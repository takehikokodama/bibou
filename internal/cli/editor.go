package cli

import (
	"os"

	"github.com/takehikokodama/bibou/internal/editor"
	"github.com/takehikokodama/bibou/internal/store"
)

// editorError はエディタが正常に終了しなかったことを表す（終了コード1）。
type editorError struct{ err error }

func (e *editorError) Error() string {
	return "エディタが正常に終了しませんでした: " + e.err.Error()
}
func (e *editorError) Unwrap() error { return e.err }

// defaultRunEditor はエディタで path を開く。
func defaultRunEditor(path string) error {
	cmd := editor.Command(path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// editText は initial を書いた一時ファイルをエディタで開き、編集後の内容を返す。末尾の改行は取り除く。
func editText(initial string) (string, error) {
	path, err := editor.WriteTemp(initial)
	if err != nil {
		return "", &store.IOError{Op: "一時ファイルの作成", Err: err}
	}
	defer os.Remove(path)
	if err := runEditor(path); err != nil {
		return "", &editorError{err: err}
	}
	s, err := editor.ReadResult(path)
	if err != nil {
		return "", &store.IOError{Op: "一時ファイルの読み込み", Err: err}
	}
	return s, nil
}
