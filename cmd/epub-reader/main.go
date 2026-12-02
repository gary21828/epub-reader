package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"cli-epub-reader/internal/epub"
	"cli-epub-reader/internal/progress"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <epub-file>\n", os.Args[0])
		os.Exit(1)
	}

	epubPath := os.Args[1]
	book, err := epub.Open(epubPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening EPUB: %v\n", err)
		os.Exit(1)
	}
	defer book.Close()

	fmt.Printf("Title:  %s\n", book.Title())
	fmt.Printf("Author: %s\n\n", book.Author())

	chapters := book.Chapters()
	if len(chapters) == 0 {
		fmt.Println("No chapters found.")
		return
	}

	prog, _ := progress.Load(epubPath)
	reader := bufio.NewReader(os.Stdin)

	// Offer to resume
	startIdx := 0
	startOffset := 0
	if prog.Chapter >= 0 && prog.Chapter < len(chapters) {
		fmt.Printf("Resume from chapter %d (%s) at line %d? [Y/n]: ",
			prog.Chapter+1, truncate(chapters[prog.Chapter].Title, 40), prog.Offset)
		input, _ := reader.ReadString('\n')
		if strings.TrimSpace(strings.ToLower(input)) != "n" {
			startIdx = prog.Chapter
			startOffset = prog.Offset
		}
	}

	current := startIdx
	offset := startOffset
	for {
		if current < 0 || current >= len(chapters) {
			current = showChapterMenu(chapters, current, reader)
			if current < 0 {
				break
			}
			offset = 0 // fresh start when picking from menu
		}

		action, newOffset := readChapter(chapters, current, offset, reader)
		offset = newOffset

		// Always save current position
		_ = progress.Save(epubPath, progress.Progress{Chapter: current, Offset: offset})

		switch action {
		case "next":
			if current+1 < len(chapters) {
				current++
				offset = 0
				_ = progress.Save(epubPath, progress.Progress{Chapter: current, Offset: 0})
			} else {
				fmt.Println("End of book.")
				current = -1
			}
		case "prev":
			if current > 0 {
				current--
				offset = 0
				_ = progress.Save(epubPath, progress.Progress{Chapter: current, Offset: 0})
			} else {
				fmt.Println("Already at first chapter.")
				current = -1
			}
		case "menu":
			current = -1
		case "quit":
			return
		default:
			// finished chapter normally → auto-advance to next
			if current+1 < len(chapters) {
				current++
				offset = 0
				_ = progress.Save(epubPath, progress.Progress{Chapter: current, Offset: 0})
			} else {
				fmt.Println("End of book.")
				current = -1
			}
		}
	}
}

func showChapterMenu(chapters []epub.Chapter, current int, reader *bufio.Reader) int {
	const pageSize = 20
	page := 0
	if current >= 0 {
		page = current / pageSize
	}
	totalPages := (len(chapters) + pageSize - 1) / pageSize

	for {
		clearScreen()
		start := page * pageSize
		end := start + pageSize
		if end > len(chapters) {
			end = len(chapters)
		}

		fmt.Printf("Table of Contents (page %d/%d)\n\n", page+1, totalPages)
		for i := start; i < end; i++ {
			marker := "  "
			if i == current {
				marker = "→ "
			}
			fmt.Printf("%s%3d. %s\n", marker, i+1, truncate(chapters[i].Title, 55))
		}

		fmt.Print("\n[number] jump   n/p page   q/m back: ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))

		if input == "q" || input == "quit" || input == "m" || input == "" {
			return current // stay on current
		}
		if input == "n" || input == "next" {
			if page+1 < totalPages {
				page++
			}
			continue
		}
		if input == "p" || input == "prev" {
			if page > 0 {
				page--
			}
			continue
		}

		n, err := strconv.Atoi(input)
		if err != nil || n < 1 || n > len(chapters) {
			continue
		}
		return n - 1
	}
}

// readChapter pages through a chapter starting at the given line offset.
// Returns the action and the last offset that was displayed.
func readChapter(chapters []epub.Chapter, idx, startOffset int, reader *bufio.Reader) (string, int) {
	ch := chapters[idx]
	lines := strings.Split(ch.Content, "\n")
	pageSize, colWidth := getLayout()

	// Pre-wrap everything so pagination is on display lines
	var displayLines []string
	for _, line := range lines {
		displayLines = append(displayLines, wrapText(line, colWidth)...)
	}
	if len(displayLines) == 0 {
		displayLines = []string{""}
	}

	// Map original offset to a display-line offset (approximate)
	startDisplay := 0
	if startOffset > 0 && startOffset < len(lines) {
		count := 0
		for i := 0; i < startOffset && i < len(lines); i++ {
			count += len(wrapText(lines[i], colWidth))
		}
		startDisplay = count
	}
	if startDisplay >= len(displayLines) {
		startDisplay = 0
	}

	currentDisplay := startDisplay
	for currentDisplay < len(displayLines) {
		clearScreen()
		fmt.Printf("%s\n\n", truncate(ch.Title, 70))

		end := currentDisplay + pageSize
		if end > len(displayLines) {
			end = len(displayLines)
		}
		for _, dl := range displayLines[currentDisplay:end] {
			fmt.Println(dl)
		}
		currentDisplay = end

		// Progress as percentage of display lines
		pct := 0
		if len(displayLines) > 0 {
			pct = currentDisplay * 100 / len(displayLines)
		}
		if pct > 100 {
			pct = 100
		}
		status := fmt.Sprintf("Ch %d/%d  •  %d%%  •  [n]ext [p]rev [m]enu [q]uit",
			idx+1, len(chapters), pct)
		fmt.Printf("\n%s\n", status)

		// Map back to original line offset for saving
		origOffset := 0
		acc := 0
		for origOffset < len(lines) && acc < currentDisplay {
			acc += len(wrapText(lines[origOffset], colWidth))
			origOffset++
		}

		if currentDisplay < len(displayLines) {
			fmt.Print("› ")
			input, _ := reader.ReadString('\n')
			input = strings.TrimSpace(strings.ToLower(input))
			switch input {
			case "n", "next":
				return "next", origOffset
			case "p", "prev":
				return "prev", origOffset
			case "m", "menu":
				return "menu", origOffset
			case "q", "quit":
				return "quit", origOffset
			}
			// Enter continues
		} else {
			fmt.Print("› ")
			input, _ := reader.ReadString('\n')
			input = strings.TrimSpace(strings.ToLower(input))
			switch input {
			case "n", "next":
				return "next", origOffset
			case "p", "prev":
				return "prev", origOffset
			case "m", "menu":
				return "menu", origOffset
			case "q", "quit":
				return "quit", origOffset
			default:
				return "next", origOffset
			}
		}
	}
	return "menu", len(lines)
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
	for _, w := range words {
		// Hard-break words that are longer than the column
		for len(w) > width {
			if current != "" {
				lines = append(lines, current)
				current = ""
			}
			lines = append(lines, w[:width])
			w = w[width:]
		}
		if current == "" {
			current = w
		} else if len(current)+1+len(w) <= width {
			current += " " + w
		} else {
			lines = append(lines, current)
			current = w
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

func padRight(s string, width int) string {
	if len(s) >= width {
		return s[:width]
	}
	return s + strings.Repeat(" ", width-len(s))
}

func clearScreen() {
	fmt.Print("\033[2J\033[H")
}

func getLayout() (pageSize int, colWidth int) {
	fd := int(os.Stdout.Fd())
	width, height := 80, 24
	if term.IsTerminal(fd) {
		if w, h, err := term.GetSize(fd); err == nil {
			width, height = w, h
		}
	}

	// Page size based on height
	usableH := height - 6
	if usableH < 10 {
		usableH = 10
	}
	if usableH > 60 {
		usableH = 60
	}
	pageSize = usableH

	// Single column with a small margin
	colWidth = width - 4
	if colWidth < 40 {
		colWidth = 40
	}
	return
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}
