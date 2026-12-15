<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/banner-light.png">
  <img alt="Trustabl Discover. Find the AI agents your company runs." src="docs/assets/banner-light.png">
</picture>

Trustabl Discover is an open-source command-line tool that finds the AI agents a company runs, on its machines and in its code. Its command is `trustabl-discover`.

## What it finds

- **On a machine:** AI agents and assistants installed as apps, packages or editor extensions, the MCP servers they are set up to use, Claude Code's settings, hooks, skills, subagents and plugins, and Codex settings.
- **In code:** agent frameworks in manifests and imports, MCP client configs, coding-agent setup files and A2A agent cards in local repositories. With the Trustabl Analyzer installed, each repo where something was seen gets a list of its agents.

What to look for comes from a dated detection bundle that ships with the tool: products, agent frameworks and MCP SDKs, the MCP config locations of nine clients (Claude Code, Claude Desktop, Cline, Codex, Continue, Cursor, Gemini CLI, GitHub Copilot and Roo Code) and programs that enforce policy on agents. Discover warns when the bundle is more than 120 days old. See [docs/signatures.md](docs/signatures.md).

## Sources

Discover reads two sources today, each with its own command.

| Source | Command | What it reads |
|---|---|---|
| This machine | `endpoint` | Apps, packages and editor extensions, whether config files exist, process names and paths, MCP server lists, Claude Code and Codex settings, and the git email of each account |
| Local repositories | `code` | Manifests, imports, MCP client configs, coding-agent setup files, A2A agent cards, and deploy files for image digests and ARNs |

Connectors for the services below are built, but no command runs them yet. None has been run against a real account, so each one is marked Untested.

- **Repositories across an organization:** GitHub, GitLab, Azure DevOps and Bitbucket Cloud (Untested)
- **Device management:** Fleet (Untested)
- **Identity and SaaS:** Okta, Microsoft Entra ID, Microsoft 365, Google Workspace and Slack (Untested)
- **Agent platforms and cloud:** Microsoft Agent 365, Microsoft Copilot Studio, Salesforce Agentforce, Amazon Bedrock AgentCore, Amazon ECS, Kubernetes, n8n and A2A agent cards (Untested)

## Quick start

There is no release yet, so build from source. You need Go 1.25 or newer.

    git clone https://github.com/trustabl/shadow-ai.git
    cd shadow-ai
    go build ./cmd/trustabl-discover

Scan this machine and save the report:

    ./trustabl-discover endpoint > machine-report.json

Run it as an administrator (root on Linux and macOS, an elevated prompt on Windows) to read every account on the machine. As an ordinary user, it reads only your own account and says how many others it did not read.

Scan local repositories:

    ./trustabl-discover code --repo ./agents --repo ./tools > code-report.json

For a list of the agents in each repo, install the Trustabl Analyzer, the free open-source `trustabl` scanner, so that `trustabl` is on your PATH. Then run `trustabl rules pull` once. Without the Analyzer, repos where something was seen are listed as candidates.

Check the build and the age of its detection data:

    ./trustabl-discover version

On Windows, the program is `trustabl-discover.exe`.

## Outputs

The `endpoint` and `code` commands each print one JSON report on stdout and a short note on stderr. The report follows the schema in [docs/report-schema.md](docs/report-schema.md), version 2. `endpoint --schema 1` writes the older form.

The exit code is 0 when everything was read in full, 5 when the report printed but part of the machine could not be read, 3 when no account could be read, and 2 for bad usage or a report that could not be written. Code 1 is never used.

[docs/endpoint.md](docs/endpoint.md) and [docs/code-scan.md](docs/code-scan.md) describe every flag, field and limit.

## How it keeps your data safe

- **Read only.** Discover changes nothing in the places it scans. The machine scan reads names and settings, never the contents of your files. The code scan reads manifests, configs and import lines, and keeps no file contents in its report.
- **Nothing to install.** It is one program. The machine scan installs nothing and runs no helper program.
- **Nothing leaves the machine.** The machine and code scans make no network call; the code scan runs the Analyzer with rule updates and telemetry off. Reports go to stdout, and Discover sends them nowhere.
- **No secrets in reports.** Discover never keeps a process's command line or environment, an MCP server's environment values, headers or arguments other than the package it launches, or API keys and tokens. Code scans keep MCP server names only, and credentials are removed from git remote URLs.
- **Credentials stay in your keychain.** `trustabl-discover connect` stores a source's credential in the macOS Keychain, the Windows Credential Manager or the Linux Secret Service, never in a plain file. It asks for the secret at a hidden prompt and never takes it on the command line. Variables named `TRUSTABL_<ID>_<FIELD>` work too, for CI. Connectors make read-only calls only. See [docs/credentials.md](docs/credentials.md).
- **Private files.** The folders Discover keeps are readable only by you. On Linux and macOS it refuses a folder that other users can write to.

## Status

Early development. There is no release yet, so there are no install packages: build from source as above.

- The `endpoint` and `code` commands can be run today.
- `connect`, `disconnect` and `doctor` manage source credentials. They have no sources to work with yet, since no connector is wired in.
- Built, and not yet shown by a command: grouping what was found into agents, a risk score from 0 to 100 for each agent, and SARIF output for code scanning.
- A command that reads every source in one pass is not built yet.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Commits need a DCO sign-off (`git commit -s`).

## Security

To report a vulnerability, see [SECURITY.md](SECURITY.md). To check a release download, see [docs/verifying-releases.md](docs/verifying-releases.md).

## License

Apache-2.0. See [LICENSE](LICENSE), [NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
