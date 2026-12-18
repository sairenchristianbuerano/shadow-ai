# Okta

Source id `okta`. Fills: found, identity, access. Mode: incremental.

**Untested, use at your own risk.** This connector has never run against a real Okta account. Its tests run against a fake server built from the vendor's documented API. If you run it, please [send feedback](#feedback).

It reads your Okta org for personal agents. It finds the OAuth consents people gave to agent clients, and the sign-ins people made to agent apps. Each agent it finds gets an Owner (the person), and a Touches entry (the consent and its scopes). It keeps an event only when the signatures bundle names the client or app as a personal agent, and only when the event names a person by address.

## What it reads

- `GET /api/v1/apps` (200 per page): the app id, label and OAuth client id, to name each client. Nothing else from an app is kept.
- `GET /api/v1/logs`: the System Log, only for the events `app.oauth2.as.consent.grant`, `app.oauth2.consent.grant` and `user.authentication.sso`. From each event it uses the time, the outcome, the actor (a person's address) and the targets. A sign-in names its app as a target. A consent has one target, the grant, which is named for its scope and holds the app's client id in its detail entry.
- `POST /oauth2/v1/token`: only with a private key. It asks Okta for an access token.

It skips events that did not succeed. It drops any event for a client or app the bundle does not name as an agent, and any event whose actor is not a person with an address (counted as unattributed). It never reads users, groups or policies.

## Set it up

You need an Okta org. Consent events exist only for custom authorization servers, which need Okta API Access Management. The System Log keeps 90 days, so a run sees the last 90 days only.

| Field | Variable | Needed | What it is |
|---|---|---|---|
| domain | `TRUSTABL_OKTA_DOMAIN` | yes | Your org's Okta domain, such as `acme.okta.com`, in lowercase. It must end in okta.com, oktapreview.com, okta-emea.com or okta-gov.com. |
| client_id | `TRUSTABL_OKTA_CLIENT_ID` | with a private key | The client ID of the API service app. |
| key_id | `TRUSTABL_OKTA_KEY_ID` | no | The key's `kid` as Okta shows it. |
| private_key | `TRUSTABL_OKTA_PRIVATE_KEY` | with form `private_key` | The app's private key in PEM, RSA (2048 bits or more) or P-256. |
| api_token | `TRUSTABL_OKTA_API_TOKEN` | with form `api_token` | An Okta API token. |

Prefer the private key (the connector's own requirements call it recommended). It asks for only two scopes, where an API token reads with all of its administrator's access. With a private key the connector signs a client assertion and asks for a token. If Okta requires DPoP (the code notes that a new service app requires it by default), it answers with a DPoP proof made from a key it creates for the run.

Detect looks for an API token only. It reads `OKTA_CLIENT_ORGURL` with `OKTA_CLIENT_TOKEN`, then the `orgUrl` and `token` lines of `~/.okta/okta.yaml`. It uses them only when the address is an https Okta domain the connector accepts. It checks the token with one call to `GET /api/v1/users/me` and keeps nothing from the answer. It also notices Okta Verify (on macOS and Windows), an `okta` command, the `~/.okta/okta.yaml` file and `TRUSTABL_OKTA_DOMAIN` as signs. Run `trustabl-discover connect okta` to store a credential in the keychain.

## Least permissions

- Scopes: `okta.logs.read` and `okta.apps.read`.
- Role: Read-only Administrator, for the API service app.

Without `okta.apps.read` the connector still reads the log, but cannot tie a consent to an agent (gap `okta-apps`). An API token of a read-only administrator also works, but it reads with all of that administrator's access. The connector does not need that and does not refuse or warn on it.

## Footprint

| Call | How many per run | Notes |
|---|---|---|
| `POST /oauth2/v1/token` | 0 with an API token. 1 to 6 with a private key | A bound, not a usual count. Up to 3 tries when Okta asks for a DPoP proof or nonce. If `okta.apps.read` is not granted, a second token request (up to 3 tries) asks for the log scope alone. |
| `GET /api/v1/apps` | 1 to 100 | One per 200 apps, so `ceil(apps / 200)`, at most 100 pages (20,000 apps). |
| `GET /api/v1/logs` | 1 to 100 | One per 1,000 matching events, plus one last page that comes back empty, at most 100 pages (100,000 events). One more if a stored cursor is refused and the read starts over. |
| `GET /api/v1/users/me` | 0 | Sent only by Detect, once, to check a found API token. |

Total: `token (0 to 6) + ceil(apps / 200) + ceil(events / 1000) + 1`, with at most 100 pages of apps and 100 of logs. The token and DPoP counts are upper bounds, not what a normal run sends. A server that asks for a DPoP nonce can add one request to an API call. Each retry of a busy answer counts as a request. The request budget for the API `okta` is 500 per pass. The page caps stop a large org: a pass reads at most 100,000 log events and 20,000 apps.

First run: it reads from 90 days back, which is all the System Log keeps, 100 pages at a time at most. It then stores Okta's next link as the cursor. A later run goes on from that link, so it reads only new events. If Okta refuses the stored link (the first page answers HTTP 400), the run starts over from 90 days back. An event read twice is stored once. If a run stops at the page cap, the next run goes on from where it stopped.

## Audit events

The connector requests an access token (with a private key), lists apps and reads the System Log. It sends only reads. Whether Okta records these reads in its own audit log is not verified. Check your Okta audit log after a first run.

## What it cannot see

- `okta-apps`: Okta apps could not be read in full, so a consent to a client may not be tied to an agent. It is named when the credential lacks `okta.apps.read`, when the org has more than 20,000 apps, or when the read failed. App sign-ins are still read.
- `okta-system-log`: the System Log could not be read, so consents and sign-ins are not seen. Grant `okta.logs.read`. What was read before the failure is kept, and the next run resumes at the page that failed.
- `okta-system-log-backlog`: the System Log holds more events than one pass reads, so the rest are not seen yet. The next run continues.
- `values-left-out`: some scopes were left out because the report does not take them.

## Feedback

Run `trustabl-discover feedback okta`. It writes `./trustabl-discover-feedback/okta-<date>.log` and prints a link to open an issue with the source, version and status filled in. The file lists what the connector's last recorded pass sent: methods, path templates, page counts, retries, statuses, error codes and durations, never a header, body, token, host or record id. A run keeps a record of every pass that reached its source, and the file is built from the last one. Read the file before you share it. Nothing is uploaded.
