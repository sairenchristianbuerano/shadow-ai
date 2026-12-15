# The endpoint command

`trustabl-discover endpoint` scans the machine it runs on for AI agents and prints one report on stdout. It installs nothing, runs no helper program and makes no network call. It reads names and settings, never the contents of your files.

```
trustabl-discover endpoint --machine dev-0142 --person-domain corp.test > report.json
```

Run it as an administrator (root on Linux and macOS, an elevated prompt on Windows) to read every account on the machine. Run as an ordinary user, it reads only that user's account and says how many other accounts it did not read.

## What it reads

The signatures bundle says what to look for and where (see [signatures.md](signatures.md)). The command has one reader for each kind of place.

| Reader | What it looks at |
|---|---|
| Machine | The device name, the operating system and its version, and a hashed serial number and hardware id where the system gives them (see "Device ids"). |
| Homes | Which accounts have a home folder. On Windows the profile list in the registry; elsewhere the home folders. |
| Applications | macOS app bundles and their `Info.plist`, the Windows uninstall keys (machine-wide and for each loaded profile), and Debian package records on Linux. |
| Packages | Global npm packages, Python packages, pipx and uv tools, Homebrew formulae and casks, and scoop apps. |
| Extensions | Editor extension folders in each home. |
| Config files | Whether each product's config file exists in a home. Nothing is read from it. |
| Processes | The name and program path of each running process. |
| MCP configs | The MCP server lists at the locations the bundle names. |
| Parts | Claude Code settings, hooks, skills, subagents and plugins, and Codex settings, in the user's home and in the machine's managed locations (files, macOS managed preferences, the Windows registry). |
| Owner | The git email of each home, from the files the bundle names. |

A path or product name is never written in the program: it all comes from the bundle.

## What it prints, and what it never keeps

The report is schema version 2 (see [report-schema.md](report-schema.md)): the device, each agent or lead found, each part, and each control, with the evidence for each. One report line holds only names and declared settings:

- Kept: product names and versions, the paths of the files and folders where things were found (with `~/` standing for a home), skill, subagent, plugin, marketplace and MCP server names, the tools a skill or subagent lists, hook event names and the program a hook runs when the bundle knows it, permission rule counts, the Claude Code and Codex flags that turn approvals or the sandbox off, and for an MCP server the launched package or the host.
- Never kept: the content of any file, the text of a skill or subagent, a hook's command line, a process's command line or environment, an MCP server's `env`, headers or arguments other than the launched package, and API keys or tokens.

A name that is not a plain label (for example one with a line break, `<`, or an emoji) is dropped and counted as `skipped_label`.

## Flags

| Flag | Meaning |
|---|---|
| `--machine NAME` | The device name to report. Default: the machine's host name, lower-cased. |
| `--person ADDRESS` | The person who owns the machine (see "Who owns what"). Optional. |
| `--person-domain DOMAIN` | A mail domain. Each account `dana` is then `dana@DOMAIN`. Optional. |
| `--at TIME` | The report time, RFC 3339 UTC to the second, such as `2026-12-15T09:30:00Z`. Default: now. |
| `--interval-seconds N` | How often the report repeats. 0 (the default) leaves it out. |
| `--schema 1` or `2` | The report version. Default 2. Version 1 holds agents and leads only; the rest is left out and the count is on stderr. |
| `--collector NAME` | The collector name in the report. Default `discover-endpoint`. |
| `--signatures FILE` | A newer signatures bundle (all commands take this). |
| `--osqueryi PATH`, `--print-pack` | Accepted and ignored in this release, with a note on stderr: this build runs no helper programs. |

## Exit codes

| Code | Meaning |
|---|---|
| 0 | The machine was read in full and the report is on stdout. |
| 2 | Bad usage: a flag value that is refused (the message names the flag), or a host name that is not a valid device name (pass `--machine`). Nothing is on stdout. |
| 3 | No home on the machine could be read. Nothing is on stdout. |
| 5 | The report is on stdout, but part of the machine was not read in full: the scan ran out of time, a read was denied, or a size, entry or depth limit was reached. |

Codes are checked in the order 2, 3, 5. The last line on stderr is always a summary, for example `endpoint: 18 observations, 2 homes read; not covered: ...`.

## What it says it could not cover

These codes are in the report's `not_covered` list and in the stderr summary. Counts go only to the summary.

| Code | Meaning |
|---|---|
| `skipped_link` | A link was not followed. Links are skipped at the last part of every path, and at every part below a home. The home folder itself may be a link. |
| `skipped_special_file` | A pipe, socket or device was not read. |
| `skipped_placeholder` | A file that is only a cloud placeholder (not on disk) was not read. |
| `skipped_cap` | A file or folder went past a limit: 16 MiB for a file, 200,000 entries, 16 folders deep, 256 MiB read per account, or 2 seconds for one file. |
| `skipped_outside` | An installed plugin listed a folder outside the home it belongs to, so it was not read. |
| `skipped_unparsed` | A file could not be understood as the format the bundle names. |
| `skipped_label` | A name or other field did not fit the report's rules and was left out. |
| `skipped_invalid` | An observation could not be made valid and was dropped. |
| `read_denied.<class>` | The account running the scan was not allowed to read part of a class of places: `home`, `config`, `managed`, `plugins`, `apps`, `packages`, `extensions`, `registry` or `processes`. |
| `scan_deadline` | The scan reached its time limit (5 minutes) and reports what it had. |
| `other_accounts` | Accounts that were not read because the scan was not elevated. |
| `lead_without_person` | A personal-agent app was found but no person could be named, so it was left out. Pass `--person` or `--person-domain`. |
| `registry_unloaded` | Windows only: a profile whose registry hive is not loaded was not read through the registry. |
| `server_managed_policy` | Claude Code is on the machine but no local managed policy was found. Policy that only a server holds cannot be seen from here. |
| `signatures_stale` | The detection data is old. |
| `jetbrains`, `browser_extensions`, `parts.gemini-cli`, `parts.vscode`, `parts.cursor`, `parts.codex-hooks` | Not read in this release. |
| `msix`, `wsl` | Not read in this release (Windows). |
| `rpm`, `snap`, `flatpak` | Not read in this release (Linux). |

Which of these make the exit code 5: `scan_deadline`, `skipped_cap` and every `read_denied.<class>`. A link, a special file, a placeholder, a file that does not parse, another account, and anything "not read in this release" do not.

## Who owns what

Each home belongs to an account, and each agent found in a home is tied to a person.

- With one person account on the machine, `--person` is the owner of the device and of everything on it.
- With several, `--person` goes only on machine-wide items. Each home's items take `account@DOMAIN` from `--person-domain`, else that home's git email, else nobody.
- The `root` home counts as machine-wide.
- A personal-agent app with no person is left out and counted as `lead_without_person`.

The report also tells the Console how each person was learned: by the person domain (a strong claim) or from the account name and git email (a weaker one), and whether every owner file of the home was looked at.

## Device ids

So the Console can tell that two reports are about one device, every observation carries the device keys the scan knows:

- `device-name:<name>`
- `device-serial:<hash>`, the SHA-256 in hex of the serial number, trimmed and upper-cased.
- `device-uuid:<hash>`, the SHA-256 in hex of the hardware UUID, trimmed and lower-cased.

An empty value, a placeholder value on the bundle's junk list, and an all-`F` UUID give no key. The serial number and UUID themselves are never in the report.

## Known limits

- On macOS, a process row carries a name only (no program path), and no serial number or hardware id is read.
- On Windows, a profile whose registry hive is not loaded is not read through the registry. The files in its home are still read, and `registry_unloaded` is named.
- On macOS, managed preferences are read at the device level only (`/Library/Managed Preferences/<domain>.plist`). The per-user folders under it name an account, so they are not read.
- A signed-in command line tool's address is not read. The owner fields in the bundle hold git only.
- Parts for Gemini CLI, VS Code and Cursor, and Codex hooks, JetBrains, browser extensions, MSIX and WSL apps, and rpm, snap and flatpak packages are not read in this release.
