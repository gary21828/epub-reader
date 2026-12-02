# epub-reader

A lightweight terminal EPUB reader written in Go.

## Features

- Open and read EPUB files in the terminal
- Cleaner reading pane with minimal status line (chapter X/Y • percentage)
- Instant `m` toggle to a highlighted TOC
- Two-column layout when the terminal is wide enough (≥120 columns)
- Adaptive page size based on terminal height
- Progress saving (resumes last chapter + line offset)
- Auto-advance to the next chapter when you finish the current one

## Build

```bash
go build -o epub-reader ./cmd/epub-reader
```

## Run

```bash
./epub-reader path/to/book.epub
```

## Controls

While reading:
- `Enter` — next page (or next chapter at the end)
- `n` — next chapter
- `p` — previous chapter
- `m` — chapter table (TOC)
- `q` — quit

Chapter table:
- Enter a chapter number to jump
- `n` / `p` — next/previous page of the list
- `q` / `m` — back to reading

## License

MIT
