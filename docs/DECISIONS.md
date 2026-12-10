# Decisions

Non-obvious choices and probe results, newest last. Each entry gives the date and the reason.

## D-001 Owner decisions (Phase 0, 2026-10-25)

| Topic | Decision |
|---|---|
| Repo and module | Repo `obsidian-mcp`, module `github.com/swiftj/obsidian-mcp`. The binary stays `obs-mcp`. |
| Vault location | Plain local folders. There is no sync layer, so sync-conflict handling is low priority: it is documented, but not built beyond etag checks. |
| Journal | On by default, at `~/.local/state/obs-mcp/journal`, capped at 500 MB. The oldest entries are pruned first. |
| Privacy | `OBS_MCP_DENY` ships empty by default. The feature itself is still built. |
| Phase 6 | No Obsidian CLI backend and no `query_base`. Bases are parsed, validated and edited only. `internal/obscli/` is not created. |
| Probes | Manual. The CLI is not enabled on the owner's machine. Claude builds scratch vaults and a checklist, the owner acts in Obsidian, and Claude diffs what Obsidian wrote. |

## D-002 Obsidian version under test (2026-10-25)

The installed app is **1.14.4**: the asar is `obsidian-1.14.4.asar`, and the installer is 1.6.7. The latest release is 1.15.0 (2026-10-22). Probe results are recorded against 1.14.4. Before relying on a probe for behaviour the 1.15 changelog mentions, re-check it on 1.15.

## D-003 Tooling (2026-10-25)

- Go 1.27.3. There are no dependencies yet.
- The Makefile sets a private `GOCACHE` (`.gocache/`, which is gitignored).
- golangci-lint 2.15 with a small linter set (`.golangci.yml`). misspell uses its default locale, because spec field names such as JSON Canvas `color` are US spellings.

## D-004 Source pinning and release status (2026-10-25)

- **Help pages:** pinned to `obsidianmd/obsidian-help@f333c95` and the JSON Canvas spec to `obsidianmd/jsoncanvas@456f843` (see `docs/obsidian/FETCHED.md`). The help pages are byte-identical to what obsidian.md/help serves today.
- **Correction to CLAUDE.md:** 1.15.0 (2026-10-22) is an **Early access** release. The latest **public** release is **1.14.5**, published the same day. Its notes list no changes in our areas. Requirements are written against public behaviour. Anything that exists only in 1.15 EA is tagged as such in the spec.

## D-005 Spec contract conventions (2026-10-25)

- **IDs and phases:** IDs are `<GROUP>-<AREA>-<NN>`, and each carries a phase tag `pN`. `internal/speccov` enforces coverage for every ID with phase ≤ `docs/PHASE`. A test "names" an ID by containing it anywhere in a `_test.go` file. `testdata/` is excluded from that scan.
- **New groups:** `M-*` (meta: spec integrity and source checksums) was added beyond the groups in CLAUDE.md. Search, daily notes, templates and attachments sit under `V-*`, because they live in `vault/` subpackages.
- **Policy items:** `[policy]` marks our own choices where Obsidian defines nothing. These need owner review:
  - V-WRITE-08: refuse new names with link-breaking characters
  - V-SRCH-05: tag display casing
  - O-MATH-01: math spans are opaque
  - P-JSON-01: JSON frontmatter is read-only
  - C-NODE-02: generated IDs are unique across nodes and edges

## D-006 Probe results, Obsidian 1.14.4 (2026-10-25)

Method: a made-up scratch vault (`testdata/probes/vault/`) opened in Obsidian 1.14.4 on macOS. The evidence is what Obsidian wrote to disk, plus a dump of its own metadata cache, resolver and link generator (`scripts/probe-dump.js`). The owner stopped the manual probing after the settings step. Items that weren't probed are marked **assumed**: they follow the docs and existing servers, and use the conservative choice.

**Vault files (probed)**
- Opening a vault creates `.obsidian/` with `app.json` `{}`, `appearance.json` `{}`, `core-plugins.json` and `workspace.json`. JSON is 2-space indented, with no trailing newline.
- `core-plugins.json` is an object mapping plugin id to bool. Daily notes, Templates, Bases, Canvas and Properties are on by default.
- No lock file exists while the vault is open (V-LOCK-01).
- `app.json` holds only keys changed from the default. The defaults are `newLinkFormat` `shortest`, `useMarkdownLinks` false, `alwaysUpdateLinks` false, `newFileLocation` `root`, `newFileFolderPath` `/`, `attachmentFolderPath` `/`, and no `userIgnoreFilters`.
- Observed values: `"newFileLocation": "folder"` with `"newFileFolderPath": "pr06/excluded"`, and `"userIgnoreFilters": ["pr06/excluded/"]`. A folder picked in Manage is stored with a trailing `/`.
- Excluded files are hidden from views, but their links stay in the link index.
- `types.json` is `{"types": {name: type}}`, written the first time a type changes, and it also records `aliases`, `cssclasses` and `tags`. Types seen: `text`, `multitext`, `number`, `checkbox`, `date`, `datetime`. Changing a type rewrote no note.
- The date-time picker wrote `p_picked: 1972-05-13T00:00:00`: unquoted, with seconds, and appended as the last key. All other bytes were unchanged.

**Link resolution (probed)** (L-RES-01..05)
- Case-insensitive.
- `.md` is optional.
- A path-bearing target matches by path suffix (`a/Tie` finds `pr01/a/Tie.md`).
- Aliases do **not** resolve.
- Same-named files resolve as follows:
  - the file in the source's folder wins
  - otherwise the shortest path wins
  - between equal-length paths (`pr01/a/Tie`, `pr01/b/Tie`) Obsidian chose `b`, which is not alphabetical, so we report these as ambiguous
- Markdown destinations are percent-decoded, and `./`, `../` and a leading `/` work. A destination with an unencoded space and no `<…>` is not a link.

**Link generation (probed)** (L-REN-02)

| Format | Link written |
|---|---|
| shortest | the bare name if it is unique in the vault, otherwise the full path |
| relative | the path from the note's folder (`../a/Tie`) |
| absolute | the full vault path |

- `.md` is dropped, and other extensions are kept.
- Markdown style is `[Name](dest.md#sub)` with only spaces encoded as `%20`.

**Where links count (probed)** (O-CMT-01, O-HTML-01)
- **Indexed:** normal text, `%%inline%%` and `%%` block comments, inline HTML, callouts, tables (`\|` alias), embeds, Markdown links, and quoted frontmatter values (including list items).
- **Not indexed:** fenced, inline and indented code; math; HTML blocks; escaped `\[[`; unquoted `[[x]]` in frontmatter.
- **Deviation from CLAUDE.md §3:** CLAUDE.md said to skip links in comments when renaming. Because Obsidian counts them as links, we index and rewrite them, so a rename never leaves a stale backlink.

**Markdown structure (probed)** (O-FM-01, O-HEAD-01, O-TAG-*)

*Frontmatter*
- **Recognised:** an exact `---` opening and closing line, with LF or CRLF, a BOM (offsets exclude it), or a JSON body.
- **Not recognised:** `--- `, a leading blank line, `----`, indented fences, a `...` close, or no close.
- **Empty or invalid YAML:** the block is still frontmatter, with no properties.

*Headings*
- ATX headings with at most 3 spaces of indent, plus setext headings.
- Closing `#`s are dropped.
- `#NoSpace` is a tag, not a heading.
- Heading text keeps `[[..|..]]`, `**`, `%%`, `#`, `|` and `^` as written.

*Block IDs*
- Recognised: ` ^id` at the end of a paragraph or list item, or alone on the line after a quote or table.
- Not recognised: `^under_score`, `x^id` with no space, and IDs inside code.

*Tags*
- **Tags:** `#y1984`, `#émoji🙂`, `#日本語`, `#-lead`, `#_lead`, `#/slash` and `**#bold**`.
- **Split or trimmed:** `#a#b` gives two tags, `#trail.` gives `trail`, and `#tag,comma` gives `tag`.
- **Not tags:** `#123`, `word#x`, `(#paren)`, URL fragments, and code.
- **Case and nesting:** case is merged, and parent tags are listed.
- **Frontmatter `tags`:**
  - a list (block or flow) gives one tag per item, with `#` stripped
  - a one-word scalar gives one tag
  - `one, two` and `two words` give none
  - singular `tag:` gives none

**Type inference with no `types.json` entry (probed)** (P-TYPE-06)

| Value | Inferred |
|---|---|
| `7`, `3.14` | number |
| `false` | checkbox |
| `2024-02-29`, `"2024-01-15"` | date |
| `2024-02-29T08:15` | datetime |
| `2024-02-29T08:15:00` | **text** |
| `"42"`, `"[[README]]"`, empty, `null` | text |
| block or flow list | multitext |
| nested map, unquoted `[[x]]` | unknown |

**Assumed, not probed**
- **Watcher (PR-08):** we write atomically (temp file and rename). Lost updates are prevented by etags, not by Obsidian's watcher.
- **Daily notes and templates (PR-11):** both option files were `{}` at their defaults. We read the documented keys (`folder`, `format`, `template`; `folder`, `dateFormat`, `timeFormat`), ignore unknown keys, and use the documented defaults.
- **Attachment location (PR-06):**
  - `/` = vault root, `./` = same folder, `./<name>` = subfolder, anything else = that folder
  - this is the encoding existing Obsidian tools use; only the default `/` was observed
- **Renames (PR-01/04/13/14 rewrite side):** we rewrite every link the index resolves to the old path, in the configured format.
- **Alias click (PR-03):** irrelevant, because aliases don't resolve.
- **Canvas formatting (PR-16):** [policy] keep the file's existing indentation; new files use tabs.

## D-007 YAML library: `go.yaml.in/yaml/v3` (2026-10-25)

Spiked in a scratch module against `go.yaml.in/yaml/v3` v3.0.5 and `github.com/goccy/go-yaml` v1.19.2. Both build with `CGO_ENABLED=0`.

| Check | yaml/v3 | goccy |
|---|---|---|
| Position per key and value | line and column (columns count runes) | byte offset, line and column (byte offsets correct with UTF-8 and CRLF) |
| End position of a value | no | no |
| Comments | head and line comments on nodes | attached to nodes with `ParseComments` |
| `yes` | string (YAML 1.2) | string |
| `1e3` | float (YAML 1.2 core, as JS parsers read it) | **string** |
| `2024-01-15` | `!!timestamp` tag, raw text kept | string |

**Choice: `go.yaml.in/yaml/v3`.**
- **Edits don't need parser byte offsets.** Edits are line-span patches: a key's span runs from its line to the line before the next sibling key. Neither library gives end positions, so we compute spans from our own line table. Line and column are enough for that.
- **Scalar typing matches YAML 1.2 core.** That is what Obsidian's JavaScript parser uses, and it matters for type inference and validation.
- **It is the maintained continuation of `gopkg.in/yaml.v3`,** under the YAML organisation.

The dependency is added in Phase 2, not before.

## D-008 Vault core choices (Phase 1, 2026-10-25)

- **Trash naming [policy]:**
  - Deleted files go to `.trash/<same path>`.
  - On a collision the name becomes `<stem>~N<ext>`, with the lowest free N. `ListTrash` strips a trailing `~N` to recover the original path.
  - A file whose real name ends in `~N` therefore restores to the stripped name by default. `Restore` takes an explicit destination for that case.
  - Moves into and out of `.trash` link and then unlink, so they never overwrite an existing file.
- **Creates never overwrite:** the content is written to a temp file and hard-linked into place. If the filesystem has no hard links, an exclusive create is used instead.
- **Replace checks the etag twice:** once before writing, and again just before the rename. That narrows the window for an Obsidian save landing in between.
- **Journal layout:**
  - Entries live in `<journal>/<vault name>-<hash of the vault path>/<time>-<seq>/`, holding `meta.json` plus `data` (the previous bytes). Files are `0600`.
  - Create and restore entries keep no data.
  - Pruning removes the oldest entries across all vaults until the total is within the cap, always keeping the newest.
  - If the journal is on and recording fails, the write is refused.
- **Listing:**
  - Names starting with `.`, symlinks, and hidden or denied paths are skipped without descending into them.
  - Each folder's entries are sorted by name.
  - `webm` is classified as video; file-formats.md lists it under both audio and video.
- **Hardening beyond the spec:** paths with control characters or invalid UTF-8 are refused, as are `.md` writes with invalid UTF-8.
- **Plan deviation:** steps 2–4 of the Phase 1 plan were committed together, because their tests share fixtures and call across trash, write and journal.

## D-009 Scanner, properties and edit choices (Phase 2, 2026-10-25)

**Dependency:** `go.yaml.in/yaml/v3` v3.0.5, added for frontmatter (D-007). The binaries stay CGO-free, which `make verify-static` checks.

**Scanner (`vault/ofm`)**
- **Inline scanning is per line.** Inline code, math and Markdown links don't span lines. Wikilinks and inline `%%` comments can't in Obsidian either.
- **Comments:** links inside `%%` comments are reported, with `InComment` (D-006). Tags in comments are **not** reported (assumed, not probed).
- **Headings in quotes or lists** are blocks, but they aren't in `Doc.Headings` and don't start sections.
- **Tag characters** follow the probe results:
  - A tag ends at whitespace, at ASCII punctuation other than `-` `_` `/`, or at U+2000–206F and U+2E00–2E7F.
  - A `#` right after a letter, a digit or `(` doesn't start a tag, unless it directly follows another tag (`#a#b`).
- **Task items:** a task item's text is scanned after its checkbox, so `[` in `[[] …` is the box, not a link. The fuzzer found this case.
- **Block IDs:** a lone `^id` line after a paragraph labels nothing. Obsidian's behaviour there wasn't probed. After a list, quote, callout or table, it labels that block (D-006).
- **Other choices:** `webm` embeds and the size `|W` apply only to image extensions. Markdown destinations are percent-decoded, and invalid escapes are kept as written.

**Properties (`vault/props`)**
- **Patch range:** a key's lines run from its line to the next key's line, minus trailing blank lines and column-0 comments, which belong to the next key.
- **Self-check:** every patch is re-read before it is returned. It is refused unless every other property keeps its exact bytes and value, and the target appears once. The fuzzer drove this design: it found bare CRs, `---` document markers inside frontmatter, indented root mappings and explicit `?` keys.
- **Refused as unpatchable:** frontmatter with bare CRs, document markers, indented or flow-style root mappings, invalid YAML, and JSON (P-JSON-01).
- **Property names:** at most 256 bytes of valid UTF-8, with no control characters, and not starting with `#`. Values must be valid UTF-8.
- **Writing values:**
  - Strings are plain when that reads back unchanged; otherwise yaml/v3 quotes them. Values containing `[[` or line breaks are always double-quoted.
  - Lists keep an existing list's style (its block item prefix, or flow), and new lists use `  - `.
  - A `Datetime` value without seconds gets `:00`.
  - Overwriting a nested (map) value is refused. Other keys around it are fine.
- **Tags:** frontmatter tags come only from the exact key `tags`, matching D-006, where the singular `tag` gave none. Property reads still treat `tag` as `tags` (P-KEY-02).

**Edits (`Vault.Edit`)**
- **Heading paths:** `A#B` means a heading `B` with `A` among its enclosing headings, in order. An exact match is tried first, then a unique case-insensitive one. Ambiguity is refused with the candidates and their lines.
- **`replace_section`** replaces the whole section body, subsections included, and keeps the blank lines around it.
- **`insert_after_heading`** inserts after the heading's leading blank lines.
- **`replace_text`** matches only in the body, never the frontmatter. It needs at least one match, and the count must equal the expected count.
- **`replace_block`** keeps the ` ^id` marker. Block IDs are compared case-insensitively.
- **No line-ending normalisation:** edits and property writes don't normalise line endings, so mixed-ending files keep every byte outside the edit. `Replace`, which rewrites the whole file, still converts to the file's style (V-WRITE-05).
- **Spec additions:** V-EDIT-01..03 were added for the library edit ops, which CLAUDE.md puts in Phase 2. The owner approved this with the Phase 2 plan.

## D-010 Phase 3 choices: links and search (2026-10-25)

**Excluded files (assumed)** (V-SRCH-03)
- A `userIgnoreFilters` entry wrapped in slashes (`/re/`) is a regular expression, matched anywhere in the path with Go's `regexp`. An entry that doesn't compile is ignored.
- Any other entry is a case-sensitive path prefix, which covers the observed folder form `pr06/excluded/`.
- Only the folder form was probed. The rest follows existing Obsidian tools.

**Resolver** (L-RES-01..05)
- **Order:**
  1. An empty target is the note itself.
  2. A target starting with `./`, `../` or `/` is a path relative to the note's folder or to the vault root. Nothing else is tried, and a path that climbs out of the vault is unresolved.
  3. Otherwise, an exact vault path wins, then a path relative to the note's folder.
  4. Otherwise, every file whose path ends with the target at a folder boundary is a candidate. The one in the note's folder wins, then the shortest path, and a tie is ambiguous (D-006).
- **Matching:** it ignores case, and `.md` is optional. `X.md` is preferred over a file named exactly `X`.
- **Candidates:** any visible file, attachments included. Hidden and denied files are never candidates, but excluded files are.
- **Canvas file nodes** resolve the same way. Their `file` is normally a full vault path.

**Index**
- **Lazy, incremental:** both indexes are built on first use. Each query re-lists the vault and re-reads only files whose modification time or size changed. If a file is added or removed, every link is re-resolved, which is cheap: it's map lookups.
- **10k notes:** first build plus query takes about 3 s for links (400k links) and about 1 s for search; warm queries take 40–60 ms (Apple silicon).
- **Canvas:** decoded minimally (`file` nodes only) until Phase 6 adds validation. An invalid canvas gives no links.
- **Backlinks and orphans [policy]:** a note's links to itself don't count as backlinks or stop it being an orphan. Orphans are files of any kind with no incoming link from another file.
- **Unresolved:** ambiguous links aren't counted as unresolved. They carry their candidates instead.
- **Frontmatter links:** these carry the line of their value. Their spans are offsets into the value, so a Phase 5 rewrite patches the property, not the note bytes.

**Search [policy]** (V-SRCH-01..05)
- **Tokens:** runs of letters, marks and digits, lower-cased, without stemming. Han, Hiragana and Katakana are one token per character.
- **What's indexed:** the whole file, including frontmatter, plus the note's name, which counts twice.
- **Queries:**
  - every word must match, and a `"quoted phrase"` must appear verbatim, ignoring case
  - ranking is BM25 (k1 = 1.2, b = 0.75), then path
  - a query with no text lists matches by path
- **Snippets:** up to 3 matching lines per result, each about 160 bytes with `…` where it's cut.
- **Pages:** default 20 results, maximum 100. The cursor is an offset into the result list.
- **Tag filter:** matches inline and frontmatter tags. A tag filter also matches nested tags.
- **Property filter:** matches a scalar or any list item, ignoring case; deprecated keys are read as plural. An empty value only needs the property.
- **Tag listing:** counts notes. A parent's count includes notes that have only a nested tag.

## D-011 Phase 4 choices: MCP server v1 (2026-10-26)

**Dependencies**
- **`github.com/modelcontextprotocol/go-sdk` v1.8.0** is the official SDK (CLAUDE.md), and the latest release (2026-09-04). It is pure Go and its transitive modules are pure Go; `make verify-static` passes.
- **`golang.org/x/sys` was raised to v0.44.0.** The SDK pulls in v0.41.0, and govulncheck flagged a Windows-only advisory (GO-2026-5024) in that version. We never build for Windows, but the bump keeps the scan clean.

**Config** (X-SRV-02)
- **Vaults** are positional args. `NAME=FOLDER` names a vault, when NAME contains no slash; otherwise the folder name is used. Duplicate names, compared ignoring case, are an error.
- **The first vault is the default** when a tool omits `vault`, and an unknown name is an error.
- **Flags win over env.** Flags must come before the vault args (Go `flag` rules).
- **Journal:** `OBS_MCP_JOURNAL` takes `on` (`~/.local/state/obs-mcp/journal`), `off`, or an absolute folder. The 500 MB cap is fixed. Read-only mode opens no journal.

**Output** (X-SRV-06, X-SRV-07) [policy]
- **Untrusted text:** each result is a short line of server text, then the vault-derived text in one or more blocks:
  - the block starts `<<<NOTE-CONTENT nonce=N label>>>` and ends `<<<END NOTE-CONTENT nonce=N>>>`
  - N is 16 random hex digits, new for each call, so a note can't end the block early
  - paths, link text, snippets, property values and diffs all count as vault text
- **Structured content** carries paths, etags, counts, cursors, properties and outline. Note bodies, snippets and diffs appear only in the text.
- **Page sizes:**
  - listings default to 50 items, with a maximum of 200, and each page's text is capped at 64 KB
  - search keeps the library's page size of 20, with a maximum of 100
  - a cursor is an offset into the result list
- **Read caps:** `read_note` returns at most 256 KB, cut on a line boundary, with a hint to continue with `start_line`. `read_notes` takes at most 20 paths and 512 KB in all.
- **Section and block reads:** `read_note` by heading includes the heading line and the section's trailing blank lines. By block, it returns the block's text and, for a standalone ID line, that line too.

**Tools** [policy]
- **`.md` only:** `create_note`, `edit_note` and `replace_note` write notes only. Canvas and Bases get validated tools in Phase 6.
- **`list_trash`** is registered in read-only mode too: it only reads.
- **Annotations:**
  - read tools: `readOnlyHint` true, not destructive, idempotent
  - `create_note` and `restore_from_trash`: not destructive
  - every other write tool: destructive
  - no write tool is idempotent
  - every tool: `openWorldHint` false
- **`delete_note`** returns the path inside `.trash`, which is what `restore_from_trash` and `list_trash` use.
- **`orphans`** has a `notes_only` filter. By default it lists files of any kind (D-010).

**Errors** (X-SRV-10)
- Typed errors become tool errors whose text ends with `Hint: …`:

  | Error | Hint |
  |---|---|
  | conflict | call `read_note` again and retry with the new etag |
  | file already exists | read it, then edit or replace it with its etag, or pick another path |
  | missing etag | read the note first |
  | not found | check the path with `list_notes` or `search` |
  | path refused | the path rules |
  | ambiguous link | the candidates |
  | edit target | the candidates, or the tool that lists headings and block IDs |
  | property type | the type hint from `props` |

**Logging** (X-SRV-01)
- One INFO line per tool call: tool, vault, path, duration and ok/error.
- The arguments, which can hold note text, are logged only at DEBUG.

**Commits:** the read and write tools landed in one commit (`feat(mcpserver): …`), not two. They share the server core, and splitting them wouldn't leave a commit that builds.

## D-012 Phase 5 choices: organise (2026-10-26)

**Spec changes** (owner-approved with the Phase 5 plan)
- **L-REN-03** now says only code and math are never rewritten. Links in comments are rewritten, as D-006 already decided, because Obsidian indexes them.
- **L-REN-09** is now tested through a new `rename_block` tool, which was added to X-TOOL-08. No listed tool moves blocks between notes.

**Change sets (`Vault.Apply`)**
- **What a set holds:** writes, creates, and moves (optionally with new bytes). A path may appear in only one change.
- **Checks before writing:** under the write lock, every etag and destination is checked before the first write. A conflict refuses the whole set.
- **All-or-nothing:** the steps then run with the atomic primitives. On a failure, the finished steps are reversed newest first. If that reversal fails too, the error is a `*RollbackError` that keeps both errors.
- **Moving:** moves may carry any visible file kind, attachments included. Rewritten bytes are allowed only for `.md`, `.canvas` and `.base`, and a move can't change the extension.
- **Empty folders:** after a set succeeds, the source folders its moves emptied are removed, as Obsidian does when moving a folder. Folders that still hold anything, hidden files included, stay.
- **Journal:** every step is journaled under one batch ID with its size and `etag_after`.

**Undo**
- **What it undoes:** the newest single write or whole batch. It refuses when a file no longer has its `etag_after`, or when the journal has pruned part of the batch.
- **Reversal:**

  | Original change | Undo |
  |---|---|
  | create | moves the file to `.trash`, which is safer than deleting it |
  | replace | writes the previous bytes back |
  | trash, restore, move | moves the file back, restoring its old bytes if the move rewrote them |

- **No undo stack:** undo isn't journaled; its entries are removed, so the next undo goes one step further back.
- **Not journaled:** `create_folder` is not journaled, so undo skips it.

**Link rewriting [policy]** (L-REN-01..10)
- **Which links change:** every link that resolved before a move is resolved again, as written, from its source's new path against the file set after the move. It is rewritten only if it would no longer reach the moved target. This also fixes:
  - relative links inside moved notes
  - links elsewhere that would quietly re-resolve, or become ambiguous, because a same-named file arrived
- **How they're written:** each rewrite keeps the link's own style (a wikilink stays a wikilink, Markdown stays Markdown) and uses `newLinkFormat`.
  - Candidates are tried in order: the vault's format, then the full path, then a `./` relative path.
  - The first one that resolves back to the target is used. If none does, the link is reported and left alone (L-REN-04).
- **Where the bytes change:**
  - **Body links:** only the target and subpath spans change.
  - **Frontmatter links:** patched where their text appears as written. One written with YAML escapes, or one whose new text would need escaping, is reported and left alone.
  - **Canvas file nodes:** the node's `"file"` and `"subpath"` JSON string tokens are patched in place; JSON is written without HTML escaping.
- **Re-check:** every patched file is parsed again. If any link reads back differently from the plan, that file is left alone and reported.
- **Round trips:** A → B → A is byte-exact when the links were already written in the vault's format, which is what L-REN-07 tests. A link written in another form, such as a full path in a shortest-format vault, comes back in the vault's format.
- **Heading and block renames:**
  - `rename_heading` matches subpath chains like a heading path: exact text first, then ignoring case. With several equal headings, the first in the note is the one meant [assumed: Obsidian opens the first].
  - A Markdown link's subpath is written with spaces as `%20`.
  - The note's text is patched only in the heading's text, so `#` markers and closing `#`s stay. New heading text can't contain `#`, `|`, `[[`, `]]` or a line break, or start with `^`.
  - `rename_block` takes letters, digits and `-` only, and refuses an ID the note already has.

**Tag and property renames [policy]** (P-TAGREN-01, P-REN-01)
- **Inline tags:** renamed in place when the folded name equals the old tag or starts with `old/`. The nested suffix keeps its casing.
- **Frontmatter `tags`:** rewritten with `props.Set`, so only that key's lines change. A one-word scalar becomes a one-item list, the form Obsidian writes.
- **Property renames:** a note that already has the new name is skipped and listed. A note whose frontmatter can't be parsed is listed too, because it might hold the property.

**Etags for organise tools [policy]**
- Moves and renames of files don't take an etag: they don't change the moved file's content.
- `rename_heading` and `rename_block` change the named note, so they take its etag.
- Every file a plan touches is etag-checked by `Apply`, so an edit between planning and applying refuses the whole set.

**Daily notes and templates [assumed]** (V-DAILY-01/02, V-TPL-01/02)
- **Moment.js tokens supported** (English names):
  - year: `YYYY YY`
  - quarter: `Q`
  - month: `M MM MMM MMMM`
  - day: `D DD Do`
  - day of year: `DDD DDDD`
  - weekday: `d dd ddd dddd E`
  - ISO week: `W WW GG GGGG`
  - hour: `H HH h hh`
  - minute and second: `m mm s ss`
  - AM/PM: `A a`
  - literals: `[text]` and `\x`
- **Refused:** any other run of a Moment.js token letter (`X x k S Z z w g e N L l y Y`, and runs such as `HHH` or `Mo`), with the token named. Letters that aren't Moment.js tokens are copied as written.
- **Template variables:**
  - matched as `{{ name }}` or `{{ name:FORMAT }}`, with names ignoring case
  - `{{title:…}}` is left as written
  - other `{{…}}` text and all `<% %>` text are copied verbatim
- **Daily notes:**
  - `{{date}}` is the note's date in the daily-note format; `{{time}}` is the current time in `templates.json`'s time format (default `HH:mm`)
  - a template setting without an extension gets `.md`
  - a missing template is an error
  - `append_to_daily_note` creates the note first if needed
- **Templates:**
  - `create_from_template` takes a vault path, or a name in the template folder
  - `{{date}}` and `{{time}}` are now, in `templates.json`'s formats
  - `list_templates` needs the template folder to be set
  - `list_templates` is read-only, so it is registered in read-only mode too

**Attachments [policy]** (V-ATT-01)
- **Where the file goes** (`attachmentFolderPath`):
  - `/` or empty: the vault root
  - `./`: the note's folder
  - `./x`: subfolder `x` of the note's folder
  - anything else: that vault folder
- **Name clashes:** ` 1`, ` 2`, … are added before the extension [assumed].
- **The source file** must be an absolute path to a regular file:
  - no symlink, and no segment starting with `.` (such as `~/.ssh`)
  - image, audio, video or PDF only
  - at most 100 MB
- **Writing:** `Vault.CreateAttachment` is the only way to write these kinds.
- **The returned embed:** `![[target]]`, or `![](target)` with `useMarkdownLinks`, in `newLinkFormat`.
- **Undo:** an attachment is journaled as a create, so undo moves it to `.trash`.

## D-013 Phase 6 choices: Canvas and Bases (2026-10-26)

**Spec change** (owner-approved with the Phase 6 plan)
- **X-TOOL-11** gains `create_canvas`, matching `create_base`. `create_note` writes only `.md`, so without it there was no way to make a new canvas.

**Canvas edits [policy]** (C-NODE-02, C-COL-01, C-PRES-01, C-EDIT-01)
- **Colours:** a preset `"1"` to `"6"`, or `#RRGGBB`. The spec shows only a six-digit hex example, so `#RGB` and names are refused.
- **Integers:** `x`, `y`, `width` and `height` must be integer literals; `1.0` is a problem.
- **Generated IDs:** 16 random lowercase hex digits, unique across nodes and edges.
- **Bytes:** a JSON span parser keeps each node's and edge's byte range.
  - Untouched elements keep their bytes. An updated element has only its changed values patched; new keys go at its end, and removed keys take one separator with them.
  - New elements are appended (z-order, C-ORD-01). They copy the layout of the array's last element, or the other array's, or are written on one line.
  - New keys follow the spec's field order. A new canvas is tab-indented, with one node or edge per line, and has no final newline.
- **Strings:** written without HTML escaping. Text that isn't valid UTF-8 is refused.
- **File nodes:** `file` and `background` paths must pass the vault path checks.
- **Problems already in a file** don't block an edit; only problems an edit introduces do. The rest are reported, so a canvas with plugin extras can still be edited.
- **Link index:** the link rewriter and the scanner now use the same canvas parser.

**Bases [policy]** (B-SCH-01..B-VIEW-01, B-EDIT-01, B-EMB-01)
- **Expressions:** filter statements and formulas are never parsed or evaluated (B-NOQ-01); only their YAML shape is checked.
- **Unknown keys** are allowed at every level: views and plugins may add them.
- **Warnings don't block.** A `formula.x` property ID naming no formula is a warning: the docs don't say such a base is invalid, and an edit may add the formula later.
- **View summaries** must name a default summary from the docs table or a top-level `summaries` entry.
- **View names** must be unique, so a name can address a view in an edit path.
- **Code blocks:** a ```` ```base ```` block is validated like a file. Blocks inside quotes or lists are skipped.

**YAML edits (`internal/yamledit`) [policy]**
- **Unit of change:** one entry, a key with its value or a list item. Its range runs from the start of its line to the next line at its indentation or less; trailing blank and comment lines stay outside.
- **Fallbacks:** when the entry isn't alone at the start of its line (the first key after a list dash), or its parent is in flow style (`[a, b]`), the nearest entry above that is rewritten instead. With none, the whole document is rewritten.
- **Writing:** entries are written in block style at their column, with the file's indent unit and line endings. Flow style inside a rewritten entry is kept. Comments inside a rewritten entry are lost; every other byte stays.
- **New keys:** values arrive as JSON objects, whose key order is lost in transit. New mappings use the docs' key order (`type`, `name`, `limit`, `groupBy`, …), then the rest sorted.
- **Self-check:** every result is parsed again and must equal the edited tree exactly, or nothing is written.
- **The `props` package is unchanged.**

## D-014 Phase 7 choices: packaging (2026-10-31)

**Desktop extension** (X-PLUG-01..04, X-PLUG-09)
- **Manifest:** `plugin/mcpb/manifest.json` passed `mcpb validate` (CLI 2.1.2) unchanged, so the validator forced no field changes.
- **Command line:** `args` are `["--", "${user_config.vaults}"]`. The vaults are args so the array expands; `--` ends flag parsing, so a vault folder whose name starts with `-` isn't read as a flag.
- **Settings:** the three settings go through the server's env variables. `journal` is a boolean, and the server already reads `true` and `false` as on and off.
- **`tools`:** the manifest lists every tool with a one-line description; a test keeps it equal to the server's list.
- **No icon** and no signing: `mcpb info` reports "Not signed".
- **Version:** the manifest's `version` is the one version. The Makefile reads it for the binary's `-X main.version`, and a test checks that the plugin's version equals it.

**Plugin** (X-PLUG-05..08)
- **Layout:** the Cowork / Claude Code plugin lives in `plugin/cowork/` (`.claude-plugin/plugin.json` and `skills/`), so the plugin zip never includes the Desktop manifest. There is no `bin/` and no `.mcp.json`; the server comes from the Desktop extension.
- **Skills:** written from scratch from `docs/obsidian/*`, `docs/jsoncanvas/spec-1.0.md` and the tools' behaviour. No text from kepano/obsidian-skills or any other source is used, so no third-party licence applies.
- **Drift test:** every snake_case word that a skill writes as inline code, outside code blocks, must appear somewhere in the server's tool list JSON: a tool name, an argument or output field, or a value a description names, such as an edit op. A renamed or removed tool therefore fails the build.
- **View types:** the Bases skill names only the view types in the fetched docs (`table`, `kanban`).

**Cowork check by the owner (2026-10-31)**
- **Answer:** Cowork tasks do get tools from enabled Desktop extensions. The open question from CLAUDE.md §Packaging is answered, and the plugin needs no `.mcp.json`.
- **Gotcha found on the way:** the first test failed because Desktop installed the extension disabled. Its log said "has missing required configuration, not enabling automatically": the vault folders were chosen after the install, and the extension stayed off until it was switched on in Settings › Extensions. The README's install steps now say so.

## D-015 Replacing attachments, and trash for every file kind (2026-10-31)

**Bug fixed (V-TRASH-04)**
- **What was wrong:** `Trash` and `Restore` checked paths as content writes, which allow only `.md`, `.canvas` and `.base`. `delete_note` and `restore_from_trash` therefore refused images, audio, video and PDFs, contrary to `delete_note`'s description.
- **Fix:** they now use a new access level, `accessFile`. It applies the hidden-folder, config-folder and deny checks but no extension check, the same rule moves already follow (D-012).
- **Undo:** undoing the trash of an attachment needed the next change too.

**`replace_attachment` (V-ATT-02) [policy]**
- **What it does:** replaces an existing attachment's bytes in place. The etag comes from `get_note_info`, which returns one for any file.
- **Same type only:** the new local file must have the same extension (ignoring case). A new format means a new file name, so that case is `attach_file` plus editing the embeds.
- **Local file rules:** the same as `attach_file`: an absolute path, no hidden folders, an attachment kind, not a symlink, ≤100 MB.
- **Write path:** shared with `replace` (`replaceResolved`): etag check under the write lock, a journal entry with the old bytes, and an atomic replace that keeps the file mode.
- **Diff:** no text diff; the dry run shows a size summary line instead.
- **Journal size:** old versions count against the 500 MB journal cap, so a few large replacements push older undo entries out sooner.
- **Undo:** writing journaled binary bytes back is allowed only inside `Undo`, through `applyOpts.allowAttachments`, and only for attachment kinds. No tool can write binary through `Apply`.
- **Error hint:** the stale-etag hint now names `get_note_info` for attachments, because `read_note` reads only text.
- **Version:** the extension and plugin are now 0.2.0.

## D-016 Phase 8 choices: command line and releases (2026-12-09)

**Why a command line**
- **The trigger:** tool calls from claude.ai chats that run tools through Claude Desktop timed out after four minutes. Desktop's logs for 2026-11-02 and 2026-11-04 showed the calls never reached the server: it answered every call it received within 320 ms, while the websocket bridge between claude.ai and Desktop dropped many times.
- **What the CLI gives:** an agent with a local shell, such as Claude Code, runs the tools with no bridge, no Desktop and no tool schemas held in context.

**How commands run** (X-CLI-01) [policy]
- **In-process MCP client.** A command starts the server in its own process, connects the SDK's client over `mcp.NewInMemoryTransports`, and calls the tool. Schema validation, defaults, handlers and error hints are the server's own, so a command can't drift from its tool, and a new tool is a command with no extra code.
- **Rejected:** calling the handlers directly. It would have needed a second decoding and validation path beside the SDK's.
- **Flags** come from each tool's input schema: text, numbers, bare booleans, repeatable text lists, and JSON for objects. Arguments without a flag fill the required text parameters in schema order, which is the input struct's field order (`edit-note PATH ETAG`). A value of `-` is read from stdin, once per command.
- **Flag parser:** hand-written, about 100 lines. The standard `flag` package stops at the first argument that isn't a flag, and a CLI library would be a dependency for little gain.
- **`call`** takes exactly the MCP input, for agents that already have it as JSON.
- **Help needs no vault:** help and `tools` read the tool list from a server with no vaults.

**Output and exit codes** (X-CLI-02) [policy]
- Text is the tool's own text, with note content still inside its `<<<NOTE-CONTENT>>>` markers, so the untrusted-content rule holds for shell agents too.
- The exit code comes from the typed library error, passed to the CLI by `Server.OnToolError` before it becomes text. A failed call the handler never saw was refused by the input schema: exit 2.
- A missing etag is a usage error (2); a stale one is a conflict (3).

**Vaults** (X-CLI-03) [policy]
- Order: `-vault-dir`, `OBS_MCP_VAULTS`, then the nearest folder at or above the working directory that holds `.obsidian`.
- Discovery looks for `.obsidian` only. A vault with a renamed config folder must be named with `-vault-dir` or `OBS_MCP_VAULTS`.

**Serving** (X-CLI-04) [policy]
- `serve` is the documented form. The older `obs-mcp VAULT...` still serves, so the Desktop manifest and existing configs didn't change.
- A first argument that is a command name is a command. A vault folder with a tool's name, given as a bare relative name, therefore needs `serve` or `./name`. Whatever follows `--` is always a vault; Desktop's manifest passes `--` (D-014).

**Journal shared by processes** (V-JRN-04)
- **What was wrong:** the journal's lock was a mutex, so it protected one process only. A command can run while Desktop's server is up, and both write to `~/.local/state/obs-mcp/journal`.
- **Fix:** every journal operation also holds `flock` on `<journal>/lock`. Entry folders are made with `Mkdir`, so an ID is never reused.
- **Notes themselves** were already safe across processes: etag checks and atomic renames.
- **Platforms:** `flock` lives in a `unix` build file. There is no Windows path, as CLAUDE.md requires. On a filesystem without `flock`, the journal falls back to its in-process lock.
- **Undo across processes:** `undo_last_write` reverses the newest journal entry whichever process wrote it, so a command can undo a change Claude Desktop made, and the reverse.

**Performance**
- Each command builds its indexes from scratch. On a generated 10,000-note vault (39 MB) on Apple silicon: reads and listings 0.04 s, backlinks and orphans 0.6 s, search and tags 1.1 s. No index is kept on disk.

**Releases** (X-PLUG-10) [owner decision]
- **Local:** `make release` builds, verifies and publishes with `gh`. No CI workflow.
- **Unsigned:** no Apple Developer ID signing or notarisation. Go's linker ad-hoc signs darwin/arm64 binaries, which Apple silicon requires. A browser download is quarantined by macOS, so the README installs with `curl` and gives the `xattr` fix.
- **Assets:** `obs-mcp-<os>-<arch>.tar.gz` for the three targets, the `.mcpb`, the plugin zip and `SHA256SUMS`. Names carry no version, so `releases/latest/download/<name>` is a stable address.
- **Version:** the extension, plugin and binary are now 0.3.0.

## D-017 A skill inside the binary (2026-12-09)

**What** (X-CLI-06) [owner decision]
- The `obsidian-cli` skill teaches an agent to use the commands, so nobody has to describe them in a `CLAUDE.md`.
- It is embedded in the binary from `plugin/cli/skills/obsidian-cli/SKILL.md`. `obs-mcp skill install` writes it to `~/.claude/skills`, or to `--dir`; `obs-mcp skill` prints it.

**Why inside the binary**
- People who install with `curl` have only the binary, with no repository to copy a skill from.
- The skill always matches the commands of the binary that wrote it. Running `skill install` again after an upgrade replaces the old copy.

**Other agents**
- `skill install codex` and `skill install agy` write the same file to Codex's and Antigravity's skills folders. All three agents read `<skills>/<name>/SKILL.md` with `name` and `description` frontmatter, so one file serves them.
- The folders were read off this Mac on 2026-12-09: Codex 0.157.0 names `$CODEX_HOME/skills`, default `~/.codex/skills`, in its own skill installer, and Antigravity 1.5.18 keeps the owner's existing skill in `~/.gemini/antigravity/skills`.

- `skill install all` is the one command for any user. An agent counts as present when the parent of its skills folder exists (`~/.claude`, `~/.codex` or `$CODEX_HOME`, `~/.gemini/antigravity`), so it never creates a home for an agent that isn't installed. It prints one line per agent, skipped ones included. (0.3.2)

**Why one skill, apart from the plugin's three**
- The three plugin skills name MCP tools and their arguments. A shell agent needs commands, flags, stdin, `--json` and exit codes, and may have none of the other three installed, so this one stands alone. It repeats the safety rules and the edit loop, and sends the agent to `obs-mcp help` for details.
- It is not in the Cowork plugin zip. Cowork gets the tools from the Desktop extension, and a skill for a command it may not be able to run would mislead it.

**Kept honest by tests**
- Every `obs-mcp ...` line in the skill is parsed against the real command's flags, and every command or flag named in its text must exist.
- That test found a parser fault on its first run: an argument such as `'- Talked to Sam'` was read as a flag. Now only a word shaped like `-name`, `--name` or `--name=value` is a flag, so list items and negative numbers are arguments.

**Version:** the extension, plugin and binary are now 0.3.1.

## D-018 The journal in a sandbox (2026-12-09)

**What went wrong**
- A user ran `obs-mcp` from Claude Code in a sandbox that allowed no writes to `~/.local/state`. The server opened the journal at start, so every command failed with "operation not permitted", reads included.

**Choices** (V-JRN-05) [owner decision]
- **Open on first use.** The journal folder is opened by the first change or undo. Reading never touches it.
- **Fall back to the temp folder.** When the default folder can't be used, the journal is `$TMPDIR/obs-mcp-journal-<uid>`, with a warning on stderr. Sandboxes normally leave the temp folder writable, so changes keep their undo.
  - That history is separate from the default journal's, so it isn't shared with Claude Desktop, and it lasts only until the temp folder is cleared.
  - The folder is made with mode 0700. One that is a link, belongs to another user or is open to other users is refused, because a temp folder can be shared and the journal holds note text.
- **Never replace a named folder.** If `OBS_MCP_JOURNAL` names a folder that fails, the change is refused. The owner chose where note text is kept.
- **Refuse, don't write without undo.** With no usable folder a change fails and names `OBS_MCP_JOURNAL`. Writing silently without undo would break the undo-by-default promise; `OBS_MCP_JOURNAL=off` is the owner's explicit way to do it.
- **Rejected: a journal in the working folder.** It would leave old note text in project folders, where it could be committed by accident.

**Side effect for the server:** an unusable journal folder no longer stops `obs-mcp serve` from starting. The server starts, and the first change falls back or is refused as above.

**Not ours to fix:** a sandbox that blocks writes to the vault itself. The README and the skill say to start the agent inside the vault or allow the vault folder.

**Version:** 0.3.3.

## D-019 The CLI skill is named `obs` (2026-12-09)

**What** (X-CLI-06) [owner decision]
- The skill embedded in the binary was `obsidian-cli`. From 0.3.4 it is `obs`, so the owner can call it as `/obs`. D-017 and the 0.3.1 to 0.3.3 release notes use the old name.

**Upgrades**
- `skill install` removes the copy under the old name from the folder it installs into, so an agent doesn't load both.
- It removes only a `SKILL.md` that is ours: its frontmatter has `name: obsidian-cli` and mentions `obs-mcp`. kepano/obsidian-skills ships a different skill called `obsidian-cli`, for Obsidian's own CLI, and that one is left alone. The old name clashing with it was a second reason to rename.

**Not affected:** the MCP tools, the Desktop extension and the three skills in the Cowork plugin. The skill is a file inside the binary that only the `skill` command reads.

**Version:** 0.3.4.

## D-020 Catching up with Obsidian 1.16 (2026-12-10)

**Sources.** The changelog entries for 1.15 public, 1.15.1, 1.16.0 and 1.16.1, summarised in `docs/obsidian/CHANGELOG-excerpts.md`. 1.16 is early access. Nothing here was probed: Obsidian's CLI isn't installed on this machine and the owner's app was running, so each rule below is **assumed from the changelog**.

**Frontmatter closing line** (O-FM-01) [assumed]
- The closing `---` may be followed by spaces or tabs. 1.16.1 says Live Preview and `getFrontMatterInfo()` accept this.
- The opening line must still be exactly `---`. The Phase 0 probe file had a trailing space on both lines and 1.14.4 reported no properties, so that probe still holds and its test is unchanged.
- **Unknown:** what 1.15 and earlier do with a trailing space on the closing line only. If they treat the block as body text, a property edit there changes text Obsidian doesn't show as properties until 1.16.1. The edit is still a minimal patch of that key's lines.
- **Before this change** such a note read as having no properties, its property lines became a heading, and `prepend` wrote above them.

**Date & time with a space** (P-TYPE-04, P-TYPE-06) [assumed]
- An untyped `YYYY-MM-DD HH:mm` is inferred as date & time. With seconds it stays text, as the `T` form with seconds does (D-006); the changelog's example has no seconds.
- A date or date & time that doesn't exist, such as `2026-02-31`, is inferred as text.
- Writing the spaced form to a date & time property is accepted and stored as `YYYY-MM-DDTHH:mm:00`, the picker's form, which every Obsidian version reads. Existing values are never rewritten.

**`append_to_section`** (V-EDIT-01, X-TOOL-05) [policy]
- Obsidian 1.15 added "append to a heading" to its URI and CLI. Our ops could add at the top of a section or replace it, but not add at its end.
- The new op inserts at the end of the heading's **own** content: before its first subheading, and before the blank lines that end that content. To add after a subsection, name the subsection (`Tasks#Done`).
- This is our definition. Where exactly Obsidian's own command inserts was not checked.

**Not done: the default template for new notes** (1.16.0)
- `create_note` doesn't apply it. The changelog doesn't name the settings key, and guessing one is against the rules. It waits for a probe, or for 1.16 to be documented.

**Checked, no change needed**
- `![[Drawing.png#invert]]` still resolves to the image: `#invert` is kept as a subpath, so moves and renames carry it along.
- Obsidian no longer falls back to `.trash`. We always use `.trash`, as before.
- A property name starting with `---` was already read correctly, since only a line that is `---` closes the block.
- Mermaid, footnote and callout rendering, Bases display and mobile changes don't touch files.

**Version:** 0.3.5.

## D-021 An icon for the Desktop extension (2026-12-10)

**What** (X-PLUG-11) [owner decision]
- The extension showed Claude Desktop's default icon. It now has its own: `plugin/mcpb/icon.png`, 512×512 with a transparent corner, named by the manifest's `icon` field and packed at the top of the `.mcpb`.

**Design**
- A stone of black volcanic glass, cut in facets, with a keyhole: obsidian, and a vault. It sits on a rounded tile with a teal-to-indigo gradient so it reads on light and dark backgrounds.
- It is our own drawing. It deliberately doesn't use the Obsidian app's logo, its purple, or its crystal shape, since this project isn't made by Obsidian.

**Making the PNG**
- The source is `plugin/mcpb/icon.svg`. The PNG is drawn from it by headless Chrome at twice the size on a transparent background, then scaled to 512 with ImageMagick. ImageMagick's own SVG reader dropped the gradients, and Quick Look adds a white background.
- The PNG is committed, so building the extension needs neither tool.

**Version:** 0.3.6.

## D-022 The same icon for the skills plugin (2026-12-10)

**What** (X-PLUG-12) [owner decision]
- The plugin carries the extension's icon: a byte-for-byte copy of `plugin/mcpb/icon.png` at `plugin/cowork/.claude-plugin/icon.png`, named by `"icon": "./.claude-plugin/icon.png"` in `plugin.json`. A test fails if the two files differ.

**Why this field and this path**
- **Documented:** `plugin.json` has an `icon` field, a path to an image inside the plugin. The plugin manifest reference (code.claude.com/docs/en/plugins/manifest-reference, read 2026-12-10) says it is for the plugin's listing in Anthropic's directory and that Claude Code doesn't read it. No size or format is given.
- **Prior art:** two of Anthropic's own plugins (`claude-for-manufacturing`, `champion-kit`) keep a 512 or 1024 px PNG at `.claude-plugin/icon.png`, with no `icon` key. We use that path, and also name it, so both ways of finding it work.
- It is not at the top level and not in `bin/`, which Cowork refuses.

**Not known** [assumed]
- Whether Claude Desktop shows this icon for a plugin uploaded as a zip under Customize › Plugins. The docs don't say, and it wasn't tried. If it doesn't, nothing breaks: the plugin shows the default icon as before.
- Claude Code before 2.1.281 warns about `icon` as an unknown field and still loads the plugin.

**Version:** 0.3.7.

