package editor

import (
	"os"
	"testing"
)

func TestName(t *testing.T) {
	tests := []struct{ visual, editor, want string }{
		{"code --wait", "nano", "code --wait"},
		{"", "nano", "nano"},
		{"  ", "", "vi"},
	}
	for _, tt := range tests {
		t.Setenv("VISUAL", tt.visual)
		t.Setenv("EDITOR", tt.editor)
		if got := Name(); got != tt.want {
			t.Errorf("Name() = %q, want %q", got, tt.want)
		}
	}
}

func TestCommandEditsFile(t *testing.T) {
	// エディタの代わりに、ファイルへ追記するだけのコマンドを使う
	t.Setenv("VISUAL", `sh -c 'printf "2行目\n\n" >> "$1"' sh`)
	path, err := WriteTemp("1行目\n")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	if err := Command(path).Run(); err != nil {
		t.Fatal(err)
	}
	got, err := ReadResult(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1行目\n2行目" {
		t.Errorf("got %q", got)
	}
}
