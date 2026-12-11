# Contributing

Thank you for helping. This file says how to build, test and send a change.

## Build and test

You need Go 1.25 or newer.

    go build ./...
    go test ./...

## Checks that CI runs

Run these before you open a pull request.

- Formatting: `gofmt -l .` must print nothing.
- Vet: `go vet ./...`
- Module files: `go mod tidy -diff` must print nothing.
- Static analysis: `go run honnef.co/go/tools/cmd/staticcheck@v0.6.1 ./...` (run it with Go 1.25).
- Tests: `go test ./...`
- Release scripts and workflow rules: `bash scripts/selftest.sh`

## Sign-off

Every commit needs a `Signed-off-by` line. Use `git commit -s` to add it. The line certifies the Developer Certificate of Origin, which you can read at https://developercertificate.org. The project asks for no contributor license agreement.

## Pull requests

- Open pull requests against `main`.
- Keep each pull request to one change.
- Write commit subjects as `type(scope): subject`. The types are `feat`, `fix`, `docs`, `style`, `refactor`, `test` and `chore`.
- Pin every GitHub Action by its full commit SHA, with the version in a comment on the same line.
- A new dependency needs an entry in `THIRD_PARTY_NOTICES.md`.
