package epub

import (
	"fmt"
	"strings"

	"github.com/timsims/pamphlet"
	"golang.org/x/net/html"
)

// Book wraps an opened EPUB.
type Book struct {
	parser *pamphlet.Parser
	book   *pamphlet.Book
}

// Chapter holds title and plain-text content.
type Chapter struct {
	Title   string
	Content string
}

// Open opens an EPUB file and returns a Book.
func Open(path string) (*Book, error) {
	p, err := pamphlet.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open epub: %w", err)
	}

	b := p.GetBook()
	if b == nil {
		p.Close()
		return nil, fmt.Errorf("failed to parse book metadata")
	}

	return &Book{
		parser: p,
		book:   b,
	}, nil
}

// Close releases resources.
func (b *Book) Close() {
	if b.parser != nil {
		b.parser.Close()
	}
}

// Title returns the book title.
func (b *Book) Title() string {
	if b.book == nil || b.book.Title == "" {
		return "(untitled)"
	}
	return b.book.Title
}

// Author returns the primary author.
func (b *Book) Author() string {
	if b.book == nil || b.book.Author == "" {
		return "(unknown)"
	}
	return b.book.Author
}

// Chapters returns all chapters with plain text content.
func (b *Book) Chapters() []Chapter {
	if b.book == nil {
		return nil
	}

	out := make([]Chapter, 0, len(b.book.Chapters))
	for _, ch := range b.book.Chapters {
		title := ch.Title
		if title == "" {
			title = ch.Href
		}

		raw, err := ch.GetContent()
		if err != nil {
			continue
		}
		text := htmlToText(raw)

		out = append(out, Chapter{
			Title:   title,
			Content: text,
		})
	}
	return out
}

// htmlToText converts HTML/XHTML to plain text, preserving paragraph breaks.
func htmlToText(htmlStr string) string {
	doc, err := html.Parse(strings.NewReader(htmlStr))
	if err != nil {
		// Fallback to simple strip if parsing fails
		return stripTags(htmlStr)
	}

	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			text := strings.TrimSpace(n.Data)
			if text != "" {
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
					b.WriteString(" ")
				}
				b.WriteString(text)
			}
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "p", "div", "br", "h1", "h2", "h3", "h4", "h5", "h6", "li":
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
					b.WriteString("\n")
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "li":
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
					b.WriteString("\n")
				}
			}
		}
	}
	walk(doc)

	// Normalize multiple newlines and trim
	lines := strings.Split(b.String(), "\n")
	var clean []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			clean = append(clean, line)
		}
	}
	return strings.Join(clean, "\n\n")
}

// stripTags is a fallback simple HTML tag stripper.
func stripTags(html string) string {
	var b strings.Builder
	inTag := false
	for _, r := range html {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
