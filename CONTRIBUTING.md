# Contributing

Thanks for looking. Helical is a personal, free project that is meant to stay **quick, visual and fun**. Small, careful changes are the easiest to accept.

## Before you start

Open an issue first for anything bigger than a small fix, so we can agree it fits. Every feature has to pass the rules in [`ROADMAP.md`](ROADMAP.md):

1. Who is this for, and what goes wrong without it?
2. A setting is a design failure. Prefer one good default.
3. Invisible until needed. No permanent clutter.
4. Everything is built twice (browser and native), so a feature must earn that cost.
5. Each dependency is a long-term commitment. Fewer is better.
6. Stay fast and fun. If it slows the helix or startup, it does not ship as it is.

## How the code is laid out

- **Browser build** (repository root, module `cstevens.ca/helical`): Go standard library only, no cgo. The web page is in `web/` and is embedded in the program.
- **Native build** (`native/`, module `cstevens.ca/helical/native`): Ebitengine. It draws the same helix in its own window.
- Several Go files are shared and **must stay identical** in both modules (for example `fileops*.go`, `flatten.go`, `playlist.go`, `m3utools.go`, `archive.go`, `hashfile.go`, `stats.go`). If you change one, copy it to the other and run both test suites.
- Features land in **both builds**, with the same behaviour.

## Build and test

You need a current Go (see `go.mod`; use the latest patch release, because the standard library is part of every binary).

```bash
# browser build
go vet ./... && go test ./...

# native build (Linux needs libgl1-mesa-dev, xorg-dev; tests need a display, e.g. xvfb)
cd native && go mod tidy && go vet ./... && xvfb-run -a go test -count=1 ./...

# everything, for all platforms
./build.sh -v dev            # browser build, all platforms, into dist/
(cd native && ./build.sh -v dev -s)   # native build for this OS (and Windows) into native/dist/
./vulncheck.sh               # known-vulnerability check (needs govulncheck)
```

Please add or update a test for what you change. The a11y baseline (axe, keyboard, 24 px targets) is part of "done" for anything in the web page.

## Pull requests

- One change per pull request, with a clear description of the problem it solves.
- Say which of the two builds you ran, and on which operating system.
- Do not add a dependency without saying why the standard library or existing code will not do.
- Do not commit build output (`dist/`, `installers/`, `*.exe`).

## About the code

Much of this code was written with the help of an AI assistant (Claude), then reviewed and tested by the author. Contributions are judged on whether they work, are tested and fit the rules above, however they were written.

By contributing you agree that your contribution is licensed under the MIT licence in `LICENSE`.
