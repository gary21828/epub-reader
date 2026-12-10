package main

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode"

	"cli-epub-reader/internal/epub"
	"cli-epub-reader/internal/progress"
	"golang.org/x/term"
)

const (
	ansiReset   = "\033[0m"
	ansiBold    = "\033[1m"
	ansiReverse = "\033[7m"

	clearFrame     = "\033[2J\033[H"
	enterAltScreen = "\033[?1049h"
	leaveAltScreen = "\033[?1049l"
	enableMouse    = "\033[?1000h\033[?1006h"
	disableMouse   = "\033[?1006l\033[?1000l"
)

// layout describes the geometry of the two-pane screen.
type layout struct {
	width      int
	leftWidth  int
	rightWidth int
	gap        int
	pageSize   int
}

// cellLine is one line of a pane. style is an ANSI prefix applied after the
// text has been padded, so highlighting spans the full pane width.
type cellLine struct {
	text  string
	style string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func run() error {
	restore := openAlternateScreen()
	defer restore()
	reader := bufio.NewReader(os.Stdin)

	epubPath := ""
	if len(os.Args) >= 2 {
		epubPath = os.Args[1]
	} else {
		chosen, ok := selectEPUB(reader)
		if !ok {
			return fmt.Errorf("No EPUB selected.")
		}
		epubPath = chosen
		clearScreen()
	}

	// Reading one book at a time; "switch book" returns the next path.
	for epubPath != "" {
		next, err := readBook(epubPath, reader)
		if err != nil {
			return fmt.Errorf("Error: %w", err)
		}
		epubPath = next
		if epubPath != "" {
			clearScreen()
		}
	}
	return nil
}

// readBook opens and reads one book. It returns the path of another book to
// open, or "" when the app should exit.
func readBook(epubPath string, reader *bufio.Reader) (string, error) {
	book, err := epub.Open(epubPath)
	if err != nil {
		return "", fmt.Errorf("open epub: %w", err)
	}
	defer book.Close()
	progress.RecentAdd(epubPath)

	fmt.Printf("Title:  %s\n", book.Title())
	fmt.Printf("Author: %s\n\n", book.Author())

	chapters := book.Chapters()
	if len(chapters) == 0 {
		return "", fmt.Errorf("no chapters found")
	}

	prog, _ := progress.Load(epubPath)

	// Drop bookmarks that point outside this book (e.g. the file changed).
	if len(prog.Bookmarks) > 0 {
		valid := prog.Bookmarks[:0]
		for _, b := range prog.Bookmarks {
			if b.Chapter >= 0 && b.Chapter < len(chapters) {
				valid = append(valid, b)
			}
		}
		prog.Bookmarks = valid
	}

	// Offer to resume, but only when progress has actually been saved.
	current := 0
	offset := 0
	if progress.Exists(epubPath) && prog.Chapter >= 0 && prog.Chapter < len(chapters) {
		fmt.Printf("Resume from chapter %d (%s) at line %d? [Y/n]: ",
			prog.Chapter+1, truncate(chapters[prog.Chapter].Title, 40), prog.Offset)
		input, err := reader.ReadString('\n')
		if err != nil && strings.TrimSpace(input) == "" {
			// No more input: start from the beginning and let the reader exit.
		} else if strings.TrimSpace(strings.ToLower(input)) != "n" {
			current = prog.Chapter
			offset = prog.Offset
		}
	}

	save := func() {
		prog.Chapter = current
		prog.Offset = offset
		_ = progress.Save(epubPath, prog)
	}

	notice := ""
	startOnLastPage := false
	for {
		action, newOffset := readChapter(chapters, current, offset, startOnLastPage, prog.Bookmarks, notice, reader)
		notice = ""
		startOnLastPage = false
		offset = newOffset
		save()

		switch action {
		case "next":
			if current+1 < len(chapters) {
				current++
				offset = 0
				save()
			} else {
				fmt.Println("End of book.")
				chosen := showChapterMenu(chapters, current, prog.Bookmarks, reader)
				if chosen < 0 {
					return "", nil
				}
				current = chosen
				offset = 0
				save()
			}
		case "prev":
			if current > 0 {
				current--
				offset = 0
				save()
			}
			// At the first chapter: keep the current page.
		case "previous-page":
			current--
			startOnLastPage = true
		case "menu":
			if chosen := showChapterMenu(chapters, current, prog.Bookmarks, reader); chosen >= 0 {
				current = chosen
				offset = 0
				save()
			}
		case "bookmark":
			if prog.ToggleBookmark(current, offset) {
				notice = "Bookmark added"
			} else {
				notice = "Bookmark removed"
			}
			save()
		case "bookmarks":
			if len(prog.Bookmarks) == 0 {
				notice = "No bookmarks yet — press b to add one"
				continue
			}
			if bm, ok := showBookmarks(chapters, &prog, save, reader); ok {
				current = bm.Chapter
				offset = bm.Offset
				save()
			}
		case "selector":
			// Position is already saved above; close this book and pick another.
			chosen, ok := selectEPUB(reader)
			if !ok {
				notice = "Switch cancelled"
				continue
			}
			return chosen, nil
		case "quit":
			return "", nil
		}
	}
}

// showChapterMenu displays the table of contents on the left and a preview of
// the highlighted chapter on the right. It returns the selected chapter index,
// or -1 when the user backs out.
func showChapterMenu(chapters []epub.Chapter, current int, bookmarks []progress.Bookmark, reader *bufio.Reader) int {
	restore, raw := makeRawIfTerminal()
	defer restore()
	return chapterMenuLoop(chapters, current, bookmarkChapters(bookmarks), reader, raw)
}

func chapterMenuLoop(chapters []epub.Chapter, current int, marks map[int]bool, reader *bufio.Reader, raw bool) int {
	lay := getLayout()
	rows := lay.pageSize
	if rows < 1 {
		rows = 1
	}
	totalPages := (len(chapters) + rows - 1) / rows

	page := 0
	if current >= 0 {
		page = current / rows
	}
	selected := current
	if selected < 0 || selected >= len(chapters) {
		selected = page * rows
	}

	// jump holds the chapter number as the user types it.
	jump := ""

	for {
		start := page * rows
		end := start + rows
		if end > len(chapters) {
			end = len(chapters)
		}
		if selected < start {
			selected = start
		}
		if selected >= end {
			selected = end - 1
		}

		var left []cellLine
		for i := start; i < end; i++ {
			left = append(left, chapterLine(chapters, i, selected, marks))
		}

		right := chapterPreview(chapters[selected], lay.rightWidth, rows)
		header := "Preview: " + chapters[selected].Title
		status := fmt.Sprintf("TOC %d/%d  •  ↑/↓ move  [n/p] page  [0-9] jump  [enter] open  [q] back",
			page+1, totalPages)
		if jump != "" {
			status = fmt.Sprintf("Jump to chapter: %s  •  [enter] go  [backspace] edit  [q] cancel", jump)
		}

		renderScreen(lay, "CONTENTS", header, left, right, status)

		fmt.Print("› ")
		cmd, err := readMenuCommand(reader, raw)
		if err != nil {
			return -1
		}

		switch cmd {
		case "back":
			if jump != "" {
				jump = ""
				continue
			}
			return -1
		case "backspace":
			if jump != "" {
				jump = jump[:len(jump)-1]
			}
			continue
		case "enter":
			if jump != "" {
				n, err := strconv.Atoi(jump)
				jump = ""
				if err == nil && n >= 1 && n <= len(chapters) {
					return n - 1
				}
				continue
			}
			return selected
		case "up":
			if selected > 0 {
				selected--
				if selected < page*rows {
					page--
				}
			}
			continue
		case "down":
			if selected+1 < len(chapters) {
				selected++
				if selected >= (page+1)*rows {
					page++
				}
			}
			continue
		case "pgup":
			if page > 0 {
				page--
				selected = page * rows
			}
			continue
		case "pgdn":
			if page+1 < totalPages {
				page++
				selected = page * rows
			}
			continue
		case "unknown":
			continue
		}

		if strings.HasPrefix(cmd, "line:") {
			n, err := strconv.Atoi(strings.TrimPrefix(cmd, "line:"))
			if err == nil && n >= 1 && n <= len(chapters) {
				return n - 1
			}
			continue
		}
		if len(cmd) == 1 && cmd[0] >= '0' && cmd[0] <= '9' {
			jump += cmd
			continue
		}
	}
}

// readMenuCommand reads one menu command. In raw mode a command is a single
// keypress (including arrow-key escape sequences); otherwise a whole line is
// read so piped/non-terminal input still works.
func readMenuCommand(reader *bufio.Reader, raw bool) (string, error) {
	if !raw {
		line, err := reader.ReadString('\n')
		line = strings.TrimSpace(strings.ToLower(line))
		if err != nil && line == "" {
			return "", err
		}
		switch line {
		case "", "enter":
			return "enter", nil
		case "q", "quit", "m", "back", "esc":
			return "back", nil
		case "n", "next", "pgdn":
			return "pgdn", nil
		case "p", "prev", "pgup":
			return "pgup", nil
		case "j", "down", "+":
			return "down", nil
		case "k", "up", "-":
			return "up", nil
		}
		if _, err := strconv.Atoi(line); err == nil {
			return "line:" + line, nil
		}
		return "unknown", nil
	}

	key, err := readRawKey(reader)
	if err != nil {
		return "", err
	}
	switch key {
	case "enter":
		return "enter", nil
	case "backspace":
		return "backspace", nil
	case "up":
		return "up", nil
	case "down":
		return "down", nil
	case "pgup":
		return "pgup", nil
	case "pgdn":
		return "pgdn", nil
	case "ctrl-c":
		return "back", nil
	case "j":
		return "down", nil
	case "k":
		return "up", nil
	case "n":
		return "pgdn", nil
	case "p":
		return "pgup", nil
	case "q", "m":
		return "back", nil
	}
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		return key, nil
	}
	return "unknown", nil
}

// readRawKey reads a single keypress from a terminal in raw mode.
func readRawKey(reader *bufio.Reader) (string, error) {
	b, err := reader.ReadByte()
	if err != nil {
		return "", err
	}
	switch {
	case b == '\r' || b == '\n':
		return "enter", nil
	case b == '\t':
		return "tab", nil
	case b == 0x7f || b == 0x08:
		return "backspace", nil
	case b == 0x03:
		return "ctrl-c", nil
	case b == 0x1b:
		return readEscapeSequence(reader)
	}
	if b >= 0x20 && b < 0x7f {
		return string(b), nil
	}
	return "unknown", nil
}

// readEscapeSequence consumes a CSI/SS3 sequence (arrows, PgUp/PgDn, etc.).
func readEscapeSequence(reader *bufio.Reader) (string, error) {
	b2, err := reader.ReadByte()
	if err != nil {
		return "", err
	}
	if b2 != '[' && b2 != 'O' {
		return "unknown", nil
	}
	var sequence [32]byte
	length := 0
	for {
		c, err := reader.ReadByte()
		if err != nil {
			return "", err
		}
		if length < len(sequence) {
			sequence[length] = c
			length++
		}
		if c >= 0x40 && c <= 0x7e {
			break
		}
	}
	if length == len(sequence) {
		return "unknown", nil
	}
	seq := sequence[:length]
	final := seq[len(seq)-1]
	if b2 == '[' && seq[0] == '<' {
		if final == 'M' {
			return readMouseWheel(seq[1 : len(seq)-1]), nil
		}
		return "unknown", nil
	}
	switch final {
	case 'A':
		return "up", nil
	case 'B':
		return "down", nil
	case 'C':
		return "right", nil
	case 'D':
		return "left", nil
	case '~':
		if len(seq) >= 2 && seq[0] == '5' {
			return "pgup", nil
		}
		if len(seq) >= 2 && seq[0] == '6' {
			return "pgdn", nil
		}
	}
	return "unknown", nil
}

func readMouseWheel(report []byte) string {
	button, _, ok := strings.Cut(string(report), ";")
	code, err := strconv.Atoi(button)
	if !ok || err != nil {
		return "unknown"
	}
	const modifiers = 4 | 8 | 16
	switch code &^ modifiers {
	case 64:
		return "wheel-up"
	case 65:
		return "wheel-down"
	}
	return "unknown"
}

// readChapterCommand reads one reading-view command. On a terminal a single
// keypress is used; otherwise a line is read so piped input still works.
func readChapterCommand(reader *bufio.Reader, raw bool) (string, error) {
	if raw {
		key, err := readRawKey(reader)
		if err != nil {
			return "", err
		}
		switch key {
		case "enter":
			return "", nil
		case "n", "down":
			return "next", nil
		case "p", "up":
			return "prev", nil
		case "m":
			return "menu", nil
		case "b":
			return "bookmark", nil
		case "B":
			return "bookmarks", nil
		case "s":
			return "selector", nil
		case "q", "ctrl-c":
			return "quit", nil
		case "left", "pgup", "wheel-up":
			return "pageup", nil
		case "right", "pgdn", "wheel-down":
			return "pagedown", nil
		}
		return "ignore", nil
	}

	line, err := reader.ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	if err != nil && line == "" {
		return "", err
	}
	switch line {
	case "", "enter":
		return "", nil
	case "n", "next", "down":
		return "next", nil
	case "p", "prev", "up":
		return "prev", nil
	case "m", "menu":
		return "menu", nil
	case "b", "bookmark":
		return "bookmark", nil
	case "bookmarks", "blist":
		return "bookmarks", nil
	case "s", "switch", "selector":
		return "selector", nil
	case "q", "quit":
		return "quit", nil
	case "pgup", "pageup":
		return "pageup", nil
	case "pgdn", "pagedown":
		return "pagedown", nil
	}
	return "", nil
}

// showBookmarks displays saved locations on the left and a page preview on the
// right. It returns the selected bookmark, or false when the user backs out.
func showBookmarks(chapters []epub.Chapter, prog *progress.Progress, save func(), reader *bufio.Reader) (progress.Bookmark, bool) {
	restore, raw := makeRawIfTerminal()
	defer restore()

	lay := getLayout()
	rows := lay.pageSize
	if rows < 1 {
		rows = 1
	}
	selected := 0

	for {
		if len(prog.Bookmarks) == 0 {
			return progress.Bookmark{}, false
		}
		if selected >= len(prog.Bookmarks) {
			selected = len(prog.Bookmarks) - 1
		}
		if selected < 0 {
			selected = 0
		}

		start := 0
		if selected >= rows {
			start = selected - rows/2
		}
		if start+rows > len(prog.Bookmarks) {
			start = len(prog.Bookmarks) - rows
		}
		if start < 0 {
			start = 0
		}
		end := start + rows
		if end > len(prog.Bookmarks) {
			end = len(prog.Bookmarks)
		}

		var left []cellLine
		for i := start; i < end; i++ {
			b := prog.Bookmarks[i]
			marker := "  "
			style := ""
			if i == selected {
				marker = "▸ "
				style = ansiReverse
			}
			ch := chapters[b.Chapter]
			pct := bookmarkPercent(ch, b.Offset, lay.rightWidth)
			text := fmt.Sprintf("%s%*d. %3d%% %s", marker, numWidth(len(chapters)), b.Chapter+1, pct, ch.Title)
			left = append(left, cellLine{text: text, style: style})
		}

		b := prog.Bookmarks[selected]
		ch := chapters[b.Chapter]
		right := chapterPage(ch, lay.rightWidth, rows, b.Offset)
		header := "Preview: " + ch.Title
		status := fmt.Sprintf("Bookmarks %d/%d  •  ↑/↓ move  [enter] open  [d] delete  [q] back",
			selected+1, len(prog.Bookmarks))

		renderScreen(lay, "BOOKMARKS", header, left, right, status)

		fmt.Print("› ")
		cmd, err := readBookmarkCommand(reader, raw)
		if err != nil {
			return progress.Bookmark{}, false
		}

		switch cmd {
		case "back":
			return progress.Bookmark{}, false
		case "enter":
			return b, true
		case "up":
			if selected > 0 {
				selected--
			}
		case "down":
			if selected+1 < len(prog.Bookmarks) {
				selected++
			}
		case "pgup":
			selected -= rows
			if selected < 0 {
				selected = 0
			}
		case "pgdn":
			selected += rows
			if selected >= len(prog.Bookmarks) {
				selected = len(prog.Bookmarks) - 1
			}
		case "delete":
			prog.RemoveBookmark(selected)
			save()
			if len(prog.Bookmarks) == 0 {
				return progress.Bookmark{}, false
			}
			if selected >= len(prog.Bookmarks) {
				selected = len(prog.Bookmarks) - 1
			}
		}
	}
}

// readBookmarkCommand reads one bookmark-list command.
func readBookmarkCommand(reader *bufio.Reader, raw bool) (string, error) {
	if raw {
		key, err := readRawKey(reader)
		if err != nil {
			return "", err
		}
		switch key {
		case "enter":
			return "enter", nil
		case "up", "k":
			return "up", nil
		case "down", "j":
			return "down", nil
		case "pgup", "p":
			return "pgup", nil
		case "pgdn", "n":
			return "pgdn", nil
		case "d":
			return "delete", nil
		case "q", "b", "B", "ctrl-c":
			return "back", nil
		}
		return "unknown", nil
	}

	line, err := reader.ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	if err != nil && line == "" {
		return "", err
	}
	switch line {
	case "", "enter":
		return "enter", nil
	case "up", "k":
		return "up", nil
	case "down", "j":
		return "down", nil
	case "pgup", "p", "prev":
		return "pgup", nil
	case "pgdn", "n", "next":
		return "pgdn", nil
	case "d", "delete":
		return "delete", nil
	case "q", "quit", "b", "back":
		return "back", nil
	}
	return "unknown", nil
}

// makeRawIfTerminal puts stdin into raw mode when it is a terminal. The
// returned restore function is always safe to call.
func makeRawIfTerminal() (restore func(), raw bool) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return func() {}, false
	}
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return func() {}, false
	}
	return func() { term.Restore(fd, oldState) }, true
}

func supportsAlternateScreen() bool {
	return os.Getenv("TERM") != "dumb" &&
		term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

func openAlternateScreen() func() {
	if !supportsAlternateScreen() {
		return func() {}
	}
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return func() {}
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	fmt.Print(enterAltScreen)
	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			term.Restore(fd, state)
			fmt.Print(disableMouse + leaveAltScreen)
		})
	}
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-signals:
			cleanup()
			os.Exit(128 + int(sig.(syscall.Signal)))
		case <-done:
		}
	}()
	return func() {
		cleanup()
		signal.Stop(signals)
		close(done)
	}
}

// wrapChapter pre-wraps a chapter and maps each display line back to the
// original content line for progress saving.
func wrapChapter(ch epub.Chapter, width int) (display []string, orig []int) {
	for i, line := range strings.Split(ch.Content, "\n") {
		wrapped := wrapText(line, width)
		for range wrapped {
			orig = append(orig, i)
		}
		display = append(display, wrapped...)
	}
	if len(display) == 0 {
		return []string{""}, []int{0}
	}
	return display, orig
}

// displayOffset maps an original line offset to a display-line offset.
func displayOffset(orig []int, lineOffset int) int {
	if lineOffset <= 0 {
		return 0
	}
	for i, o := range orig {
		if o >= lineOffset {
			return i
		}
	}
	return 0
}

// readChapter pages through a chapter starting at the given line offset while
// keeping the table of contents visible on the left.
// Returns the action and the original line offset of the displayed page.
func readChapter(chapters []epub.Chapter, idx, startOffset int, startOnLastPage bool, bookmarks []progress.Bookmark, notice string, reader *bufio.Reader) (string, int) {
	ch := chapters[idx]
	lay := getLayout()
	displayLines, displayOrig := wrapChapter(ch, lay.rightWidth)
	currentDisplay := displayOffset(displayOrig, startOffset)
	if startOnLastPage {
		currentDisplay = (len(displayLines) - 1) / lay.pageSize * lay.pageSize
	}
	marks := bookmarkChapters(bookmarks)
	left := chapterPaneLines(chapters, idx, lay.pageSize, marks)

	restore, raw := makeRawIfTerminal()
	defer restore()
	if raw && supportsAlternateScreen() {
		fmt.Print(enableMouse)
		defer fmt.Print(disableMouse)
	}

	for currentDisplay < len(displayLines) {
		end := currentDisplay + lay.pageSize
		if end > len(displayLines) {
			end = len(displayLines)
		}

		// Original line offset for the start of this page.
		origOffset := displayOrig[currentDisplay]

		right := displayLines[currentDisplay:end]

		pct := end * 100 / len(displayLines)
		status := fmt.Sprintf("Ch %d/%d • %d%% • ↑↓ch PgUp/PgDn pg b-mark B-list m-menu s-switch q-quit",
			idx+1, len(chapters), pct)
		if notice != "" {
			status = fmt.Sprintf("%s  •  Ch %d/%d  •  %d%%", notice, idx+1, len(chapters), pct)
			notice = ""
		}

		renderScreen(lay, "CONTENTS", ch.Title, left, right, status)

		fmt.Print("› ")
		cmd, err := readChapterCommand(reader, raw)
		if err != nil {
			return "quit", origOffset
		}
		switch cmd {
		case "next":
			return "next", origOffset
		case "prev":
			return "prev", origOffset
		case "menu":
			return "menu", origOffset
		case "bookmark":
			return "bookmark", origOffset
		case "bookmarks":
			return "bookmarks", origOffset
		case "selector":
			return "selector", origOffset
		case "quit":
			return "quit", origOffset
		case "pageup":
			if currentDisplay == 0 && idx > 0 {
				return "previous-page", origOffset
			}
			currentDisplay = max(0, currentDisplay-lay.pageSize)
			continue
		case "ignore":
			continue
		}

		// Enter or PageDown advances to the next page.
		if end >= len(displayLines) {
			return "next", origOffset
		}
		currentDisplay = end
	}
	return "menu", 0
}

// chapterPaneLines builds the visible chapter list, scrolling to keep the
// current chapter in view.
func chapterPaneLines(chapters []epub.Chapter, current, rows int, marks map[int]bool) []cellLine {
	if rows <= 0 {
		return nil
	}
	start := 0
	if current >= rows {
		start = current - rows/2
	}
	if start+rows > len(chapters) {
		start = len(chapters) - rows
	}
	if start < 0 {
		start = 0
	}
	end := start + rows
	if end > len(chapters) {
		end = len(chapters)
	}

	out := make([]cellLine, 0, end-start)
	for i := start; i < end; i++ {
		out = append(out, chapterLine(chapters, i, current, marks))
	}
	return out
}

// chapterLine formats one chapter row. A '*' after the marker means the
// chapter contains at least one bookmark.
func chapterLine(chapters []epub.Chapter, i, selected int, marks map[int]bool) cellLine {
	marker := "  "
	style := ""
	if i == selected {
		marker = "▸ "
		style = ansiReverse
	}
	if marks[i] {
		if i == selected {
			marker = "▸*"
		} else {
			marker = " *"
		}
	}
	text := fmt.Sprintf("%s%*d. %s", marker, numWidth(len(chapters)), i+1, chapters[i].Title)
	return cellLine{text: text, style: style}
}

func bookmarkChapters(bookmarks []progress.Bookmark) map[int]bool {
	marks := make(map[int]bool, len(bookmarks))
	for _, b := range bookmarks {
		marks[b.Chapter] = true
	}
	return marks
}

// chapterPage returns one page of a chapter starting at the given line offset.
func chapterPage(ch epub.Chapter, width, rows, offset int) []string {
	if rows <= 0 {
		return nil
	}
	display, orig := wrapChapter(ch, width)
	start := displayOffset(orig, offset)
	end := start + rows
	if end > len(display) {
		end = len(display)
	}
	return display[start:end]
}

// bookmarkPercent estimates the reading progress of a bookmark within its
// chapter, based on display lines.
func bookmarkPercent(ch epub.Chapter, offset, width int) int {
	display, orig := wrapChapter(ch, width)
	if len(display) == 0 {
		return 0
	}
	pct := displayOffset(orig, offset) * 100 / len(display)
	if pct > 100 {
		pct = 100
	}
	return pct
}

// chapterPreview returns the first rows display lines of a chapter.
func chapterPreview(ch epub.Chapter, width, rows int) []string {
	if rows <= 0 {
		return nil
	}
	var out []string
	for _, line := range strings.Split(ch.Content, "\n") {
		out = append(out, wrapText(line, width)...)
		if len(out) >= rows {
			break
		}
	}
	if len(out) == 0 {
		out = []string{"(empty chapter)"}
	}
	if len(out) > rows {
		out = out[:rows]
	}
	return out
}

// renderScreen draws both panes with a header, a rule, the page rows, another
// rule, and a footer/status line. It uses explicit CRLF so it also renders
// correctly while the terminal is in raw mode (where OPOST is disabled).
func renderScreen(lay layout, leftHeader, rightHeader string, left []cellLine, right []string, footer string) {
	var frame strings.Builder
	frame.WriteString(clearFrame)
	writeLine(&frame, joinRow(lay, cellLine{text: leftHeader, style: ansiBold}, cellLine{text: rightHeader, style: ansiBold}))
	writeLine(&frame, rule(lay, "┬"))
	for i := 0; i < lay.pageSize; i++ {
		var l cellLine
		if i < len(left) {
			l = left[i]
		}
		r := ""
		if i < len(right) {
			r = right[i]
		}
		writeLine(&frame, joinRow(lay, l, cellLine{text: r}))
	}
	writeLine(&frame, rule(lay, "┴"))
	writeLine(&frame, fit(footer, lay.width))
	fmt.Print(frame.String())
}

func writeLine(frame *strings.Builder, s string) {
	frame.WriteString(s)
	frame.WriteString("\r\n")
}

// joinRow combines one left-pane cell and one right-pane cell.
func joinRow(lay layout, left, right cellLine) string {
	l := fit(left.text, lay.leftWidth)
	if left.style != "" {
		l = left.style + l + ansiReset
	}
	r := fit(right.text, lay.rightWidth)
	if right.style != "" {
		r = right.style + r + ansiReset
	}
	return l + strings.Repeat(" ", lay.gap/2) + "│" + strings.Repeat(" ", lay.gap-lay.gap/2-1) + r
}

// rule draws a horizontal border. joiner is "┬" for the top rule and "┴" for
// the bottom rule, so the vertical dividers stop at the border instead of
// running through it.
func rule(lay layout, joiner string) string {
	return strings.Repeat("─", lay.leftWidth) + "─" + joiner + "─" + strings.Repeat("─", lay.rightWidth)
}

// runeWidth returns the number of terminal columns a rune occupies. It is a
// compact wcwidth-style approximation that covers CJK, Hangul and emoji.
func runeWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 32 || (r >= 0x7f && r < 0xa0):
		return 0
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), unicode.Is(unicode.Cf, r):
		return 0
	}
	if r >= 0x1100 && (r <= 0x115f || // Hangul Jamo
		r == 0x2329 || r == 0x232a ||
		(r >= 0x2e80 && r <= 0xa4cf && r != 0x303f) || // CJK ... Yi
		(r >= 0xa960 && r <= 0xa97f) || // Hangul Jamo Extended-A
		(r >= 0xac00 && r <= 0xd7a3) || // Hangul Syllables
		(r >= 0xf900 && r <= 0xfaff) || // CJK Compatibility Ideographs
		(r >= 0xfe10 && r <= 0xfe19) || // Vertical forms
		(r >= 0xfe30 && r <= 0xfe6f) || // CJK Compatibility Forms
		(r >= 0xff00 && r <= 0xff60) || // Fullwidth Forms
		(r >= 0xffe0 && r <= 0xffe6) ||
		(r >= 0x1b000 && r <= 0x1b001) ||
		(r >= 0x1f200 && r <= 0x1f251) ||
		(r >= 0x1f300 && r <= 0x1f64f) || // Emoji
		(r >= 0x1f680 && r <= 0x1f6ff) ||
		(r >= 0x1f900 && r <= 0x1f9ff) ||
		(r >= 0x1fa70 && r <= 0x1faff) ||
		(r >= 0x20000 && r <= 0x3fffd)) { // CJK Extension B+
		return 2
	}
	return 1
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeWidth(r)
	}
	return w
}

// fit truncates or pads s to exactly width terminal columns.
func fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(s) <= width {
		return s + strings.Repeat(" ", width-displayWidth(s))
	}

	target := width
	suffix := ""
	if width > 1 {
		target = width - 1
		suffix = "…"
	}

	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeWidth(r)
		if w+rw > target {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	if w < target {
		b.WriteString(strings.Repeat(" ", target-w))
	}
	return b.String() + suffix
}

func wrapText(s string, width int) []string {
	if width <= 0 {
		return []string{s}
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}

	var lines []string
	current := ""
	currentW := 0
	flush := func() {
		if current != "" {
			lines = append(lines, current)
			current = ""
			currentW = 0
		}
	}

	for _, w := range words {
		wr := []rune(w)
		ww := displayWidth(string(wr))

		if ww <= width {
			if current == "" {
				current, currentW = string(wr), ww
			} else if currentW+1+ww <= width {
				current += " " + string(wr)
				currentW += 1 + ww
			} else {
				flush()
				current, currentW = string(wr), ww
			}
			continue
		}

		// The word itself is wider than the pane (common for CJK text):
		// split it into chunks that each fit the column.
		for len(wr) > 0 {
			cut, cw := 0, 0
			for cut < len(wr) {
				rw := runeWidth(wr[cut])
				if cw+rw > width {
					break
				}
				cw += rw
				cut++
			}
			if cut == 0 {
				cut = 1 // a single rune wider than the column
				cw = runeWidth(wr[0])
			}

			chunk := string(wr[:cut])
			wr = wr[cut:]
			if len(wr) == 0 {
				// Keep the final chunk open so the next word can join it.
				flush()
				current, currentW = chunk, cw
			} else {
				flush()
				lines = append(lines, chunk)
			}
		}
	}

	flush()
	return lines
}

func clearScreen() {
	fmt.Print(clearFrame)
}

func getLayout() layout {
	fd := int(os.Stdout.Fd())
	width, height := 80, 24
	if term.IsTerminal(fd) {
		if w, h, err := term.GetSize(fd); err == nil {
			width, height = w, h
		}
	}
	if width < 20 {
		width = 20
	}
	if height < 12 {
		height = 12
	}

	const gap = 3

	leftWidth := width / 3
	if leftWidth < 24 {
		leftWidth = 24
	}
	if leftWidth > 40 {
		leftWidth = 40
	}
	if leftWidth > width/2 {
		leftWidth = width / 2
	}
	rightWidth := width - leftWidth - gap
	if rightWidth < 10 {
		leftWidth = width - gap - 10
		if leftWidth < 8 {
			leftWidth = 8
		}
		rightWidth = width - leftWidth - gap
		if rightWidth < 4 {
			rightWidth = 4
		}
	}

	// header + rule + page rows + rule + status + prompt
	pageSize := height - 6
	if pageSize < 6 {
		pageSize = 6
	}
	if pageSize > 60 {
		pageSize = 60
	}

	return layout{
		width:      width,
		leftWidth:  leftWidth,
		rightWidth: rightWidth,
		gap:        gap,
		pageSize:   pageSize,
	}
}

func numWidth(n int) int {
	return len(strconv.Itoa(n))
}

func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if displayWidth(s) <= max {
		return s
	}

	target := max
	suffix := ""
	if max > 1 {
		target = max - 1
		suffix = "…"
	}

	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeWidth(r)
		if w+rw > target {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + suffix
}
