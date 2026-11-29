## What problem does this solve, and for whom?

## What changed?

## Checklist

- [ ] `go vet ./... && go test ./...` pass (browser build)
- [ ] `cd native && go vet ./... && xvfb-run -a go test ./...` pass (native build)
- [ ] The change is in **both** builds, or I explain below why not
- [ ] Shared Go files are identical in both modules
- [ ] No new dependency (or I explain why one is needed)
- [ ] Docs updated (`README.md`, `native/README.md`, `ROADMAP.md`, `CHANGELOG.md`) if behaviour changed

Tested on (OS and build):
