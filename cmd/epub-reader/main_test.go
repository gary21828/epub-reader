package main

import (
	"bufio"
	"strings"
	"testing"

	"cli-epub-reader/internal/epub"
)

func TestReadChapterCommandMouse(t *testing.T) {
	tests := []struct {
		name   string
		report string
		want   string
	}{
		{"wheel up", "\x1b[<64;20;10M", "pageup"},
		{"wheel down", "\x1b[<65;20;10M", "pagedown"},
		{"wheel with modifiers", "\x1b[<85;20;10M", "pagedown"},
		{"horizontal wheel", "\x1b[<66;20;10M", "ignore"},
		{"click", "\x1b[<0;20;10M", "ignore"},
		{"release", "\x1b[<0;20;10m", "ignore"},
		{"long report", "\x1b[<64;" + strings.Repeat("1", 32) + ";10M", "ignore"},
		{"page up key", "\x1b[5~", "pageup"},
		{"right arrow key", "\x1b[C", "pagedown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := bufio.NewReader(strings.NewReader(tt.report + "q"))
			if got, err := readChapterCommand(reader, true); err != nil || got != tt.want {
				t.Fatalf("readChapterCommand() = %q, %v, want %q", got, err, tt.want)
			}
			if got, err := readChapterCommand(reader, true); err != nil || got != "quit" {
				t.Fatalf("next command = %q, %v, want quit", got, err)
			}
		})
	}
}

func TestDisplayWidth(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"你好", 4},
		{"a你b", 4},
		{"e\u0301", 1}, // combining acute accent
		{"▸", 1},
	}
	for _, tc := range cases {
		if got := displayWidth(tc.in); got != tc.want {
			t.Errorf("displayWidth(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestFit(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"abc", 5, "abc  "},
		{"abcdef", 5, "abcd…"},
		{"你好", 5, "你好 "},
		{"你好世界", 5, "你好…"},
		{"你好", 3, "你…"},
		{"abc", 1, "a"},
		{"abc", 0, ""},
	}
	for _, tc := range cases {
		got := fit(tc.in, tc.width)
		if got != tc.want {
			t.Errorf("fit(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
		}
		if tc.width > 0 && displayWidth(got) != tc.width {
			t.Errorf("fit(%q, %d) width = %d, want %d", tc.in, tc.width, displayWidth(got), tc.width)
		}
	}
}

func TestWrapTextASCII(t *testing.T) {
	got := wrapText("the quick brown fox", 10)
	want := []string{"the quick", "brown fox"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("wrapText = %q, want %q", got, want)
	}
}

func TestWrapTextLongWord(t *testing.T) {
	got := wrapText("abcdefghij", 4)
	want := []string{"abcd", "efgh", "ij"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("wrapText = %q, want %q", got, want)
	}
}

func TestWrapTextCJK(t *testing.T) {
	const input = "你好世界你好世界"
	got := wrapText(input, 5)
	if strings.Join(got, "") != input {
		t.Fatalf("wrapText dropped characters: %q", got)
	}
	for _, line := range got {
		if w := displayWidth(line); w > 5 {
			t.Errorf("line %q has width %d, want <= 5", line, w)
		}
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"abc", 5, "abc"},
		{"abcdef", 5, "abcd…"},
		{"你好世界", 5, "你好…"},
		{"你好世界", 3, "你…"},
	}
	for _, tc := range cases {
		if got := truncate(tc.in, tc.max); got != tc.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
		}
	}
}

func TestJoinRowWidth(t *testing.T) {
	lay := layout{leftWidth: 10, rightWidth: 20, gap: 3}
	row := joinRow(lay, cellLine{text: "chapter", style: ansiReverse}, cellLine{text: "text"})
	plain := strings.NewReplacer(ansiReverse, "", ansiReset, "").Replace(row)
	if got, want := displayWidth(plain), 33; got != want {
		t.Fatalf("row width = %d, want %d (%q)", got, want, plain)
	}
}

func TestReadMenuCommandRaw(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"\x1b[A", "up"},
		{"\x1b[B", "down"},
		{"\x1b[1;5A", "up"}, // Ctrl+Up
		{"\x1b[5~", "pgup"},
		{"\x1b[6~", "pgdn"},
		{"\x1b[H", "unknown"},
		{"\r", "enter"},
		{"\n", "enter"},
		{"\x7f", "backspace"},
		{"j", "down"},
		{"k", "up"},
		{"n", "pgdn"},
		{"p", "pgup"},
		{"q", "back"},
		{"7", "7"},
	}
	for _, tc := range cases {
		r := bufio.NewReader(strings.NewReader(tc.in))
		got, err := readMenuCommand(r, true)
		if err != nil {
			t.Fatalf("readMenuCommand(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("readMenuCommand(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestReadMenuCommandLine(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"\n", "enter"},
		{"j\n", "down"},
		{"k\n", "up"},
		{"n\n", "pgdn"},
		{"p\n", "pgup"},
		{"q\n", "back"},
		{"120\n", "line:120"},
	}
	for _, tc := range cases {
		r := bufio.NewReader(strings.NewReader(tc.in))
		got, err := readMenuCommand(r, false)
		if err != nil {
			t.Fatalf("readMenuCommand(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("readMenuCommand(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestReadChapterCommandSwitch(t *testing.T) {
	// Line mode (piped input).
	r := bufio.NewReader(strings.NewReader("s\n"))
	got, err := readChapterCommand(r, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != "selector" {
		t.Fatalf("readChapterCommand(s) = %q, want selector", got)
	}

	// Raw key from readRawKey.
	if key, err := readRawKey(bufio.NewReader(strings.NewReader("s"))); err != nil || key != "s" {
		t.Fatalf("readRawKey(s) = %q, %v", key, err)
	}
}

func TestReadBookmarkCommandRaw(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"\r", "enter"},
		{"\x1b[A", "up"},
		{"\x1b[B", "down"},
		{"\x1b[5~", "pgup"},
		{"\x1b[6~", "pgdn"},
		{"d", "delete"},
		{"q", "back"},
	}
	for _, tc := range cases {
		r := bufio.NewReader(strings.NewReader(tc.in))
		got, err := readBookmarkCommand(r, true)
		if err != nil {
			t.Fatalf("readBookmarkCommand(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("readBookmarkCommand(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestReadBookmarkCommandLine(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"\n", "enter"},
		{"j\n", "down"},
		{"k\n", "up"},
		{"n\n", "pgdn"},
		{"p\n", "pgup"},
		{"d\n", "delete"},
		{"q\n", "back"},
	}
	for _, tc := range cases {
		r := bufio.NewReader(strings.NewReader(tc.in))
		got, err := readBookmarkCommand(r, false)
		if err != nil {
			t.Fatalf("readBookmarkCommand(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("readBookmarkCommand(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestChapterLineBookmarkMarker(t *testing.T) {
	chapters := []epub.Chapter{{Title: "One"}, {Title: "Two"}}
	marks := map[int]bool{0: true}

	if got := chapterLine(chapters, 0, 0, marks).text; !strings.HasPrefix(got, "▸*") {
		t.Errorf("selected bookmarked chapter line = %q, want ▸* prefix", got)
	}
	if got := chapterLine(chapters, 0, 1, marks).text; !strings.HasPrefix(got, " *") {
		t.Errorf("bookmarked chapter line = %q, want ' *' prefix", got)
	}
	if got := chapterLine(chapters, 1, 1, marks).text; !strings.HasPrefix(got, "▸ ") {
		t.Errorf("selected unbookmarked chapter line = %q, want '▸ ' prefix", got)
	}
}
