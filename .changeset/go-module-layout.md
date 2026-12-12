---
"@sightmap/sightkick": minor
---

Move the Go module from `generator/` to `go/`, and the `main` package to
`go/cmd/sightkick/`, so the tree says what it builds: a `sightkick` CLI, not just
a generator. Building from source changes: `cd generator && go build .` is now
`cd go && go build ./cmd/sightkick`, and `go run . build <app>` is
`go run ./cmd/sightkick build <app>`. The Go module is now `sightkick` (was
`sightkick/generator`). The release archives, binary name and npm packages are
unchanged.
