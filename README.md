# CLI EPUB Reader

A lightweight terminal EPUB reader written in Go.

## Status

Interactive two-pane reader. Opens an EPUB and shows the chapter table on the left with the chapter text on the right.

## Build

```bash
go build -o epub-reader ./cmd/epub-reader
```

## Run

```bash
./epub-reader path/to/book.epub
```

## Features

- Metadata (title, author)
- **Two-pane reading view**: table of contents on the left, chapter text on the right
- The TOC stays in sync with the current chapter and scrolls to keep it visible
- **Chapter table** (`m`): arrow-key navigation, direct chapter-number jump, and a live preview on the right
- Improved HTML → plain text (paragraph-aware)
- Simple pager (Enter for next page)
- **Progress saving** (resumes last chapter + page/line offset; stored in user config dir)
- **Bookmarks**: `b` toggles the current page, `B` opens a bookmark list, and bookmarked chapters get a `*` marker in the TOC
- **Chapter navigation** while reading: `↑`/`↓` or `n`/`p` for chapters, `PgUp`/`PgDn` or `←`/`→` for pages, `m` menu, `q` quit
- Adaptive page size based on terminal height
- Automatic word wrapping to fit the right pane
- Wide-character/CJK-aware width calculation keeps both panes aligned

## Controls

Reading (keys act immediately—no Enter needed):

| Key | Action |
| --- | --- |
| `Enter` / `PgDn` / `→` | Next page (or next chapter at the end) |
| `PgUp` / `←` | Previous page |
| `↓` / `n` | Next chapter |
| `↑` / `p` | Previous chapter |
| `b` | Toggle a bookmark on the current page |
| `B` | Open the bookmark list |
| `m` | Open the chapter table |
| `q` | Quit (saves progress) |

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
| `PgUp` / `PgDn` or `p` / `n` | Next / previous page of bookmarks |
| `Enter` | Jump to the selected bookmark |
| `d` | Delete the selected bookmark |
| `q` / `b` / `B` | Back to reading |

Bookmarks are saved in the same per-book file as reading progress, so they
survive restarts.

## License

MIT
