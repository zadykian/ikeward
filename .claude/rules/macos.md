---
paths:
  - "**/*_darwin.go"
  - "**/*_darwin_test.go"
  - "**/*_linux.go"
  - "**/*_linux_test.go"
  - "Makefile"
  - ".github/workflows/ci.yml"
---

# macOS

ikeward builds for linux/amd64, linux/arm64 and darwin/arm64, with cgo off. A file's name parts
what one system alone compiles from what both do.

## The files

- A file that Linux alone compiles takes a `_linux.go` name, and its tests `_linux_test.go`. They
  are `internal/host`'s netlink, nftables and `bindTo`, and `cmd/ikeward`'s commands. A file that
  darwin alone compiles takes `_darwin.go`.
- `cmd/ikeward` wires each system in `system_linux.go` and `system_darwin.go`: its `system`,
  `live()` and `commands`. `root.go`, `main.go` and `main_test.go` are shared.
- Logic that needs no system call goes in a file with no build tag, tested on Linux with fakes. A
  `_darwin.go` file holds the calls that darwin alone compiles.
- A name that one system's files alone use lives in that system's files: golangci-lint's `unused`
  reads darwin's build too.

## The checks

- `make vet` and `make golangci-lint` read the module for the host, then with
  `GOOS=darwin GOARCH=arm64`. That stands on the `go vet` and `golangci-lint run` lines alone,
  never on `make` or `go run`. `make lint-file` lints darwin too, and `govulncheck` and `licenses`
  take darwin/arm64 beside `PLATFORMS`.
- `GOOS=darwin GOARCH=arm64 go vet ./...` compiles darwin's files and their tests on Linux, and
  runs none. CI's `macos` job, on macOS on arm64, is the one place where they run.
- `tests/installer` skips on macOS, which has no `sha256sum`.
- macOS caps a Unix socket's path at 104 bytes, which a path under its `TMPDIR` can pass. A test's
  socket goes under a short directory of `/tmp`, as the fake charon's does.
