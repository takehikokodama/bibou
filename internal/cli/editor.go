package cli

import (
	"os"
	"os/exec"
	"strings"

	"github.com/example/bibou/internal/store"
)

// editorError はエディタが正常に終了しなかったことを表す（終了コード1）。
type editorError struct{ err error }

func (e *editorError) Error() string {
	return "エディタが正常に終了しませんでした: " + e.err.Error()
}
func (e *editorError) Unwrap() error { return e.err }

// editorCommand は $VISUAL、$EDITOR、vi の順に使うエディタを決める。
func editorCommand() string {
	for _, k := range []string{"VISUAL", "EDITOR"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return "vi"
}

// defaultRunEditor はエディタで path を開く。$EDITOR に引数（code --wait など）を書いてもよいように sh を通す。
func defaultRunEditor(path string) error {
	cmd := exec.Command("sh", "-c", editorCommand()+` "$1"`, "sh", path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// editText は initial を書いた一時ファイルをエディタで開き、編集後の内容を返す。末尾の改行は取り除く。
func editText(initial string) (string, error) {
	f, err := os.CreateTemp("", "bibou-*.md")
	if err != nil {
		return "", &store.IOError{Op: "一時ファイルの作成", Err: err}
	}
	path := f.Name()
	defer os.Remove(path)
	_, werr := f.WriteString(initial)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return "", &store.IOError{Op: "一時ファイルへの書き込み", Err: werr}
	}
	if err := runEditor(path); err != nil {
		return "", &editorError{err: err}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", &store.IOError{Op: "一時ファイルの読み込み", Err: err}
	}
	return strings.TrimRight(string(b), "\r\n"), nil
}
