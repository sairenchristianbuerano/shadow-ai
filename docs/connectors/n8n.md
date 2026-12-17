# n8n

Source id `n8n`. Fills: found, access. Mode: snapshot.

**Live-tested on 2026-12-17 against a self-hosted n8n.** The live check ran against n8n 3.6.5 Community Edition with an API key that holds only `workflow:list` and `workflow:read`. It covered a published workflow with an unpublished draft, a draft-only workflow, an agent used as another agent's tool, HTTP, MCP and vector store tools, and the archived workflows, disabled nodes and agents with no model that it must skip. Its tests also run against a fake server built from the vendor's documented API. If you run it on another version, please [send feedback](#feedback).

It reads the workflows of one n8n instance and reports each AI agent in them. An agent is a node of type AI Agent, an agent used as another agent's tool, or an OpenAI Assistant. An agent node with no chat model attached is skipped, except an OpenAI Assistant, which brings its own. For each agent it adds the tools attached to it and the systems those tools reach.

## What it reads

- `GET /api/v1/workflows`: a page of workflows, with `limit=25` and `excludePinnedData=true`, then the next page by cursor.

It keeps nothing of a workflow except what is listed here. A published workflow is read as its published version. A workflow that was never published is read as its draft. Archived workflows are skipped, and so are disabled nodes.

What it keeps per agent:

- The agent's name (the workflow name, plus the node name when a workflow holds more than one agent).
- Tool names: the names of the nodes attached as tools, as the model sees them.
- Connectors: `http:<host>` or `mcp:<host>` for an HTTP or MCP tool (the host only, never a path or query), and `credential:<kind>` for each kind of credential a node uses.
- Knowledge: `vector-store` when a vector store sits behind a tool. The walk behind a tool goes at most 3 steps.

It never keeps which credential a node uses, only its kind. It never keeps node parameters, pinned data or prompts.

## Set it up

You need an n8n instance with its public API turned on.

| Field | Variable | Needed | What it is |
|---|---|---|---|
| url | `TRUSTABL_N8N_URL` | yes | The address of your instance, for example `https://n8n.corp.test`. A path prefix is allowed and makes a different instance. |
| api_key | `TRUSTABL_N8N_API_KEY` | yes | An n8n API key, sent as the `X-N8N-API-KEY` header. |

There is one credential form. Detect finds no credential. It only notices signs of n8n on this machine (a running process named `n8n`, a `~/.n8n` folder), so you still give the URL and the key. Run `trustabl-discover connect n8n` to store the key in the keychain.

## Least permissions

An API key with `workflow:list` and `workflow:read`. Use an owner's or an admin's key, so that every project's workflows are read. The connector names no gap for workflows a narrower key cannot see. The connector does not need any write scope.

## Footprint

| Call | How many per run | Notes |
|---|---|---|
| `GET /api/v1/workflows` | ceil(W / 25), at least 1 | W is the number of workflows, archived ones included. |

Total: ceil(W / 25) requests. The request budget for the `n8n` API is the default 10,000 (the connector sets none). A listing stops at 4,000 pages, which is 100,000 workflows, and that cap is reached before the budget. A cursor that repeats also ends the listing. A pass stops after 10 minutes.

## Audit events

The connector sends an API key on each request and only lists workflows. It sends no write. Whether n8n records these reads in its own audit log is not verified. Check your n8n audit log after a first run.

## What it cannot see

- `sub-workflow-tools`: an agent calls another workflow as a tool, and what that workflow reaches is not followed.
- `expression-urls`: an HTTP or MCP tool's address is an expression, or has no host to read, so it is known only when the workflow runs.
- `published-version-unread`: a workflow is published but the listing did not carry its published version, so its draft was read, which may differ.
- `workflows`: the listing stopped before its end (an error after some pages, a repeated cursor, or the page cap). An error on the first page fails the run instead.
- `values-left-out`: a name or value did not fit the report format and was left out.

It does not read n8n's standalone agents, the ones built in the Agents section rather than inside a workflow, and it does not count the Databricks AI Agent node as an agent. Neither is reported, and no gap names them yet.

## Feedback

Run `trustabl-discover feedback n8n`. It writes `./trustabl-discover-feedback/n8n-<date>.log` and prints a link to open an issue with the source, version and status filled in. The file lists what the connector's last recorded pass sent: methods, path templates, page counts, retries, statuses, error codes and durations, never a header, body, token, host or record id. A run keeps a record of every pass that reached its source, and the file is built from the last one. Read the file before you share it. Nothing is uploaded.
