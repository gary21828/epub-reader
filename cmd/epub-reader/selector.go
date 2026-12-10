package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cli-epub-reader/internal/progress"
)

// fileEntry is one row in the file selector.
type fileEntry struct {
	name    string
	path    string
	isDir   bool
	size    int64
	modTime time.Time
}

// selectorLayout describes the three selector panels.
type selectorLayout struct {
	width       int
	fileWidth   int
	recentWidth int
	infoWidth   int
	gap         int
	pageSize    int
}

// selectEPUB chooses an EPUB file. On a terminal it opens an interactive file
// browser; otherwise it reads a single path from stdin. It reports whether a
// file was selected.
func selectEPUB(reader *bufio.Reader) (string, bool) {
	restore, raw := makeRawIfTerminal()
	defer restore()

	if !raw {
		fmt.Print("EPUB file (blank to cancel): ")
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", false
		}
		path := strings.TrimSpace(line)
		return path, path != ""
	}

	return fileSelectorLoop(reader)
}

func fileSelectorLoop(reader *bufio.Reader) (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	active := 0 // 0 = files, 1 = recent books
	selFile, selRecent := 0, 0

	for {
		files := listEPUBs(dir)
		if len(files) == 0 {
			files = []fileEntry{{name: "(no EPUB files here)"}}
		}
		recent := recentEntries()
		if selFile >= len(files) {
			selFile = len(files) - 1
		}
		if selFile < 0 {
			selFile = 0
		}
		if selRecent >= len(recent) {
			selRecent = len(recent) - 1
		}
		if selRecent < 0 {
			selRecent = 0
		}

		lay := newSelectorLayout()
		left := selectorRows(files, selFile, lay.pageSize, active == 0)
		mid := selectorRows(recent, selRecent, lay.pageSize, active == 1)

		var right []string
		if active == 0 {
			right = selectorInfo(files[selFile])
		} else if len(recent) > 0 {
			right = recentInfo(recent[selRecent])
		} else {
			right = []string{"No recent books yet", "", "Open a book and it will", "appear on this panel."}
		}

		activeName := "FILES"
		if active == 1 {
			activeName = "RECENT"
		}
		status := fmt.Sprintf("[%s]  Tab/→ switch  ↑/↓ move  PgUp/PgDn page  Enter open  ←/h up  q cancel   |   %s",
			activeName, dir)

		renderSelector(lay,
			cellLine{text: "FILES", style: panelHeaderStyle(active == 0)},
			cellLine{text: "RECENT BOOKS", style: panelHeaderStyle(active == 1)},
			cellLine{text: "DETAILS", style: ansiBold},
			left, mid, right, status)

		fmt.Print("› ")
		key, err := readRawKey(reader)
		if err != nil {
			return "", false
		}

		switch key {
		case "tab", "right":
			active = 1
		case "left":
			if active == 1 {
				active = 0
			} else {
				dir = filepath.Dir(dir)
				selFile = 0
			}
		case "backspace", "h":
			if active == 0 {
				dir = filepath.Dir(dir)
				selFile = 0
			}
		case "up", "k":
			if active == 0 {
				if selFile > 0 {
					selFile--
				}
			} else if selRecent > 0 {
				selRecent--
			}
		case "down", "j":
			if active == 0 {
				if selFile+1 < len(files) {
					selFile++
				}
			} else if selRecent+1 < len(recent) {
				selRecent++
			}
		case "pgup":
			if active == 0 {
				selFile -= lay.pageSize
				if selFile < 0 {
					selFile = 0
				}
			} else {
				selRecent -= lay.pageSize
				if selRecent < 0 {
					selRecent = 0
				}
			}
		case "pgdn":
			if active == 0 {
				selFile += lay.pageSize
				if selFile >= len(files) {
					selFile = len(files) - 1
				}
			} else {
				selRecent += lay.pageSize
				if selRecent >= len(recent) {
					selRecent = len(recent) - 1
				}
			}
		case "enter":
			if active == 1 {
				if len(recent) > 0 {
					return recent[selRecent].path, true
				}
				continue
			}
			f := files[selFile]
			if f.isDir && f.path != "" {
				dir = f.path
				selFile = 0
				continue
			}
			if f.path == "" {
				continue
			}
			return f.path, true
		case "q", "ctrl-c":
			return "", false
		}
	}
}

func panelHeaderStyle(active bool) string {
	if active {
		return ansiReverse
	}
	return ansiBold
}

// selectorLayout splits the terminal into three panels: files, recent books
// and details.
func newSelectorLayout() selectorLayout {
	base := getLayout()
	gap := 3
	avail := base.width - 2*gap
	if avail < 12 {
		avail = 12
	}
	fileWidth := avail * 4 / 10
	recentWidth := avail * 3 / 10
	infoWidth := avail - fileWidth - recentWidth
	return selectorLayout{
		width:       base.width,
		fileWidth:   fileWidth,
		recentWidth: recentWidth,
		infoWidth:   infoWidth,
		gap:         gap,
		pageSize:    base.pageSize,
	}
}

// renderSelector draws the three panels, their rules, and a status line. It
// uses CRLF so the display renders correctly while stdin is in raw mode.
func renderSelector(lay selectorLayout, leftHeader, midHeader, rightHeader cellLine, left, mid []cellLine, right []string, footer string) {
	var frame strings.Builder
	frame.WriteString(clearFrame)
	writeLine(&frame, joinSelector(lay, leftHeader, midHeader, rightHeader))
	writeLine(&frame, selectorRule(lay, "┬"))
	for i := 0; i < lay.pageSize; i++ {
		var l, m cellLine
		if i < len(left) {
			l = left[i]
		}
		if i < len(mid) {
			m = mid[i]
		}
		r := ""
		if i < len(right) {
			r = right[i]
		}
		writeLine(&frame, joinSelector(lay, l, m, cellLine{text: r}))
	}
	writeLine(&frame, selectorRule(lay, "┴"))
	writeLine(&frame, fit(footer, lay.width))
	fmt.Print(frame.String())
}

func joinSelector(lay selectorLayout, a, b, c cellLine) string {
	render := func(text, style string, width int) string {
		out := fit(text, width)
		if style != "" {
			out = style + out + ansiReset
		}
		return out
	}
	sep := strings.Repeat(" ", lay.gap/2) + "│" + strings.Repeat(" ", lay.gap-lay.gap/2-1)
	return render(a.text, a.style, lay.fileWidth) +
		sep + render(b.text, b.style, lay.recentWidth) +
		sep + render(c.text, c.style, lay.infoWidth)
}

// selectorRule draws a panel border. joiner is "┬" at the top and "┴" at the
// bottom so the dividers terminate at the border.
func selectorRule(lay selectorLayout, joiner string) string {
	sep := "─" + joiner + "─"
	return strings.Repeat("─", lay.fileWidth) + sep +
		strings.Repeat("─", lay.recentWidth) + sep +
		strings.Repeat("─", lay.infoWidth)
}

// listEPUBs returns directories and EPUB files in dir, with a leading ".."
// entry for the parent directory.
func listEPUBs(dir string) []fileEntry {
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	entries := []fileEntry{{name: "..", path: filepath.Dir(dir), isDir: true}}
	for _, item := range items {
		name := item.Name()
		if item.IsDir() {
			entries = append(entries, fileEntry{
				name:  name + "/",
				path:  filepath.Join(dir, name),
				isDir: true,
			})
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".epub") {
			continue
		}
		info, err := item.Info()
		if err != nil {
			continue
		}
		entries = append(entries, fileEntry{
			name:    name,
			path:    filepath.Join(dir, name),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}

	sort.SliceStable(entries[1:], func(i, j int) bool {
		a, b := entries[i+1], entries[j+1]
		if a.isDir != b.isDir {
			return a.isDir
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
	return entries
}

// recentEntries returns the recently opened books that still exist on disk.
func recentEntries() []fileEntry {
	var out []fileEntry
	for _, path := range progress.RecentLoad() {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		out = append(out, fileEntry{
			name:    filepath.Base(path),
			path:    path,
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}
	return out
}

// selectorRows returns the visible slice of entries with the selection in
// view. Only the active panel shows a highlighted marker.
func selectorRows(entries []fileEntry, selected, rows int, active bool) []cellLine {
	if rows <= 0 || len(entries) == 0 {
		return nil
	}
	start := 0
	if selected >= rows {
		start = selected - rows/2
	}
	if start+rows > len(entries) {
		start = len(entries) - rows
	}
	if start < 0 {
		start = 0
	}
	end := start + rows
	if end > len(entries) {
		end = len(entries)
	}

	out := make([]cellLine, 0, end-start)
	for i := start; i < end; i++ {
		marker := "  "
		style := ""
		if active && i == selected {
			marker = "▸ "
			style = ansiReverse
		}
		text := fmt.Sprintf("%s%s", marker, entries[i].name)
		out = append(out, cellLine{text: text, style: style})
	}
	return out
}

// selectorInfo builds the details panel for a file or directory.
func selectorInfo(e fileEntry) []string {
	if e.isDir {
		return []string{
			"Directory",
			e.name,
			e.path,
			"",
			"Press Enter to open",
		}
	}
	return []string{
		"EPUB file",
		e.name,
		fmt.Sprintf("Size: %s", humanSize(e.size)),
		"Modified: " + e.modTime.Format("2006-01-02 15:04"),
		e.path,
		"Press Enter to read",
	}
}

// recentInfo builds the details panel for a recently opened book.
func recentInfo(e fileEntry) []string {
	return []string{
		"Recently opened",
		e.name,
		fmt.Sprintf("Size: %s", humanSize(e.size)),
		"Modified: " + e.modTime.Format("2006-01-02 15:04"),
		e.path,
		"Press Enter to read",
	}
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	for _, suffix := range []string{"KB", "MB", "GB"} {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%.1f TB", value/unit)
}
