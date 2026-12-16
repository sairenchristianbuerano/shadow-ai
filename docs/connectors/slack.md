# Slack

Source id `slack`. Fills: access. Mode: incremental.

**Untested, use at your own risk.** This connector has never run against a real Slack account. Its tests run against a fake server built from the vendor's documented API. If you run it, please [send feedback](#feedback).

It reads a Slack Enterprise organization for personal agents. It adds to your agents what they touch: the apps your organization approved, and the app installs in the audit log (who installed which app, with which scopes). It never creates a found or identity entry. An approved app is recorded as the organization's own record and claims no grant, because approved is not installed. An install is a grant of the person who made it, unless the app was uninstalled after it, in the entries read in the same run.

## What it reads

- `GET /admin.apps.approved.list` on the Web API (1,000 per page): the app id and name of each approved app.
- `GET /logs` on the Audit Logs API (1,000 per page): the actions `app_installed`, `app_scopes_expanded`, `app_resources_added` and `app_uninstalled`. It uses the time, the action, the actor's email, and the app's id, name and scopes.

It keeps only apps the signatures bundle names as personal agents. An install with no usable person address is counted as unattributed. It reads no messages, channels or files.

## Set it up

Both APIs belong to Slack's Enterprise plan (Enterprise Grid). On a lower plan there is no API that lists apps by name, so the connector reads nothing and the report says why, as a gap, rather than reading as no agents. You need a user token of the Enterprise organization's Owner, from an app installed on the whole organization.

| Field | Variable | Needed | What it is |
|---|---|---|---|
| token | `TRUSTABL_SLACK_TOKEN` | yes | A Slack user token of the org's Owner, in the form `xoxp-<token>` (or the rotating `xoxe.xoxp-` or `xoxe-` form). |

Detect finds nothing of its own, because no vendor variable or command line tool holds an Enterprise token. It notices the Slack app and `TRUSTABL_SLACK_TOKEN` as signs. Run `trustabl-discover connect slack` to store the token in the keychain.

## Least permissions

- `auditlogs:read`, for the audit log. It takes an org Owner's token.
- `admin.apps:read`, for the approved apps. It takes an org admin's token.

The connector needs nothing else. It does not refuse or warn on a token with more scopes, and it sends only reads.

## Footprint

| Call | How many per run | Notes |
|---|---|---|
| `GET /admin.apps.approved.list` | 1 to 50 | One per 1,000 approved apps, 50 pages at most. |
| `GET /logs` | 1 to 50 | One per 1,000 matching entries, 50 pages at most. |

There is no token request and no whoami check. Total: `ceil(approved apps / 1000) + ceil(entries / 1000)`, at most 100. A busy answer that is tried again counts as a request. The request budget is 100 for the API `slack-api` and 100 for `slack-audit` per pass. The page cap of 50 per source stops a large organization.

First run: the audit log is read from 180 days back. After a run that reads to the end, the next run starts 1 hour before that run's time, to cover entries that arrive late. If a run stops at the page cap, the stored start stays the same, so the next run reads the same entries again from that start. Reading an entry twice stores it once.

## Audit events

The connector lists approved apps and reads the audit log with the Owner's token. It sends only reads. Whether Slack records these reads in its own audit log is not verified. Check your Slack audit log after a first run.

## What it cannot see

- `slack-approved-apps`: the approved apps could not be read. It needs the Enterprise plan and an org admin's token with `admin.apps:read`, installed on the whole organization. It is also named when the organization approved more than 50,000 apps (50 pages).
- `slack-audit-logs`: the audit log could not be read. It needs the Enterprise plan and an org Owner's token with `auditlogs:read`, installed on the whole organization.
- `slack-audit-logs-backlog`: the audit log holds more app installs than one pass reads. The next pass reads them again from the same start.
- `values-left-out`: some scopes were left out because the report cannot hold them.

A refusal of the token itself (such as `invalid_auth` or `token_revoked`) fails the pass instead of becoming a gap. The gap's reason code is `not_licensed`, `missing_permission`, `limit_reached`, `budget_spent` (the request budget ran out) or `provider_error`.

## Feedback

Run `trustabl-discover feedback slack`. It writes `./trustabl-discover-feedback/slack-<date>.log` and prints a link to open an issue with the source, version and status filled in. The file lists what the connector's last recorded pass sent: methods, path templates, page counts, retries, statuses, error codes and durations, never a header, body, token, host or record id. A run keeps a record of every pass that reached its source, and the file is built from the last one. Read the file before you share it. Nothing is uploaded.
