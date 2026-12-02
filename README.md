# epub-reader

A lightweight terminal EPUB reader written in Go.

## Features

- Open and read EPUB files in the terminal
- Chapter list with pagination (works with books that have hundreds of chapters)
- Progress saving (resumes last chapter + line offset)
- Auto-advance to the next chapter when you finish the current one
- Adaptive page size based on terminal height
- Simple keyboard navigation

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
- `m` — chapter table
- `q` — quit

Chapter table:
- Enter a chapter number to jump
- `n` / `p` — next/previous page of the list
- `q` — quit

## License

MIT
