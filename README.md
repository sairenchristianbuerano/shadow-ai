# Trustabl Discover

Trustabl Discover is an open-source command-line tool for finding the AI agents a company runs. Its command is `trustabl-discover`.

## Status

Early development. There is no release yet. This repository holds the project scaffold: the `trustabl-discover version` command, the CI checks and the release pipeline. It also holds the report schema, described in [docs/report-schema.md](docs/report-schema.md). The discovery commands are not in it yet.

## Build from source

You need Go 1.25 or newer.

    go build ./cmd/trustabl-discover
    ./trustabl-discover version

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Commits need a DCO sign-off (`git commit -s`).

## Security

To report a vulnerability, see [SECURITY.md](SECURITY.md). To check a release download, see [docs/verifying-releases.md](docs/verifying-releases.md).

## License

Apache-2.0. See [LICENSE](LICENSE), [NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
