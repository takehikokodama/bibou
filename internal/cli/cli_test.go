package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/takehikokodama/bibou/internal/app"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var loc = time.FixedZone("TEST", 9*60*60)

// 2026-12-04（金）21:00
var baseTime = time.Date(2026, 12, 4, 21, 0, 0, 0, loc)

type env struct {
	t   *testing.T
	dir string
	// エディタの代わり。呼ばれたときのファイルの内容を記録し、edited を書き込む。
	editorSaw string
	edited    string
	editorErr error
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, dir: t.TempDir()}
	t.Setenv("BIBOU_HOME", e.dir)
	oldNow, oldEditor := now, runEditor
	now = func() time.Time { return baseTime }
	runEditor = func(path string) error {
		b, _ := os.ReadFile(path)
		e.editorSaw = string(b)
		if e.editorErr != nil {
			return e.editorErr
		}
		return os.WriteFile(path, []byte(e.edited), 0o600)
	}
	t.Cleanup(func() { now, runEditor = oldNow, oldEditor })
	return e
}

type result struct {
	stdout, stderr string
	code           int
}

func (e *env) run(args ...string) result {
	return e.runIn("", args...)
}

func (e *env) runIn(stdin string, args ...string) result {
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errb)
	return result{out.String(), errb.String(), code}
}

// mustRun は終了コード0を期待する。
func (e *env) mustRun(args ...string) string {
	e.t.Helper()
	r := e.run(args...)
	if r.code != 0 {
		e.t.Fatalf("bibou %s: code=%d stderr=%s", strings.Join(args, " "), r.code, r.stderr)
	}
	return r.stdout
}

func (e *env) itemsFile() string {
	b, _ := os.ReadFile(filepath.Join(e.dir, "items.jsonl"))
	return string(b)
}

func parseObject(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("JSONオブジェクトではない: %v\n%s", err, s)
	}
	return m
}

func parseLines(t *testing.T, s string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, ln := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		if ln == "" {
			continue
		}
		out = append(out, parseObject(t, ln))
	}
	return out
}

func wantCode(t *testing.T, r result, code int, stderrContains string) {
	t.Helper()
	if r.code != code {
		t.Errorf("code = %d, want %d (stderr=%s)", r.code, code, r.stderr)
	}
	if !strings.Contains(r.stderr, stderrContains) {
		t.Errorf("stderr %q に %q が含まれない", r.stderr, stderrContains)
	}
}

const itemJSON1 = `{"id":1,"title":"2026-12-04 定例","body":"","tags":["meeting"],"priority":1,"status":"open","star":false,"due":"2026-12-10","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","deleted_at":null,"source":""}`

func TestAddJSON(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "meeting", "--prefix", "{date} ")
	out := e.mustRun("add", "定例", "-t", "meeting", "-p", "1", "-d", "2026-12-10", "--json")
	if out != itemJSON1+"\n" {
		t.Errorf("got  %s\nwant %s", out, itemJSON1)
	}
}

func TestAddFlagsAnywhere(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "work")
	// フラグはタイトルの前後どこにあってもよい。--json もどこでもよい
	out := e.mustRun("--json", "add", "-t", "work", "見積もり", "-p", "2", "を作る")
	m := parseObject(t, out)
	if m["title"] != "見積もり を作る" || m["priority"] != 2.0 {
		t.Errorf("got %v", m)
	}
}

func TestAddText(t *testing.T) {
	e := newEnv(t)
	out := e.mustRun("add", "資料を探す")
	want := "  ID  P  ★  タイトル    タグ  期限  作成\n" +
		"   1  -     資料を探す              2026-12-04 21:00\n"
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

func TestAddErrors(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "meeting")
	tests := []struct {
		name     string
		args     []string
		contains string
	}{
		{"タイトルなし", []string{"add"}, "タイトル"},
		{"未登録のタグ", []string{"add", "x", "-t", "meetng"}, "meeting"},
		{"優先度が数値でない", []string{"add", "x", "-p", "high"}, "-p"},
		{"優先度が範囲外", []string{"add", "x", "-p", "5"}, "優先度"},
		{"期限が不正", []string{"add", "x", "-d", "someday"}, "someday"},
		{"-bと-eの両方", []string{"add", "x", "-b", "a", "-e"}, "-e"},
		{"知らないフラグ", []string{"add", "x", "--color", "red"}, "--color"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantCode(t, e.run(tt.args...), 1, tt.contains)
		})
	}
	if e.itemsFile() != "" {
		t.Errorf("エラーなのに書き込まれた: %s", e.itemsFile())
	}
}

func TestAddWithEditor(t *testing.T) {
	e := newEnv(t)
	e.edited = "1行目\n2行目\n\n"
	m := parseObject(t, e.mustRun("add", "x", "-e", "--json"))
	// 末尾の空行は取り除く
	if m["body"] != "1行目\n2行目" {
		t.Errorf("body = %q", m["body"])
	}
	if e.editorSaw != "" {
		t.Errorf("新規作成ではエディタを空で開く: %q", e.editorSaw)
	}
}

func TestEditorFailure(t *testing.T) {
	e := newEnv(t)
	e.editorErr = os.ErrPermission
	wantCode(t, e.run("add", "x", "-e"), 1, "エディタ")
	if e.itemsFile() != "" {
		t.Error("エディタが失敗したのに書き込まれた")
	}
}

func TestDefaultRunEditor(t *testing.T) {
	// $EDITOR に引数付きのコマンドを書いても動くこと。ファイル名に空白があってもよい
	dir := t.TempDir()
	path := filepath.Join(dir, "a b.md")
	os.WriteFile(path, []byte("x"), 0o600)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "sed -i s/x/edited/")
	if err := defaultRunEditor(path); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "edited" {
		t.Errorf("content = %q", b)
	}
	t.Setenv("EDITOR", "false")
	if err := defaultRunEditor(path); err == nil {
		t.Error("エディタが失敗したらエラーにする")
	}
}

func seed(e *env) {
	e.t.Helper()
	e.mustRun("tag", "create", "work")
	e.mustRun("tag", "create", "project-a")
	e.mustRun("tag", "create", "meeting", "--prefix", "{date} ")
	e.mustRun("add", "見積もり", "-t", "work,project-a", "-p", "1", "-d", "2026-12-01") // 1 期限切れ
	e.mustRun("add", "定例", "-t", "meeting", "-p", "1", "-d", "2026-12-10")          // 2
	e.mustRun("add", "資料を探す", "-p", "2")                                            // 3
	e.mustRun("add", "報告書", "-t", "work", "-p", "3", "-d", "today")                 // 4
	e.mustRun("star", "2")
	e.mustRun("done", "4")
}

func TestLsText(t *testing.T) {
	e := newEnv(t)
	seed(e)
	out := e.mustRun("ls")
	want := "" +
		"  ID  P  ★  タイトル         タグ            期限          作成\n" +
		"   1  1     見積もり         work,project-a  2026-12-01 !  2026-12-04 21:00\n" +
		"   2  1  ★  2026-12-04 定例  meeting         2026-12-10    2026-12-04 21:00\n" +
		"   3  2     資料を探す                                     2026-12-04 21:00\n" +
		"3件\n"
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}

	// 完了は ✓、削除済みは × を先頭に付ける。完了した項目の期限切れには ! を付けない
	e.mustRun("rm", "3")
	out = e.mustRun("ls", "--status", "all", "--sort", "created")
	want = "" +
		"  ID  P  ★  タイトル         タグ            期限          作成\n" +
		"   1  1     見積もり         work,project-a  2026-12-01 !  2026-12-04 21:00\n" +
		"   2  1  ★  2026-12-04 定例  meeting         2026-12-10    2026-12-04 21:00\n" +
		"✓  4  3     報告書           work            2026-12-04    2026-12-04 21:00\n" +
		"3件\n"
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	out = e.mustRun("ls", "--status", "deleted")
	if !strings.Contains(out, "×  3  2     資料を探す"+strings.Repeat(" ", 14)+"2026-12-04 21:00") {
		t.Errorf("got\n%s", out)
	}
}

func TestLsEmpty(t *testing.T) {
	e := newEnv(t)
	if out := e.mustRun("ls"); out != "0件\n" {
		t.Errorf("got %q", out)
	}
	if out := e.mustRun("ls", "--json"); out != "" {
		t.Errorf("got %q", out)
	}
}

func TestLsLongTitleIsTruncated(t *testing.T) {
	e := newEnv(t)
	e.mustRun("add", strings.Repeat("あ", 30))
	out := e.mustRun("ls")
	lines := strings.Split(out, "\n")
	if !strings.Contains(lines[1], strings.Repeat("あ", 19)+"…") || strings.Contains(lines[1], strings.Repeat("あ", 20)) {
		t.Errorf("40桁に収まるよう切り詰めること:\n%s", out)
	}
	// --json は切り詰めない
	if m := parseObject(t, e.mustRun("show", "1", "--json")); m["title"] != strings.Repeat("あ", 30) {
		t.Errorf("title = %v", m["title"])
	}
}

func TestLsJSONAndFilters(t *testing.T) {
	e := newEnv(t)
	seed(e)
	tests := []struct {
		args []string
		ids  []float64
	}{
		{[]string{"ls"}, []float64{1, 2, 3}},
		{[]string{"ls", "-r"}, []float64{3, 2, 1}},
		{[]string{"ls", "-t", "work"}, []float64{1}},
		{[]string{"ls", "-t", "work", "--status", "all"}, []float64{1, 4}},
		{[]string{"ls", "-q", "資料"}, []float64{3}},
		{[]string{"ls", "--status", "done"}, []float64{4}},
		{[]string{"ls", "--due", "overdue"}, []float64{1}},
		{[]string{"ls", "--due", "week", "--status", "all"}, []float64{1, 2, 4}},
		{[]string{"ls", "--star"}, []float64{2}},
		{[]string{"ls", "--sort", "title"}, []float64{2, 1, 3}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			lines := parseLines(t, e.mustRun(append(tt.args, "--json")...))
			var got []float64
			for _, m := range lines {
				got = append(got, m["id"].(float64))
			}
			if len(got) != len(tt.ids) {
				t.Fatalf("ids = %v, want %v", got, tt.ids)
			}
			for i := range got {
				if got[i] != tt.ids[i] {
					t.Fatalf("ids = %v, want %v", got, tt.ids)
				}
			}
		})
	}
	wantCode(t, e.run("ls", "--status", "wip"), 1, "wip")
	wantCode(t, e.run("ls", "-t", "wrok"), 1, "work")
}

func TestShow(t *testing.T) {
	e := newEnv(t)
	seed(e)
	e.mustRun("edit", "1", "-b", "見積もりの本文\n2行目")
	e.mustRun("rm", "1")
	out := e.mustRun("show", "1")
	want := "" +
		"#1 見積もり\n" +
		"状態:     未完了（削除済み）\n" +
		"優先度:   1（高）\n" +
		"スター:   なし\n" +
		"タグ:     work, project-a\n" +
		"期限:     2026-12-01（期限切れ）\n" +
		"作成:     2026-12-04 21:00\n" +
		"更新:     2026-12-04 21:00\n" +
		"削除:     2026-12-04 21:00\n" +
		"\n" +
		"見積もりの本文\n" +
		"2行目\n"
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}

	m := parseObject(t, e.mustRun("show", "2", "--json"))
	if m["title"] != "2026-12-04 定例" || m["star"] != true {
		t.Errorf("got %v", m)
	}

	wantCode(t, e.run("show", "99"), 1, "99")
	wantCode(t, e.run("show", "abc"), 1, "abc")
	wantCode(t, e.run("show"), 1, "id")
}

func TestShowMinimal(t *testing.T) {
	e := newEnv(t)
	e.mustRun("add", "x")
	e.mustRun("done", "1")
	want := "" +
		"#1 x\n" +
		"状態:     完了\n" +
		"優先度:   なし\n" +
		"スター:   なし\n" +
		"タグ:     なし\n" +
		"期限:     なし\n" +
		"作成:     2026-12-04 21:00\n" +
		"更新:     2026-12-04 21:00\n"
	if out := e.mustRun("show", "1"); out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

func TestEdit(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "meeting", "--prefix", "{date} ")
	e.mustRun("add", "x", "-b", "古い本文", "-t", "meeting")
	m := parseObject(t, e.mustRun("edit", "1", "--title", "新しいタイトル", "--json"))
	if m["title"] != "新しいタイトル" || m["body"] != "古い本文" {
		t.Errorf("got %v", m)
	}
	e.edited = "新しい本文\n"
	m = parseObject(t, e.mustRun("edit", "1", "-e", "--json"))
	if m["body"] != "新しい本文" {
		t.Errorf("body = %v", m["body"])
	}
	if e.editorSaw != "古い本文" {
		t.Errorf("今の本文を開くこと: %q", e.editorSaw)
	}
	// -b "" で本文を消せる
	m = parseObject(t, e.mustRun("edit", "1", "-b", "", "--json"))
	if m["body"] != "" {
		t.Errorf("body = %v", m["body"])
	}

	wantCode(t, e.run("edit", "1"), 1, "--title")
	wantCode(t, e.run("edit", "99", "--title", "x"), 1, "99")
	wantCode(t, e.run("edit", "1", "-b", "x", "-e"), 1, "-e")
}

// edit でも TUI の r と同じフィールドを変えられる（決定事項 54）。
func TestEditFields(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "work")
	e.mustRun("tag", "create", "idea")
	e.mustRun("tag", "create", "meeting", "--prefix", "{date} ")
	e.mustRun("add", "x", "-t", "work")

	// -t はタグを置き換える。接頭辞は付けない
	m := parseObject(t, e.mustRun("edit", "1", "-t", "idea,meeting", "-p", "2", "-d", "+3d",
		"--star", "--source", "notes/a.md", "--json"))
	if m["title"] != "x" {
		t.Errorf("title = %v（接頭辞を付けないこと）", m["title"])
	}
	if fmt.Sprint(m["tags"]) != "[idea meeting]" || m["priority"] != float64(2) || m["due"] != "2026-12-07" ||
		m["star"] != true || m["source"] != "notes/a.md" {
		t.Errorf("got %v", m)
	}

	// 外す：-t "" でタグをすべて、-d none で期限、--no-star でスター、--source "" で source
	m = parseObject(t, e.mustRun("edit", "1", "-t", "", "-d", "none", "--no-star", "--source", "", "-p", "0", "--json"))
	if fmt.Sprint(m["tags"]) != "[]" || m["due"] != nil || m["star"] != false || m["source"] != "" || m["priority"] != float64(0) {
		t.Errorf("got %v", m)
	}

	// テキストの出力
	if out := e.mustRun("edit", "1", "--star"); !strings.Contains(out, "x") {
		t.Errorf("out = %q", out)
	}

	wantCode(t, e.run("edit", "1", "-t", "wrk"), 1, "work")
	wantCode(t, e.run("edit", "1", "-p", "5"), 1, "優先度")
	wantCode(t, e.run("edit", "1", "-d", "13/40"), 1, "13/40")
	wantCode(t, e.run("edit", "1", "--star", "--no-star"), 1, "--no-star")
	// 何も指定しないときのエラーに新しいオプションも挙げる
	wantCode(t, e.run("edit", "1"), 1, "-t")
}

func TestMultiIDCommands(t *testing.T) {
	e := newEnv(t)
	e.mustRun("add", "a")
	e.mustRun("add", "b")

	for _, cmd := range []string{"done", "reopen", "star", "unstar", "rm", "restore"} {
		t.Run(cmd, func(t *testing.T) {
			lines := parseLines(t, e.mustRun(cmd, "1", "2", "--json"))
			if len(lines) != 2 || lines[0]["id"] != 1.0 || lines[1]["id"] != 2.0 {
				t.Errorf("got %v", lines)
			}
			before := e.itemsFile()
			r := e.run(cmd, "1", "99", "--json")
			wantCode(t, r, 1, `{"error":"id 99 の項目はありません"}`)
			if r.stdout != "" {
				t.Errorf("stdout = %q", r.stdout)
			}
			if e.itemsFile() != before {
				t.Error("一部だけ書き込まれた")
			}
			wantCode(t, e.run(cmd), 1, "id")
		})
	}
	// 1件でも JSON Lines（オブジェクト1行）
	if lines := parseLines(t, e.mustRun("done", "1", "--json")); len(lines) != 1 {
		t.Errorf("got %v", lines)
	}
}

func TestDoneText(t *testing.T) {
	e := newEnv(t)
	e.mustRun("add", "a")
	out := e.mustRun("done", "1")
	want := "  ID  P  ★  タイトル  タグ  期限  作成\n" +
		"✓  1  -     a                     2026-12-04 21:00\n"
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

func TestPriAndDue(t *testing.T) {
	e := newEnv(t)
	e.mustRun("add", "a")
	if m := parseObject(t, e.mustRun("pri", "1", "3", "--json")); m["priority"] != 3.0 {
		t.Errorf("got %v", m)
	}
	if m := parseObject(t, e.mustRun("pri", "1", "0", "--json")); m["priority"] != 0.0 {
		t.Errorf("got %v", m)
	}
	wantCode(t, e.run("pri", "1", "4"), 1, "優先度")
	wantCode(t, e.run("pri", "1", "x"), 1, "x")
	wantCode(t, e.run("pri", "1"), 1, "優先度")

	if m := parseObject(t, e.mustRun("due", "1", "mon", "--json")); m["due"] != "2026-12-07" {
		t.Errorf("got %v", m)
	}
	if m := parseObject(t, e.mustRun("due", "1", "none", "--json")); m["due"] != nil {
		t.Errorf("got %v", m)
	}
	wantCode(t, e.run("due", "1", "13/40"), 1, "13/40")
	wantCode(t, e.run("due", "1"), 1, "期限")
}

func TestLabel(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "work")
	e.mustRun("tag", "create", "home")
	e.mustRun("tag", "create", "meeting", "--prefix", "{date} ")
	e.mustRun("add", "a", "-t", "work")
	m := parseObject(t, e.mustRun("label", "1", "+home", "-work", "+meeting", "--json"))
	tags, _ := json.Marshal(m["tags"])
	if string(tags) != `["home","meeting"]` || m["title"] != "a" {
		t.Errorf("got %v", m)
	}
	before := e.itemsFile()
	wantCode(t, e.run("label", "1", "+hom"), 1, "home")
	wantCode(t, e.run("label", "1", "home"), 1, "+")
	wantCode(t, e.run("label", "1"), 1, "タグ")
	wantCode(t, e.run("label", "99", "+home"), 1, "99")
	if e.itemsFile() != before {
		t.Error("エラーなのに書き込まれた")
	}
}

func TestTagCommands(t *testing.T) {
	e := newEnv(t)
	out := e.mustRun("tag", "create", "work", "-d", "仕事", "--color", "blue")
	if out != "タグ work を登録しました\n" {
		t.Errorf("got %q", out)
	}
	m := parseObject(t, e.mustRun("tag", "create", "meeting", "--prefix", "{date} ", "--json"))
	if m["name"] != "meeting" || m["prefix"] != "{date} " {
		t.Errorf("got %v", m)
	}
	e.mustRun("add", "a", "-t", "work")
	e.mustRun("add", "b", "-t", "work")

	out = e.mustRun("tag", "ls")
	want := "" +
		"名前     件数  色    接頭辞     説明\n" +
		"meeting     0        \"{date} \"\n" +
		"work        2  blue             仕事\n"
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	lines := parseLines(t, e.mustRun("tag", "ls", "--json"))
	if len(lines) != 2 || lines[1]["name"] != "work" || lines[1]["count"] != 2.0 || lines[1]["description"] != "仕事" {
		t.Errorf("got %v", lines)
	}

	out = e.mustRun("tag", "edit", "work", "--color", "red", "-d", "")
	if out != "タグ work を変更しました\n" {
		t.Errorf("got %q", out)
	}
	m = parseObject(t, e.mustRun("tag", "edit", "work", "--prefix", "[w] ", "--json"))
	if m["color"] != "red" || m["description"] != "" || m["prefix"] != "[w] " {
		t.Errorf("got %v", m)
	}
	wantCode(t, e.run("tag", "edit", "work"), 1, "-d")

	wantCode(t, e.run("tag", "rm", "work"), 1, "2 件")
	if out := e.mustRun("tag", "rm", "meeting"); out != "タグ meeting を消しました\n" {
		t.Errorf("got %q", out)
	}
	e.mustRun("tag", "create", "old")
	m = parseObject(t, e.mustRun("tag", "rm", "old", "--json"))
	if m["name"] != "old" {
		t.Errorf("got %v", m)
	}

	wantCode(t, e.run("tag", "create", "work"), 1, "すでに")
	wantCode(t, e.run("tag", "create", "Bad"), 1, "Bad")
	wantCode(t, e.run("tag", "create", "x", "--color", "pink"), 1, "pink")
	wantCode(t, e.run("tag", "create"), 1, "タグ名")
	wantCode(t, e.run("tag"), 1, "create")
	wantCode(t, e.run("tag", "frob"), 1, "frob")
}

func TestTagLsEmpty(t *testing.T) {
	e := newEnv(t)
	if out := e.mustRun("tag", "ls"); out != "タグはありません\n" {
		t.Errorf("got %q", out)
	}
}

func TestErrorJSON(t *testing.T) {
	e := newEnv(t)
	r := e.run("show", "1", "--json")
	if r.code != 1 || r.stdout != "" {
		t.Errorf("got %+v", r)
	}
	m := parseObject(t, r.stderr)
	if m["error"] != "id 1 の項目はありません" || len(m) != 1 {
		t.Errorf("stderr = %s", r.stderr)
	}
	r = e.run("show", "1")
	if r.stderr != "bibou: id 1 の項目はありません\n" {
		t.Errorf("stderr = %q", r.stderr)
	}
}

func TestIOErrorExitCode2(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root では確かめられない")
	}
	e := newEnv(t)
	os.Chmod(e.dir, 0o500)
	t.Cleanup(func() { os.Chmod(e.dir, 0o700) })
	r := e.run("add", "x", "--json")
	if r.code != 2 {
		t.Errorf("code = %d, stderr=%s", r.code, r.stderr)
	}
	if m := parseObject(t, r.stderr); m["error"] == nil {
		t.Errorf("stderr = %s", r.stderr)
	}
}

func TestWarnings(t *testing.T) {
	e := newEnv(t)
	e.mustRun("add", "a")
	f, _ := os.OpenFile(filepath.Join(e.dir, "items.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("{broken\n")
	f.Close()

	r := e.run("ls")
	if r.code != 0 || !strings.HasPrefix(r.stderr, "警告: items.jsonl:2: ") {
		t.Errorf("got %+v", r)
	}
	r = e.run("ls", "--json")
	m := parseObject(t, strings.TrimSpace(r.stderr))
	if r.code != 0 || m["file"] != "items.jsonl" || m["line"] != 2.0 || !strings.HasPrefix(m["warning"].(string), "items.jsonl:2: ") {
		t.Errorf("got %+v", r)
	}
	if len(parseLines(t, r.stdout)) != 1 {
		t.Errorf("stdout = %s", r.stdout)
	}
}

func TestUsageErrors(t *testing.T) {
	e := newEnv(t)
	wantCode(t, e.run("frob"), 1, "frob")
	wantCode(t, e.run("done", "abc"), 1, "abc")
	wantCode(t, e.run("done", "0"), 1, "0")
	wantCode(t, e.run("show", "1", "2"), 1, "引数")
	r := e.run("frob", "--json")
	if m := parseObject(t, r.stderr); r.code != 1 || m["error"] == nil {
		t.Errorf("got %+v", r)
	}
}

func TestHelpAndVersion(t *testing.T) {
	e := newEnv(t)
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}, {"add", "-h"}} {
		r := e.run(args...)
		if r.code != 0 || !strings.Contains(r.stdout, "bibou add") || !strings.Contains(r.stdout, "bibou tag create") {
			t.Errorf("%v: got %+v", args, r)
		}
	}
	r := e.run("--version")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "bibou ") {
		t.Errorf("got %+v", r)
	}
}

func TestDoesNotTouchHome(t *testing.T) {
	// BIBOU_HOME を使うので、HOME の下には何も作らない
	home := t.TempDir()
	t.Setenv("HOME", home)
	e := newEnv(t)
	e.mustRun("add", "x")
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Errorf("HOME に書き込んだ: %v", entries)
	}
}

const importInput = `{"title":"見積もりを送る","tags":["meeting"],"priority":1,"due":"2026-12-10","source":"notes/mtg/1204.md"}
{"title":"資料を探す","id":99}
`

func TestImport(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "meeting", "--prefix", "{date} ")
	r := e.runIn(importInput, "import")
	if r.code != 0 {
		t.Fatalf("code=%d stderr=%s", r.code, r.stderr)
	}
	want := "" +
		"  ID  P  ★  タイトル        タグ     期限        作成\n" +
		"   1  1     見積もりを送る  meeting  2026-12-10  2026-12-04 21:00\n" +
		"   2  -     資料を探す                           2026-12-04 21:00\n" +
		"2件を取り込みました\n"
	if r.stdout != want {
		t.Errorf("got\n%s\nwant\n%s", r.stdout, want)
	}
	// 接頭辞は付かない
	if m := parseObject(t, e.mustRun("show", "1", "--json")); m["title"] != "見積もりを送る" || m["source"] != "notes/mtg/1204.md" {
		t.Errorf("got %v", m)
	}
}

func TestImportJSON(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "meeting")
	r := e.runIn(importInput, "import", "--json")
	lines := parseLines(t, r.stdout)
	if r.code != 0 || len(lines) != 2 || lines[0]["id"] != 1.0 || lines[1]["id"] != 2.0 {
		t.Errorf("got %+v", r)
	}
}

func TestImportDryRun(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "meeting")
	r := e.runIn(importInput, "import", "--dry-run")
	if r.code != 0 || !strings.HasSuffix(r.stdout, "2件を取り込む予定です（--dry-run のため書き込んでいません）\n") ||
		!strings.Contains(r.stdout, "見積もりを送る") {
		t.Errorf("got %+v", r)
	}
	if e.itemsFile() != "" {
		t.Error("--dry-run なのに書き込まれた")
	}
	r = e.runIn(importInput, "import", "--dry-run", "--json")
	if lines := parseLines(t, r.stdout); r.code != 0 || len(lines) != 2 {
		t.Errorf("got %+v", r)
	}
	if e.itemsFile() != "" {
		t.Error("--dry-run なのに書き込まれた")
	}
}

func TestImportErrors(t *testing.T) {
	e := newEnv(t)
	e.mustRun("tag", "create", "meeting")
	in := `{"title":"ok"}
{"title":"x","tags":["meetng"]}
{"title":"x","due":"today"}
`
	r := e.runIn(in, "import")
	want := "" +
		"bibou: 2行が不正なため取り込みませんでした\n" +
		"  2行目: 未登録のタグです: meetng（候補: meeting）\n" +
		"  3行目: 期限は YYYY-MM-DD の形式で指定してください: \"today\"\n"
	if r.code != 1 || r.stderr != want || r.stdout != "" {
		t.Errorf("code=%d\nstderr=\n%s\nwant\n%s", r.code, r.stderr, want)
	}

	r = e.runIn(in, "import", "--json")
	wantJSON := `{"error":"2行が不正なため取り込みませんでした","lines":[{"line":2,"error":"未登録のタグです: meetng（候補: meeting）"},{"line":3,"error":"期限は YYYY-MM-DD の形式で指定してください: \"today\""}]}` + "\n"
	if r.code != 1 || r.stderr != wantJSON {
		t.Errorf("code=%d\nstderr=%s\nwant  =%s", r.code, r.stderr, wantJSON)
	}
	if e.itemsFile() != "" {
		t.Error("不正な行があるのに書き込まれた")
	}

	wantCode(t, e.runIn("", "import", "extra"), 1, "extra")
}

func TestImportEmpty(t *testing.T) {
	e := newEnv(t)
	if out := e.mustRun("import"); out != "0件を取り込みました\n" {
		t.Errorf("got %q", out)
	}
}

func TestNoArgsStartsTUI(t *testing.T) {
	e := newEnv(t)
	var gotDir string
	orig := runTUI
	runTUI = func(a *app.App, dir string) error {
		gotDir = dir
		return nil
	}
	t.Cleanup(func() { runTUI = orig })
	if r := e.run(); r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	if gotDir != e.dir {
		t.Errorf("TUI に渡したデータディレクトリ = %q, want %q", gotDir, e.dir)
	}
}
