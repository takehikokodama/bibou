// Package tui は bibou の TUI（Bubble Tea）。キー操作はすべてロジック層（app）の関数を呼ぶ。
package tui

import (
	"fmt"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/editor"
	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

// mode は今の画面（入力欄を含む）。
type mode int

const (
	modeList mode = iota
	modeDetail
	modeHelp
	modeSearch
	modeCreate
	modeLabel
	modeDue
	modeHome
	modeEdit
)

// listKind は一覧の種類。
type listKind int

const (
	kindOpen listKind = iota
	kindAll
	kindDone
	kindDeleted
	kindTag
	kindUntagged
)

var kindNames = map[listKind]string{
	kindOpen: "未完了", kindAll: "すべて", kindDone: "完了", kindDeleted: "削除済み", kindTag: "タグ", kindUntagged: "タグなし",
}

var sortNames = map[string]string{"pri": "優先度", "due": "期限", "created": "作成日", "title": "タイトル"}

// reloadMsg はファイルが変わったので読み直すことを表す。
type reloadMsg struct{}

// editorDoneMsg はエディタが閉じたことを表す。
type editorDoneMsg struct {
	path string
	err  error
	// forForm なら新規作成のフォームの本文、そうでなければ ids[0] の項目の本文を書き換える。
	forForm bool
	id      int64
}

// Model は TUI の状態。
type Model struct {
	app           *app.App
	width, height int
	keys          keyState
	mode          mode
	helpReturn    mode // ヘルプを閉じたときに戻る画面
	fromDetail    bool // 入力欄を詳細画面から開いた
	confirmQuit   bool // q を押して、終了の確認を待っている
	formReturn    mode // 新規作成のフォームを閉じたときに戻る画面

	home       []homeEntry
	homeCursor int

	kind         listKind
	tag          string // kindTag のときのタグ
	query        string // 検索語（今の一覧を絞り込む）
	sortIdx      int    // app.SortKeys の添字
	base         []*model.Item
	items        []*model.Item // base を query で絞り込んだもの。画面に出す一覧
	tags         []*model.Tag  // 名前順
	cursor       int
	offset       int // 一覧の表示を始める行
	selected     map[int64]bool
	detailID     int64
	detailOffset int // 詳細画面のスクロールの位置（行）

	undo    []*app.Undo
	message string // 状態行に出す知らせ
	warning string // 読めない行があったときの警告

	search  lineInput
	due     lineInput
	targets []int64 // タグの付け外し・期限の入力の対象
	form    itemForm
	picker  picker

	// execEditor はエディタで path を開くコマンドを作る。テストでは差し替える。
	execEditor func(path string, done func(error) tea.Msg) tea.Cmd

	// cursorAt は、描いている画面で端末のカーソルを置く位置。入力欄がなければ nil。View のたびに作り直す
	cursorAt *tea.Position
}

func newModel(a *app.App) (*Model, error) {
	m := &Model{
		app:      a,
		selected: map[int64]bool{},
		search:   newInput("/"),
		due:      newInput("期限: "),
		execEditor: func(path string, done func(error) tea.Msg) tea.Cmd {
			return tea.ExecProcess(editor.Command(path), done)
		},
		width: 80, height: 24,
		mode: modeHome, // 起動するとホーム（決定事項 46）
	}
	m.due.Placeholder = "2026-12-10 / 12/10 / today / tomorrow / +3d / mon〜sun / none"
	a.Warn = m.warn
	if err := m.refresh(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Model) warn(w store.Warning) {
	m.warning = fmt.Sprintf("%s の %d行目が読めません（書き込むと .broken に退避されます）", w.File, w.Line)
}

func (m *Model) Init() tea.Cmd { return nil }

// ---- 一覧 ----

func (m *Model) listParams() app.ListParams {
	p := app.ListParams{Sort: app.SortKeys[m.sortIdx]}
	switch m.kind {
	case kindOpen:
		p.Status = "open"
	case kindAll:
		p.Status = "all"
	case kindDone:
		p.Status = "done"
	case kindDeleted:
		p.Status = "deleted"
	case kindTag:
		p.Status, p.Tag = "open", m.tag // タグで絞り込むのは未完了だけ（決定事項 35）
	case kindUntagged:
		p.Status, p.NoTag = "open", true
	}
	return p
}

// refresh はファイルを読み直して一覧を作り直す。カーソルと選択はできるだけ保つ。
// ホームを開いているときは、ホームの件数を作り直す。
func (m *Model) refresh() error {
	m.warning = ""
	if m.mode == modeHome {
		return m.refreshHome()
	}
	items, tags, err := m.app.ListWithTags(m.listParams())
	if err != nil {
		return err
	}
	m.base, m.tags = items, tags
	m.applyFilter()
	return nil
}

// applyFilter は base を検索語で絞り込んで items を作る。
// カーソルの項目が残っていればその項目に、なければ同じ位置に置く。選択は残っている項目だけ保つ。
func (m *Model) applyFilter() {
	var curID int64
	if it := m.current(); it != nil {
		curID = it.ID
	}
	m.items = m.items[:0:0]
	for _, it := range m.base {
		if m.query == "" || app.MatchQuery(it, m.query) {
			m.items = append(m.items, it)
		}
	}
	if i := m.indexOf(curID); i >= 0 {
		m.cursor = i
	}
	m.cursor = max(m.minCursor(), min(m.cursor, len(m.items)-1))
	visible := map[int64]bool{}
	for _, it := range m.items {
		visible[it.ID] = true
	}
	for id := range m.selected {
		if !visible[id] {
			delete(m.selected, id)
		}
	}
}

func (m *Model) indexOf(id int64) int {
	if id == 0 {
		return -1
	}
	return slices.IndexFunc(m.items, func(it *model.Item) bool { return it.ID == id })
}

// hasNewRow は、一覧の先頭に「＋ 新規作成」の行を出すかどうか（決定事項 59）。
// 作った項目がそのまま出る未完了の一覧（すべて・タグ・タグなし）だけに出す。
func (m *Model) hasNewRow() bool {
	return m.kind == kindOpen || m.kind == kindTag || m.kind == kindUntagged
}

// minCursor はカーソルの上の端。新規作成の行があれば -1（その行）、なければ 0。
func (m *Model) minCursor() int {
	if m.hasNewRow() {
		return -1
	}
	return 0
}

// onNewRow はカーソルが「＋ 新規作成」の行にあるかどうか。
func (m *Model) onNewRow() bool { return m.hasNewRow() && m.cursor < 0 }

// current はカーソルの項目を返す。一覧が空か、カーソルが新規作成の行にあれば nil。
func (m *Model) current() *model.Item {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return nil
	}
	return m.items[m.cursor]
}

func (m *Model) detailItem() *model.Item {
	if i := m.indexOf(m.detailID); i >= 0 {
		return m.items[i]
	}
	return nil
}

// targetIDs は操作の対象（決定事項 43）。詳細画面では表示している項目、一覧では選択した項目か、なければカーソルの項目。
func (m *Model) targetIDs() []int64 {
	if m.mode == modeDetail {
		if m.detailItem() != nil {
			return []int64{m.detailID}
		}
		return nil
	}
	var ids []int64
	for _, it := range m.items {
		if m.selected[it.ID] {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		if it := m.current(); it != nil {
			ids = []int64{it.ID}
		}
	}
	return ids
}

func (m *Model) switchList(k listKind, tag string) {
	m.kind, m.tag = k, tag
	m.query = ""
	m.search.SetValue("")
	m.cursor, m.offset = m.minCursor(), 0 // 新規作成の行があれば、そこから始める
	clear(m.selected)
	m.reload()
}

// reload は読み直し、失敗したら状態行に出す。
func (m *Model) reload() {
	if err := m.refresh(); err != nil {
		m.message = errorText(err)
	}
}

func errorText(err error) string {
	return "エラー: " + err.Error()
}

// ---- 更新 ----

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case reloadMsg:
		m.reload()
		m.afterChange()
		return m, nil
	case editorDoneMsg:
		return m, m.editorDone(msg)
	case tea.KeyPressMsg:
		return m, m.handleKey(msg)
	case tea.PasteMsg:
		m.paste(msg)
		return m, nil
	}
	return m, nil
}

// paste は端末からの貼り付けを、開いている入力欄に渡す。入力欄がなければ何もしない。
func (m *Model) paste(msg tea.PasteMsg) {
	switch m.mode {
	case modeSearch:
		m.search.Update(msg)
		m.query = m.search.Value()
		m.applyFilter()
	case modeDue:
		m.due.Update(msg)
	case modeCreate, modeEdit:
		if m.form.focus != fieldStar {
			m.form.fields[m.form.focus].Update(msg)
		}
	}
}

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch m.mode {
	case modeSearch:
		return m.searchKey(msg)
	case modeCreate, modeEdit:
		return m.formKey(msg)
	case modeLabel:
		return m.labelKey(key)
	case modeDue:
		return m.dueKey(msg)
	}

	scr := screenList
	switch m.mode {
	case modeDetail:
		scr = screenDetail
	case modeHelp:
		scr = screenHelp
	case modeHome:
		scr = screenHome
	}
	if key == "ctrl+c" {
		return tea.Quit
	}
	// 終了の確認中：y か、もう一度 q で終了する。それ以外のキーは取り消すだけ（決定事項 41）
	if m.confirmQuit {
		m.confirmQuit = false
		m.message = ""
		m.keys = keyState{}
		if key == "y" || key == "q" {
			return tea.Quit
		}
		return nil
	}
	act := m.keys.resolve(scr, key)
	if act != actNone {
		m.message = ""
	}
	return m.do(act)
}

func (m *Model) do(act action) tea.Cmd {
	switch act {
	case actQuit:
		m.confirmQuit = true
		m.message = "終了しますか？ (y/n)"
	case actPageDown:
		m.scrollDetail(m.detailHeight() - 1)
	case actPageUp:
		m.scrollDetail(-(m.detailHeight() - 1))
	case actDown:
		if m.mode == modeDetail {
			m.scrollDetail(1)
			return nil
		}
		if m.mode == modeHome {
			m.homeCursor = min(m.homeCursor+1, len(m.home)-1)
			return nil
		}
		m.cursor = min(m.cursor+1, len(m.items)-1)
		m.cursor = max(m.cursor, m.minCursor())
	case actUp:
		if m.mode == modeDetail {
			m.scrollDetail(-1)
			return nil
		}
		if m.mode == modeHome {
			m.homeCursor = max(m.homeCursor-1, 0)
			return nil
		}
		m.cursor = max(m.cursor-1, m.minCursor())
	case actOpen:
		if m.mode == modeHome {
			m.openHomeEntry()
			return nil
		}
		if m.mode == modeList && m.onNewRow() {
			return m.do(actCreate)
		}
		if it := m.current(); it != nil {
			m.detailID = it.ID
			m.detailOffset = 0
			m.mode = modeDetail
		}
	case actBack:
		if m.mode == modeHelp {
			m.mode = m.helpReturn
			m.helpReturn = modeList
		} else {
			m.mode = modeList
		}
	case actHelp:
		m.helpReturn = m.mode
		m.mode = modeHelp
	case actSelect:
		if it := m.current(); it != nil {
			if m.selected[it.ID] {
				delete(m.selected, it.ID)
			} else {
				m.selected[it.ID] = true
			}
		}
	case actSelectAll:
		for _, it := range m.items {
			m.selected[it.ID] = true
		}
	case actSelectNone:
		clear(m.selected)
	case actGoOpen:
		m.mode = modeList
		m.switchList(kindOpen, "")
	case actGoAll:
		m.mode = modeList
		m.switchList(kindAll, "")
	case actGoDone:
		m.mode = modeList
		m.switchList(kindDone, "")
	case actGoDeleted:
		m.mode = modeList
		m.switchList(kindDeleted, "")
	case actHome:
		m.goHome()
	case actSort:
		m.sortIdx = (m.sortIdx + 1) % len(app.SortKeys)
		app.SortItems(m.base, app.SortKeys[m.sortIdx], false)
		m.applyFilter()
	case actSearch:
		m.search.SetValue(m.query)
		m.search.CursorEnd()
		m.mode = modeSearch
		return m.search.Focus()
	case actCreate:
		m.form = newCreateForm(m.tags)
		// タグの一覧からなら、そのタグをはじめから入れておく（決定事項 56）。ホームは一覧を選ぶ画面なので入れない
		if m.mode != modeHome && m.kind == kindTag {
			m.form.fields[fieldTags].SetValue(m.tag)
		}
		m.formReturn = m.mode
		m.mode = modeCreate
		return m.form.focusCmd()
	case actUndo:
		m.doUndo()
	case actDone:
		m.apply(m.app.ToggleDone, describeDone)
	case actDelete:
		if m.kind == kindDeleted {
			m.apply(m.app.Restore, describeRestore) // 削除済み一覧では復元（決定事項 20）
		} else {
			m.apply(m.app.Remove, describeRemove)
		}
	case actStar:
		m.apply(m.app.ToggleStar, describeStar)
	case actPriUp:
		if m.mode == modeHome {
			m.moveTag(true)
			return nil
		}
		m.apply(func(ids ...int64) (*app.Result, error) { return m.app.StepPriority(true, ids...) }, describePriority(true))
	case actPriDown:
		if m.mode == modeHome {
			m.moveTag(false)
			return nil
		}
		m.apply(func(ids ...int64) (*app.Result, error) { return m.app.StepPriority(false, ids...) }, describePriority(false))
	case actLabel:
		return m.openLabel()
	case actDue:
		ids := m.targetIDs()
		if len(ids) == 0 {
			return nil
		}
		m.targets = ids
		m.due.SetValue("")
		m.rememberDetail()
		m.mode = modeDue
		return m.due.Focus()
	case actEditBody:
		return m.editBody()
	case actEditFields:
		return m.openEditForm()
	}
	return nil
}

// apply は対象の項目に op を適用し、元に戻すための情報を積んで、何をしたかを状態行に出す。
func (m *Model) apply(op func(ids ...int64) (*app.Result, error), describe describer) {
	ids := m.targetIDs()
	if len(ids) == 0 {
		return
	}
	m.applyTo(ids, op, describe)
}

func (m *Model) applyTo(ids []int64, op func(ids ...int64) (*app.Result, error), describe describer) bool {
	res, err := op(ids...)
	if err != nil {
		m.message = errorText(err)
		return false
	}
	if res.Undo.Empty() {
		m.message = "変更はありません" // 戻すものがないので z の対象にしない
	} else {
		m.pushUndo(res.Undo)
		m.message = describe(res.Items) + undoHint
	}
	if m.mode != modeDetail {
		clear(m.selected)
	}
	m.reload()
	m.afterChange()
	return true
}

func (m *Model) pushUndo(u *app.Undo) {
	if !u.Empty() {
		m.undo = append(m.undo, u)
	}
}

// afterChange は、詳細画面の項目が今の一覧から外れたら一覧に戻る（決定事項 33）。
func (m *Model) afterChange() {
	if m.mode == modeDetail && m.detailItem() == nil {
		m.mode = modeList
	}
}

func (m *Model) doUndo() {
	if len(m.undo) == 0 {
		m.message = "元に戻す操作はありません"
		return
	}
	u := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	if _, err := m.app.Undo(u); err != nil {
		m.message = errorText(err)
		return
	}
	m.message = "元に戻しました"
	m.reload()
	m.afterChange()
}

// ---- 検索 ----

func (m *Model) searchKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "enter":
		m.search.Blur()
		m.mode = modeList
		return nil
	case "esc":
		m.search.Blur()
		m.search.SetValue("")
		m.query = ""
		m.applyFilter()
		m.mode = modeList
		return nil
	case "ctrl+c":
		return tea.Quit
	}
	m.search.Update(msg)
	if m.query != m.search.Value() {
		m.query = m.search.Value()
		m.applyFilter()
	}
	return nil
}

// ---- 期限 ----

func (m *Model) dueKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "enter":
		v := strings.TrimSpace(m.due.Value())
		if v == "" {
			m.closeDue()
			return nil
		}
		if m.applyTo(m.targets, func(ids ...int64) (*app.Result, error) { return m.app.SetDue(v, ids...) }, describeDue) {
			m.closeDue()
		}
		return nil
	case "esc":
		m.message = ""
		m.closeDue()
		return nil
	case "ctrl+c":
		return tea.Quit
	}
	m.due.Update(msg)
	return nil
}

func (m *Model) closeDue() {
	m.due.Blur()
	m.targets = nil
	m.mode = m.returnMode()
}

// returnMode は入力欄を閉じたときに戻る画面。詳細画面から開いていて、その項目がまだ一覧にあれば詳細画面に戻る。
func (m *Model) returnMode() mode {
	back := m.fromDetail && m.detailItem() != nil
	m.fromDetail = false
	if back {
		return modeDetail
	}
	return modeList
}

// ---- タグの付け外し ----

func (m *Model) openLabel() tea.Cmd {
	ids := m.targetIDs()
	if len(ids) == 0 {
		return nil
	}
	if len(m.tags) == 0 {
		m.message = "登録済みのタグがありません（bibou tag create で登録します）"
		return nil
	}
	var items []*model.Item
	for _, id := range ids {
		if i := m.indexOf(id); i >= 0 {
			items = append(items, m.items[i])
		}
	}
	m.targets = ids
	m.picker = newPicker(m.tags, items)
	m.rememberDetail()
	m.mode = modeLabel
	return nil
}

// rememberDetail は、入力欄を閉じたあとに詳細画面へ戻れるように覚えておく。
func (m *Model) rememberDetail() {
	m.fromDetail = m.mode == modeDetail
}

func (m *Model) labelKey(key string) tea.Cmd {
	switch key {
	case "j", "down":
		m.picker.move(1)
	case "k", "up":
		m.picker.move(-1)
	case "space", "x":
		m.picker.cycle()
	case "enter":
		add, remove := m.picker.changes()
		if len(add) > 0 || len(remove) > 0 {
			if !m.applyTo(m.targets, func(ids ...int64) (*app.Result, error) { return m.app.Label(add, remove, ids...) }, describeLabel) {
				return nil
			}
		}
		m.targets = nil
		m.mode = m.returnMode()
	case "esc":
		m.targets = nil
		m.mode = m.returnMode()
	case "ctrl+c":
		return tea.Quit
	}
	return nil
}

// ---- 本文の編集 ----

func (m *Model) editBody() tea.Cmd {
	ids := m.targetIDs()
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 1 {
		m.message = "本文の編集は1件ずつ行います（選択を解除してください）"
		return nil
	}
	it, err := m.app.Get(ids[0])
	if err != nil {
		m.message = errorText(err)
		return nil
	}
	return m.openEditor(it.Body, false, it.ID)
}

func (m *Model) openEditor(initial string, forForm bool, id int64) tea.Cmd {
	path, err := editor.WriteTemp(initial)
	if err != nil {
		m.message = errorText(err)
		return nil
	}
	return m.execEditor(path, func(err error) tea.Msg {
		return editorDoneMsg{path: path, err: err, forForm: forForm, id: id}
	})
}

func (m *Model) editorDone(msg editorDoneMsg) tea.Cmd {
	defer os.Remove(msg.path)
	if msg.err != nil {
		m.message = "エディタが正常に終了しませんでした: " + msg.err.Error()
		return nil
	}
	body, err := editor.ReadResult(msg.path)
	if err != nil {
		m.message = errorText(err)
		return nil
	}
	if msg.forForm {
		m.form.body = body
		return m.form.focusCmd()
	}
	m.applyTo([]int64{msg.id}, func(ids ...int64) (*app.Result, error) {
		return m.app.Edit(ids[0], app.EditParams{Body: &body})
	}, describeBody)
	return nil
}
