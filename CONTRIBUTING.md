# Contributing

Thanks for taking the time to improve pixeltwin.

## Development

pixeltwin uses only the Go standard library. You need Go 1.25 or newer and,
for linting, golangci-lint v2.

```sh
make fmt vet lint test   # or the individual go commands
make demo                # dashboard with the procedural demo set, token "demo"
```

The dashboard lives in `internal/server/ui` as plain HTML, CSS and
JavaScript. There is no build step: edit, rebuild the binary, reload.

## Guidelines

- Keep commits small and focused; use Conventional Commit messages
  (`feat(phash): ...`, `fix(ui): ...`, `test(group): ...`).
- Add a test with every behaviour change. If you touch hashing or the
  default thresholds, `internal/synth/synth_test.go` and
  `internal/analysis/analysis_test.go` must still separate every demo scene.
- Test images are drawn by code in `internal/synth`. Do not add photographs
  or any image you did not generate.
- pixeltwin must never delete, move or rewrite a user's file.
- Do not add third-party dependencies.
