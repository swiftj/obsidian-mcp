# obsidian-mcp

`obs-mcp` lets Claude read, search, edit and reorganise your Obsidian vaults. It works on the vault folders directly, so Obsidian doesn't need to be running.

It ships in two pieces:
- **`obs-mcp`:** one static binary, with nothing else to install. It is an MCP server, and every tool is also a [command](#command-line) for agents that have a shell.
- **Skills:** three skills in a plugin that teach Claude to use the MCP tools carefully, and one [built into the binary](#the-agent-skill) for the commands.

## Why it's safe to point at your notes

- **No lost updates.** Every read returns an etag, and every change to an existing file must quote it. If you edited the note in Obsidian since Claude read it, the change is refused and Claude re-reads.
- **Small edits.** Edits patch only the bytes they change: a section, a block, a property's lines, one canvas node or one base entry. The rest of the file stays byte for byte, line endings and all.
- **Links keep working.** Moving or renaming a note, folder, heading, block ID, tag or property rewrites the links that would otherwise break. Ambiguous links are reported, never guessed, and multi-file changes apply all or nothing.
- **Preview and undo.**
  - Every write has a dry run that shows the diff.
  - Deletes go to the vault's `.trash` folder.
  - `undo_last_write` reverses the last change, including a whole folder move.
- **A sandbox.** Paths can't leave the vault, follow symlinks, or reach `.obsidian`, `.git`, `.trash` or other hidden folders. You can hide more paths, such as `Journal/**`, from every tool.
- **No code execution and no network.** The server never runs Obsidian commands, plugins, Templater, scripts or URIs. Note text is passed to Claude as clearly marked data, and Claude is told never to follow instructions found in it.

## Install

Each [release](https://github.com/swiftj/obsidian-mcp/releases/latest) has binaries for macOS on Apple silicon and for Linux (amd64 and arm64), the Claude Desktop extension, and the skills plugin.

### The binary (macOS, Apple silicon)

```sh
mkdir -p ~/.local/bin && curl -fsSL https://github.com/swiftj/obsidian-mcp/releases/latest/download/obs-mcp-darwin-arm64.tar.gz | tar -xz -C ~/.local/bin obs-mcp
```

- Make sure `~/.local/bin` is on your `PATH`, then check with `obs-mcp version`.
- **Linux:** use `obs-mcp-linux-amd64.tar.gz` or `obs-mcp-linux-arm64.tar.gz`.
- **Downloaded in a browser?** The binaries aren't signed, so macOS quarantines a browser download. Clear it with `xattr -d com.apple.quarantine obs-mcp`.
- `SHA256SUMS` in the release lists every file's checksum.

### Claude Desktop (macOS)

1. Download `obs-mcp-darwin-arm64.mcpb` from the [latest release](https://github.com/swiftj/obsidian-mcp/releases/latest).
2. Open it with Claude Desktop: double-click it, or install it from the Extensions settings.
3. Fill in the settings:

   | Setting | Value |
   |---|---|
   | **Vault folders** | one or more vault folders; the first is the default |
   | **Read-only** | offer only the reading tools |
   | **Hidden paths** | comma-separated globs no tool can see, such as `Journal/**,Private/**` |
   | **Keep undo history** | on by default; keeps previous versions of changed files, up to 500 MB, in `~/.local/state/obs-mcp/journal` |

4. **Turn the extension on** in Settings › Extensions. Desktop doesn't enable an extension that was installed before its required settings were filled in, so after choosing the vault folders, check that the switch is on.

### Claude Cowork

1. Install the Desktop extension above; it supplies the server.
2. Download `obsidian-vaults-plugin.zip` from the latest release, then upload it in Customize › Plugins › Upload. It holds only the skills.

> Cowork tasks use the server from the Desktop extension (checked 2026-10-31), so the extension must be installed and switched on.

### Claude Code

As an MCP server:

```sh
claude mcp add obs-mcp -- obs-mcp serve /path/to/vault
```

Or with no MCP server at all: Claude Code has a shell, so it can run the [commands](#command-line) directly. Run `obs-mcp skill install` once to give it the [skill](#the-agent-skill) for them. Codex and Antigravity work the same way.

- **Several vaults:** pass several folders. Use `NAME=FOLDER` to give one a name.
- **Skills:** copy the folders in `plugin/cowork/skills/` into `~/.claude/skills/`.

## Command line

Every tool is also a command. A command runs once, prints the result and exits, with the same checks as the MCP tool: etags, dry runs, the trash, undo, the sandbox, read-only mode and hidden paths.

```sh
obs-mcp tools                                         # list the commands
obs-mcp help edit-note                                # a command's flags
obs-mcp read-note Projects/Idea.md --heading Tasks
obs-mcp search --query "quarterly plan" --tags work --json
obs-mcp edit-note Projects/Idea.md ETAG --ops '[{"op":"append","text":"- [ ] Call Sam\n"}]' --dry-run
echo '{"path":"Projects/Idea.md"}' | obs-mcp call read_note --input -
```

- **Names:** a command is the tool's name with hyphens (`read-note`); the tool's own name (`read_note`) works too.
- **Flags** are the tool's parameters (`start_line` is `--start-line`). Required text parameters can be given in order without their flags, as `PATH` and `ETAG` are above. A value of `-` is read from stdin.
- **`call TOOL`** takes the tool's whole input as one JSON object: an argument, `--input FILE`, or `--input -` for stdin.
- **`--json`** prints the structured result. A failure is then `{"error": "...", "kind": "..."}`.
- **Which vault:** `-vault-dir FOLDER` before the command (repeat it for several), or `OBS_MCP_VAULTS` (folders separated by `:`), or run the command inside a vault. The flags in [Configuration](#configuration) go before the command too.

| Exit code | Meaning |
|---|---|
| 0 | success |
| 1 | the tool failed for another reason |
| 2 | bad command line or invalid arguments |
| 3 | conflict: the note changed since it was read, or the file already exists |
| 4 | not found |
| 5 | refused by the path sandbox |

### The agent skill

The binary carries a skill, `obs`, that teaches an agent to use these commands: how to find the vault, the read-etag-edit loop, JSON output and exit codes, dry runs, link-safe moves and undo. Install it once and you don't need to describe the commands in a `CLAUDE.md` or `AGENTS.md`:

```sh
obs-mcp skill install all                    # every agent below that is on this machine
obs-mcp skill install                        # Claude Code: ~/.claude/skills
obs-mcp skill install codex                  # Codex: ~/.codex/skills
obs-mcp skill install agy                    # Antigravity: ~/.gemini/antigravity/skills
obs-mcp skill install --dir .claude/skills   # any other skills folder, such as one project's
```

- Run it again after upgrading `obs-mcp` to update the skill. Before 0.3.4 the skill was called `obsidian-cli`; installing removes that old copy.
- In Claude Code you can also call it yourself with `/obs`.
- `obs-mcp skill` prints the skill, for agents that keep skills somewhere else.
- The skill doesn't know where your vault is. Start the agent inside the vault, or set `OBS_MCP_VAULTS` in your shell profile.

### Running in a sandbox

Agents often run commands in a sandbox that only lets them write inside the project folder. `obs-mcp` needs two folders:

| Folder | Needed for | In a sandbox |
|---|---|---|
| The vault | changing notes (reading needs only read access) | Start the agent inside the vault folder, or add the vault to the sandbox's writable paths. |
| The undo journal, `~/.local/state/obs-mcp/journal` | undo | Nothing to do. When it can't be written, undo history goes to the system temp folder and a warning says so. That history lasts until the temp folder is cleared. |

- **Reading never needs the journal**, so reads, search and link queries work in any sandbox that can read the vault.
- **To keep undo history somewhere else**, set `OBS_MCP_JOURNAL` to a folder the sandbox allows. A folder you name is never swapped for the temp folder: if it can't be written, changes are refused.
- **`OBS_MCP_JOURNAL=off`** makes changes with no undo history. Etag checks and the trash still apply.

## Configuration

Flags win over environment variables.

| Flag | Environment | Meaning |
|---|---|---|
| `VAULT...` | | for `serve`: vault folders, or `NAME=FOLDER`; the first is the default |
| `-vault-dir VAULT` | `OBS_MCP_VAULTS` (commands only) | a vault for a command or the server; repeat the flag for more |
| `-read-only` | `OBS_MCP_READ_ONLY=true` | register no write tools |
| `-deny GLOBS` | `OBS_MCP_DENY` | comma-separated globs hidden from every tool |
| `-journal on\|off\|DIR` | `OBS_MCP_JOURNAL` | undo history (default on, 500 MB cap, in `~/.local/state/obs-mcp/journal`; see [Running in a sandbox](#running-in-a-sandbox)) |
| `-log-level LEVEL` | `OBS_MCP_LOG_LEVEL` | `debug`, `info`, `warn` or `error`; logs go to stderr, one line per tool call (default `info` for the server, `warn` for commands) |

## Tools

| Group | Tools |
|---|---|
| Discover | `list_vaults`, `list_notes`, `get_note_info` |
| Read | `read_note` (whole, by heading, by block ID or by lines), `read_notes` |
| Search | `search` (BM25 with tag, property, path and date filters), `list_tags`, `find_by_property` |
| Links | `backlinks`, `outgoing_links`, `unresolved_links`, `orphans`, `resolve_link` |
| Write | `create_note`, `edit_note`, `replace_note`, `set_properties`, `remove_properties` |
| Trash | `delete_note`, `restore_from_trash`, `list_trash` |
| Organise | `move_note`, `rename_note`, `move_folder`, `create_folder`, `rename_heading`, `rename_block`, `rename_tag`, `rename_property` |
| Daily notes and templates | `open_daily_note`, `append_to_daily_note`, `list_templates`, `create_from_template` |
| Attachments | `attach_file`, `replace_attachment` |
| Canvas | `read_canvas`, `edit_canvas`, `create_canvas` |
| Bases | `read_base`, `create_base`, `edit_base` |
| Undo | `undo_last_write` |

## Limits

- **Bases** are read, checked and edited, but their queries are never run; only Obsidian can evaluate them.
- **Templates** fill in only `{{title}}`, `{{date}}` and `{{time}}`, with optional Moment.js formats. Templater code is copied as text.
- **Platforms:** no Windows or Intel Mac builds.
- **Sync:** vaults are treated as plain folders. Edits that a sync service makes are caught by the etag checks like any other outside edit.

## Building

You need Go (see `go.mod`). Building the Desktop extension also needs `npx`.

| Command | Does |
|---|---|
| `make lint` | gofmt, vet, staticcheck, golangci-lint and govulncheck |
| `make test` / `make test-race` | unit tests; the second with the race detector |
| `make build` | static, CGO-free binaries in `dist/` |
| `make mcpb` | packs `dist/obs-mcp-darwin-arm64.mcpb` with the pinned `@anthropic-ai/mcpb` CLI |
| `make plugin` | zips the skills plugin to `dist/obsidian-vaults-plugin.zip` |
| `make verify-static` | checks every binary, including the one inside the `.mcpb` |
| `make release-dist` | lints, tests, then builds the release assets and `SHA256SUMS` in `dist/release/` |
| `make release` | publishes them as the GitHub release for the manifest's version (needs `gh`, and a clean, pushed `main`) |

The design notes are in `docs/`:
- `SPEC_CONTRACT.md`: the numbered requirements, each named by a test
- `DECISIONS.md`: why things are the way they are
- `obsidian/` and `jsoncanvas/`: the source documentation everything is built against

## Licence

MIT; see [LICENSE](LICENSE). The pages under `docs/obsidian/` and `docs/jsoncanvas/` are copies of the Obsidian Help and JSON Canvas documentation, kept for reference, and remain under their owners' terms.
