package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func typeInto(in *lineInput, keys ...string) {
	for _, k := range keys {
		in.Update(keyMsg(k))
	}
}

func TestLineInputEditing(t *testing.T) {
	in := newInput("> ")
	in.Focus()
	for _, r := range "定例abc" {
		in.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if in.Value() != "定例abc" {
		t.Fatalf("value = %q", in.Value())
	}
	typeInto(&in, "backspace")
	if in.Value() != "定例ab" {
		t.Errorf("backspace: %q", in.Value())
	}
	// カーソルを動かして途中に入れる
	in.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	in.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	in.Update(tea.KeyPressMsg{Code: 'X', Text: "X"})
	if in.Value() != "定例Xab" {
		t.Errorf("途中に入れる: %q", in.Value())
	}
	in.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	if in.Value() != "定例Xb" {
		t.Errorf("delete: %q", in.Value())
	}
	in.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	in.Update(tea.KeyPressMsg{Code: '[', Text: "["})
	in.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	in.Update(tea.KeyPressMsg{Code: ']', Text: "]"})
	if in.Value() != "[定例Xb]" {
		t.Errorf("Home/End: %q", in.Value())
	}
	// Ctrl+U でカーソルより前を消す
	in.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	in.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if in.Value() != "]" {
		t.Errorf("Ctrl+U: %q", in.Value())
	}
	// 端では止まる
	typeInto(&in, "backspace", "backspace")
	in.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if in.Value() != "]" {
		t.Errorf("先頭での backspace: %q", in.Value())
	}
}

func TestLineInputPaste(t *testing.T) {
	in := newInput("")
	in.Focus()
	in.SetValue("ab")
	in.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	// 端末からの貼り付け。改行やタブは空白にする（1行の入力欄のため）
	in.Update(tea.PasteMsg{Content: "1\n2\t3"})
	if in.Value() != "a1 2 3b" {
		t.Errorf("paste: %q", in.Value())
	}
}

func TestLineInputIgnoresWhenBlurred(t *testing.T) {
	in := newInput("")
	in.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if in.Value() != "" {
		t.Error("フォーカスがないときは入力しない")
	}
}

func TestLineInputCharLimit(t *testing.T) {
	in := newInput("")
	in.CharLimit = 1
	in.Focus()
	in.Update(tea.KeyPressMsg{Code: '1', Text: "1"})
	in.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	if in.Value() != "1" {
		t.Errorf("CharLimit: %q", in.Value())
	}
}

func TestLineInputView(t *testing.T) {
	in := newInput("期限: ")
	in.Placeholder = "today など"
	if got := ansi.Strip(in.View()); got != "期限: today など" {
		t.Errorf("空なら薄い字で例を出す: %q", got)
	}
	in.Focus()
	in.SetValue("ab")
	in.CursorEnd()
	v := in.View()
	if got := ansi.Strip(v); !strings.HasPrefix(got, "期限: ab") {
		t.Errorf("view = %q", got)
	}
	// カーソルは端末の本物のカーソルで出すので、文字は反転させない（日本語入力の変換がカーソルの位置に出るように。決定事項 60）
	if v != ansi.Strip(v) {
		t.Errorf("偽のカーソルを描いている: %q", v)
	}
}

// CursorX はカーソルの位置（入力欄の左端からの桁数。全角は2桁）。
func TestLineInputCursorX(t *testing.T) {
	in := newInput("期限: ")
	in.Focus()
	if got := in.CursorX(); got != 6 {
		t.Errorf("空: %d", got)
	}
	in.SetValue("日本a")
	if got := in.CursorX(); got != 11 {
		t.Errorf("末尾: %d", got)
	}
	in.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	in.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if got := in.CursorX(); got != 8 {
		t.Errorf("2つ左: %d", got)
	}
}
