# GitHub organization repos

Source id `github`. Fills: found, identity, access, risk. Mode: snapshot.

**Live-tested on 2026-12-17 against a free GitHub organization.** The live check scanned an organization with six repos, with a token from an organization owner. It found four agents in three repos, built with the OpenAI Agents SDK and LangGraph. It cloned a private repo with the token, skipped a repo with no agents on its manifests and paths, skipped an archived repo, and read an empty repo as empty. Its requests matched the Footprint table below. It covered the token form. The GitHub App form ran on 2026-12-18, in a run of the [nightly org scan recipe](../recipes/github.md#nightly-org-scan) on GitHub Actions: signed in as an App with read access to Contents and Metadata, it found the same four agents, the private repo's included. GitHub Enterprise Server, a fine-grained token's permissions and repos over 1 GiB were not run. Its tests also run against a fake server built from the vendor's documented API. If you run it on another plan or host, please [send feedback](#feedback).

It lists the repos of a GitHub organization, decides from file paths and manifests which ones may hold an agent, clones those, and runs the code scan on each clone. It finds agents in code and adds an owner, the things each agent touches and its risks. Setup, permissions and gaps for all four repo hosts are in [Scanning an organization's repos](../org-scan.md). This page adds the GitHub details.

**Status in this build.** The discovery run (`trustabl-discover --org github:NAME`, see [run.md](../run.md)) runs this connector and hands each clone to the code scan.

## What it reads

- `GET /orgs/{org}/repos` (100 per page): `full_name`, `default_branch`, `archived`, `disabled`, `size`. Archived and disabled repos are skipped.
- `GET /repos/{owner}/{repo}/git/trees/{ref}`: the file `path` of each entry, and whether the list was cut short. A 409 answer (a repo with no commits) is read as an empty repo.
- `GET /repos/{owner}/{repo}/contents/{path}`: up to 10 manifest files per repo, such as `package.json`, `requirements.txt` or `pom.xml`. Each is read only to look for package names of known agent frameworks. A manifest is not kept.
- `GET /rate_limit`: only when it borrows a token, to check it.
- With a GitHub App: `GET /orgs/{org}/installation` and `POST /app/installations/{id}/access_tokens`.
- `git clone --depth 1` of each candidate repo from `https://github.com/{owner}/{repo}.git` (your Enterprise Server address when `url` is set), then the code scan reads the clone. See [Code scan](../code-scan.md).

## Set it up

You need an organization on github.com (or GitHub Enterprise Server) and a credential that can read its repos.

| Field | Variable | Needed | What it is |
|---|---|---|---|
| orgs | `TRUSTABL_GITHUB_ORGS` | yes | Organization names to scan. Each must be a GitHub organization name. |
| url | `TRUSTABL_GITHUB_URL` | no | Your Enterprise Server address. https, no path. |
| max_repos | `TRUSTABL_GITHUB_MAX_REPOS` | no | Most repos to clone in one run, 1 to 100000. Default 1000. |
| token | `TRUSTABL_GITHUB_TOKEN` | with form token | A token on one line, no spaces. |
| private_key | `TRUSTABL_GITHUB_PRIVATE_KEY` | with form app | The GitHub App's RSA private key, in PEM. |
| app_id | `TRUSTABL_GITHUB_APP_ID` | with form app | The App's ID or client ID. |

Give either a token or an App key. The code reads the token first, so a token wins when both are set. Prefer the App: the connector asks GitHub for an installation token that can only read contents and metadata, renews it before it ends, and drops it after the run. With a token, you control what it can do.

Detect looks for, in order, `GH_TOKEN` and `GITHUB_TOKEN` (or `GH_ENTERPRISE_TOKEN` and `GITHUB_ENTERPRISE_TOKEN` when `GH_HOST` names an Enterprise Server host), then the output of `gh auth token`. It checks the token with GitHub before use. Under `--yes` or in CI, a token borrowed from these variables or from `gh` is used only when you name the source with `--only`, or name a GitHub organization with `--org`. Run `trustabl-discover connect github` to store a credential in the OS keychain.

## Least permissions

- Read access to `Contents` and `Metadata` on the organization's repos, through a fine-grained token or a GitHub App.
- A classic token needs `repo`, which can also write. The connector does not need that, and it does not warn about it. Prefer the other two.
- A GitHub App token is minted with `contents: read` and `metadata: read` only, even when the App itself holds more.

## Footprint

| Call | How many per run | Notes |
|---|---|---|
| `GET /rate_limit` | 0 or 1 | Only when a token is borrowed. |
| `GET /orgs/{org}/installation` | 1 per org | App form only. |
| `POST /app/installations/{id}/access_tokens` | 1 per org, more on a long run | App form only. A new one when under 10 minutes of life is left. |
| `GET /orgs/{org}/repos` | ceil(repo records / 100) per org | At most 1000 pages (100,000 records). More than that is a `repos-not-listed` gap. |
| `GET /repos/{owner}/{repo}/git/trees/{ref}` | 1 per listed repo | Skipped when the default branch name is empty or has a `/`. |
| `GET /repos/{owner}/{repo}/contents/{path}` | 0 to 10 per repo | None when a marker path is seen. More than 10 manifests means no reads and a clone. |
| `git clone` (not an API call) | 1 per candidate repo | At most `max_repos` (default 1000), 5 minutes each. |

API requests per run: the rate limit check (0 or 1) + 2 x orgs (App only, more when a token is renewed) + list pages + R + M, where R is the repos listed and M is at most 10 x R. The request budget for `github` is 200,000 per pass; a pass that runs out stops and the report names a gap. Repos over 1 GiB (by the size GitHub reports) are not cloned. A pass in the discovery run may run for up to 6 hours, so a large organization can be read in full. A pass that runs out of time keeps what it read and the report carries a `pass-timeout` gap.

## Audit events

It signs in with a token, or with an App key that mints an installation token (the `POST` above creates a short-lived token and nothing else). It then lists repos, reads trees and manifests, and clones over HTTPS with the same credential. It sends no write call. On a free organization, the audit log showed no event for the listing, the tree and manifest reads or the clones. It showed only changes, such as a new repo or pull request. Whether a paid plan records them is not verified. Check your GitHub audit log after a first run.

## What it cannot see

The first five are always listed. The rest appear when a pass meets them.

- `default-branch-only`: only the default branch was read.
- `repos-prefiltered`: some repos were skipped on manifests and paths alone.
- `committers-not-read`: clones are shallow, so who committed is not known.
- `archived-repos`: archived and disabled repos were skipped.
- `setup_parts_not_read`: the code scan reads the parts of a Claude Code setup only, so the parts of any other client's setup, such as a `.mcp.json` that GitHub Copilot also uses, are not read. It is a standing limit, not a failed read, so it does not make the pass partial.
- `repos-not-listed`: the repo list was cut short, for example by an error on a later page.
- `repos-not-scanned`: a clone or scan failed, a repo had no usable name, or time ran out. The reason is one of `missing_permission`, `unreachable`, `timeout`, `provider_error`, `credential_refused`, `rate_limited`, `budget_spent` or `limit_reached`, and `partial` for a repo with no usable name.
- `repos-over-limit`: more candidates than `max_repos`.
- `repos-too-large`: repos over 1 GiB were not cloned.

Gaps from the code scan on a repo are added with the reason `partial`. Each one makes the pass partial, except `setup_parts_not_read`.

## Feedback

Run `trustabl-discover feedback github`. It writes `./trustabl-discover-feedback/github-<date>.log` and prints a link to open an issue with the source, version and status filled in. The file lists what the connector's last recorded pass sent: methods, path templates, page counts, retries, statuses, error codes and durations, never a header, body, token, host or record id. A run keeps a record of every pass that reached its source, and the file is built from the last one. Read the file before you share it. Nothing is uploaded.
