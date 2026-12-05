package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/example/bibou/internal/app"
	"github.com/example/bibou/internal/model"
)

// ---- 新規作成のフォーム ----

const (
	fieldTitle = iota
	fieldTags
	fieldPriority
	fieldDue
	numFields
)

var fieldLabels = [numFields]string{"タイトル", "タグ", "優先度", "期限"}

// createForm は新規作成の入力。タイトル・タグ・優先度・期限を1画面で入力し、本文は Ctrl+E でエディタを開いて書く。
type createForm struct {
	fields   [numFields]lineInput
	focus    int
	body     string
	tagNames []string
	hint     string // タグの補完の候補
}

func newCreateForm(tags []*model.Tag) createForm {
	f := createForm{}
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

func (f *createForm) focusCmd() tea.Cmd {
	for i := range f.fields {
		f.fields[i].Blur()
	}
	return f.fields[f.focus].Focus()
}

func (f *createForm) moveFocus(d int) tea.Cmd {
	f.focus = (f.focus + d + numFields) % numFields
	f.hint = ""
	return f.focusCmd()
}

// completeTag は最後のタグ名を、登録済みのタグ名で補完する。
// 候補が1つならその名前に、複数なら共通する先頭部分まで伸ばし、候補を hint に出す。
func (f *createForm) completeTag() {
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
	in.CursorEnd()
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

// params はフォームの入力を app.AddParams にする。優先度が数字でなければエラーの文を返す。
func (f *createForm) params() (app.AddParams, string) {
	p := app.AddParams{
		Title: strings.TrimSpace(f.fields[fieldTitle].Value()),
		Due:   strings.TrimSpace(f.fields[fieldDue].Value()),
		Body:  f.body,
	}
	for _, t := range strings.Split(f.fields[fieldTags].Value(), ",") {
		if t = strings.TrimSpace(t); t != "" {
			p.Tags = append(p.Tags, t)
		}
	}
	if s := strings.TrimSpace(f.fields[fieldPriority].Value()); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return p, "優先度は 0〜3 で指定してください"
		}
		p.Priority = n
	}
	return p, ""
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
		return m.openEditor(f.body, true, 0)
	case "enter":
		return m.submitForm()
	}
	f.fields[f.focus].Update(msg)
	return nil
}

func (m *Model) submitForm() tea.Cmd {
	p, errText := m.form.params()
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
