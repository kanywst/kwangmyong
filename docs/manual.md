# kwangmyong manual

English | [日本語](manual.ja.md) | [README](../README.md)

## Profile

```toml
# ~/.config/kwangmyong/config.toml
[identity]
names    = ["Taro Yamada", "山田 太郎"]
logins   = ["tyamada", "old-github-handle"]
emails   = ["taro@example.com"]
hosts    = ["Taros-MacBook-Pro"]
literals = []
```

This machine's login, home directory, full name, hostname and global git identity are added on every run (`--no-auto` turns that off). Each entry also matches the forms it shows up in:

| Kind | Also matches |
| --- | --- |
| Latin name | swapped, `.` `_` `-` or no separator, any case, `tyamada`, `t.yamada` |
| CJK name | swapped, with or without half-width, full-width or `・` separators |
| Login | `/Users/x`, `/home/x`, `C:\Users\x`, `-Users-x-`, `x@host`; the bare word from 5 characters |
| Email | URL-encoded |
| Host | spaced and possessive (`Taro's MacBook Pro`) |

GitHub noreply addresses are never reported. In CI, put the same TOML in `KWANGMYONG_IDENTITY`.

A repository can allowlist paths and values in `.kwangmyong.toml`. It cannot hold an `[identity]`.

```toml
[allow]
paths  = ["testdata/**", "**/*_test.go"]
values = ["^example$"]
```

## The full-screen view

`scan` and `github` open a full-screen view. The sweep runs with a live count; then each place you were found sits next to the masked line, what leaks, why it matters, where else the same value turns up, and the fix.

| Key | |
| --- | --- |
| `↑` `↓` `j` `k` | move |
| `←` `→` `tab` `1`-`5` | all, files, history, metadata, GitHub |
| `/` | search; it only sees masked text, so it cannot reveal a value |
| `r` | show values on this screen only |
| `e` | open the file at that line in `$VISUAL` or `$EDITOR` |
| `p` | draft the history rewrite |
| `q` | quit; the verdict stays in the scrollback |

A clean sweep closes by itself.

## The report

Piped output, `CI`, `--no-tui`, `KWANGMYONG_NO_TUI`, and `--format json` or `sarif` print a report: each place with the masked line underlined, a summary of what kinds of information leak and where, and a verdict. `TARGET EXPOSED` comes with a threat level, how many finds a file edit fixes and how many are baked into history, and the next command. `TARGET DARK` says what was swept and what was looked for.

Values are shown as a prefix and a fingerprint (`ta…[27fc08b6]`). `--reveal` shows them raw; SARIF stays masked regardless. Color is on in a terminal and off when piped or with `NO_COLOR`.

## Scanning GitHub

`kwangmyong github` reads `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token`.

- Forks are skipped unless you pass `--forks`.
- Review bodies cost one request per pull request. `--reviews=false` skips them.
- Discussions, with comments and replies, are read in repositories that have them turned on. `--discussions=false` skips them. A token that cannot read discussions stops the sweep instead of reporting nothing.
- Wikis are cloned and scanned like `scan --history`: pages, page names, commit metadata, and every older or deleted page still in the history. `--wikis=false` skips them. GitHub answers with the same 404 for a wiki with no pages and for a private wiki the token cannot read, so both are skipped.
- The logs of the 10 most recent workflow runs in each repository are read. `--logs=N` reads more and `--logs=0` none. Runs whose logs expired are skipped, and a token that cannot read Actions stops the sweep.

## Rewriting history

`kwangmyong plan` writes `replacements.txt`, `mailmap` and `PLAN.md` to a private temp directory (`--out` picks one). They hold the raw values, so keep them out of every repository.

```sh
git filter-repo --sensitive-data-removal \
  --replace-text replacements.txt --replace-message replacements.txt --mailmap mailmap
```

`PLAN.md` starts with what a rewrite cannot fix (forks, clones, caches, signatures, closed PR diffs), then the first changed commit, the tags that move and the force-push steps. For a Go module with released tags in range, a fix commit is usually the better trade.

## Git hooks

```sh
kwangmyong hook install   # pre-commit, commit-msg and pre-push for this repository
```

| Hook | Checks |
| --- | --- |
| `kwangmyong hook pre-commit` | the staged diff and the identity the commit will carry |
| `kwangmyong hook commit-msg <file>` | the message, without comments or the verbose diff |
| `kwangmyong hook pre-push` | every commit being pushed: metadata and contents |

[pre-commit](https://pre-commit.com):

```yaml
repos:
  - repo: https://github.com/kanywst/kwangmyong
    rev: v0
    hooks:
      - id: kwangmyong
      - id: kwangmyong-commit-msg
      - id: kwangmyong-pre-push
```

lefthook:

```yaml
pre-commit:
  commands:
    kwangmyong:
      run: kwangmyong hook pre-commit
commit-msg:
  commands:
    kwangmyong:
      run: kwangmyong hook commit-msg {1}
pre-push:
  commands:
    kwangmyong:
      run: kwangmyong hook pre-push
      use_stdin: true
```

## Coding agents

Each agent's pre-tool hook sends the tool call on stdin; kwangmyong checks shell commands (`git commit`, `git push`, `gh` bodies and body files), file writes into the repository, and GitHub MCP writes, and exits `2` to block with the reason on stderr.

| Agent | Config | Entry |
| --- | --- | --- |
| Claude Code | `.claude/settings.json` | `PreToolUse`, matcher `Bash\|Write\|Edit\|MultiEdit\|NotebookEdit\|mcp__github__.*`, `kwangmyong hook claude` |
| Codex CLI | `.codex/hooks.json` | `PreToolUse`, matcher `Bash\|apply_patch\|mcp__github__.*`, `kwangmyong hook codex` |
| Gemini CLI | `.gemini/settings.json` | `BeforeTool`, matcher `run_shell_command\|write_file\|replace\|mcp_github_.*`, `kwangmyong hook gemini` |
| Cursor | `.cursor/hooks.json` | `beforeShellExecution`, `beforeMCPExecution`, `preToolUse`: `kwangmyong hook cursor` |
| GitHub Copilot | `.github/hooks/kwangmyong.json` | `preToolUse`: `kwangmyong hook copilot` |
| Windsurf | `.windsurf/hooks.json` | `pre_run_command`, `pre_write_code`, `pre_mcp_tool_use`: `kwangmyong hook windsurf` |
| Kiro | `.kiro/hooks/kwangmyong.json` | `PreToolUse`, matcher `shell\|write\|@mcp`: `kwangmyong hook kiro` |
| Devin | `.devin/hooks.v1.json` | `PreToolUse`: `kwangmyong hook devin` |

Claude Code:

```json
{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash|Write|Edit|MultiEdit|NotebookEdit|mcp__github__.*", "hooks": [{ "type": "command", "command": "kwangmyong hook claude" }] }
    ]
  }
}
```

Cursor:

```json
{
  "version": 1,
  "hooks": {
    "beforeShellExecution": [{ "command": "kwangmyong hook cursor" }],
    "beforeMCPExecution": [{ "command": "kwangmyong hook cursor" }],
    "preToolUse": [{ "command": "kwangmyong hook cursor", "matcher": "Write" }]
  }
}
```

The adapters follow each agent's published hook format; fields that differ between versions are probed rather than assumed.

## CI

The action installs the release binary after checking it against `checksums.txt` and runs `scan --history --strict .` (change it with `args`). The identity comes from a secret in TOML, the same keys as the `[identity]` table:

```toml
names  = ["Taro Yamada", "山田 太郎"]
logins = ["tyamada"]
emails = ["taro@example.com"]
```

Anywhere else, set `KWANGMYONG_IDENTITY` to the same TOML. A malformed value fails without echoing it. Output is masked in logs, and `--format sarif` is always masked whatever `--reveal` says.
