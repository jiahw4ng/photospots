The React app in `web/` builds into `dist/` here (`make web-build`), and the Go
server embeds and serves it. `dist/` is not committed; this file keeps the
directory, and the `//go:embed web` in `model.go`, valid on a fresh clone.
