<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/banner-light.png">
  <img alt="Trustabl Discover. Find the AI agents your company runs." src="docs/assets/banner-light.png">
</picture>

Trustabl Discover is an open-source command-line tool that finds the AI agents a company runs, on its machines and in its code. Its command is `trustabl-discover`.

## What it finds

- **On a machine:** AI agents and assistants that are installed as apps, packages or editor extensions, or running. Also the MCP servers they are set up to use, Claude Code's settings, hooks, skills, subagents and plugins, and Codex settings.
- **In code:** agent frameworks in manifests and imports, MCP client configs, coding-agent setup files and A2A agent cards in local repositories. With the Trustabl Analyzer installed, each repo where something was seen gets a list of its agents.

What to look for comes from a dated detection bundle built into the program: products, agent frameworks and MCP SDKs, the MCP config locations of nine clients (Claude Code, Claude Desktop, Cline, Codex, Continue, Cursor, Gemini CLI, GitHub Copilot and Roo Code) and programs that enforce policy on agents. Each scan warns when the bundle is more than 120 days old, and `--signatures FILE` runs with a newer one. See [docs/signatures.md](docs/signatures.md).

## Sources

Discover reads two sources today, each with its own command.

| Source | Command | What it reads |
|---|---|---|
| This machine | `endpoint` | Apps, packages and editor extensions, whether config files exist, process names and paths, MCP server lists, Claude Code and Codex settings, and the git email of each account |
| Local repositories | `code` | Manifests, imports, MCP client configs, coding-agent setup files, A2A agent cards, deploy files for image digests and ARNs, CODEOWNERS, and the address with the most commits in the last 90 days to each file where it found something |

Connectors for the services below are built, but no command runs them yet. None has been run against a real account, so each one is marked Untested. `sources` lists every source with what it fills, its test status and its setup page in [docs/connectors](docs/connectors/README.md).

- **Repositories across an organization:** GitHub, GitLab, Azure DevOps and Bitbucket Cloud (Untested)
- **Device management:** Fleet (Untested)
- **Identity and SaaS:** Okta, Microsoft Entra ID, Microsoft 365, Google Workspace and Slack (Untested)
- **Agent platforms and cloud:** Microsoft Agent 365, Microsoft Copilot Studio, Salesforce Agentforce, OpenAI Frontier, Amazon Bedrock AgentCore, Amazon ECS, Kubernetes, n8n and A2A agent cards (Untested)

## Quick start

There is no release yet, so build from source. You need Go 1.26 or newer.

```sh
git clone https://github.com/trustabl/shadow-ai.git
cd shadow-ai
go build ./cmd/trustabl-discover
```

Scan this machine and save the report:

```sh
./trustabl-discover endpoint > machine-report.json
```

Run it as an administrator (root on Linux and macOS, an elevated prompt on Windows) to read every account on the machine. As an ordinary user, it reads only your own account and says how many other accounts it did not read.

Scan local repositories:

```sh
./trustabl-discover code --repo ./agents --repo ./tools > code-report.json
```

For a list of the agents in each repo, install the [Trustabl Analyzer](https://github.com/trustabl/agent-reliability-analyzer), the free open-source `trustabl` scanner, so that `trustabl` is on your PATH. Then run `trustabl rules pull` once, and again when its rule cache gets old. Without the Analyzer, or with `--no-analyze`, repos where something was seen are listed as candidates.

Check the build and the age of its detection data:

```sh
./trustabl-discover version
```

On Windows, the program is `trustabl-discover.exe`.

[docs/evaluate.md](docs/evaluate.md) walks through a first scan of one machine and one repo, and how to read the report. [docs/setup.md](docs/setup.md) covers setting it up for a team: connecting sources and the optional push.

## Outputs

`endpoint` and `code` each print one JSON report on stdout, and notes for you on stderr. The report follows version 2 of the schema in [docs/report-schema.md](docs/report-schema.md). `endpoint --schema 1` writes the older form.

With `--push URL`, `endpoint` and `code` also send the report to a Trustabl Console once it is printed, and `push FILE --to URL` sends a report file. The token comes from `TRUSTABL_COLLECTOR_TOKEN`. See [docs/push.md](docs/push.md).

`endpoint` exits 0 when it read the machine in full, 5 when the report printed but part of the machine was not read in full, 3 when no account could be read, and 2 on an error such as bad usage. `code` exits 0 when the report is written and 2 when it is not. A push that the Console refuses, or that cannot reach it after retries, exits 6, unless `endpoint` already exits 5. A push the Console takes only in part exits 0 and lists what it refused on stderr. The other commands exit 0 when they work and 2 when they do not. No command uses 1.

[docs/endpoint.md](docs/endpoint.md) and [docs/code-scan.md](docs/code-scan.md) describe the flags, fields and limits.

## How it keeps your data safe

- **Read only.** Discover only reads. On a machine it reads names and settings, never the contents of your files. In a repo it reads manifests, configs and import lines. When installed, the Analyzer reads the repo's source files to list its agents. From its output the report keeps a fixed set of facts, such as each agent's name, file, line, framework and language, and the tools and permission counts of coding-agent setups. Reports hold no file contents.
- **Installs nothing.** Discover is one program that runs, prints its report and exits. The machine scan runs no helper program. The code scan runs `git` with its network protocols turned off, and the Analyzer when it is installed (`--no-analyze` skips it).
- **Nothing leaves the machine unless you push it.** Discover makes no network call in the machine and code scans, and the code scan runs the Analyzer with rule updates and telemetry off. Reports go to stdout. Only `push`, or `--push` on a scan, sends a report, and only to the Trustabl Console address you give, over https (plain http goes only to this machine).
- **No secrets in reports.** Discover never keeps a process's command line or environment, an MCP server's environment values, headers or arguments other than the package it launches or the host it connects to, or API keys and tokens. Code scans keep MCP server names only, and credentials are removed from git remote URLs.
- **Reports can name people.** A machine report can hold the address given with `--person`, addresses built with `--person-domain`, and each account's git email. A code report can hold the address CODEOWNERS gives for an agent's file. For a repo listed as a candidate, it can hold the CODEOWNERS address or the address with the most commits in the last 90 days to the file that made it a candidate. Before you scan staff machines, see [docs/deploying-to-employees.md](docs/deploying-to-employees.md).
- **Credentials in the OS keychain.** `trustabl-discover connect` stores a source's credential in the macOS Keychain, the Windows Credential Manager or the Linux Secret Service, never in a plain file. It asks for the secret at a hidden prompt and never takes it on the command line. Variables named `TRUSTABL_<ID>_<FIELD>` work too, for CI. Connectors make read-only calls only. See [docs/credentials.md](docs/credentials.md).
- **Private state.** What Discover keeps between runs sits in a folder only you can read, and holds no credentials. On Linux and macOS it refuses a folder that other users can write to. See [docs/state.md](docs/state.md).

For security teams, [docs/security-model.md](docs/security-model.md) says what each command reads and calls, what Discover never reads, keeps or sends, and how to check a release.

## Status

Early development, with no release yet. Build from source as above.

- The `endpoint` and `code` commands can be run today, and `push` sends their reports to a Trustabl Console.
- `doctor` shows the age of the detection data, whether the OS keychain can be used, and, for each source, which credential it would use and whether it was tested. `connect` stores a source's credential in the OS keychain and `disconnect` removes it. `sources` lists every source, and `feedback` writes a source's call log to a local file, with a link to tell us how it went. Every connector is built in, but no command runs one yet, so there are no calls to log.
- Built, and not yet shown by a command: grouping what was found into agents, a risk score from 0 to 100 for each agent, and report files in JSON and SARIF.
- A command that reads every source in one pass is not built yet.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Commits need a DCO sign-off (`git commit -s`).

## Security

To report a vulnerability, see [SECURITY.md](SECURITY.md). To check a release download, see [docs/verifying-releases.md](docs/verifying-releases.md).

## License

Apache-2.0. See [LICENSE](LICENSE), [NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
