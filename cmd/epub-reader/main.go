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
			current = showChapterMenu(chapters, reader)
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

func showChapterMenu(chapters []epub.Chapter, reader *bufio.Reader) int {
	const pageSize = 20
	page := 0
	totalPages := (len(chapters) + pageSize - 1) / pageSize

	for {
		start := page * pageSize
		end := start + pageSize
		if end > len(chapters) {
			end = len(chapters)
		}

		fmt.Printf("\nChapters (page %d/%d):\n", page+1, totalPages)
		for i := start; i < end; i++ {
			fmt.Printf("  %3d. %s\n", i+1, truncate(chapters[i].Title, 60))
		}

		fmt.Print("\nEnter chapter number, n=next page, p=prev page, q=quit: ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))

		if input == "q" || input == "quit" || input == "exit" {
			return -1
		}
		if input == "n" || input == "next" {
			if page+1 < totalPages {
				page++
			} else {
				fmt.Println("Already on last page.")
			}
			continue
		}
		if input == "p" || input == "prev" {
			if page > 0 {
				page--
			} else {
				fmt.Println("Already on first page.")
			}
			continue
		}

		n, err := strconv.Atoi(input)
		if err != nil || n < 1 || n > len(chapters) {
			fmt.Println("Invalid input. Enter a chapter number, n, p, or q.")
			continue
		}
		return n - 1
	}
}

// readChapter pages through a chapter starting at the given line offset.
// Returns the action and the last offset that was displayed.
func readChapter(chapters []epub.Chapter, idx, startOffset int, reader *bufio.Reader) (string, int) {
	ch := chapters[idx]
	fmt.Printf("\n=== %s ===\n", ch.Title)
	fmt.Println("(n=next chapter, p=prev chapter, m=menu, q=quit)")

	lines := strings.Split(ch.Content, "\n")
	pageSize := getPageSize()

	// Clamp offset
	if startOffset < 0 {
		startOffset = 0
	}
	if startOffset >= len(lines) {
		startOffset = 0
	}

	currentOffset := startOffset
	for currentOffset < len(lines) {
		end := currentOffset + pageSize
		if end > len(lines) {
			end = len(lines)
		}
		fmt.Println()
		for _, line := range lines[currentOffset:end] {
			fmt.Println(line)
		}
		displayedUpTo := end

		if end < len(lines) {
			fmt.Print("\n--- Enter=more, n=next, p=prev, m=menu, q=quit --- ")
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
			// Enter or other → continue
			currentOffset = displayedUpTo
		} else {
			// End of chapter
			fmt.Print("\n--- End of chapter (Enter=next chapter, m=menu, p=prev, q=quit) --- ")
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
				return "next", displayedUpTo // Enter or anything else → next chapter
			}
		}
	}
	return "menu", currentOffset
}

func getPageSize() int {
	fd := int(os.Stdout.Fd())
	if term.IsTerminal(fd) {
		_, height, err := term.GetSize(fd)
		if err == nil && height > 10 {
			// Leave room for prompt and status lines
			usable := height - 6
			if usable < 10 {
				usable = 10
			}
			// Cap so very tall screens don't show an enormous wall of text
			if usable > 60 {
				usable = 60
			}
			return usable
		}
	}
	return 18 // fallback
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
