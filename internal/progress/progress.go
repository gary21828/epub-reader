package progress

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Bookmark marks a saved location in a book.
type Bookmark struct {
	Chapter int `json:"chapter"` // 0-based chapter index
	Offset  int `json:"offset"`  // line offset within the chapter (0-based)
}

// Progress stores reading position and bookmarks for a book.
type Progress struct {
	Chapter   int        `json:"chapter"`             // 0-based chapter index
	Offset    int        `json:"offset"`              // line offset within the chapter (0-based)
	Bookmarks []Bookmark `json:"bookmarks,omitempty"` // saved locations, sorted by chapter/offset
}

// ToggleBookmark adds a bookmark at the given location, or removes it if one
// already exists there. It reports whether the bookmark was added.
func (p *Progress) ToggleBookmark(chapter, offset int) bool {
	for i, b := range p.Bookmarks {
		if b.Chapter == chapter && b.Offset == offset {
			p.Bookmarks = append(p.Bookmarks[:i], p.Bookmarks[i+1:]...)
			return false
		}
	}
	p.Bookmarks = append(p.Bookmarks, Bookmark{Chapter: chapter, Offset: offset})
	sort.Slice(p.Bookmarks, func(i, j int) bool {
		if p.Bookmarks[i].Chapter != p.Bookmarks[j].Chapter {
			return p.Bookmarks[i].Chapter < p.Bookmarks[j].Chapter
		}
		return p.Bookmarks[i].Offset < p.Bookmarks[j].Offset
	})
	return true
}

// RemoveBookmark removes the bookmark at index i.
func (p *Progress) RemoveBookmark(i int) {
	if i < 0 || i >= len(p.Bookmarks) {
		return
	}
	p.Bookmarks = append(p.Bookmarks[:i], p.Bookmarks[i+1:]...)
}

// configFile locates an epub-reader config file. Existing files in the
// old directory stay in use so upgrades preserve reading history.
func configFile(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	currentDir := filepath.Join(dir, "epub-reader")
	currentPath := filepath.Join(currentDir, name)
	if _, err := os.Stat(currentPath); !os.IsNotExist(err) {
		return currentPath, err
	}

	legacyPath := filepath.Join(dir, "cli-epub-reader", name)
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		return legacyPath, err
	}
	if err := os.MkdirAll(currentDir, 0o755); err != nil {
		return "", err
	}
	return currentPath, nil
}

// filePath returns the progress file path for a given epub path.
func filePath(epubPath string) (string, error) {
	abs, err := filepath.Abs(epubPath)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	hash := hex.EncodeToString(sum[:8]) // short hash is enough
	return configFile(hash + ".json")
}

// Exists reports whether saved progress exists for the given epub path.
func Exists(epubPath string) bool {
	path, err := filePath(epubPath)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// Load reads progress for the given epub path. Returns zero value if none exists.
func Load(epubPath string) (Progress, error) {
	path, err := filePath(epubPath)
	if err != nil {
		return Progress{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Progress{}, nil
		}
		return Progress{}, err
	}
	var p Progress
	if err := json.Unmarshal(data, &p); err != nil {
		return Progress{}, err
	}
	return p, nil
}

// Save writes progress for the given epub path.
func Save(epubPath string, p Progress) error {
	path, err := filePath(epubPath)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Clear removes the progress file.
func Clear(epubPath string) error {
	path, err := filePath(epubPath)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Path returns the progress file path (useful for debugging).
func Path(epubPath string) (string, error) {
	return filePath(epubPath)
}
