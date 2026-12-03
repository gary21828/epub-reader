package progress

import (
	"encoding/json"
	"testing"
)

func TestToggleBookmark(t *testing.T) {
	var p Progress
	if !p.ToggleBookmark(2, 40) {
		t.Fatal("expected bookmark to be added")
	}
	if !p.ToggleBookmark(0, 10) {
		t.Fatal("expected bookmark to be added")
	}
	if !p.ToggleBookmark(2, 5) {
		t.Fatal("expected bookmark to be added")
	}
	if len(p.Bookmarks) != 3 {
		t.Fatalf("got %d bookmarks, want 3", len(p.Bookmarks))
	}
	want := []Bookmark{{0, 10}, {2, 5}, {2, 40}}
	for i, b := range want {
		if p.Bookmarks[i] != b {
			t.Errorf("bookmark %d = %+v, want %+v", i, p.Bookmarks[i], b)
		}
	}

	if p.ToggleBookmark(2, 5) {
		t.Fatal("expected bookmark to be removed")
	}
	if len(p.Bookmarks) != 2 {
		t.Fatalf("got %d bookmarks, want 2", len(p.Bookmarks))
	}
}

func TestRemoveBookmark(t *testing.T) {
	p := Progress{Bookmarks: []Bookmark{{1, 2}, {3, 4}}}
	p.RemoveBookmark(0)
	if len(p.Bookmarks) != 1 || p.Bookmarks[0] != (Bookmark{3, 4}) {
		t.Fatalf("unexpected bookmarks: %+v", p.Bookmarks)
	}
	p.RemoveBookmark(5) // out of range: no-op
	if len(p.Bookmarks) != 1 {
		t.Fatalf("out-of-range removal changed bookmarks: %+v", p.Bookmarks)
	}
}

func TestProgressJSON(t *testing.T) {
	// Old files without bookmarks still load.
	var old Progress
	if err := json.Unmarshal([]byte(`{"chapter":4,"offset":12}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.Chapter != 4 || old.Offset != 12 || len(old.Bookmarks) != 0 {
		t.Fatalf("unexpected old progress: %+v", old)
	}

	data, err := json.Marshal(Progress{
		Chapter:   1,
		Offset:    2,
		Bookmarks: []Bookmark{{3, 4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"chapter":1,"offset":2,"bookmarks":[{"chapter":3,"offset":4}]}` {
		t.Fatalf("unexpected JSON: %s", data)
	}
}
