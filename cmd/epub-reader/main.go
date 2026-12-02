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
	pageSize, twoCol, colWidth := getLayout()

	// Clamp offset
	if startOffset < 0 {
		startOffset = 0
	}
	if startOffset >= len(lines) {
		startOffset = 0
	}

	currentOffset := startOffset
	for currentOffset < len(lines) {
		clearScreen()
		var displayedUpTo int

		// Minimal header
		fmt.Printf("%s\n\n", truncate(ch.Title, 70))

		if twoCol {
			leftEnd := currentOffset + pageSize
			if leftEnd > len(lines) {
				leftEnd = len(lines)
			}
			rightEnd := leftEnd + pageSize
			if rightEnd > len(lines) {
				rightEnd = len(lines)
			}

			left := lines[currentOffset:leftEnd]
			right := lines[leftEnd:rightEnd]

			maxRows := len(left)
			if len(right) > maxRows {
				maxRows = len(right)
			}
			for i := 0; i < maxRows; i++ {
				l := ""
				if i < len(left) {
					l = left[i]
				}
				r := ""
				if i < len(right) {
					r = right[i]
				}
				if len(l) > colWidth {
					l = l[:colWidth-3] + "..."
				}
				if len(r) > colWidth {
					r = r[:colWidth-3] + "..."
				}
				fmt.Printf("%-*s  %s\n", colWidth, l, r)
			}
			displayedUpTo = rightEnd
		} else {
			end := currentOffset + pageSize
			if end > len(lines) {
				end = len(lines)
			}
			for _, line := range lines[currentOffset:end] {
				fmt.Println(line)
			}
			displayedUpTo = end
		}

		// Minimal status line
		pct := 0
		if len(lines) > 0 {
			pct = displayedUpTo * 100 / len(lines)
		}
		if pct > 100 {
			pct = 100
		}
		status := fmt.Sprintf("Ch %d/%d  •  %d%%  •  [n]ext [p]rev [m]enu [q]uit",
			idx+1, len(chapters), pct)
		fmt.Printf("\n%s\n", status)

		if displayedUpTo < len(lines) {
			fmt.Print("› ")
			input, _ := reader.ReadString('\n')
			input = strings.TrimSpace(strings.ToLower(input))
			switch input {
			case "n", "next":
				return "next", displayedUpTo
			case "p", "prev":
				return "prev", displayedUpTo
			case "m", "menu":
				return "menu", displayedUpTo
			case "q", "quit":
				return "quit", displayedUpTo
			}
			currentOffset = displayedUpTo
		} else {
			fmt.Print("› ")
			input, _ := reader.ReadString('\n')
			input = strings.TrimSpace(strings.ToLower(input))
			switch input {
			case "n", "next":
				return "next", displayedUpTo
			case "p", "prev":
				return "prev", displayedUpTo
			case "m", "menu":
				return "menu", displayedUpTo
			case "q", "quit":
				return "quit", displayedUpTo
			default:
				return "next", displayedUpTo
			}
		}
	}
	return "menu", currentOffset
}

func clearScreen() {
	fmt.Print("\033[2J\033[H")
}

func getLayout() (pageSize int, twoCol bool, colWidth int) {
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

	// Two-column if wide enough
	const minTwoColWidth = 120
	const gutter = 4
	if width >= minTwoColWidth {
		twoCol = true
		colWidth = (width - gutter) / 2
		if colWidth < 40 {
			colWidth = 40
		}
	} else {
		twoCol = false
		colWidth = width - 2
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
