# bibou

[English](README.md)

bibou は、ターミナルで使う個人用の超軽量 todo・メモツールです。todo とメモを1つの「項目」として扱い、ローカルの JSON Lines に保存します。CLI と、Gmail 風のキー操作で使う TUI があります。

名前は「備忘（びぼう）」から取りました。

- **速い**：常駐プロセスのない Go の単一バイナリです。1万件のデータで、追加は 30ms 以内、一覧表示は 25ms 以内です
- **同時に書き込んでも安全**：書き込みのたびにファイルをロックし、一時ファイルからの置き換えで保存します。TUI を開いたまま CLI で書き込めます
- **Claude Code から操作する前提**：アプリに AI 機能はありません。`--json` 出力と厳密な `import` コマンドだけを用意し、判断は同梱の[スキル](skills/bibou/SKILL.md)で Claude Code が行います

## インストール

Go が入っている場合：

```sh
go install github.com/takehikokodama/bibou@latest
```

Go が入っていない場合（Linux、amd64）：

```sh
curl -L https://github.com/takehikokodama/bibou/releases/latest/download/bibou_linux_amd64.tar.gz | tar xz -C ~/.local/bin bibou
```

バイナリは `linux_amd64`、`linux_arm64`、`darwin_amd64`、`darwin_arm64` 向けを用意しています。ダウンロードしたファイルは、リリースページの `checksums.txt` で確認できます。

## 使ってみる

登録したタグだけを使えるので、最初にタグを作ります。

```sh
bibou tag create work -d "仕事" --color blue
bibou tag create meeting -d "会議・議事録" --color yellow --prefix "{date} "

bibou add "見積もりを確認する" -t work -p 1 -d fri
bibou add "定例" -t meeting            # タイトルは「2026-12-04 定例」になる
bibou ls
bibou done 1

bibou                                  # TUI を開く
```

サンプルデータで試すときは、別のデータディレクトリを使います（サンプルは英語です）。

```sh
export BIBOU_HOME=/tmp/bibou-demo
mkdir -p $BIBOU_HOME && cp examples/tags.jsonl $BIBOU_HOME/
bibou import < examples/items.jsonl
bibou
```

## CLI

| コマンド | 内容 |
| --- | --- |
| `bibou` | TUI を開く |
| `bibou add <タイトル> [-t タグ,...] [-p 0-3] [-d 期限] [-b 本文 \| -e]` | 項目を追加する。`-e` を付けるとエディタで本文を書ける |
| `bibou ls [-t タグ] [-q 検索語] [--status open\|done\|deleted\|all] [--due today\|week\|overdue] [--star] [--sort pri\|due\|created\|title] [-r]` | 一覧を表示する。既定は未完了のみで、優先度→期限→新しい順。右端の列は作成日時 |
| `bibou show <id>` | 項目を表示する |
| `bibou edit <id> [--title タイトル] [-b 本文 \| -e] [-t タグ,...] [-p 0-3] [-d 期限\|none] [--star \| --no-star] [--source 文字列]` | 項目を編集する。`-t` は今のタグを置き換える（`-t ""` ですべて外す）。`--source ""` で source を外す |
| `bibou done <id...>` / `bibou reopen <id...>` | 完了にする／未完了に戻す |
| `bibou pri <id> <0-3>` | 優先度を設定する（1=高、2=中、3=低、0=なし） |
| `bibou due <id> <期限\|none>` | 期限を設定する／外す |
| `bibou star <id...>` / `bibou unstar <id...>` | スターを付ける／外す |
| `bibou label <id> +タグ -タグ ...` | タグを付ける・外す |
| `bibou rm <id...>` / `bibou restore <id...>` | 削除済みにする／元に戻す（status はそのまま残る） |
| `bibou tag create <名前> [-d 説明] [--color 色] [--prefix テンプレート]` | タグを登録する。名前に使えるのは英小文字・数字・ハイフン |
| `bibou tag ls` | タグと使用件数を表示する |
| `bibou tag edit <名前> [-d …] [--color …] [--prefix …]` | タグを変更する |
| `bibou tag rm <名前>` | タグの登録を消す（削除済みを含め、使っている項目がないときだけ） |
| `bibou import [--dry-run] < items.jsonl` | JSON Lines からまとめて追加する（Claude Code 向け） |

- 期限は `2026-12-10`、`12/10`、`today`、`tomorrow`、`+3d`、`mon`〜`sun`（次に来るその曜日）で指定できます
- どのコマンドも `--json` を付けると JSON で出力します（一覧は JSON Lines）。エラーは `{"error":"…"}` の形になります
- 終了コード：`0` 成功、`1` 入力の誤り（存在しない id、未登録のタグなど）、`2` ファイル操作の失敗（ロック待ちの時間切れを含む）
- タグの接頭辞：`"{date} "` のような接頭辞を持つタグを付けて `add` か TUI で作成すると、タイトルの先頭に付きます。使える変数は `{date}` だけです。`import`・`label`・編集では付きません
- 色は色名（`red`、`blue` など）か ANSI の番号（`214`）で指定します
- エディタは `$VISUAL` → `$EDITOR` → `vi` の順に探します

### import

`bibou import` は1行に1つの JSON を読みます。受け付けるフィールドは `title`（必須）、`body`、`tags`、`priority`、`due`（`YYYY-MM-DD` のみ）、`source`、`star` です。`id`、`created`、`updated`、`status` は無視します。1行でも不正な行があれば何も取り込まず、不正な行をすべて報告します。`--dry-run` を付けると、書き込まずに作成予定の項目を表示します。

```json
{"title":"テスト計画をチームに送る","tags":["work"],"priority":2,"due":"2026-12-15","source":"notes/mtg/1204.md"}
```

## TUI

引数なしで `bibou` を実行します。最初にホームが開き、「すべて」・各タグ・「タグなし」が未完了の件数とともに並び、その下に「完了」が完了の件数とともに並びます。選ぶとその一覧が開きます。どの画面も一番上の行に「ホーム › work › #12 見積もりを確認」のように今いる場所を出します。未完了の一覧では先頭が「＋ 新規作成」の行で、開いたときのカーソルはそこにあり、Enter で新しい項目を作れます。一覧の各行には、ID・選択の印・スター・優先度・タイトル・タグ・期限・作成日時が並びます（画面が狭いときは作成日時を出しません）。キー操作は Gmail に合わせており、「受信トレイ＝未完了」「アーカイブ＝完了」と読み替えます。

### 一覧

| キー | 動作 |
| --- | --- |
| `j` / `k`、`↓` / `↑` | 下へ／上へ移動 |
| `o` / `Enter` | 詳細を開く（「＋ 新規作成」の行では新規作成） |
| `c` | 新規作成（タイトル・タグ・優先度・期限。`Ctrl+E` でエディタを開いて本文を書く）。タグの一覧では、そのタグがはじめから入る |
| `e` | 完了にする（完了一覧では未完了に戻す。「すべて」では項目ごとに切り替える） |
| `#` | 削除済みにする（削除済み一覧では元に戻す） |
| `s` | スターの切り替え |
| `l` | タグの付け外し |
| `b` | 期限の設定 |
| `r` | タイトル・タグ・優先度・期限・スター・source を1つのフォームで編集する |
| `E` | 本文をエディタで編集する |
| `+` / `-` | 優先度を上げる／下げる |
| `x` | 選択の切り替え。選択中はまとめて操作できる |
| `*` `a` / `*` `n` | すべて選択／選択解除 |
| `/` | 検索（入力に合わせて今の一覧を絞り込む） |
| `S` | 並び順の切り替え（優先度→期限→作成日→タイトル） |
| `g` `i` / `g` `a` / `g` `d` / `g` `t` | 未完了／すべて／完了／削除済みの一覧へ |
| `h`、`g` `l`、`Esc` | ホームへ |
| `z` | 元に戻す（TUI を開いている間の操作を何段でも） |
| `?` | キー一覧 |
| `q` | 終了（確認が出る。`y` か `q` で終了） |
| `Ctrl+C` | すぐに終了 |

### 詳細

| キー | 動作 |
| --- | --- |
| `j` / `k`、`↓` / `↑` | 1行スクロール |
| `PgDn` / スペース、`PgUp` | 1画面スクロール |
| `Enter`、`E` | 本文をエディタで編集する |
| `u` / `Esc` | 一覧に戻る |

`e`・`#`・`s`・`l`・`b`・`r`・`+`・`-`・`z` もここで使えます。タイトル・本文・source の URL は、対応している端末ではリンクになります。

### ホーム

| キー | 動作 |
| --- | --- |
| `j` / `k` | 移動 |
| `Enter` / `o` | 一覧を開く |
| `c` | 新規作成 |
| `+` / `-` | カーソルのタグを上へ／下へ動かす。並びは保存され、`l`・タグの補完・`bibou tag ls` でも同じ並びになる |
| `q` / `Esc` | 終了（確認が出る） |

TUI はデータファイルを監視しており、CLI などほかのプロセスが書き込むと読み直します。カーソルの位置と選択はできるだけ保ちます。

## データ

データは `~/.bibou/` に置きます。環境変数 `BIBOU_HOME` を設定するとそちらを使います。

| ファイル | 内容 |
| --- | --- |
| `items.jsonl` | 項目（1行1件） |
| `tags.jsonl` | タグの定義 |
| `*.bak` | 書き込む直前の内容（1世代） |
| `*.broken` | JSON として読めなかった行の退避先 |
| `.lock` | 書き込み中のロック用ファイル |

どちらも UTF-8 の JSON Lines なので、ほかのツールでも読めます。変更するときは、ロックと検証を通すため CLI を使ってください。bibou の知らないフィールドは、書き戻すときもそのまま残ります。

```json
{"id":42,"title":"2026-12-04 定例","body":"","tags":["meeting","project-a"],"priority":1,"status":"open","star":false,"due":"2026-12-10","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","deleted_at":null,"source":"notes/mtg/1204.md"}
```

## Claude Code のスキル

[skills/bibou](skills/bibou/SKILL.md) のスキルを入れると、Claude Code が議事録からのやることの取り込み、次にやることの提案、資料のチェックリストとの合わせ表示を行えます。書き込みは CLI だけを通し、書き込む前に確認を取ります。スキルは英語で書いています。

```sh
mkdir -p ~/.claude/skills
cp -r skills/bibou ~/.claude/skills/
```

## 開発

```sh
go vet ./...
go test -race ./...

# 1万件でのベンチマーク
go test -bench . -benchtime 20x ./internal/bench/
# プロセスの起動を含めた時間を目標と比べる
BIBOU_PERF=1 go test -run Perf -v ./internal/e2e/
# テストデータを作る
go run ./tools/gendata -dir /tmp/bibou-10k -n 10000
```

`v0.1.0` のようなタグを push すると、GoReleaser がリリースを作ります。仕様の全体は [docs/requirements.md](docs/requirements.md) にあります。

## ライセンス

[MIT](LICENSE)
