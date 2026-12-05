// Package cli はコマンドラインの解析と出力を扱う。
//
// 終了コードは、成功が0、入力の誤りが1、ファイル操作の失敗が2。
// --json はどの位置にあってもよく、付けると結果をJSONで、エラーを {"error":"…"} で出す。
package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
	"github.com/takehikokodama/bibou/internal/tui"
	"github.com/takehikokodama/bibou/internal/version"
)

// テストで差し替える。
var (
	now       = time.Now
	runEditor = defaultRunEditor
)

const (
	exitOK    = 0
	exitInput = 1
	exitIO    = 2
)

// usageError は引数の誤り（終了コード1）。
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

type ctx struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	json           bool
	app            *app.App
	dir            string // データディレクトリ
}

// Run は bibou のコマンドを実行し、終了コードを返す。
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	args, jsonOut := extractJSON(args)
	c := &ctx{stdin: stdin, stdout: stdout, stderr: stderr, json: jsonOut}
	if err := c.dispatch(args); err != nil {
		return c.fail(err)
	}
	return exitOK
}

// extractJSON は "--" より前にある --json を取り除く。
func extractJSON(args []string) ([]string, bool) {
	out := make([]string, 0, len(args))
	found := false
	for i, a := range args {
		if a == "--" {
			out = append(out, args[i:]...)
			break
		}
		if a == "--json" {
			found = true
			continue
		}
		out = append(out, a)
	}
	return out, found
}

func (c *ctx) fail(err error) int {
	code := exitIO
	var ue *usageError
	var ee *editorError
	switch {
	case app.IsInput(err), errors.As(err, &ue), errors.As(err, &ee):
		code = exitInput
	case store.IsIO(err):
		code = exitIO
	}
	// import の不正な行は、行ごとの理由も出す
	type lineJSON struct {
		Line  int    `json:"line"`
		Error string `json:"error"`
	}
	var lines []lineJSON
	var ie *app.ImportError
	if errors.As(err, &ie) {
		for _, le := range ie.Lines {
			lines = append(lines, lineJSON{le.Line, le.Msg})
		}
	}

	if c.json {
		b, _ := model.Encode(struct {
			Error string     `json:"error"`
			Lines []lineJSON `json:"lines,omitempty"`
		}{err.Error(), lines})
		fmt.Fprintf(c.stderr, "%s\n", b)
		return code
	}
	fmt.Fprintf(c.stderr, "bibou: %s\n", err)
	for _, l := range lines {
		fmt.Fprintf(c.stderr, "  %d行目: %s\n", l.Line, l.Error)
	}
	return code
}

func (c *ctx) warn(w store.Warning) {
	if c.json {
		b, _ := model.Encode(struct {
			Warning string `json:"warning"`
			File    string `json:"file"`
			Line    int    `json:"line"`
		}{w.String(), w.File, w.Line})
		fmt.Fprintf(c.stderr, "%s\n", b)
		return
	}
	fmt.Fprintf(c.stderr, "警告: %s\n", w)
}

func (c *ctx) openApp() error {
	dir, err := store.DefaultDir()
	if err != nil {
		return err
	}
	a := app.New(store.New(dir))
	a.Now = now
	a.Warn = c.warn
	c.app, c.dir = a, dir
	return nil
}

// runTUI は TUI を起動する。テストでは差し替える。
var runTUI = tui.Run

type command func(c *ctx, args []string) error

var commands = map[string]command{
	"add":     cmdAdd,
	"ls":      cmdLs,
	"show":    cmdShow,
	"edit":    cmdEdit,
	"done":    multiID((*app.App).Done),
	"reopen":  multiID((*app.App).Reopen),
	"star":    multiID((*app.App).Star),
	"unstar":  multiID((*app.App).Unstar),
	"rm":      multiID((*app.App).Remove),
	"restore": multiID((*app.App).Restore),
	"pri":     cmdPri,
	"due":     cmdDue,
	"label":   cmdLabel,
	"tag":     cmdTag,
	"import":  cmdImport,
}

func (c *ctx) dispatch(args []string) error {
	if len(args) == 0 {
		if err := c.openApp(); err != nil {
			return err
		}
		return runTUI(c.app, c.dir)
	}
	switch args[0] {
	case "help", "-h", "--help":
		c.printUsage()
		return nil
	case "--version":
		fmt.Fprintln(c.stdout, version.String())
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return usagef("知らないコマンドです: %s（bibou help でコマンドの一覧を表示します）", args[0])
	}
	if err := c.openApp(); err != nil {
		return err
	}
	return cmd(c, args[1:])
}

const usage = `bibou - todo とメモを1つの「項目」として扱う、個人用の超軽量ツール

使い方:
  bibou                                   TUI を起動する
  bibou add <タイトル> [-t タグ,...] [-p 0-3] [-d 期限] [-b 本文 | -e]
  bibou ls [-t タグ] [-q 検索語] [--status open|done|deleted|all]
           [--due today|week|overdue] [--star] [--sort pri|due|created|title] [-r]
  bibou show <id>
  bibou edit <id> [--title タイトル] [-b 本文 | -e] [-t タグ,...] [-p 0-3]
           [-d 期限|none] [--star | --no-star] [--source 文字列]
  bibou done <id...>     / bibou reopen <id...>
  bibou pri <id> <0-3>
  bibou due <id> <期限|none>
  bibou star <id...>     / bibou unstar <id...>
  bibou label <id> +タグ -タグ ...
  bibou rm <id...>       / bibou restore <id...>
  bibou tag create <名前> [-d 説明] [--color 色] [--prefix テンプレート]
  bibou tag ls
  bibou tag edit <名前> [-d 説明] [--color 色] [--prefix テンプレート]
  bibou tag rm <名前>
  bibou import [--dry-run] < items.jsonl

共通のオプション:
  --json      結果をJSONで出力する（一覧は JSON Lines）
  --version   バージョンを表示する

期限の書き方: 2026-12-10、12/10、today、tomorrow、+3d、mon〜sun
データの場所: ~/.bibou（環境変数 BIBOU_HOME で変更できる）
`

func (c *ctx) printUsage() { fmt.Fprint(c.stdout, usage) }

// newFlags はコマンドごとのフラグを作る。
func newFlags(name string) *pflag.FlagSet {
	fs := pflag.NewFlagSet(name, pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse はフラグを解析し、残りの位置引数を返す。-h なら使い方を表示して help=true を返す。
func (c *ctx) parse(fs *pflag.FlagSet, args []string) (rest []string, help bool, err error) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			c.printUsage()
			return nil, true, nil
		}
		return nil, false, usagef("引数の誤り（%s）: %v", fs.Name(), err)
	}
	return fs.Args(), false, nil
}

func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, usagef("id が不正です: %s", s)
	}
	return id, nil
}

func parseIDs(args []string) ([]int64, error) {
	if len(args) == 0 {
		return nil, usagef("id を指定してください")
	}
	ids := make([]int64, 0, len(args))
	for _, a := range args {
		id, err := parseID(a)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// oneID は位置引数がちょうど1つの id であることを確かめる。
func oneID(args []string) (int64, error) {
	switch {
	case len(args) == 0:
		return 0, usagef("id を指定してください")
	case len(args) > 1:
		return 0, usagef("引数が多すぎます: %s", strings.Join(args[1:], " "))
	}
	return parseID(args[0])
}

func splitTags(s string) []string {
	var out []string
	for _, t := range strings.Split(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}
