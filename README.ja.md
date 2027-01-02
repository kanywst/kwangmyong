<img src="docs/logo.png" width="150" alt="kwangmyong: 虫眼鏡で身分証をのぞき込む泥棒" align="right">

# kwangmyong

[English](README.md) | 日本語

kwangmyong (クァンミョン。朝鮮語の 광명、「光明」) は、git リポジトリに残った自分の身元を探すツールです。名前、ログイン名、メールアドレス、ホスト名、ホームディレクトリのパスを、ファイル、履歴、commit のメタデータ、GitHub 上から見つけます。

![架空の開発者のホームパス、ホスト名、名前、Claude Code のセッションリンクが入ったリポジトリで、gitleaks は何も見つけず、kwangmyong の対話画面が 6 件をたどり、Claude Code の hook が gh pr create を止め、きれいなリポジトリは TARGET DARK になる](docs/demo/demo.gif)

デモの開発者は架空の人物です。

コーディングエージェントは、見たものを README やログや PR にそのまま書きます。`/Users/you/...`、`you@your-laptop ~ %`、`claude.ai/code/session_...` のリンクなどです。認証情報ではないので、secret scanner は反応しません。鍵を探す secret scanner はそのまま使い、これを並べて使ってください。

## インストール

```sh
brew install --cask kanywst/tap/kwangmyong
```

Scoop (Windows):

```sh
scoop bucket add kanywst https://github.com/kanywst/scoop-bucket
scoop install kanywst/kwangmyong
```

Go からなら:

```sh
go install github.com/kanywst/kwangmyong/cmd/kwangmyong@latest
```

バイナリは [releases](https://github.com/kanywst/kwangmyong/releases) にあります。

## はじめかた

```sh
kwangmyong init               # このマシンの情報からプロファイルを書く
kwangmyong scan --history .   # 削除済みファイルも含めてこのリポジトリを調べる
kwangmyong hook install       # 以後の commit と push を毎回チェックする
```

`init` はこのマシンの情報でプロファイルを埋め、`~/.config/kwangmyong/config.toml` に書きます。名前の別表記や昔のログイン名は自分で足してください。各項目が何に一致するかは[マニュアル](docs/manual.ja.md#プロファイル)にあります。

## コマンド

```sh
kwangmyong scan [path]             # ファイル、ファイル名、commit と tag のメタデータ
kwangmyong scan --history [path]   # 加えて、まだ辿れる削除済み blob すべて
kwangmyong scan --staged           # 次の commit で増える分だけ
kwangmyong github <owner>[/repo]   # issue、PR、コメント、レビュー、release、discussion、wiki、Actions のログ、gist
kwangmyong plan [path]             # git filter-repo の入力とチェックリスト
kwangmyong identity                # 何を探すか (マスク済み)
kwangmyong init                    # プロファイルを書く
kwangmyong hook <name>             # 下を参照
```

終了コードは `0` が確実なものなし、`1` が検出あり、`2` がエラーです。`--strict` を付けると warn でも失敗します。

端末では `scan` と `github` が全画面で開きます。パイプ、CI、`--no-tui` ではレポートを出力し、`--format` で JSON か SARIF にできます。値はどこでもマスクします (`ta…[27fc08b6]`)。生の値を出すのは `--reveal` を付けたときだけです。SARIF は常にマスクします。

## ルール

| ルール | 重大度 |
| --- | --- |
| `identity.name`、`.login`、`.email`、`.host`、`.literal` | high |
| `generic.autogen-email` (`user@Host.local`) | high |
| `generic.agent-session-url` (Claude Code と Codex のセッションリンク) | high |
| `generic.home-path` (誰かのホームパス) | warn |
| `github.unclaimed-handle` (誰でも取得できる昔のログイン名) | warn |

## hook

`kwangmyong hook install` で、リポジトリに pre-commit、commit-msg、pre-push の hook が入ります。[pre-commit と lefthook](docs/manual.ja.md#git-の-hook) からも同じチェックを呼べます。

Claude Code では、`.claude/settings.json` に次を書くと、身元の入った `git commit`、`gh` コマンド、ファイル書き込み、GitHub MCP の呼び出しを止めます。

```json
{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash|Write|Edit|MultiEdit|NotebookEdit|mcp__github__.*", "hooks": [{ "type": "command", "command": "kwangmyong hook claude" }] }
    ]
  }
}
```

ほかに[7 種類のエージェント](docs/manual.ja.md#コーディングエージェント)に対応しています。Codex CLI、Gemini CLI、Cursor、GitHub Copilot、Windsurf、Kiro、Devin です。

## CI

```yaml
- uses: actions/checkout@v7
  with:
    fetch-depth: 0 # --history には全 commit が要る
- uses: kanywst/kwangmyong@v0
  with:
    identity: ${{ secrets.KWANGMYONG_IDENTITY }}
    sarif: kwangmyong.sarif
- uses: github/codeql-action/upload-sarif@v4
  if: always()
  with:
    sarif_file: kwangmyong.sarif
```

`KWANGMYONG_IDENTITY` には、プロファイルの `[identity]` のキーを TOML で入れます。[CI の詳細](docs/manual.ja.md#ci)。

## 履歴の書き換え

`kwangmyong plan` は `replacements.txt`、`mailmap`、`PLAN.md` を非公開の一時ディレクトリに書きます (`--out` で場所を指定)。中身は生の値なので、どのリポジトリにも入れないでください。 `git filter-repo` のコマンドと、書き換えでは消せないものは[マニュアル](docs/manual.ja.md#履歴の書き換え)にあります。

## release の検証

v0.2.0 以降、各アーカイブには SBOM (`.sbom.json`) が付き、`checksums.txt` には release workflow が cosign keyless で署名しています。

```sh
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/(kanywst|0-draft)/kwangmyong/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c checksums.txt
```

v0.4.0 より前の release は `0-draft/kwangmyong` から出ていたので、正規表現はそちらも通します。

## 対象外

GitHub Actions の artifact は調べません。

## ライセンス

[Apache-2.0](LICENSE)
