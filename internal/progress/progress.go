package progress

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

// Progress stores reading position for a book.
type Progress struct {
	Chapter int `json:"chapter"` // 0-based chapter index
	Offset  int `json:"offset"`  // line offset within the chapter (0-based)
}

// filePath returns the progress file path for a given epub path.
func filePath(epubPath string) (string, error) {
	abs, err := filepath.Abs(epubPath)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	hash := hex.EncodeToString(sum[:8]) // short hash is enough

	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	dir = filepath.Join(dir, "cli-epub-reader")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, hash+".json"), nil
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
