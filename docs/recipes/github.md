# GitHub Actions

**Pull request check run on 2026-12-17. Nightly org scan not yet run.** The pull request check ran on GitHub Actions in a public repository of a free organization. The repository holds two agents, built with the OpenAI Agents SDK and LangGraph, and a `.mcp.json`. Trustabl Discover has no release yet, so the install step was swapped for a build from source at a pinned commit. Every other step ran as written. The run covered:

- Three pushes to `main`. Each uploaded its report to code scanning under the category `trustabl-discover`. The alerts kept their numbers across the runs, and an alert followed its agent when lines were added above it.
- A pull request that adds an agent the check scores High. The scan step exited 4 and failed the job, both uploads still ran, and code scanning added an alert on the pull request.
- A readme-only pull request, and one that only moved a High agent down a line. Both passed.
- A pull request that adds a second shell tool to a High agent. It failed the job.

It did not cover the release download and its attestation check, a private repository, a pull request from a fork, a required status check, or the nightly org scan, which needs a GitHub App and a Console token. [How they are tested](README.md#how-they-are-tested) says what else has been checked.

## Pull request check

Copy [github/trustabl-discover.yml](github/trustabl-discover.yml) to `.github/workflows/trustabl-discover.yml` in the repository to check.

It runs on every pull request and on every push to `main`. If your default branch has another name, change `branches: [main]`. The job:

1. Downloads Trustabl Discover with the job's own token and checks the archive's build attestation, with `--signer-workflow`, so only an archive built by this repository's release workflow is installed.
2. Downloads the Analyzer, checks it against the SHA-256 beside its version, and pulls its production rules.
3. On a pull request, fetches the base commit and passes it as `--base` with `--fail-on high`. On a push to `main`, it scans without a gate, so code scanning stays current.
4. Uploads the SARIF report to code scanning under the category `trustabl-discover`, and keeps the report folder as an artifact. Both uploads run when the scan fails.

The check's score leaves out the time an agent has gone without governance, so a new agent the report puts in the High band can still pass `--fail-on high`. In the run above, a new agent with one shell tool scored 70 in the report and passed the check. [The pull request check](../run.md#the-pull-request-check) explains the score.

It needs no secrets. `security-events: write` lets it upload to code scanning, which needs `actions: read` in private repositories. Code scanning in a private or internal repository needs GitHub Code Security. Without it, or with a token that cannot write security events, as a pull request from a fork may get, the upload fails and the job's result stays the scan's.

To block merges, make the `discover` job a required status check in the branch's ruleset or protection rule.

## Nightly org scan

Copy [github/trustabl-discover-nightly.yml](github/trustabl-discover-nightly.yml) to `.github/workflows/` in a repository your security team owns. It runs every day at 02:17 UTC, and by hand from the Actions tab. It scans every repository of the organization and sends the report to your Trustabl Console.

A workflow's own token reads only its own repository, so the scan signs in as a GitHub App:

1. Create a GitHub App with read access to Contents and Metadata, and install it on the organization. [connectors/github.md](../connectors/github.md) lists what the scan calls.
2. In the repository's settings, add the App's ID as the variable `DISCOVER_APP_ID` and its private key as the secret `DISCOVER_APP_PRIVATE_KEY`.
3. Add the Console's token for the `discover` collector as the secret `TRUSTABL_COLLECTOR_TOKEN`. See [push.md](../push.md).
4. In the scan step, replace `corp` with your organization and `https://console.corp.test` with your Console's address.

The report names people, so the workflow keeps it for 7 days. Set `retention-days` to your own retention rule; [deploying-to-employees.md](../deploying-to-employees.md#retention) has more on retention.

## Keeping them current

Each action is pinned to a commit SHA, with its version in a comment. Dependabot keeps the pins current when it watches `.github/workflows`. Trustabl Discover's version is in the install step's name, the release tag and the archive name. The Analyzer's is in `V` and `S` in its step. Change a version and its SHA-256 together; see [changing versions](README.md#changing-versions).
