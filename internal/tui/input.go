package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// lineInput は1行の入力欄。
//
// bubbles の textinput は、取り込むだけで atotto/clipboard の初期化が PATH を探し回り、
// WSL では CLI のすべてのコマンドが約120ms遅くなるため、必要な機能だけを自前で持つ。
// 貼り付けは端末のブラケットペースト（tea.PasteMsg）で受け取るので、クリップボードのライブラリは要らない。
type lineInput struct {
	Prompt      string
	Placeholder string
	CharLimit   int // 0 なら制限なし

	value   []rune
	pos     int // カーソルの位置（value の添字）
	focused bool
}

func newInput(prompt string) lineInput { return lineInput{Prompt: prompt} }

func (in *lineInput) Value() string { return string(in.value) }

// SetValue は値を置き換え、カーソルを末尾に置く。
func (in *lineInput) SetValue(s string) {
	in.value = []rune(s)
	in.pos = len(in.value)
}

func (in *lineInput) CursorEnd() { in.pos = len(in.value) }

// Focus は入力を受け付けるようにする。tea.Cmd を返すのは呼び出し側の書き方を揃えるため（常に nil）。
func (in *lineInput) Focus() tea.Cmd {
	in.focused = true
	return nil
}

func (in *lineInput) Blur() { in.focused = false }

// Update はキーと貼り付けを処理する。フォーカスがなければ何もしない。
func (in *lineInput) Update(msg tea.Msg) {
	if !in.focused {
		return
	}
	switch msg := msg.(type) {
	case tea.PasteMsg:
		// 1行の入力欄なので、改行やタブは空白にする
		s := strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == '\t' {
				return ' '
			}
			return r
		}, msg.Content)
		in.insert([]rune(s))
	case tea.KeyPressMsg:
		switch msg.String() {
		case "backspace":
			if in.pos > 0 {
				in.value = append(in.value[:in.pos-1], in.value[in.pos:]...)
				in.pos--
			}
		case "delete":
			if in.pos < len(in.value) {
				in.value = append(in.value[:in.pos], in.value[in.pos+1:]...)
			}
		case "left":
			in.pos = max(0, in.pos-1)
		case "right":
			in.pos = min(len(in.value), in.pos+1)
		case "home":
			in.pos = 0
		case "end":
			in.pos = len(in.value)
		case "ctrl+u":
			in.value = in.value[in.pos:]
			in.pos = 0
		default:
			if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
				in.insert([]rune(msg.Text))
			}
		}
	}
}

func (in *lineInput) insert(rs []rune) {
	if in.CharLimit > 0 {
		rs = rs[:max(0, min(len(rs), in.CharLimit-len(in.value)))]
	}
	if len(rs) == 0 {
		return
	}
	v := make([]rune, 0, len(in.value)+len(rs))
	v = append(v, in.value[:in.pos]...)
	v = append(v, rs...)
	v = append(v, in.value[in.pos:]...)
	in.value = v
	in.pos += len(rs)
}

// View は入力欄を描く。フォーカスがあればカーソルの位置の文字を反転させる。空なら Placeholder を薄く出す。
func (in *lineInput) View() string {
	if len(in.value) == 0 && !in.focused {
		if in.Placeholder == "" {
			return in.Prompt
		}
		return in.Prompt + styleFaint.Render(in.Placeholder)
	}
	if !in.focused {
		return in.Prompt + string(in.value)
	}
	before := string(in.value[:in.pos])
	cur, after := " ", ""
	if in.pos < len(in.value) {
		cur, after = string(in.value[in.pos]), string(in.value[in.pos+1:])
	}
	s := in.Prompt + before + styleCursor.Render(cur) + after
	if len(in.value) == 0 && in.Placeholder != "" {
		s += styleFaint.Render(" " + in.Placeholder)
	}
	return s
}
