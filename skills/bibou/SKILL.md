---
name: bibou
description: Manage the user's todos and notes in bibou, a local CLI/TUI todo and memo tool. Use when the user asks to import action items from meeting minutes, to suggest what to work on next, to show bibou items together with checklists from project documents, or otherwise to read or update their bibou items and tags.
---

# bibou

bibou keeps todos and notes as "items" in local JSON Lines files (`~/.bibou/`, or `$BIBOU_HOME`).
The app has no AI features. You do the judgment; the app is a fast, strict store that you drive through its CLI.

## Rules

- **Write only through the CLI.** Never edit `items.jsonl` or `tags.jsonl` directly. The CLI takes a file lock and validates input; direct edits can lose concurrent changes from the TUI.
- **Read with `bibou ls --json`** (JSON Lines, one item per line). Use `bibou show <id> --json` for a single item and `bibou tag ls --json` for tags.
- **Ask before creating tags.** Only registered tags can be used. If a new tag seems useful, propose its name, description and color, and run `bibou tag create` only after the user agrees.
- **Ask before writing.** Show what you are about to add or change, and run the command only after the user approves.
- Pass `--json` to every command whose output you parse. Exit codes: `0` success, `1` invalid input (unknown id, unregistered tag, bad date), `2` file error (including a lock timeout; retry once).

## Data you will see

`bibou ls --json` prints one object per line:

```json
{"id":1,"title":"Review the estimate for project A","body":"","tags":["work","project-a"],"priority":1,"status":"open","star":false,"due":"2026-12-10","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","deleted_at":null,"source":"notes/mtg/1204.md"}
```

- `priority`: 1 = high, 2 = medium, 3 = low, 0 = none
- `status`: `open` or `done`; `deleted_at` is set when the item is in the trash
- `source`: where the item came from (for example the path of the minutes). Use it to detect duplicates
- Without options, `ls` lists open items only. Useful options: `--status open|done|deleted|all`, `-t <tag>`, `-q <text>`, `--due today|week|overdue`, `--star`, `--sort pri|due|created|title`

`bibou tag ls --json` prints tags with their usage count:

```json
{"name":"meeting","description":"Meetings and minutes","color":"yellow","prefix":"{date} ","count":12}
```

Read each tag's `description`: it explains what the tag is for, so you can choose tags for new items.

## Commands for writing

| Purpose | Command |
| --- | --- |
| Add many items at once | `bibou import --json < items.jsonl` (see below) |
| Add one item | `bibou add "<title>" -t tag1,tag2 -p 0-3 -d <due> -b "<body>" --json` |
| Set priority | `bibou pri <id> <0-3> --json` |
| Set or clear the due date | `bibou due <id> <date or none> --json` |
| Mark done / reopen | `bibou done <id...> --json` / `bibou reopen <id...> --json` |
| Add / remove tags | `bibou label <id> +tag -tag --json` |
| Edit several fields at once | `bibou edit <id> --title "<title>" -b "<body>" -t tag1,tag2 -p 0-3 -d <due or none> --star\|--no-star --source "<text>" --json` (give only the fields to change; `-t` replaces all tags) |
| Move to trash / restore | `bibou rm <id...> --json` / `bibou restore <id...> --json` |
| Create a tag (after the user agrees) | `bibou tag create <name> -d "<description>" --color <color> --json` |

Due dates for `add` and `due` accept `2026-12-10`, `12/10`, `today`, `tomorrow`, `+3d` and `mon`..`sun`.

### `bibou import`

Reads JSON Lines from stdin. Accepted fields: `title` (required), `body`, `tags`, `priority`, `due`, `source`, `star`.

```json
{"title":"Send the test plan to the team","tags":["work","project-b"],"priority":2,"due":"2026-12-15","source":"notes/mtg/1204.md"}
```

- `due` must be `YYYY-MM-DD`. Convert relative dates ("by Friday") yourself before importing.
- `id`, `created`, `updated` and `status` are decided by the app and ignored. Any other field makes the line invalid.
- Tag prefixes are **not** applied on import. If the title should start with a date (for example meeting items), write it into the title yourself: `"2026-12-04 Weekly sync"`.
- If any line is invalid, nothing is imported. The error lists each bad line:
  `{"error":"1行が不正なため取り込みませんでした","lines":[{"line":3,"error":"未登録のタグです: wrk（候補: work）"}]}`
  (messages are in Japanese). Fix the lines and run again.
- Run with `--dry-run --json` first to check the input without writing.

## Workflows

### 1. Import action items from meeting minutes

1. Read the minutes the user points to and extract concrete action items (who does what, by when).
2. Run `bibou tag ls --json` and choose tags for each item from the tag descriptions. Set `source` to the path of the minutes.
3. Run `bibou ls --status all --json` and look for possible duplicates: items with the same `source`, or with a similar title. Mark them as duplicate candidates instead of adding them silently.
4. Show the user a table of the candidates (title, tags, priority, due, duplicate notes). Adjust it as they say.
5. After the user approves, write the approved items to a temporary JSONL file, run `bibou import --dry-run --json < file`, then `bibou import --json < file`. Report how many items were added.

### 2. Suggest what to work on next

1. Run `bibou ls --json` (open items). Add `--due week` or `-t <tag>` if the user narrows the scope.
2. Compare the items with the current project's documents, the tag descriptions and the due dates.
3. Suggest a short list of items to do now, each with a one-line reason (deadline, blocks other work, matches the current project, and so on).
4. Only if the user agrees, write the changes back, for example `bibou pri <id> 1 --json` or `bibou due <id> <date> --json`.

### 3. Show bibou items together with checklists from documents

1. Read the Markdown files in the project and collect unchecked items such as `- [ ] …`.
2. Run `bibou ls --json`.
3. Show one combined list. For every entry, show where it comes from (`bibou #<id>` or `<file>:<line>`), and point out entries that look like the same task.
4. Ask the user whether to import any of the document items into bibou. If yes, follow the import steps above, with `source` set to the file path.
