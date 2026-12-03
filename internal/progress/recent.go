package progress

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// MaxRecent is the number of recently opened books kept in the list.
const MaxRecent = 10

// RecentLoad returns the most recently opened books (most recent first).
func RecentLoad() []string {
	path, err := configFile("recent.json")
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var paths []string
	if err := json.Unmarshal(data, &paths); err != nil {
		return nil
	}
	return paths
}

// RecentAdd records path as the most recently opened book, keeping at most
// MaxRecent entries and dropping any earlier duplicate.
func RecentAdd(path string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return
	}

	paths := RecentLoad()
	kept := make([]string, 0, len(paths)+1)
	kept = append(kept, abs)
	for _, p := range paths {
		if p == abs {
			continue
		}
		kept = append(kept, p)
		if len(kept) == MaxRecent {
			break
		}
	}

	config, err := configFile("recent.json")
	if err != nil {
		return
	}
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(config, data, 0o644)
}
