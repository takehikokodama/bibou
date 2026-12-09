# bibou

[日本語](README.ja.md)

bibou is a tiny personal todo and memo tool for the terminal. Todos and notes are the same thing here, an "item", kept in local JSON Lines files. It has a CLI and a keyboard-driven TUI with Gmail-like shortcuts.

The name comes from the Japanese word 備忘 (*bibō*), "a memorandum; something to keep from forgetting".

- **Fast**: a single Go binary with no daemon. With 10,000 items, adding takes under 30 ms and listing under 25 ms.
- **Safe with concurrent writers**: every write takes a file lock and replaces the file atomically, so the TUI and the CLI can be used at the same time.
- **Made to be driven by Claude Code**: the app has no AI features. It offers `--json` output and a strict `import` command, and the bundled [skill](skills/bibou/SKILL.md) does the thinking.

> Messages from the CLI and the TUI are in Japanese.

## Install

With Go:

```sh
go install github.com/takehikokodama/bibou@latest
```

Without Go (Linux, amd64):

```sh
curl -L https://github.com/takehikokodama/bibou/releases/latest/download/bibou_linux_amd64.tar.gz | tar xz -C ~/.local/bin bibou
```

Binaries are built for `linux_amd64`, `linux_arm64`, `darwin_amd64` and `darwin_arm64`. Check downloads against `checksums.txt` on the release page.

## Quick start

Only registered tags can be used, so create some tags first:

```sh
bibou tag create work -d "Work tasks" --color blue
bibou tag create meeting -d "Meetings and minutes" --color yellow --prefix "{date} "

bibou add "Review the estimate" -t work -p 1 -d fri
bibou add "Weekly sync" -t meeting     # the title becomes "2026-12-04 Weekly sync"
bibou ls
bibou done 1

bibou                                  # open the TUI
```

To try it with sample data, use a separate data directory:

```sh
export BIBOU_HOME=/tmp/bibou-demo
mkdir -p $BIBOU_HOME && cp examples/tags.jsonl $BIBOU_HOME/
bibou import < examples/items.jsonl
bibou
```

## CLI

| Command | Description |
| --- | --- |
| `bibou` | Open the TUI |
| `bibou add <title> [-t tag,...] [-p 0-3] [-d due] [-b body \| -e]` | Add an item. `-e` writes the body in your editor |
| `bibou ls [-t tag] [-q text] [--status open\|done\|deleted\|all] [--due today\|week\|overdue] [--star] [--sort pri\|due\|created\|title] [-r]` | List items. Open items only by default, sorted by priority, then due date, then newest first. The last column shows when each item was created |
| `bibou show <id>` | Show an item |
| `bibou edit <id> [--title title] [-b body \| -e] [-t tag,...] [-p 0-3] [-d due\|none] [--star \| --no-star] [--source text]` | Edit an item. `-t` replaces all tags (`-t ""` removes them); `--source ""` clears the source |
| `bibou done <id...>` / `bibou reopen <id...>` | Mark done / reopen |
| `bibou pri <id> <0-3>` | Set the priority (1 = high, 2 = medium, 3 = low, 0 = none) |
| `bibou due <id> <due\|none>` | Set or clear the due date |
| `bibou star <id...>` / `bibou unstar <id...>` | Star / unstar |
| `bibou label <id> +tag -tag ...` | Add and remove tags |
| `bibou rm <id...>` / `bibou restore <id...>` | Move to the trash / restore (the item keeps its status) |
| `bibou tag create <name> [-d description] [--color color] [--prefix template]` | Register a tag. Names use `a-z`, `0-9` and `-` |
| `bibou tag ls` | List tags with their usage counts |
| `bibou tag edit <name> [-d ...] [--color ...] [--prefix ...]` | Change a tag |
| `bibou tag rm <name>` | Unregister a tag (only when no item uses it, including items in the trash) |
| `bibou import [--dry-run] < items.jsonl` | Add items in bulk from JSON Lines (for Claude Code) |

- Due dates accept `2026-12-10`, `12/10`, `today`, `tomorrow`, `+3d` and `mon`..`sun` (the next such day).
- Add `--json` to any command to get JSON (JSON Lines for lists). Errors become `{"error":"..."}`.
- Exit codes: `0` success, `1` invalid input (unknown id, unregistered tag, ...), `2` file error (including a lock timeout).
- Tag prefixes: a tag with a prefix such as `"{date} "` adds it to the title when an item is created with `add` or in the TUI. `{date}` is the only variable. Prefixes are not added by `import`, `label` or when editing.
- Colors are color names (`red`, `blue`, ...) or ANSI numbers (`214`).
- The editor is `$VISUAL`, then `$EDITOR`, then `vi`.

### import

`bibou import` reads one JSON object per line. Accepted fields are `title` (required), `body`, `tags`, `priority`, `due` (`YYYY-MM-DD` only), `source` and `star`. `id`, `created`, `updated` and `status` are ignored. If any line is invalid, nothing is imported and every bad line is reported. `--dry-run` checks the input and prints the items that would be created.

```json
{"title":"Send the test plan to the team","tags":["work"],"priority":2,"due":"2026-12-15","source":"notes/mtg/1204.md"}
```

## TUI

Run `bibou` with no arguments. It opens on the home screen, which lists "All", each tag and "No tag" with their open item counts, and below them "完了" (done) with the number of done items. Choose one to open its list. The top line of every screen shows where you are, such as `ホーム › work › #12 Review the estimate`. In lists of open items, the first row is "＋ 新規作成" (new item) and the cursor starts there: press `Enter` on it to create an item. Each row shows the ID, selection mark, star, priority, title, tags, due date and creation time (the creation time is hidden when the terminal is narrow). The shortcuts follow Gmail: think of the inbox as open items and the archive as done items.

### List

| Key | Action |
| --- | --- |
| `j` / `k`, `↓` / `↑` | Move down / up |
| `o` / `Enter` | Open the item (on the "＋ 新規作成" row, create an item) |
| `c` | Create an item (title, tags, priority, due; `Ctrl+E` writes the body in your editor). In a tag's list, that tag is filled in |
| `e` | Mark done (reopen in the done list; toggle each item in "All") |
| `#` | Move to the trash (restore in the trash list) |
| `s` | Toggle the star |
| `l` | Add or remove tags |
| `b` | Set the due date |
| `r` | Edit the title, tags, priority, due date, star and source in one form |
| `E` | Edit the body in your editor |
| `+` / `-` | Raise / lower the priority |
| `x` | Select the item. Actions then apply to all selected items |
| `*` `a` / `*` `n` | Select all / none |
| `/` | Search (filters the current list as you type) |
| `S` | Change the sort order (priority, due, created, title) |
| `g` `i` / `g` `a` / `g` `d` / `g` `t` | Go to open / all / done / trash |
| `h`, `g` `l`, `Esc` | Go to the home screen |
| `z` | Undo (several steps, while the TUI is open) |
| `?` | Show all keys |
| `q` | Quit (asks for confirmation; `y` or `q` quits) |
| `Ctrl+C` | Quit at once |

### Item

| Key | Action |
| --- | --- |
| `j` / `k`, `↓` / `↑` | Scroll by a line |
| `PgDn` / `Space`, `PgUp` | Scroll by a page |
| `Enter`, `E` | Edit the body in your editor |
| `u` / `Esc` | Back to the list |

`e`, `#`, `s`, `l`, `b`, `r`, `+`, `-` and `z` also work here. URLs in the title, body and source are clickable links in terminals that support them.

### Home

| Key | Action |
| --- | --- |
| `j` / `k` | Move |
| `Enter` / `o` | Open the list |
| `c` | Create an item |
| `+` / `-` | Move the tag under the cursor up / down. The order is saved and also used by `l`, tag completion and `bibou tag ls` |
| `q` / `Esc` | Quit (asks for confirmation) |

The TUI watches the data files and reloads when another process (for example the CLI) changes them, keeping the cursor and the selection.

## Data

Data lives in `~/.bibou/`, or in `$BIBOU_HOME` if it is set.

| File | Content |
| --- | --- |
| `items.jsonl` | Items, one per line |
| `tags.jsonl` | Tag definitions |
| `*.bak` | The previous version of each file (one generation) |
| `*.broken` | Lines that could not be read as JSON, moved out of the main file |
| `.lock` | The lock file used while writing |

Both files are plain UTF-8 JSON Lines that you can read with other tools. To change them, use the CLI so that the lock and the validation are applied. Fields that bibou does not know are kept when it writes the files back.

```json
{"id":42,"title":"2026-12-04 Weekly sync","body":"","tags":["meeting","project-a"],"priority":1,"status":"open","star":false,"due":"2026-12-10","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","deleted_at":null,"source":"notes/mtg/1204.md"}
```

## Claude Code skill

The skill in [skills/bibou](skills/bibou/SKILL.md) teaches Claude Code to import action items from meeting minutes, suggest what to work on next, and show bibou items together with checklists from your documents. It writes only through the CLI and asks before writing.

```sh
mkdir -p ~/.claude/skills
cp -r skills/bibou ~/.claude/skills/
```

## Development

```sh
go vet ./...
go test -race ./...

# Benchmarks with 10,000 items
go test -bench . -benchtime 20x ./internal/bench/
# Timings including process startup, compared with the targets
BIBOU_PERF=1 go test -run Perf -v ./internal/e2e/
# Generate test data
go run ./tools/gendata -dir /tmp/bibou-10k -n 10000
```

Releases are built by GoReleaser when a tag like `v0.1.0` is pushed. The full specification (in Japanese) is in [docs/requirements.md](docs/requirements.md).

## License

[MIT](LICENSE)
