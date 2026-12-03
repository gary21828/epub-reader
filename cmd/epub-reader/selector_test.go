package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListEPUBs(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.epub", "a.EPUB", "notes.txt", "sub"} {
		path := filepath.Join(dir, name)
		if name == "sub" {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	entries := listEPUBs(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.name)
	}
	want := []string{"..", "sub/", "a.EPUB", "b.epub"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("entries = %q, want %q", names, want)
	}
	if !entries[1].isDir {
		t.Fatalf("directory entry not marked as dir: %+v", entries[1])
	}
	if entries[2].isDir {
		t.Fatalf("EPUB entry marked as dir: %+v", entries[2])
	}
}

func TestSelectorRowsScroll(t *testing.T) {
	var entries []fileEntry
	for i := 0; i < 10; i++ {
		entries = append(entries, fileEntry{name: string(rune('a' + i))})
	}

	rows := selectorRows(entries, 8, 4, true)
	if len(rows) != 4 {
		t.Fatalf("got %d rows, want 4", len(rows))
	}
	if !strings.Contains(rows[2].text, "▸") || !strings.Contains(rows[2].text, "i") {
		t.Fatalf("selection not visible: %q", rows[2].text)
	}

	// The inactive panel has no highlight marker.
	if rows := selectorRows(entries, 8, 4, false); strings.Contains(rows[2].text, "▸") {
		t.Fatalf("inactive panel has a highlight: %q", rows[2].text)
	}
}

func TestSelectorLayoutWidths(t *testing.T) {
	lay := newSelectorLayout()
	if got := lay.fileWidth + lay.gap + lay.recentWidth + lay.gap + lay.infoWidth; got != lay.width {
		t.Fatalf("panel widths sum to %d, want %d", got, lay.width)
	}
	if lay.fileWidth <= lay.recentWidth || lay.recentWidth <= 0 {
		t.Fatalf("unexpected panel widths: %+v", lay)
	}
}

func TestReadRawKeyTab(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("\t"))
	got, err := readRawKey(r)
	if err != nil {
		t.Fatal(err)
	}
	if got != "tab" {
		t.Fatalf("readRawKey(tab) = %q, want tab", got)
	}
}

func TestHumanSize(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{512, "512 B"},
		{2048, "2.0 KB"},
		{5 * 1024 * 1024, "5.0 MB"},
	}
	for _, tc := range cases {
		if got := humanSize(tc.n); got != tc.want {
			t.Errorf("humanSize(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}
