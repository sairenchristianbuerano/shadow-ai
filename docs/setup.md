# Set up Trustabl Discover

This page is for the person who installs Trustabl Discover and runs it for a team. It covers installing it, connecting sources, and sending reports to a Trustabl Console, which is optional. To try it first on one machine and one repo, see [evaluate.md](evaluate.md).

## Install

There is no release yet, so build from source. You need Go 1.26 or newer, and git.

```sh
git clone https://github.com/trustabl/shadow-ai.git
cd shadow-ai
go build ./cmd/trustabl-discover
./trustabl-discover version
```

`version` prints the build and the date of its detection data. On Windows, the program is `trustabl-discover.exe`.

Releases will have an archive for each platform, with SHA-256 checksums, build attestations and an SBOM for each binary. [verifying-releases.md](verifying-releases.md) shows how to check a download. Release binaries are checksummed and attested. They are not code signed yet.

### The Analyzer, for the code scan

The code scan lists the agents in a repo only when the [Trustabl Analyzer](https://github.com/trustabl/agent-reliability-analyzer), the free open-source `trustabl` scanner, is on your PATH. It needs version 0.1.13 or newer. Run `trustabl rules pull` once, and again when its rule cache gets old. Without the Analyzer, repos where something was seen are listed as candidates.

Either way, a repo needs an `origin` remote, because the report names a repo by it. A folder without one gives no rows, only the `repo_no_remote` gap and a note on stderr.

## Check the machine

```sh
./trustabl-discover doctor
```

`doctor` shows the age of the detection data, whether the OS keychain can be used and whether it sees a CI system. For each source it shows whether the source was found, which credential it would use and where that comes from, and whether the source has been tested against a real account. It never shows a credential's value. To find a signed-in session it may run a service's own command line tool, such as `az`, except when it runs as an administrator. To check a credential it found, it makes a read-only call to that service.

## Connect sources

The machine scan (`endpoint`) and the code scan (`code`) need no credentials.

Connectors for services such as GitHub, Okta and Microsoft Entra ID are built in, but no command runs them yet. You can set up their credentials now:

```sh
./trustabl-discover sources
./trustabl-discover connect okta
./trustabl-discover disconnect okta
```

- `sources` lists every source, what it fills, whether it has been tested and its setup page.
- `connect ID` asks for a source's credential at a hidden prompt and keeps it in the OS keychain. It takes no secret on the command line and makes no network call.
- `disconnect ID` removes the stored credential.

Each source's page in [connectors](connectors/README.md) lists the least permissions it needs. Give Discover a read-only credential. In CI and scripts, set variables named `TRUSTABL_<ID>_<FIELD>` instead, such as `TRUSTABL_OKTA_DOMAIN` and `TRUSTABL_OKTA_API_TOKEN`. [credentials.md](credentials.md) says where a credential can come from and how it is kept.

No connector has run against a real account yet, so each is marked "Untested, use at your own risk". `trustabl-discover feedback ID` writes a source's call log to a local file, with a link to tell us how it went.

## Send reports to a Trustabl Console (optional)

A scan prints its report on stdout and sends it nowhere by itself. If your organization runs a Trustabl Console, `--push` also sends the report there. This is the only call Discover makes to anything Trustabl, and it happens only when you ask for it.

### On the Console

The Console needs no change for Trustabl Discover, only a token for each collector name. Its operator:

1. Makes one token per collector name, a random string of at least 32 characters, for example with `openssl rand -hex 32`.
2. Adds the tokens to the Console's `INVENTORY_COLLECTOR_TOKENS` setting as `name=token` pairs, comma separated: `discover=<token>,discover-endpoint=<token>`. `endpoint` reports as `discover-endpoint` and `code` as `discover`.
3. Restarts the Console service. It reads `INVENTORY_COLLECTOR_TOKENS` only when it starts.

A kind of run that should keep its own coverage, such as a nightly CI scan, gets its own name and token: `--collector ci-nightly` with `ci-nightly=<token>`.

### Where Discover runs

Put the token for the run's collector name in the `TRUSTABL_COLLECTOR_TOKEN` environment variable, and add `--push` with the Console's address:

```sh
export TRUSTABL_COLLECTOR_TOKEN="$(cat discover-endpoint.token)"
./trustabl-discover endpoint --push https://console.example.com > machine-report.json
```

`code --push URL` works the same way with the `discover` token, and `push FILE --to URL` sends a report file that a run wrote earlier. Discover sends the token as a bearer token and never prints it. [push.md](push.md) covers the address rules, parts, retries, what is printed and the exit codes.

### Known limits

These hold until the Console reads schema version 2.

- **Each collector has one fixed list of gaps.** The Console keeps one coverage row per collector, so an endpoint report is sent with the same `not_covered` list from every machine: everything this release does not read on any operating system, plus `signatures_stale` when the detection data is old. A machine's own gaps stay in its local report and in its summary line on stderr.
- **The refused count can be too low for a push sent in parts.** A report with more than 1,000 observations or 2 MiB goes in parts, and the Console shows only the last part's refused count. `push` lists every part's refusals on stderr.

### From the osquery endpoint collector

If your machines send reports to a Trustabl Console through Trustabl's osquery-based endpoint collector, `trustabl-discover endpoint --schema 1` writes a report in the same version 1 form, with no osquery needed. Use it where a script expects that report. `--push` sends the version 1 form with or without `--schema 1`. The reports go under the collector name `discover-endpoint`, so the Console needs a token for that name.

## Run size

A run reads every connected source into one report. No command runs the connectors yet, so the numbers here come from a test that calls the same code a run will call. The test uses a made-up organization with one and a half observations for each agent, and one agent in four found in code.

Discover supports runs of up to 100,000 agents, the largest size measured.

At 100,000 agents, the run's own work (grouping what was found into agents, scoring each one, and writing the JSON and SARIF reports) took about a minute and at most 2.5 GiB of memory, and the JSON report was 163 MiB. That was on Windows 11 with a 12-core Intel Core i7-12700K and 32 GB of memory. Time and memory grow in a straight line, about half a millisecond and 25 KiB for each agent.

Reading the sources comes on top. Each source has up to 10 minutes, except the repo sources (GitHub, GitLab, Azure DevOps and Bitbucket), which may take up to 6 hours over a large organization. The machine scan has up to 5 minutes.

Two limits apply to large runs:

- `push FILE` reads a report of at most 256 MiB. That is about 150,000 agents at the measured mix, and fewer when agents carry more observations. The push sends the report in parts of at most 1,000 observations.
- GitHub code scanning refuses a SARIF file over 10 MB gzipped or with more than 25,000 results, and keeps only the 5,000 most severe. Discover's SARIF has one result for each agent or possible agent found in code, and one for each repo setup with findings. The measured mix reaches 25,000 results at 100,000 agents.
