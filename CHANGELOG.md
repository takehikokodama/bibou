# Changelog

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project follows [Semantic Versioning](https://semver.org/). The major version goes up when the data format changes in an incompatible way.

## [Unreleased]

## [0.3.0] - 2026-12-09

### Added

- The TUI home screen shows "完了" (done items) at the bottom.
- Tags can be reordered on the TUI home screen with `+` / `-`. The order is saved as `order` in tags.jsonl and used everywhere tags are listed, including `bibou tag ls`.
- Lists in the TUI show the ID of each item in the first column.

### Fixed

- In TUI input fields, the text being converted by a Japanese input method (IME) now appears where you type, not at the bottom right of the screen. The fields use the terminal's real cursor.

## [0.2.0] - 2026-12-07

### Changed

- Items with the same priority and due date are now listed newest first (by id, descending), in both the TUI and `bibou ls`. Previously they were oldest first.
- In the TUI, creating an item from a tag's list fills in that tag.

### Added

- The TUI shows a breadcrumb from the home screen at the top of every screen.
- Lists of open items in the TUI start with a "＋ 新規作成" (new item) row, where the cursor starts. Press `Enter` on it to create an item.
- Lists in the TUI and tables printed by the CLI show the creation time of each item in the last column.

## [0.1.0] - 2026-12-05

First release.

### Added

- Items (todos and notes) and tags stored as JSON Lines in `~/.bibou/` or `$BIBOU_HOME`. Unknown fields are kept when files are written back.
- CLI: `add`, `ls`, `show`, `edit`, `done`, `reopen`, `pri`, `due`, `star`, `unstar`, `label`, `rm`, `restore`, `tag create|ls|edit|rm` and `import`, with `--json` output and exit codes 0/1/2.
- Flexible due dates: `2026-12-10`, `12/10`, `today`, `tomorrow`, `+3d`, `mon`..`sun`.
- Tag prefixes with a `{date}` variable, added to the title on creation.
- Safe concurrent writes: file lock, atomic replace with fsync, one `.bak` generation, unreadable lines moved to `.broken`.
- TUI with Gmail-like keys: home screen with per-tag lists, item view with scrolling and clickable URLs, creation and edit forms, tag picker, search, sorting, multi-select, multi-step undo, and automatic reload when files change.
- Claude Code skill in `skills/bibou`, sample data in `examples/`.
- Stale temporary files left by a killed write are removed by the next write.
- `bibou edit` can also change tags, priority, due date, star and source.
- Release builds for linux and darwin (amd64, arm64) with GoReleaser.

[Unreleased]: https://github.com/takehikokodama/bibou/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/takehikokodama/bibou/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/takehikokodama/bibou/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/takehikokodama/bibou/releases/tag/v0.1.0
