package tui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/due"
	"github.com/takehikokodama/bibou/internal/model"
)

var (
	styleCursor  = lipgloss.NewStyle().Reverse(true)
	styleStatus  = lipgloss.NewStyle().Reverse(true)
	styleOverdue = lipgloss.NewStyle().Foreground(lipgloss.Red)
	styleFaint   = lipgloss.NewStyle().Faint(true)
	styleBold    = lipgloss.NewStyle().Bold(true)
	styleMessage = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	styleStar    = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
)

var colorNames = map[string]int{"black": 0, "red": 1, "green": 2, "yellow": 3, "blue": 4, "magenta": 5, "cyan": 6, "white": 7}

// tagColor はタグの色（色名、bright- 付きの色名、0〜255 の番号）を返す。なければ nil。
func tagColor(c string) color.Color {
	if c == "" {
		return nil
	}
	bright := strings.HasPrefix(c, "bright-")
	if n, ok := colorNames[strings.TrimPrefix(c, "bright-")]; ok {
		if bright {
			n += 8
		}
		return lipgloss.Color(strconv.Itoa(n))
	}
	if _, err := strconv.Atoi(c); err == nil {
		return lipgloss.Color(c)
	}
	return nil
}

// displayWidth は端末での表示幅を返す（色のエスケープシーケンスは数えない）。
func displayWidth(s string) int { return ansi.StringWidth(s) }

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if displayWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func (m *Model) View() tea.View {
	m.cursorAt = nil
	var body string
	switch m.mode {
	case modeDetail:
		body = m.viewDetail()
	case modeHelp:
		body = m.viewHelp()
	case modeCreate, modeEdit:
		body = m.viewForm()
	case modeLabel:
		body = m.viewPicker("タグの付け外し（スペースで切り替え、Enter で反映、Esc で取り消し）")
	case modeHome:
		body = m.viewHome()
	default:
		body = m.viewList()
	}
	v := tea.NewView(body)
	v.AltScreen = true
	// 入力欄があれば、端末のカーソルをそこに置く（決定事項 60）
	if p := m.cursorAt; p != nil {
		v.Cursor = tea.NewCursor(min(p.X, max(0, m.width-1)), p.Y)
	}
	return v
}

// footer は画面の下に出す行（入力欄・知らせ・状態行）。
func (m *Model) footer() []string {
	var lines []string
	switch m.mode {
	case modeSearch:
		lines = append(lines, m.search.View())
	case modeDue:
		lines = append(lines, m.due.View())
	}
	if m.warning != "" {
		lines = append(lines, styleMessage.Render(truncate(m.warning, m.width)))
	}
	if m.message != "" {
		lines = append(lines, styleMessage.Render(truncate(m.message, m.width)))
	}
	return append(lines, m.statusLine())
}

func (m *Model) statusLine() string {
	if m.mode == modeHome || m.mode == modeCreate && m.formReturn == modeHome {
		return m.fillStatus(" ホーム | Enter で開く | +/- でタグを並べ替え | h でいつでもホームへ | ? でキー一覧")
	}
	parts := []string{kindNames[m.kind]}
	if m.kind == kindTag {
		parts[0] = "タグ: " + m.tag
	}
	parts = append(parts, "並び順: "+sortNames[app.SortKeys[m.sortIdx]], fmt.Sprintf("%d件", len(m.items)))
	if n := len(m.selected); n > 0 {
		parts = append(parts, fmt.Sprintf("%d件選択", n))
	}
	if m.query != "" {
		parts = append(parts, "検索: "+m.query)
	}
	if m.mode == modeDetail {
		// 本文が画面に収まらないときは、見ている位置を出す
		if n, h := len(m.detailLines()), m.detailHeight(); n > h {
			parts = append(parts, fmt.Sprintf("%d–%d / %d行", m.detailOffset+1, min(n, m.detailOffset+h), n))
		}
	}
	parts = append(parts, "? でキー一覧")
	return m.fillStatus(" " + strings.Join(parts, " | "))
}

// fillStatus は状態行を画面の幅いっぱいに反転表示する。
func (m *Model) fillStatus(s string) string {
	s = truncate(s, m.width)
	if pad := m.width - displayWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return styleStatus.Render(s)
}

// headerHeight は画面の上に出す行（パンくずリスト）の数。
const headerHeight = 1

// layout は一番上にパンくずリストを置き、本文の行を画面の高さに収めて、下の行とつなぐ。
func (m *Model) layout(lines []string) string {
	foot := m.footer()
	h := max(1, m.height-len(foot)-headerHeight)
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	// 本文の中のカーソル（フォーム）は本文の行で数えているので、パンくずリストの分ずらす。
	// 下の入力欄（検索・期限）は footer の最初の行
	if m.cursorAt != nil {
		if m.cursorAt.Y < h {
			m.cursorAt.Y += headerHeight
		} else {
			m.cursorAt = nil
		}
	}
	if m.mode == modeSearch {
		m.cursorAt = &tea.Position{X: m.search.CursorX(), Y: headerHeight + h}
	}
	if m.mode == modeDue {
		m.cursorAt = &tea.Position{X: m.due.CursorX(), Y: headerHeight + h}
	}
	out := append([]string{m.breadcrumb()}, lines...)
	return strings.Join(append(out, foot...), "\n")
}

// ---- パンくずリスト（決定事項 58） ----

// breadcrumb はホームから今の画面までの道筋。画面の幅で切る。
func (m *Model) breadcrumb() string {
	return styleBold.Render(truncate(strings.Join(m.crumbs(m.mode), " › "), m.width))
}

// crumbs は画面 md のパンくずリストの各段。
func (m *Model) crumbs(md mode) []string {
	switch md {
	case modeHome:
		return []string{"ホーム"}
	case modeDetail:
		return append(m.crumbs(modeList), m.itemCrumb(m.detailID))
	case modeHelp:
		return append(m.crumbs(m.helpReturn), "キー一覧")
	case modeCreate:
		return append(m.crumbs(m.formReturn), "新規作成")
	case modeEdit:
		c := m.crumbs(m.formReturn)
		if m.formReturn != modeDetail {
			c = append(c, m.itemCrumb(m.form.editID))
		}
		return append(c, "編集")
	case modeDue:
		return m.crumbs(m.underlying())
	case modeLabel:
		return append(m.crumbs(m.underlying()), "タグの付け外し")
	}
	return []string{"ホーム", m.listLabel()} // 一覧と検索
}

// underlying は、期限やタグの入力を開いている画面（詳細画面か一覧）。
func (m *Model) underlying() mode {
	if m.fromDetail {
		return modeDetail
	}
	return modeList
}

// listLabel はパンくずリストでの一覧の名前。ホームの行と同じ名前にする。
func (m *Model) listLabel() string {
	switch m.kind {
	case kindOpen:
		return "すべて"
	case kindAll:
		return "すべて（完了を含む）"
	case kindTag:
		return m.tag
	}
	return kindNames[m.kind]
}

func (m *Model) itemCrumb(id int64) string {
	if i := m.indexOf(id); i >= 0 {
		return fmt.Sprintf("#%d %s", id, m.items[i].Title)
	}
	return fmt.Sprintf("#%d", id)
}

func (m *Model) viewList() string {
	foot := len(m.footer())
	h := max(1, m.height-foot-headerHeight)
	// 表示する行。新規作成の行があれば先頭に1行足す（決定事項 59）。offset と cur は表示する行で数える
	top := 0
	if m.hasNewRow() {
		top = 1
	}
	n := len(m.items) + top
	cur := m.cursor + top
	// カーソルが見える範囲に表示を動かす
	if cur < m.offset {
		m.offset = cur
	}
	if cur >= m.offset+h {
		m.offset = cur - h + 1
	}
	m.offset = max(0, min(m.offset, max(0, n-h)))

	var lines []string
	if n == 0 {
		lines = append(lines, styleFaint.Render("  項目はありません（c で新規作成）"))
	}
	today := due.Format(m.app.Now())
	end := min(n, m.offset+h)
	first := max(0, m.offset-top)
	cols := m.columns(m.items[first:max(first, end-top)])
	for d := m.offset; d < end; d++ {
		if d < top {
			lines = append(lines, m.newRow(cur == d, cols))
			continue
		}
		lines = append(lines, m.row(m.items[d-top], d == cur, today, cols))
	}
	return m.layout(lines)
}

// newRow は一覧の先頭の「＋ 新規作成」の行。タイトルの列にそろえる。
func (m *Model) newRow(cursor bool, c columnWidths) string {
	s := truncate(strings.Repeat(" ", c.titleStart())+"＋ 新規作成", m.width)
	if cursor {
		return styleCursor.Render(pad(s, m.width))
	}
	return styleFaint.Render(s)
}

// columnWidths は一覧の列の幅。表示している行の中で揃える。
type columnWidths struct {
	id, title, tags, due, created int
}

// rowFixed は、選択の印・スター・優先度とその前後の空白の幅（" ● ★ 1 "）。左端の ID の列（c.id+1）は含めない。
const rowFixed = 7

// titleStart は、行の左端からタイトルの列までの幅。
func (c columnWidths) titleStart() int { return c.id + 1 + rowFixed }

// createdFormat は一覧の作成日時の形。createdWidth はその幅。
const (
	createdFormat = "2006-01-02 15:04"
	createdWidth  = len(createdFormat)
)

// minTitleWithCreated より狭いタイトルしか残らないときは、作成日時を出さない（決定事項 57）。
const minTitleWithCreated = 20

// columns は表示する行から列の幅を決める。期限・作成日時とタグの幅を先に取り（タグは残りの3分の1まで）、残りをタイトルに使う。
// 作成日時を入れるとタイトルが狭くなりすぎるときは、作成日時を出さない。
func (m *Model) columns(items []*model.Item) columnWidths {
	var c columnWidths
	// ID の桁は、スクロールしても変わらないよう、一覧のすべての項目で一番大きい ID にそろえる（決定事項 61）
	for _, it := range m.items {
		c.id = max(c.id, len(strconv.FormatInt(it.ID, 10)))
	}
	tagsW := 0
	for _, it := range items {
		if it.Due != "" {
			c.due = max(c.due, displayWidth(it.Due))
		}
		tagsW = max(tagsW, displayWidth(strings.Join(it.Tags, ",")))
	}
	fit := func(created int) {
		rest := m.width - c.titleStart()
		if c.due > 0 {
			rest -= c.due + 1
		}
		if created > 0 {
			rest -= created + 1
		}
		c.created = created
		c.tags = min(tagsW, max(0, rest/3))
		if c.tags > 0 {
			rest -= c.tags + 1
		}
		c.title = max(4, rest)
	}
	fit(createdWidth)
	if c.title < minTitleWithCreated {
		fit(0)
	}
	return c
}

func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-displayWidth(s)))
}

// row は一覧の1行。左から ID・選択の印・スター・優先度・タイトル・タグ・期限・作成日時。
func (m *Model) row(it *model.Item, cursor bool, today string, c columnWidths) string {
	sel := " "
	if m.selected[it.ID] {
		sel = "●"
	}
	star := " "
	if it.Star {
		star = "★"
		if !cursor {
			star = styleStar.Render(star)
		}
	}
	pri := "-"
	if it.Priority != 0 {
		pri = strconv.Itoa(it.Priority)
	}

	id := strconv.FormatInt(it.ID, 10)
	id = strings.Repeat(" ", max(0, c.id-len(id))) + id // 右そろえ
	if !cursor {
		id = styleFaint.Render(id)
	}
	line := " " + id + " " + sel + " " + star + " " + pri + " " + pad(truncate(it.Title, c.title), c.title)
	if c.tags > 0 {
		tagsPlain := strings.Join(it.Tags, ",")
		tags := truncate(tagsPlain, c.tags)
		if tags == tagsPlain && !cursor {
			var parts []string
			for _, name := range it.Tags {
				parts = append(parts, m.renderTag(name, false))
			}
			tags = strings.Join(parts, ",")
		}
		line += " " + tags + strings.Repeat(" ", max(0, c.tags-displayWidth(tagsPlain)))
	}
	if c.due > 0 {
		d := it.Due
		if it.Due < today && it.Status == model.StatusOpen && !cursor {
			d = styleOverdue.Render(d) // 期限切れは赤
		}
		line += " " + d + strings.Repeat(" ", max(0, c.due-displayWidth(it.Due)))
	}
	if c.created > 0 {
		line += " " + it.Created.Format(createdFormat)
	}
	if it.Status == model.StatusDone && m.kind != kindDone && !cursor {
		line = styleFaint.Render(ansi.Strip(line)) // 未完了と混ざる一覧では、完了を薄く出す
	}
	line = truncate(line, m.width)
	if cursor {
		return styleCursor.Render(pad(ansi.Strip(line), m.width))
	}
	return line
}

func (m *Model) renderTag(name string, plain bool) string {
	if plain {
		return name
	}
	for _, tg := range m.tags {
		if tg.Name == name {
			if c := tagColor(tg.Color); c != nil {
				return lipgloss.NewStyle().Foreground(c).Render(name)
			}
		}
	}
	return name
}

var priorityNames = map[int]string{0: "なし", 1: "1（高）", 2: "2（中）", 3: "3（低）"}

// detailLines は詳細画面のすべての行（画面の幅で折り返したもの）を返す。項目がなければ nil。
// タイトル・本文・source の URL はリンクにする（決定事項 50）。
func (m *Model) detailLines() []string {
	it := m.detailItem()
	if it == nil {
		return nil
	}
	status := "未完了"
	if it.Status == model.StatusDone {
		status = "完了"
	}
	if it.Deleted() {
		status += "（削除済み）"
	}
	star := "なし"
	if it.Star {
		star = "★"
	}
	var tags []string
	for _, n := range it.Tags {
		tags = append(tags, m.renderTag(n, false))
	}
	dueText := "なし"
	if it.Due != "" {
		dueText = it.Due
		if it.Due < due.Format(m.app.Now()) && it.Status == model.StatusOpen {
			dueText = styleOverdue.Render(it.Due + "（期限切れ）")
		}
	}
	var lines []string
	for _, l := range wrapLinked(fmt.Sprintf("#%d %s", it.ID, it.Title), m.width) {
		lines = append(lines, ansi.SGR(ansi.AttrBold)+l+ansi.SGR(ansi.AttrNormalIntensity))
	}
	lines = append(lines, m.wrap([]string{
		"",
		"状態      " + status,
		"優先度    " + priorityNames[it.Priority],
		"スター    " + star,
		"タグ      " + strings.Join(tags, ", "),
		"期限      " + dueText,
		"作成      " + it.Created.Format("2006-01-02 15:04"),
		"更新      " + it.Updated.Format("2006-01-02 15:04"),
	})...)
	if it.Source != "" {
		lines = append(lines, wrapLinked("source    "+it.Source, m.width)...)
	}
	lines = append(lines, styleFaint.Render(strings.Repeat("─", max(1, min(m.width, 40)))))
	if it.Body == "" {
		lines = append(lines, styleFaint.Render("（本文なし。Enter か E で編集）"))
	} else {
		for _, l := range strings.Split(it.Body, "\n") {
			lines = append(lines, wrapLinked(l, m.width)...)
		}
	}
	return lines
}

// detailHeight は詳細画面で本文などに使える行数。
func (m *Model) detailHeight() int { return max(1, m.height-m.footerHeight()-headerHeight) }

// footerHeight は画面の下に出す行の数（footer と同じ数え方。状態行の中身は作らない）。
func (m *Model) footerHeight() int {
	n := 1 // 状態行
	if m.mode == modeSearch || m.mode == modeDue {
		n++
	}
	if m.warning != "" {
		n++
	}
	if m.message != "" {
		n++
	}
	return n
}

// maxDetailOffset はスクロールできる最大の位置。
func (m *Model) maxDetailOffset() int {
	return max(0, len(m.detailLines())-m.detailHeight())
}

// scrollDetail は詳細画面を d 行スクロールする。端ではそれ以上動かない（決定事項 49）。
func (m *Model) scrollDetail(d int) {
	m.detailOffset = max(0, min(m.detailOffset+d, m.maxDetailOffset()))
}

func (m *Model) viewDetail() string {
	lines := m.detailLines()
	m.detailOffset = max(0, min(m.detailOffset, m.maxDetailOffset()))
	return m.layout(lines[min(m.detailOffset, len(lines)):])
}

// wrap は画面の幅を超える行を折り返す。
func (m *Model) wrap(lines []string) []string {
	var out []string
	for _, l := range lines {
		if displayWidth(l) <= m.width {
			out = append(out, l)
			continue
		}
		out = append(out, strings.Split(ansi.Hardwrap(l, m.width, true), "\n")...)
	}
	return out
}

var helpRows = [][2]string{
	{"j / k", "下へ／上へ移動"},
	{"o / Enter", "詳細を開く（先頭の「＋ 新規作成」の行では新規作成）"},
	{"u", "一覧に戻る"},
	{"c", "新規作成"},
	{"e", "完了にする（完了一覧では未完了に戻す）"},
	{"#", "削除の印を付ける（削除済み一覧では復元）"},
	{"s", "スターの切り替え"},
	{"l", "タグの付け外し"},
	{"b", "期限の設定"},
	{"x", "選択の切り替え"},
	{"* → a / * → n", "すべて選択／選択解除"},
	{"/", "検索（Enter で確定、Esc で解除）"},
	{"g → i", "未完了一覧へ"},
	{"g → a", "すべての一覧へ"},
	{"g → d", "完了一覧へ"},
	{"g → t", "削除済み一覧へ"},
	{"h / g → l", "ホーム（すべて・タグ・タグなしから一覧を選ぶ）"},
	{"Esc", "詳細画面では一覧へ、一覧ではホームへ、ホームでは終了（q と同じ）"},
	{"z", "直前の操作を元に戻す"},
	{"+ / -", "優先度を上げる／下げる（ホームではタグの行を上へ／下へ動かす）"},
	{"S", "並び順を切り替える"},
	{"r", "タイトル・タグ・優先度・期限・スター・source を編集する"},
	{"E", "本文を $EDITOR で編集する（詳細画面では Enter でも）"},
	{"j / k, PgDn / PgUp", "詳細画面で本文をスクロールする（スペースでも1画面進む）"},
	{"?", "キー一覧（Esc で閉じる）"},
	{"q", "終了（y で確定。Ctrl+C はすぐに終了）"},
}

func (m *Model) viewHelp() string {
	var lines []string // 「キー一覧」はパンくずリストに出る
	for _, r := range helpRows {
		k := r[0] + strings.Repeat(" ", max(1, 16-displayWidth(r[0])))
		lines = append(lines, truncate("  "+k+r[1], m.width))
	}
	return m.layout(lines)
}

func (m *Model) viewForm() string {
	f := &m.form
	// 「新規作成」「編集」はパンくずリストに出る
	var lines []string
	if f.editID != 0 {
		lines = append(lines, styleFaint.Render(truncate("  本文は E か詳細画面の Enter で編集します", m.width)), "")
	}
	for i := range f.fields {
		label := fieldLabels[i] + strings.Repeat(" ", max(1, 10-displayWidth(fieldLabels[i])))
		mark := "  "
		if i == f.focus {
			mark = "> "
		}
		value := f.fields[i].View()
		if i == fieldStar {
			value = "なし"
			if f.star {
				value = "★"
			}
			if i == f.focus {
				value = styleCursor.Render(value) + styleFaint.Render("  スペースで切り替え")
			}
		}
		if i == f.focus && i != fieldStar {
			m.cursorAt = &tea.Position{X: displayWidth(mark+label) + f.fields[i].CursorX(), Y: len(lines)}
		}
		lines = append(lines, truncate(mark+label+value, m.width))
	}
	help := "  Enter: 保存  ↑/↓: 項目の移動  Tab: タグの補完  Esc: 取り消し"
	if f.editID == 0 {
		body := "なし"
		if f.body != "" {
			body = fmt.Sprintf("%d行", strings.Count(f.body, "\n")+1)
		}
		lines = append(lines, "  本文      "+body)
		help = "  Enter: 作成  ↑/↓: 項目の移動  Tab: タグの補完  Ctrl+E: 本文をエディタで書く  Esc: 取り消し"
	}
	if f.hint != "" {
		lines = append(lines, "", styleFaint.Render(truncate("  "+f.hint, m.width)))
	}
	lines = append(lines, "", styleFaint.Render(truncate(help, m.width)))
	return m.layout(lines)
}

func (m *Model) viewPicker(title string) string {
	lines := []string{styleBold.Render(truncate(title, m.width)), ""}
	p := &m.picker
	for i, tg := range p.tags {
		s := "  " + stateMark(p.states[i]) + " " + tg.Name
		if tg.Description != "" {
			s += "  " + tg.Description
		}
		s = truncate(s, m.width)
		if i == p.cursor {
			s = styleCursor.Render(s)
		}
		lines = append(lines, s)
	}
	return m.layout(lines)
}
