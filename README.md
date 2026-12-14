# epub-reader

A lightweight terminal EPUB reader written in Go.

## Status

Early interactive version. Opens an EPUB and shows a two-pane reading view: the chapter table on the left and the chapter text on the right.

## Build

With Go 1.26 or later, run this from the repository root.

```bash
go build -o epub-reader ./cmd/epub-reader
```

## Run

```bash
./epub-reader path/to/book.epub
```

Or run it with no arguments to pick a book from a file selector:

```bash
./epub-reader
```

The selector has three panels: files in the current folder, the last 10 opened
books, and details for the highlighted entry. If stdin is not a terminal, it
prompts for a path instead:

```bash
printf 'path/to/book.epub\n' | ./epub-reader
```

## Current features

- Metadata (title, author)
- **File selector** when no EPUB path is given: three panels for files, the last 10 opened books, and details
- **Two-pane reading view**: table of contents on the left, chapter text on the right
- The TOC stays in sync with the current chapter and scrolls to keep it visible
- **Chapter table** (`m`): arrow-key navigation, direct chapter-number jump, and a live preview on the right
- Improved HTML → plain text (paragraph-aware)
- Simple pager (Enter for next page)
- **Progress saving** resumes at the last saved chapter and text line. A long paragraph that wraps across pages may resume at the start of that paragraph.
- **Bookmarks**: `b` toggles the current page, `B` opens a bookmark list, and bookmarked chapters get a `*` marker in the TOC
- **Chapter navigation** while reading: `↑`/`↓` or `n`/`p` for chapters, `PgUp`/`PgDn` or `←`/`→` for pages, `m` menu, `q` quit
- Adaptive page size based on terminal height
- Automatic word wrapping to fit the right pane
- Wide-character/CJK-aware width calculation keeps both panes aligned

## Controls

File selector:

| Key | Action |
| --- | --- |
| `Tab` / `→` | Switch to the recent-books panel (`←` returns to files) |
| `↑` / `↓` or `j` / `k` | Move selection in the active panel |
| `PgUp` / `PgDn` | Page through the active panel |
| `Enter` | Open a folder, read the highlighted EPUB, or open a recent book |
| `←` / `h` / `Backspace` | Go to the parent folder (files panel) |
| `q` | Cancel |

The recent-books list is stored in the user config dir and keeps the last 10
books you opened, most recent first.

Reading (keys act immediately—no Enter needed):

In terminals that support the alternate screen and mouse reporting, the reader
preserves the shell's scrollback and uses the mouse wheel to turn book pages.
The shell display is restored when you quit.

| Key | Action |
| --- | --- |
| `Enter` / `PgDn` / `→` / wheel down | Next page (or first page of the next chapter) |
| `PgUp` / `←` / wheel up | Previous page (or last page of the previous chapter) |
| `↓` / `n` | Next chapter |
| `↑` / `p` | Previous chapter |
| `b` | Toggle a bookmark on the current page |
| `B` | Open the bookmark list |
| `m` | Open the chapter table |
| `s` | Save progress and open the file selector |
| `q` | Quit (saves progress) |

Switching books saves the current position and bookmarks, then opens the file
selector. Picking a new book closes the old one; cancelling returns to reading.
The next time you open the book, the resume prompt offers the saved position.

Chapter table:

| Key | Action |
| --- | --- |
| `↑` / `↓` or `j` / `k` | Move selection |
| `PgUp` / `PgDn` or `n` / `p` | Next / previous page of chapters |
| number, then `Enter` | Jump directly to that chapter |
| `Enter` | Open the highlighted chapter |
| `Backspace` | Edit the chapter number being typed |
| `q` / `m` | Back to reading |

Typing a number shows the pending jump in the status line, for example
`Jump to chapter: 120`. Press `Enter` to go there.

Bookmark list:

| Key | Action |
| --- | --- |
| `↑` / `↓` or `j` / `k` | Move selection |
| `PgUp` / `p` | Previous page of bookmarks |
| `PgDn` / `n` | Next page of bookmarks |
| `Enter` | Jump to the selected bookmark |
| `d` | Delete the selected bookmark |
| `q` / `b` / `B` | Back to reading |

Bookmarks are saved in the same per-book file as reading progress, so they
survive restarts.
New progress and recent-book files use the `epub-reader` directory under your
user config directory. Existing files from earlier versions continue to work.

## Next steps

- Optional full TUI (bubbletea)
- Search
