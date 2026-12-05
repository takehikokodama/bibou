package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/model"
)

// ---- 新規作成と編集のフォーム ----

// フォームの欄。新規作成はタイトル〜期限の4つ、編集（r）はスターと source を加えた6つ。
const (
	fieldTitle = iota
	fieldTags
	fieldPriority
	fieldDue
	fieldStar
	fieldSource
)

var fieldLabels = []string{"タイトル", "タグ", "優先度", "期限", "スター", "source"}

// itemForm は項目の入力。
// 新規作成（editID が 0）では、タイトル・タグ・優先度・期限を1画面で入力し、本文は Ctrl+E でエディタを開いて書く。
// 編集（r。決定事項 48）では、本文以外の変えられるフィールドを今の値が入った状態で開く。
type itemForm struct {
	editID   int64
	fields   []lineInput
	star     bool // スターの欄はスペースで切り替える
	focus    int
	body     string
	tagNames []string
	hint     string // タグの補完の候補
}

func newItemForm(tags []*model.Tag, n int) itemForm {
	f := itemForm{fields: make([]lineInput, n)}
	for i := range f.fields {
		f.fields[i] = newInput("")
	}
	f.fields[fieldTags].Placeholder = "work,project-a（Tab で補完）"
	f.fields[fieldPriority].Placeholder = "0〜3（1=高、2=中、3=低、0=なし）"
	f.fields[fieldPriority].CharLimit = 1
	f.fields[fieldDue].Placeholder = "2026-12-10 / 12/10 / today / tomorrow / +3d / mon〜sun"
	for _, tg := range tags {
		f.tagNames = append(f.tagNames, tg.Name)
	}
	return f
}

func newCreateForm(tags []*model.Tag) itemForm { return newItemForm(tags, fieldStar) }

// newEditForm は it の今の値を入れた編集のフォームを作る。
func newEditForm(tags []*model.Tag, it *model.Item) itemForm {
	f := newItemForm(tags, fieldSource+1)
	f.editID = it.ID
	f.fields[fieldTitle].SetValue(it.Title)
	f.fields[fieldTags].SetValue(strings.Join(it.Tags, ","))
	f.fields[fieldPriority].SetValue(strconv.Itoa(it.Priority))
	f.fields[fieldDue].SetValue(it.Due)
	f.fields[fieldDue].Placeholder = "空なら期限なし。today / +3d / fri なども使える"
	f.fields[fieldSource].SetValue(it.Source)
	f.star = it.Star
	return f
}

func (f *itemForm) focusCmd() tea.Cmd {
	for i := range f.fields {
		f.fields[i].Blur()
	}
	if f.focus == fieldStar {
		return nil
	}
	return f.fields[f.focus].Focus()
}

func (f *itemForm) moveFocus(d int) tea.Cmd {
	n := len(f.fields)
	f.focus = (f.focus + d + n) % n
	f.hint = ""
	return f.focusCmd()
}

// completeTag は最後のタグ名を、登録済みのタグ名で補完する。
// 候補が1つならその名前に、複数なら共通する先頭部分まで伸ばし、候補を hint に出す。
func (f *itemForm) completeTag() {
	in := &f.fields[fieldTags]
	v := in.Value()
	head, last := "", v
	if i := strings.LastIndex(v, ","); i >= 0 {
		head, last = v[:i+1], v[i+1:]
	}
	token := strings.TrimSpace(last)
	var cands []string
	for _, n := range f.tagNames {
		if strings.HasPrefix(n, token) {
			cands = append(cands, n)
		}
	}
	f.hint = ""
	switch len(cands) {
	case 0:
		f.hint = "一致するタグがありません"
		return
	case 1:
		token = cands[0]
	default:
		token = commonPrefix(cands)
		f.hint = "候補: " + strings.Join(cands, " ")
	}
	in.SetValue(head + token)
}

func commonPrefix(ss []string) string {
	p := ss[0]
	for _, s := range ss[1:] {
		for !strings.HasPrefix(s, p) {
			p = p[:len(p)-1]
		}
	}
	return p
}

func (f *itemForm) tags() []string {
	tags := []string{}
	for _, t := range strings.Split(f.fields[fieldTags].Value(), ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

func (f *itemForm) priority() (int, string) {
	s := strings.TrimSpace(f.fields[fieldPriority].Value())
	if s == "" {
		return 0, ""
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, "優先度は 0〜3 で指定してください"
	}
	return n, ""
}

// addParams はフォームの入力を app.AddParams にする。優先度が数字でなければエラーの文を返す。
func (f *itemForm) addParams() (app.AddParams, string) {
	pri, errText := f.priority()
	return app.AddParams{
		Title:    strings.TrimSpace(f.fields[fieldTitle].Value()),
		Tags:     f.tags(),
		Priority: pri,
		Due:      strings.TrimSpace(f.fields[fieldDue].Value()),
		Body:     f.body,
	}, errText
}

// editParams はフォームの入力を app.EditParams にする。変えていない欄も渡す（変わったものだけが記録される）。
func (f *itemForm) editParams() (app.EditParams, string) {
	pri, errText := f.priority()
	title := strings.TrimSpace(f.fields[fieldTitle].Value())
	tags := f.tags()
	due := strings.TrimSpace(f.fields[fieldDue].Value())
	source := strings.TrimSpace(f.fields[fieldSource].Value())
	star := f.star
	return app.EditParams{Title: &title, Tags: &tags, Priority: &pri, Due: &due, Star: &star, Source: &source}, errText
}

func (m *Model) formKey(msg tea.KeyPressMsg) tea.Cmd {
	f := &m.form
	switch msg.String() {
	case "esc":
		m.message = ""
		m.mode = m.formReturn
		return nil
	case "ctrl+c":
		return tea.Quit
	case "down":
		return f.moveFocus(1)
	case "up", "shift+tab":
		return f.moveFocus(-1)
	case "tab":
		if f.focus == fieldTags {
			f.completeTag()
			return nil
		}
		return f.moveFocus(1)
	case "ctrl+e":
		if f.editID == 0 {
			return m.openEditor(f.body, true, 0)
		}
		return nil
	case "enter":
		if f.editID != 0 {
			return m.submitEdit()
		}
		return m.submitForm()
	case "space":
		if f.focus == fieldStar {
			f.star = !f.star
			return nil
		}
	}
	if f.focus != fieldStar {
		f.fields[f.focus].Update(msg)
	}
	return nil
}

func (m *Model) submitForm() tea.Cmd {
	p, errText := m.form.addParams()
	if errText != "" {
		m.message = "エラー: " + errText
		return nil
	}
	res, err := m.app.Add(p)
	if err != nil {
		m.message = errorText(err)
		return nil
	}
	m.pushUndo(res.Undo)
	m.mode = m.formReturn
	m.message = "作成しました: " + res.Items[0].Title + undoHint
	m.reload()
	if i := m.indexOf(res.Items[0].ID); i >= 0 {
		m.cursor = i
	}
	return nil
}

// openEditForm は r の編集のフォームを開く。対象は1件だけ。
func (m *Model) openEditForm() tea.Cmd {
	ids := m.targetIDs()
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 1 {
		m.message = "1件ずつ編集します（選択を解除してください）"
		return nil
	}
	it, err := m.app.Get(ids[0])
	if err != nil {
		m.message = errorText(err)
		return nil
	}
	m.form = newEditForm(m.tags, it)
	m.formReturn = m.mode
	m.mode = modeEdit
	return m.form.focusCmd()
}

func (m *Model) submitEdit() tea.Cmd {
	p, errText := m.form.editParams()
	if errText != "" {
		m.message = "エラー: " + errText
		return nil
	}
	ret := m.formReturn
	m.mode = ret
	if !m.applyTo([]int64{m.form.editID}, func(ids ...int64) (*app.Result, error) {
		return m.app.Edit(ids[0], p)
	}, describeEdit) {
		m.mode = modeEdit // エラーならフォームに残る
	}
	return nil
}

// ---- タグの選択（タグの付け外しと、タグで絞り込み） ----

// タグの付き方。
const (
	tagNone = iota // どの項目にもない [ ]
	tagSome        // 一部の項目にある [-]
	tagAll         // すべての項目にある [x]
)

// picker は登録済みのタグから選ぶ一覧。タグの付け外しでは、項目ごとの付き方を3状態で持つ（決定事項 36）。
type picker struct {
	tags    []*model.Tag
	initial []int
	states  []int
	cursor  int
}

func newPicker(tags []*model.Tag, items []*model.Item) picker {
	p := picker{tags: tags, initial: make([]int, len(tags)), states: make([]int, len(tags))}
	for i, tg := range tags {
		n := 0
		for _, it := range items {
			if slices.Contains(it.Tags, tg.Name) {
				n++
			}
		}
		switch {
		case n == 0:
			p.initial[i] = tagNone
		case n == len(items):
			p.initial[i] = tagAll
		default:
			p.initial[i] = tagSome
		}
	}
	copy(p.states, p.initial)
	return p
}

func (p *picker) move(d int) {
	p.cursor = max(0, min(p.cursor+d, len(p.tags)-1))
}

// cycle はカーソルのタグの状態を切り替える。最初が [-] なら [x] → [ ] → [-]、それ以外は [x] と [ ] を行き来する。
func (p *picker) cycle() {
	i := p.cursor
	switch p.states[i] {
	case tagSome:
		p.states[i] = tagAll
	case tagAll:
		p.states[i] = tagNone
	case tagNone:
		if p.initial[i] == tagSome {
			p.states[i] = tagSome
		} else {
			p.states[i] = tagAll
		}
	}
}

// changes は最初から変わったタグを、付けるものと外すものに分けて返す。[-] のままのタグには触れない。
func (p *picker) changes() (add, remove []string) {
	for i, tg := range p.tags {
		if p.states[i] == p.initial[i] {
			continue
		}
		switch p.states[i] {
		case tagAll:
			add = append(add, tg.Name)
		case tagNone:
			remove = append(remove, tg.Name)
		}
	}
	return add, remove
}

func stateMark(s int) string {
	switch s {
	case tagAll:
		return "[x]"
	case tagSome:
		return "[-]"
	}
	return "[ ]"
}
