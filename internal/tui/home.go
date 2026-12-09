package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/takehikokodama/bibou/internal/app"
)

// ホーム：すべて・各タグ・タグなしから、開く一覧を選ぶ画面（決定事項 46）。件数はどれも未完了の項目の数。

// homeEntry はホームの1行。
type homeEntry struct {
	label string
	kind  listKind
	tag   string // kind が kindTag のとき
	color string
	count int
}

// refreshHome はホームの行と件数を作り直す。
func (m *Model) refreshHome() error {
	items, tags, err := m.app.ListWithTags(app.ListParams{Status: "open"})
	if err != nil {
		return err
	}
	m.tags = tags
	entries := []homeEntry{{label: "すべて", kind: kindOpen, count: len(items)}}
	for _, tg := range tags {
		n := 0
		for _, it := range items {
			if slices.Contains(it.Tags, tg.Name) {
				n++
			}
		}
		entries = append(entries, homeEntry{label: tg.Name, kind: kindTag, tag: tg.Name, color: tg.Color, count: n})
	}
	untagged := 0
	for _, it := range items {
		if len(it.Tags) == 0 {
			untagged++
		}
	}
	entries = append(entries, homeEntry{label: "タグなし", kind: kindUntagged, count: untagged})
	// 完了は一番下に、空行をはさんで置く。件数は完了した項目の数（決定事項 62）
	done, err := m.app.List(app.ListParams{Status: "done"})
	if err != nil {
		return err
	}
	entries = append(entries, homeEntry{label: "完了", kind: kindDone, count: len(done)})
	m.home = entries
	m.homeCursor = max(0, min(m.homeCursor, len(m.home)-1))
	return nil
}

// goHome はホームに戻る。検索と選択は解除する。カーソルは前に選んだ行のまま。
func (m *Model) goHome() {
	m.query = ""
	m.search.SetValue("")
	clear(m.selected)
	m.mode = modeHome
	m.reload()
}

// openHomeEntry はホームのカーソルの行の一覧を開く。
func (m *Model) openHomeEntry() {
	if m.homeCursor >= len(m.home) {
		return
	}
	en := m.home[m.homeCursor]
	m.mode = modeList
	m.switchList(en.kind, en.tag)
}

func (m *Model) viewHome() string {
	var lines []string // 「ホーム」はパンくずリストに出る
	w := 0
	for _, en := range m.home {
		w = max(w, displayWidth(en.label))
	}
	for i, en := range m.home {
		if en.kind == kindDone {
			lines = append(lines, "") // 未完了の一覧と、件数の意味が違う完了の間をあける
		}
		label := en.label + strings.Repeat(" ", w-displayWidth(en.label))
		row := fmt.Sprintf("  %s  %6d", label, en.count)
		switch {
		case i == m.homeCursor:
			row = styleCursor.Render(pad(row, min(m.width, displayWidth(row)+2)))
		case en.kind == kindTag:
			if c := tagColor(en.color); c != nil {
				row = "  " + lipgloss.NewStyle().Foreground(c).Render(label) + fmt.Sprintf("  %6d", en.count)
			}
		}
		lines = append(lines, truncate(row, m.width))
	}
	return m.layout(lines)
}

// moveTag はカーソルのタグをホームの並びで1つ上（up）か下へ動かす。タグ以外の行では何もしない（決定事項 63）。
// カーソルは動かしたタグについていく。
func (m *Model) moveTag(up bool) {
	if m.homeCursor >= len(m.home) || m.home[m.homeCursor].kind != kindTag {
		return
	}
	name := m.home[m.homeCursor].tag
	res, err := m.app.MoveTag(name, up)
	if err != nil {
		m.message = errorText(err)
		return
	}
	if res.Undo.Empty() {
		m.message = "変更はありません"
		return
	}
	m.pushUndo(res.Undo)
	dir := "下へ"
	if up {
		dir = "上へ"
	}
	m.message = fmt.Sprintf("タグ %s を%s動かしました%s", name, dir, undoHint)
	m.reload()
	if i := slices.IndexFunc(m.home, func(en homeEntry) bool { return en.kind == kindTag && en.tag == name }); i >= 0 {
		m.homeCursor = i
	}
}
