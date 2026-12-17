# GitLab group repos

Source id `gitlab`. Fills: found, identity, access, risk. Mode: snapshot.

**Untested, use at your own risk.** This connector has never run against a real GitLab account. Its tests run against a fake server built from the vendor's documented API. If you run it, please [send feedback](#feedback).

It lists the projects of a GitLab group and its subgroups, decides from file paths and manifests which ones may hold an agent, clones those, and runs the code scan on each clone. It finds agents in code and adds an owner, the things each agent touches and its risks. Setup, permissions and gaps for all four repo hosts are in [Scanning an organization's repos](../org-scan.md). This page adds the GitLab details.

**Status in this build.** The discovery run (`trustabl-discover --org gitlab:NAME`, see [run.md](../run.md)) runs this connector and hands each clone to the code scan.

## What it reads

- `GET /api/v4/groups/{group}/projects` (100 per page, subgroups included, archived left out, with statistics): `id`, `path_with_namespace`, `default_branch`, `archived`, `empty_repo`, `statistics.repository_size`. Archived and empty projects, and projects with no default branch, are skipped.
- `GET /api/v4/projects/{id}/repository/tree` (recursive, 100 per page): the `path` of each file. At most 10 pages for a project.
- `GET /api/v4/projects/{id}/repository/files/{path}/raw`: up to 10 manifest files per project, such as `package.json` or `requirements.txt`. Each is read only to look for package names of known agent frameworks. A manifest is not kept.
- `GET /api/v4/user`: only when it borrows a token, to check it.
- `git clone --depth 1` of each candidate project, then the code scan reads the clone. See [Code scan](../code-scan.md).

## Set it up

You need a group on gitlab.com or on your own GitLab server, and a token that can read its projects.

| Field | Variable | Needed | What it is |
|---|---|---|---|
| orgs | `TRUSTABL_GITLAB_ORGS` | yes | Group paths to scan, such as `acme/platform`. |
| url | `TRUSTABL_GITLAB_URL` | no | Your self-managed server address. https, no path. Default `https://gitlab.com`. |
| max_repos | `TRUSTABL_GITLAB_MAX_REPOS` | no | Most projects to clone in one run, 1 to 100000. Default 1000. |
| token | `TRUSTABL_GITLAB_TOKEN` | yes | A token on one line, no spaces. |

There is one credential form, a token. Detect looks for `GITLAB_TOKEN`, then the output of `glab config get token`. `GITLAB_HOST` picks a self-managed host for that lookup and fills the `url` setting. It checks the token with GitLab before use. Under `--yes` or in CI, a token borrowed from `GITLAB_TOKEN` or `glab` is used only when you name the source with `--only`, or name a GitLab group with `--org`. Run `trustabl-discover connect gitlab` to store a token in the OS keychain.

## Least permissions

- A personal, group or project access token with `read_api` and `read_repository`.
- The account behind it needs at least the Reporter role in the group.
- A token that can also write would add nothing the connector uses. The code does not refuse or warn about one.

## Footprint

| Call | How many per run | Notes |
|---|---|---|
| `GET /api/v4/user` | 0 or 1 | Only when a token is borrowed. |
| `GET /api/v4/groups/{group}/projects` | ceil(project records / 100) per group | At most 1000 pages. A next-page number past that is an error and a `repos-not-listed` gap. |
| `GET /api/v4/projects/{id}/repository/tree` | 1 to 10 per project | 100 entries per page. A larger tree counts as cut short, and the project is cloned. |
| `GET /api/v4/projects/{id}/repository/files/{path}/raw` | 0 to 10 per project | None when a marker path is seen. More than 10 manifests means no reads and a clone. |
| `git clone` (not an API call) | 1 per candidate project | At most `max_repos` (default 1000), 5 minutes each. |

API requests per run: the `GET /api/v4/user` check (0 or 1) + list pages + T + M, where T is 1 to 10 for each listed project and M is at most 10 per project. The request budget for `gitlab` is 200,000 per pass; a pass that runs out stops and the report names a gap. Projects over 1 GiB (by the repository size GitLab reports) are not cloned. A pass in the discovery run may run for up to 6 hours, so a large group can be read in full. A pass that runs out of time keeps what it read and the report carries a `pass-timeout` gap. The `GET /api/v4/user` check is sent under the API name `gitlab-api`, while the budget is declared for `gitlab`, so the check has no budget of its own and gets the default of 10,000.

## Audit events

It signs in with a token on every call, lists projects, reads trees and manifests, and clones over HTTPS with the same token. It sends no write call. Whether GitLab records these reads or clones in its own audit log is not verified. Check your GitLab audit log after a first run.

## What it cannot see

The first five are always listed. The rest appear when a pass meets them.

- `default-branch-only`: only the default branch was read.
- `repos-prefiltered`: some projects were skipped on manifests and paths alone.
- `committers-not-read`: clones are shallow, so who committed is not known.
- `archived-repos`: archived projects were skipped.
- `setup_parts_not_read`: the code scan reads the parts of a Claude Code setup only, so the parts of any other client's setup, such as a `.mcp.json` that GitHub Copilot also uses, are not read. It is a standing limit, not a failed read, so it does not make the pass partial.
- `repos-not-listed`: the project list was cut short, for example by an error on a later page.
- `repos-not-scanned`: a clone or scan failed, a project had no usable path, or time ran out. The reason is one of `missing_permission`, `unreachable`, `timeout`, `provider_error`, `credential_refused`, `rate_limited`, `budget_spent` or `limit_reached`, and `partial` for a project with no usable name.
- `repos-over-limit`: more candidates than `max_repos`.
- `repos-too-large`: projects over 1 GiB were not cloned.

Gaps from the code scan on a repo are added with the reason `partial`. Each one makes the pass partial, except `setup_parts_not_read`.

## Feedback

Run `trustabl-discover feedback gitlab`. It writes `./trustabl-discover-feedback/gitlab-<date>.log` and prints a link to open an issue with the source, version and status filled in. The file lists what the connector's last recorded pass sent: methods, path templates, page counts, retries, statuses, error codes and durations, never a header, body, token, host or record id. A run keeps a record of every pass that reached its source, and the file is built from the last one. Read the file before you share it. Nothing is uploaded.
