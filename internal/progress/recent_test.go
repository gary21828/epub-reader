package progress

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecentAdd(t *testing.T) {
	// Redirect the config dir so the test doesn't touch the user's files.
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	RecentAdd("/books/a.epub")
	RecentAdd("/books/b.epub")
	RecentAdd("/books/a.epub") // duplicate moves it back to the front

	got := RecentLoad()
	want := []string{"/books/a.epub", "/books/b.epub"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestRecentAddLimit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	for i := 0; i < MaxRecent+5; i++ {
		RecentAdd(filepath.Join("/books", string(rune('a'+i))+".epub"))
	}
	got := RecentLoad()
	if len(got) != MaxRecent {
		t.Fatalf("got %d recent books, want %d", len(got), MaxRecent)
	}
	// Most recent is the last one added.
	if want := filepath.Join("/books", string(rune('a'+MaxRecent+4))+".epub"); got[0] != want {
		t.Fatalf("most recent = %q, want %q", got[0], want)
	}

	path, err := configFile("recent.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("recent file not written: %v", err)
	}
}
