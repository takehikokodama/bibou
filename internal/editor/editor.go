// Package editor は本文を書くための外部エディタ（$VISUAL、$EDITOR、vi）を扱う。CLI と TUI の両方から使う。
package editor

import (
	"os"
	"os/exec"
	"strings"
)

// Name は $VISUAL、$EDITOR、vi の順に使うエディタを決める（決定事項 17）。
func Name() string {
	for _, k := range []string{"VISUAL", "EDITOR"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return "vi"
}

// Command はエディタで path を開くコマンドを作る。$EDITOR に引数（code --wait など）を書いてもよいように sh を通す。
// 標準入出力はつながないので、呼び出し側で設定する。
func Command(path string) *exec.Cmd {
	return exec.Command("sh", "-c", Name()+` "$1"`, "sh", path)
}

// WriteTemp は initial を書いた一時ファイルを作り、そのパスを返す。使い終わったら呼び出し側で消す。
func WriteTemp(initial string) (string, error) {
	f, err := os.CreateTemp("", "bibou-*.md")
	if err != nil {
		return "", err
	}
	_, werr := f.WriteString(initial)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(f.Name())
		return "", werr
	}
	return f.Name(), nil
}

// ReadResult はエディタで編集したあとのファイルを読む。末尾の改行は取り除く。
func ReadResult(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(b), "\r\n"), nil
}
