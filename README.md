<img src="docs/logo.png" width="150" alt="kwangmyong: a cartoon burglar holding a magnifying glass over an ID card" align="right">

# kwangmyong

English | [日本語](README.ja.md)

kwangmyong (광명, "kwang-myong", Korean for "light") finds your own identity in git repositories: your name, login, email, hostname and home paths. It looks in files, history, commit metadata and on GitHub.

![gitleaks finds nothing in a repo full of a made-up developer's home paths, hostname, name and a Claude Code session link; kwangmyong's interactive view walks all six, its Claude Code hook blocks a gh pr create, and a clean repo comes back TARGET DARK](docs/demo/demo.gif)

The developer in the demo is made up.

Coding agents copy what they see into READMEs, logs and pull requests: `/Users/you/...`, `you@your-laptop ~ %`, a `claude.ai/code/session_...` link. These are not credentials, so secret scanners do not report them. Keep your secret scanner for keys, and use this next to it.

## Install

```sh
brew install --cask kanywst/tap/kwangmyong
```

Scoop, on Windows:

```sh
scoop bucket add kanywst https://github.com/kanywst/scoop-bucket
scoop install kanywst/kwangmyong
```

Or with Go:

```sh
go install github.com/kanywst/kwangmyong/cmd/kwangmyong@latest
```

Or take a binary from [releases](https://github.com/kanywst/kwangmyong/releases).

## Start

```sh
kwangmyong init               # write your profile, filled in from this machine
kwangmyong scan --history .   # sweep this repository, deleted files included
kwangmyong hook install       # check every commit and push from now on
```

`init` fills the profile in from this machine and writes it to `~/.config/kwangmyong/config.toml`. Add the spellings of your name and the old logins that it cannot know. The [manual](docs/manual.md#profile) lists what each entry matches.

## Commands

```sh
kwangmyong scan [path]             # files, file names, commit and tag metadata
kwangmyong scan --history [path]   # plus every deleted blob still reachable
kwangmyong scan --staged           # only what the next commit adds
kwangmyong github <owner>[/repo]   # issues, PRs, comments, reviews, releases, discussions, wikis, Actions logs, gists
kwangmyong plan [path]             # git filter-repo inputs and a checklist
kwangmyong identity                # who is being looked for, masked
kwangmyong init                    # write the profile
kwangmyong hook <name>             # see below
```

Exit status: `0` nothing certain, `1` found, `2` error. `--strict` also fails on warnings.

In a terminal, `scan` and `github` open a full-screen view. In a pipe, in CI or with `--no-tui` they print a report, and `--format` gives JSON or SARIF. Values are masked everywhere (`ta…[27fc08b6]`) unless you pass `--reveal`. SARIF is always masked.

## Rules

| Rule | Severity |
| --- | --- |
| `identity.name`, `.login`, `.email`, `.host`, `.literal` | high |
| `generic.autogen-email` (`user@Host.local`) | high |
| `generic.agent-session-url` (Claude Code and Codex session links) | high |
| `generic.home-path` (anyone's home path) | warn |
| `github.unclaimed-handle` (an old login anyone can register) | warn |

## Hooks

`kwangmyong hook install` adds pre-commit, commit-msg and pre-push hooks to a repository. The same checks work with [pre-commit and lefthook](docs/manual.md#git-hooks).

For Claude Code, this in `.claude/settings.json` blocks a `git commit`, a `gh` command, a file write or a GitHub MCP call that contains your identity:

```json
{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash|Write|Edit|MultiEdit|NotebookEdit|mcp__github__.*", "hooks": [{ "type": "command", "command": "kwangmyong hook claude" }] }
    ]
  }
}
```

[Seven other agents](docs/manual.md#coding-agents) are supported: Codex CLI, Gemini CLI, Cursor, GitHub Copilot, Windsurf, Kiro and Devin.

## CI

```yaml
- uses: actions/checkout@v7
  with:
    fetch-depth: 0 # --history needs every commit
- uses: kanywst/kwangmyong@v0
  with:
    identity: ${{ secrets.KWANGMYONG_IDENTITY }}
    sarif: kwangmyong.sarif
- uses: github/codeql-action/upload-sarif@v4
  if: always()
  with:
    sarif_file: kwangmyong.sarif
```

`KWANGMYONG_IDENTITY` holds the `[identity]` keys of your profile as TOML. [More about CI](docs/manual.md#ci).

## Rewriting history

`kwangmyong plan` writes `replacements.txt`, `mailmap` and `PLAN.md` to a private temp directory (`--out` picks one). They hold the raw values, so keep them out of every repository. The [manual](docs/manual.md#rewriting-history) has the `git filter-repo` command and what a rewrite cannot fix.

## Verifying a release

From v0.2.0, each archive ships an SBOM (`.sbom.json`), and `checksums.txt` is signed by the release workflow with cosign keyless:

```sh
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/(kanywst|0-draft)/kwangmyong/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c checksums.txt
```

Releases before v0.4.0 were published from `0-draft/kwangmyong`, which the regexp also accepts.

## Not covered

Artifacts of GitHub Actions are not scanned.

## License

[Apache-2.0](LICENSE)
