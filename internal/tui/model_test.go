package tui

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

var loc = time.FixedZone("TEST", 9*60*60)

// 2026-12-04 は金曜日
var baseTime = time.Date(2026, 12, 4, 21, 0, 0, 0, loc)

type env struct {
	t   *testing.T
	app *app.App
	m   *Model
}

// newEnv は一時ディレクトリにタグと項目を作り、TUI のモデルを作る。
// 項目は title の順に id 1, 2, 3, ... になる。
func newEnv(t *testing.T, items ...app.AddParams) *env {
	t.Helper()
	dir := t.TempDir()
	a := app.New(store.New(dir))
	a.Now = func() time.Time { return baseTime }
	for _, name := range []string{"work", "home"} {
		if _, err := a.TagCreate(name, app.TagParams{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.TagCreate("meeting", app.TagParams{Prefix: ptr("{date} ")}); err != nil {
		t.Fatal(err)
	}
	for _, p := range items {
		if _, err := a.Add(p); err != nil {
			t.Fatal(err)
		}
	}
	m, err := newModel(a)
	if err != nil {
		t.Fatal(err)
	}
	m.width, m.height = 100, 30
	e := &env{t: t, app: a, m: m}
	e.press("enter") // 起動するとホームが開くので、「すべて」（未完了の一覧）を開く
	e.press("j")     // カーソルは先頭の「＋ 新規作成」の行にあるので、最初の項目へ（決定事項 59）
	return e
}

// newEnvAtHome は newEnv と同じだが、ホームを開いたままにする。
func newEnvAtHome(t *testing.T, items ...app.AddParams) *env {
	t.Helper()
	e := newEnv(t, items...)
	e.press("h")
	return e
}

func ptr[T any](v T) *T { return &v }

func keyMsg(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+e":
		return tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

// press はキーを順に送り、最後のキーで返ったコマンドを返す。
func (e *env) press(keys ...string) tea.Cmd {
	e.t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		_, cmd = e.m.Update(keyMsg(k))
	}
	return cmd
}

// typeText は文字を1つずつ入力する。
func (e *env) typeText(s string) {
	for _, r := range s {
		e.m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (e *env) visibleIDs() []int64 {
	out := []int64{}
	for _, it := range e.m.items {
		out = append(out, it.ID)
	}
	return out
}

func (e *env) wantIDs(want ...int64) {
	e.t.Helper()
	if got := e.visibleIDs(); !slices.Equal(got, want) {
		e.t.Errorf("一覧の id = %v, want %v", got, want)
	}
}

func (e *env) get(id int64) *model.Item {
	e.t.Helper()
	it, err := e.app.Get(id)
	if err != nil {
		e.t.Fatal(err)
	}
	return it
}

func (e *env) cursorID() int64 {
	if it := e.m.current(); it != nil {
		return it.ID
	}
	return 0
}

func (e *env) view() string { return e.m.View().Content }

func titles(ts ...string) []app.AddParams {
	var ps []app.AddParams
	for _, s := range ts {
		ps = append(ps, app.AddParams{Title: s})
	}
	return ps
}

func TestListShowsOpenItemsInDefaultOrder(t *testing.T) {
	e := newEnv(t,
		app.AddParams{Title: "a", Priority: 0},
		app.AddParams{Title: "b", Priority: 1},
		app.AddParams{Title: "c", Priority: 2},
	)
	e.wantIDs(2, 3, 1)
	v := e.view()
	for _, s := range []string{"未完了", "優先度", "3件"} {
		if !strings.Contains(v, s) {
			t.Errorf("状態行に %q がない:\n%s", s, v)
		}
	}
}

// 一覧の右端に作成日時を出す。期限のない行でも同じ位置にそろえる。
// 狭くてタイトルが20桁を切るときは出さない（決定事項 57）。
func TestListShowsCreated(t *testing.T) {
	e := newEnv(t, app.AddParams{Title: "期限なし"})
	e.app.Now = func() time.Time { return baseTime.Add(-26*time.Hour - 30*time.Minute) }
	if _, err := e.app.Add(app.AddParams{Title: "期限あり", Due: "2026-12-10", Tags: []string{"work"}}); err != nil {
		t.Fatal(err)
	}
	e.app.Now = func() time.Time { return baseTime }
	e.m.Update(reloadMsg{})
	e.wantIDs(2, 1) // 期限ありが先

	col := func(line, s string) int {
		t.Helper()
		plain := ansi.Strip(line)
		i := strings.Index(plain, s)
		if i < 0 {
			t.Fatalf("%q がない: %q", s, plain)
		}
		return displayWidth(plain[:i])
	}
	lines := strings.Split(e.view(), "\n")[2:] // パンくずリストと新規作成の行の下
	c2 := col(lines[0], "2026-12-03 18:30")
	c1 := col(lines[1], "2026-12-04 21:00")
	if c1 != c2 {
		t.Errorf("作成日時の位置がそろわない: %d と %d\n%s\n%s", c2, c1, lines[0], lines[1])
	}
	if col(lines[0], "2026-12-10") >= c2 {
		t.Error("作成日時は期限の右")
	}

	// 狭い画面では出さない
	e.m.width = 40
	if v := e.view(); strings.Contains(v, "21:00") || !strings.Contains(v, "期限なし") {
		t.Errorf("狭い画面:\n%s", v)
	}
}

// homeTo はホームに戻り、i 番目の行（0: すべて, 1: home, 2: meeting, 3: work, 4: タグなし）にカーソルを置く。
func (e *env) homeTo(i int) {
	e.press("h")
	for range len(e.m.home) {
		e.press("k")
	}
	for range i {
		e.press("j")
	}
}

// firstLine は画面の一番上の行（パンくずリスト）。
func (e *env) firstLine() string {
	return ansi.Strip(strings.SplitN(e.view(), "\n", 2)[0])
}

func (e *env) wantCrumb(want string) {
	e.t.Helper()
	if got := e.firstLine(); got != want {
		e.t.Errorf("パンくず = %q, want %q", got, want)
	}
}

// どの画面でも一番上の行に、ホームからのパンくずリストを出す（決定事項 58）。
func TestBreadcrumb(t *testing.T) {
	e := newEnvAtHome(t, app.AddParams{Title: "見積もり", Tags: []string{"work"}}, app.AddParams{Title: "b"})
	e.wantCrumb("ホーム")
	e.press("c")
	e.wantCrumb("ホーム › 新規作成")
	e.press("esc", "?")
	e.wantCrumb("ホーム › キー一覧")
	e.press("esc")

	// ホーム: すべて, home, meeting, work, タグなし
	e.press("j", "j", "j", "enter")
	e.wantCrumb("ホーム › work")
	e.press("j", "enter")
	e.wantCrumb("ホーム › work › #1 見積もり")
	e.press("?")
	e.wantCrumb("ホーム › work › #1 見積もり › キー一覧")
	e.press("esc", "r")
	e.wantCrumb("ホーム › work › #1 見積もり › 編集")
	e.press("esc", "l")
	e.wantCrumb("ホーム › work › #1 見積もり › タグの付け外し")
	e.press("esc", "u", "l")
	e.wantCrumb("ホーム › work › タグの付け外し")
	e.press("esc", "c")
	e.wantCrumb("ホーム › work › 新規作成")
	e.press("esc", "/")
	e.wantCrumb("ホーム › work")
	e.press("esc")

	for _, tt := range []struct {
		keys []string
		want string
	}{
		{[]string{"g", "i"}, "ホーム › すべて"},
		{[]string{"g", "a"}, "ホーム › すべて（完了を含む）"},
		{[]string{"g", "d"}, "ホーム › 完了"},
		{[]string{"g", "t"}, "ホーム › 削除済み"},
		{[]string{"home:4", "enter"}, "ホーム › タグなし"},
		{[]string{"home:5", "enter"}, "ホーム › 完了"},
	} {
		if k, ok := strings.CutPrefix(tt.keys[0], "home:"); ok {
			n, _ := strconv.Atoi(k)
			e.homeTo(n)
			tt.keys = tt.keys[1:]
		}
		e.press(tt.keys...)
		e.wantCrumb(tt.want)
	}

	// 狭い画面では切る
	e.press("g", "i", "j", "j", "enter")
	e.m.width = 12
	if w := displayWidth(e.firstLine()); w > 12 {
		t.Errorf("幅 %d: %q", w, e.firstLine())
	}
}

// 未完了の一覧（ホームから開くすべて・タグ・タグなし）では、先頭が「＋ 新規作成」の行で、開いたときのカーソルはそこにある。
// Enter（o）で新規作成のフォームを開く。項目への操作はこの行では何もしない（決定事項 59）。
func TestNewItemRow(t *testing.T) {
	e := newEnvAtHome(t, app.AddParams{Title: "a", Tags: []string{"work"}}, app.AddParams{Title: "b"})
	e.press("enter") // すべて
	listLine := func(i int) string { return ansi.Strip(strings.Split(e.view(), "\n")[1+i]) }
	if e.cursorID() != 0 || !strings.Contains(listLine(0), "＋ 新規作成") {
		t.Fatalf("先頭が新規作成の行でカーソルがない: cursor=%d %q", e.cursorID(), listLine(0))
	}
	if !strings.Contains(listLine(1), "b") || !strings.Contains(listLine(2), "a") {
		t.Errorf("項目はその下: %q %q", listLine(1), listLine(2))
	}
	if !strings.Contains(e.view(), "2件") {
		t.Error("件数に新規作成の行を数えない")
	}
	// 項目への操作は何もしない
	e.press("e", "s", "#", "x", "+", "r", "l", "b")
	if e.m.mode != modeList || len(e.m.selected) != 0 || e.get(1).Status != model.StatusOpen || e.get(2).Star || e.get(2).Deleted() {
		t.Errorf("新規作成の行で項目が変わった: mode=%v selected=%v", e.m.mode, e.m.selected)
	}
	// 上下の移動
	e.press("k")
	if e.cursorID() != 0 {
		t.Error("先頭で止まる")
	}
	e.press("j")
	if e.cursorID() != 2 {
		t.Errorf("j で最初の項目へ: %d", e.cursorID())
	}
	e.press("k")
	if e.cursorID() != 0 {
		t.Error("k で新規作成の行へ戻る")
	}
	// Enter で新規作成
	e.press("enter")
	if e.m.mode != modeCreate {
		t.Fatalf("Enter で新規作成が開かない: mode=%v", e.m.mode)
	}
	e.typeText("c")
	e.press("enter")
	if e.m.mode != modeList || e.cursorID() != 3 {
		t.Errorf("作成したらその項目にカーソル: mode=%v cursor=%d", e.m.mode, e.cursorID())
	}

	// タグの一覧では、そのタグが入ったフォームを開く。o でも開く
	e.homeTo(3)
	e.press("enter", "o") // work
	if e.m.mode != modeCreate || e.m.form.fields[fieldTags].Value() != "work" {
		t.Errorf("mode=%v タグの欄=%q", e.m.mode, e.m.form.fields[fieldTags].Value())
	}
	e.press("esc")

	// 項目のない一覧でも新規作成の行を出す
	e.homeTo(2)
	e.press("enter") // meeting
	if v := e.view(); !strings.Contains(v, "＋ 新規作成") || strings.Contains(v, "項目はありません") {
		t.Errorf("空の一覧:\n%s", v)
	}

	// 最後の項目を完了にして一覧が空になったら、カーソルは新規作成の行に
	e.homeTo(3)
	e.press("enter", "j", "e") // work の一覧は a だけ
	if e.cursorID() != 0 || e.m.mode != modeList {
		t.Errorf("cursor=%d", e.cursorID())
	}

	// 完了・削除済み・完了を含むすべての一覧には出さず、カーソルは最初の項目
	for _, keys := range [][]string{{"g", "a"}, {"g", "d"}, {"g", "t"}} {
		e.press(keys...)
		if strings.Contains(e.view(), "＋ 新規作成") {
			t.Errorf("%v の一覧に新規作成の行がある", keys)
		}
	}
	e.press("g", "a")
	if e.cursorID() == 0 {
		t.Error("g→a の一覧のカーソルは最初の項目")
	}
}

// 入力欄があるときは、端末の本物のカーソルを入力の位置に置く。日本語入力の変換はそこに出る（決定事項 60）。
func TestRealCursorAtInput(t *testing.T) {
	e := newEnv(t, app.AddParams{Title: "見積もり"})
	// wantCursorAfter はカーソルがあり、その行のカーソルより左が before であることを確かめる。
	wantCursorAfter := func(before string) {
		t.Helper()
		v := e.m.View()
		if v.Cursor == nil {
			t.Fatalf("カーソルがない（%q の後ろのはず）", before)
		}
		lines := strings.Split(ansi.Strip(v.Content), "\n")
		y, x := v.Cursor.Y, v.Cursor.X
		if y < 0 || y >= len(lines) {
			t.Fatalf("y=%d は画面の外", y)
		}
		if got := ansi.Truncate(lines[y], x, ""); got != before {
			t.Errorf("カーソルの左 = %q, want %q（x=%d y=%d 行=%q）", got, before, x, y, lines[y])
		}
	}
	noCursor := func() {
		t.Helper()
		if c := e.m.View().Cursor; c != nil {
			t.Errorf("入力欄がないのにカーソルがある: %+v", c)
		}
	}

	noCursor() // 一覧

	// 新規作成のフォーム
	e.press("c")
	wantCursorAfter("> タイトル  ")
	e.typeText("日本")
	wantCursorAfter("> タイトル  日本")
	e.press("down")
	e.typeText("wo")
	wantCursorAfter("> タグ      wo")
	e.press("esc")

	// 編集のフォーム（上に説明の行がある）。スターの欄ではカーソルを出さない
	e.press("r")
	wantCursorAfter("> タイトル  見積もり")
	e.press("down", "down", "down", "down")
	noCursor()
	e.press("down")
	wantCursorAfter("> source    ")
	e.press("esc")

	// 検索と期限は下の入力欄
	e.press("/")
	e.typeText("見")
	wantCursorAfter("/見")
	e.press("esc", "b")
	e.typeText("fri")
	wantCursorAfter("期限: fri")
	e.press("esc")
	noCursor()
}

// 一覧の左端に ID を出す。桁は一覧の中で一番大きい ID にそろえ、右そろえにする（決定事項 61）。
func TestListShowsID(t *testing.T) {
	var ps []app.AddParams
	for i := 1; i <= 12; i++ {
		ps = append(ps, app.AddParams{Title: fmt.Sprintf("項目%d", i)})
	}
	e := newEnv(t, ps...)
	lines := strings.Split(ansi.Strip(e.view()), "\n")
	// 0: パンくずリスト、1: 新規作成の行、2〜: 新しい順に 12, 11, ...
	if !strings.HasPrefix(lines[2], " 12 ") || !strings.Contains(lines[2], "項目12") {
		t.Errorf("12 の行: %q", lines[2])
	}
	if !strings.HasPrefix(lines[5], "  9 ") || !strings.Contains(lines[5], "項目9") {
		t.Errorf("9 の行は右そろえ: %q", lines[5])
	}
	// タイトルの列がそろい、新規作成の行もタイトルの列から始まる
	title := func(line, s string) int { return displayWidth(line[:strings.Index(line, s)]) }
	if a, b, c := title(lines[2], "項目12"), title(lines[5], "項目9"), title(lines[1], "＋ 新規作成"); a != b || a != c {
		t.Errorf("タイトルの列がそろわない: %d %d %d", a, b, c)
	}
}

func TestMoveCursor(t *testing.T) {
	e := newEnv(t, titles("a", "b", "c")...) // 同じ優先度・期限なので新しい順に 3, 2, 1
	if e.cursorID() != 3 {
		t.Fatalf("最初のカーソルは先頭: %d", e.cursorID())
	}
	e.press("j", "j", "j")
	if e.cursorID() != 1 {
		t.Errorf("末尾で止まる: %d", e.cursorID())
	}
	e.press("k", "up", "k", "k")
	if e.cursorID() != 0 || !e.m.onNewRow() {
		t.Errorf("先頭の新規作成の行で止まる: %d", e.cursorID())
	}
}

func TestDoneRemovesFromOpenListAndUndo(t *testing.T) {
	e := newEnv(t, titles("a", "b", "c")...)
	e.press("j", "e") // 3, 2, 1 の2番目の b を完了
	if e.get(2).Status != model.StatusDone {
		t.Fatal("完了になっていない")
	}
	e.wantIDs(3, 1)
	if e.cursorID() != 1 {
		t.Errorf("カーソルは次の項目へ: %d", e.cursorID())
	}
	e.press("z")
	if e.get(2).Status != model.StatusOpen {
		t.Fatal("z で戻らない")
	}
	e.wantIDs(3, 2, 1)
}

func TestUndoMultipleSteps(t *testing.T) {
	e := newEnv(t, titles("a", "b")...)
	e.press("s", "+", "e")
	e.press("z", "z", "z")
	it := e.get(1)
	if it.Star || it.Priority != 0 || it.Status != model.StatusOpen {
		t.Errorf("3回の z で3つとも戻る: %+v", it)
	}
	e.press("z") // 戻すものがなければ何もしない
	if !strings.Contains(e.m.message, "元に戻す操作はありません") {
		t.Errorf("message = %q", e.m.message)
	}
}

func TestDoneListReopens(t *testing.T) {
	e := newEnv(t, titles("a", "b")...)
	e.app.Done(1, 2)
	e.press("g", "d")
	e.wantIDs(2, 1)
	if !strings.Contains(e.view(), "完了") {
		t.Error("状態行が完了一覧になっていない")
	}
	e.press("e")
	if e.get(2).Status != model.StatusOpen {
		t.Error("完了一覧の e は未完了に戻す")
	}
	e.wantIDs(1)
}

func TestAllListTogglesPerItem(t *testing.T) {
	e := newEnv(t, titles("a", "b")...)
	e.app.Done(2)
	e.press("g", "a")
	e.wantIDs(2, 1)
	e.press("*", "a", "e")
	if e.get(1).Status != model.StatusDone || e.get(2).Status != model.StatusOpen {
		t.Error("すべての一覧では項目ごとに切り替える")
	}
}

func TestDeleteAndRestore(t *testing.T) {
	e := newEnv(t, titles("a", "b")...)
	e.press("#") // 先頭の b（新しい順）
	if !e.get(2).Deleted() {
		t.Fatal("削除の印が付かない")
	}
	e.wantIDs(1)
	e.press("g", "t")
	e.wantIDs(2)
	e.press("#") // 削除済み一覧では復元
	if e.get(2).Deleted() {
		t.Error("削除済み一覧の # は復元する")
	}
	e.wantIDs()
}

func TestSelectionAppliesAndClears(t *testing.T) {
	e := newEnv(t, titles("a", "b", "c")...)
	e.press("x", "j", "j", "x") // a と c を選ぶ
	if !strings.Contains(e.view(), "2件選択") {
		t.Errorf("選択の件数が出ない:\n%s", e.view())
	}
	e.press("e")
	if e.get(1).Status != model.StatusDone || e.get(2).Status != model.StatusOpen || e.get(3).Status != model.StatusDone {
		t.Error("選択した項目だけが完了になる")
	}
	if len(e.m.selected) != 0 {
		t.Error("操作のあとは選択を解除する")
	}
	e.press("z")
	if e.get(1).Status != model.StatusOpen || e.get(3).Status != model.StatusOpen {
		t.Error("1回の z でまとめて戻る")
	}

	e.press("*", "a")
	if len(e.m.selected) != 3 {
		t.Errorf("すべて選択: %d", len(e.m.selected))
	}
	e.press("*", "n")
	if len(e.m.selected) != 0 {
		t.Error("選択解除")
	}
	e.press("x", "x")
	if len(e.m.selected) != 0 {
		t.Error("x をもう一度押すと選択が外れる")
	}
}

func TestStarAndPriority(t *testing.T) {
	e := newEnv(t, app.AddParams{Title: "a"}, app.AddParams{Title: "b", Star: true})
	e.press("*", "a", "s")
	if !e.get(1).Star || !e.get(2).Star {
		t.Error("混ざっていれば全件に付く")
	}
	e.press("+", "+") // カーソルは先頭の b
	if e.get(2).Priority != 2 {
		t.Errorf("+ を2回: %d", e.get(2).Priority)
	}
	e.press("-", "-", "-")
	if e.get(2).Priority != 0 {
		t.Errorf("- で なし まで下がる: %d", e.get(2).Priority)
	}
}

func TestSortCycles(t *testing.T) {
	e := newEnv(t,
		app.AddParams{Title: "b", Priority: 1, Due: "2026-12-20"},
		app.AddParams{Title: "a", Priority: 2, Due: "2026-12-10"},
	)
	e.wantIDs(1, 2)
	e.press("S")
	if !strings.Contains(e.view(), "期限") {
		t.Error("並び順が期限になっていない")
	}
	e.wantIDs(2, 1)
	e.press("S", "S")
	if !strings.Contains(e.view(), "タイトル") {
		t.Error("並び順がタイトルになっていない")
	}
	e.wantIDs(2, 1)
	e.press("S")
	e.wantIDs(1, 2)
}

func TestSearchFiltersLive(t *testing.T) {
	e := newEnv(t, app.AddParams{Title: "見積もり"}, app.AddParams{Title: "資料", Body: "見積もりを添付"}, app.AddParams{Title: "週報"})
	e.press("/")
	e.typeText("見積")
	e.wantIDs(2, 1)
	e.press("enter")
	e.wantIDs(2, 1)
	if !strings.Contains(e.view(), "見積") {
		t.Error("状態行に検索語が出ない")
	}
	// 確定したあとも絞り込みは残り、j/k などの操作ができる
	e.press("j")
	if e.cursorID() != 1 {
		t.Errorf("cursor = %d", e.cursorID())
	}
	// もう一度 / を押して Esc で解除
	e.press("/", "esc")
	e.wantIDs(3, 2, 1)
}

func TestHomeMenu(t *testing.T) {
	// 起動するとホーム。すべて・各タグ（名前順）・タグなしを、未完了の件数付きで出す（決定事項 46）
	e := newEnvAtHome(t,
		app.AddParams{Title: "a", Tags: []string{"work"}},
		app.AddParams{Title: "b", Tags: []string{"home"}},
		app.AddParams{Title: "c", Tags: []string{"work"}},
		app.AddParams{Title: "d"},
		app.AddParams{Title: "e"},
	)
	e.app.Done(3, 5)
	e.m.Update(reloadMsg{})
	if e.m.mode != modeHome {
		t.Fatalf("mode = %v", e.m.mode)
	}
	v := e.view()
	want := []string{"すべて", "home", "meeting", "work", "タグなし"}
	last := -1
	for _, w := range want {
		i := strings.Index(v, w)
		if i < 0 || i < last {
			t.Fatalf("ホームに %q がない、または順番が違う:\n%s", w, v)
		}
		last = i
	}
	counts := map[string]int{}
	for _, en := range e.m.home {
		counts[en.label] = en.count
	}
	wantCounts := map[string]int{"すべて": 3, "home": 1, "meeting": 0, "work": 1, "タグなし": 1}
	for k, n := range wantCounts {
		if counts[k] != n {
			t.Errorf("%s の件数 = %d, want %d", k, counts[k], n)
		}
	}

	// work を開くと、work の付いた未完了だけ
	e.press("j", "j", "j", "enter")
	if e.m.mode != modeList {
		t.Fatal("一覧が開かない")
	}
	e.wantIDs(1)
	if !strings.Contains(e.view(), "タグ: work") {
		t.Error("状態行にタグ名が出ない")
	}

	// h でホームに戻る。カーソルは前に選んだところのまま
	e.press("h")
	if e.m.mode != modeHome || e.m.homeCursor != 3 {
		t.Errorf("mode=%v homeCursor=%d", e.m.mode, e.m.homeCursor)
	}

	// タグなし
	e.press("j", "enter")
	e.wantIDs(4)
	if !strings.Contains(e.view(), "タグなし") {
		t.Error("状態行に「タグなし」が出ない")
	}

	// すべて = 未完了の一覧
	e.press("h", "k", "k", "k", "k", "enter")
	e.wantIDs(4, 2, 1)
}

// ホームの一番下に、空行をはさんで「完了」を置く。件数は完了した項目の数（決定事項 62）。
func TestHomeDoneRow(t *testing.T) {
	e := newEnvAtHome(t, app.AddParams{Title: "a"}, app.AddParams{Title: "b"}, app.AddParams{Title: "c"})
	e.app.Done(1, 2)
	e.app.Remove(2) // 削除済みは数えない
	e.m.Update(reloadMsg{})
	last := e.m.home[len(e.m.home)-1]
	if last.label != "完了" || last.count != 1 {
		t.Fatalf("最後の行 = %+v", last)
	}
	lines := strings.Split(ansi.Strip(e.view()), "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "完了") })
	if i < 2 || strings.TrimSpace(lines[i-1]) != "" || !strings.Contains(lines[i-2], "タグなし") {
		t.Errorf("タグなしと完了の間に空行がない:\n%s", strings.Join(lines, "\n"))
	}
	e.homeTo(len(e.m.home) - 1)
	e.press("enter")
	e.wantIDs(1)
	e.wantCrumb("ホーム › 完了")
}

// ホームでタグの行を + で上へ、- で下へ動かす。z で戻せる。タグ以外の行では何もしない（決定事項 63）。
func TestHomeMoveTag(t *testing.T) {
	e := newEnvAtHome(t, app.AddParams{Title: "a"})
	names := func() string {
		var out []string
		for _, en := range e.m.home {
			if en.kind == kindTag {
				out = append(out, en.label)
			}
		}
		return strings.Join(out, ",")
	}
	if got := names(); got != "home,meeting,work" {
		t.Fatalf("はじめは名前順: %s", got)
	}
	e.homeTo(3) // work
	e.press("+")
	if got := names(); got != "home,work,meeting" {
		t.Errorf("+ で上へ: %s", got)
	}
	if e.m.home[e.m.homeCursor].label != "work" {
		t.Errorf("カーソルは動かしたタグについていく: %s", e.m.home[e.m.homeCursor].label)
	}
	if e.m.message != "タグ work を上へ動かしました（z で元に戻す）" {
		t.Errorf("message = %q", e.m.message)
	}
	e.press("+", "+") // 先頭のタグより上には行かない
	if got := names(); got != "work,home,meeting" {
		t.Errorf("先頭で止まる: %s", got)
	}
	if e.m.message != "変更はありません" {
		t.Errorf("message = %q", e.m.message)
	}
	e.press("-")
	if got := names(); got != "home,work,meeting" {
		t.Errorf("- で下へ: %s", got)
	}
	e.press("z")
	if got := names(); got != "work,home,meeting" {
		t.Errorf("z で戻す: %s", got)
	}
	// タグ以外の行（すべて）では何もしない
	e.homeTo(0)
	e.press("-")
	if got := names(); got != "work,home,meeting" || e.m.message != "" {
		t.Errorf("すべての行の -: %s %q", got, e.m.message)
	}
	// タグの付け外しとフォームの補完も同じ並び
	e.press("enter", "c")
	if got := strings.Join(e.m.form.tagNames, ","); got != "work,home,meeting" {
		t.Errorf("補完の候補: %s", got)
	}
	e.press("esc", "j", "l")
	var picked []string
	for _, tg := range e.m.picker.tags {
		picked = append(picked, tg.Name)
	}
	if got := strings.Join(picked, ","); got != "work,home,meeting" {
		t.Errorf("タグの付け外し: %s", got)
	}
}

func TestHomeKeyFromAnywhere(t *testing.T) {
	e := newEnv(t, titles("a", "b")...)
	// 検索と選択を解除してホームへ
	e.press("x", "/")
	e.typeText("a")
	e.press("enter", "h")
	if e.m.mode != modeHome || e.m.query != "" || len(e.m.selected) != 0 {
		t.Errorf("mode=%v query=%q selected=%v", e.m.mode, e.m.query, e.m.selected)
	}
	// 詳細画面から
	e.press("enter", "j", "enter") // 一覧の先頭は新規作成の行なので、項目へ動いてから開く
	if e.m.mode != modeDetail {
		t.Fatal("詳細が開かない")
	}
	e.press("h")
	if e.m.mode != modeHome {
		t.Error("詳細画面から h でホームに戻らない")
	}
	// g → l もホーム
	e.press("enter", "g", "l")
	if e.m.mode != modeHome {
		t.Error("g → l でホームが開かない")
	}
}

func TestHomeGlobalKeys(t *testing.T) {
	e := newEnvAtHome(t, titles("a")...)
	e.app.Done(1)
	// g → d で完了一覧へ
	e.press("g", "d")
	if e.m.mode != modeList || e.m.kind != kindDone {
		t.Errorf("mode=%v kind=%v", e.m.mode, e.m.kind)
	}
	// 項目の操作はホームでは何もしない
	e.press("h", "e", "#", "s", "x")
	if e.m.mode != modeHome || e.get(1).Status != model.StatusDone || e.get(1).Deleted() {
		t.Error("ホームで項目の操作をした")
	}
	// c で作成し、ホームに戻る。件数が増える
	e.press("c")
	e.typeText("新しい項目")
	e.press("enter")
	if e.m.mode != modeHome || e.m.home[0].count != 1 {
		t.Errorf("作成後はホームに戻り、件数が増える: mode=%v count=%d", e.m.mode, e.m.home[0].count)
	}
	// z で作成を戻す
	e.press("z")
	if e.m.home[0].count != 0 {
		t.Errorf("z のあと件数が戻らない: %d", e.m.home[0].count)
	}
	// ? と q
	e.press("?")
	if e.m.mode != modeHelp {
		t.Error("ホームで ? が使えない")
	}
	e.press("esc")
	if e.m.mode != modeHome {
		t.Error("ヘルプを閉じたらホームに戻る")
	}
	e.press("q")
	if !isQuit(e.press("y")) {
		t.Error("ホームで q → y で終了しない")
	}
}

func TestLabelPickerThreeStates(t *testing.T) {
	e := newEnv(t,
		app.AddParams{Title: "a", Tags: []string{"work"}},
		app.AddParams{Title: "b", Tags: []string{"work", "home"}},
	)
	e.press("*", "a", "l")
	if e.m.mode != modeLabel {
		t.Fatal("タグの付け外しが開かない")
	}
	v := e.view()
	// home は一部、meeting はなし、work は全件
	for _, s := range []string{"[-] home", "[ ] meeting", "[x] work"} {
		if !strings.Contains(v, s) {
			t.Errorf("%q がない:\n%s", s, v)
		}
	}
	// meeting を付け、work を外す。home は [-] のまま触れない
	e.press("j", "space", "j", "space", "enter")
	a, b := e.get(1), e.get(2)
	if !slices.Equal(a.Tags, []string{"meeting"}) || !slices.Equal(b.Tags, []string{"home", "meeting"}) {
		t.Errorf("a=%v b=%v", a.Tags, b.Tags)
	}
	if a.Title != "a" {
		t.Error("label では接頭辞を付けない")
	}

	// [-] は [x] → [ ] → [-] と巡る
	e.press("*", "a", "l")
	e.press("space")
	if !strings.Contains(e.view(), "[x] home") {
		t.Error("[-] の次は [x]")
	}
	e.press("space")
	if !strings.Contains(e.view(), "[ ] home") {
		t.Error("[x] の次は [ ]")
	}
	e.press("space")
	if !strings.Contains(e.view(), "[-] home") {
		t.Error("[ ] の次は [-] に戻る")
	}
	e.press("esc")
	if e.m.mode != modeList || !slices.Equal(e.get(2).Tags, []string{"home", "meeting"}) {
		t.Error("Esc では何も変えない")
	}
}

func TestDue(t *testing.T) {
	e := newEnv(t, titles("a")...)
	e.press("b")
	e.typeText("+3d")
	e.press("enter")
	if got := e.get(1).Due; got != "2026-12-07" {
		t.Errorf("due = %q", got)
	}
	e.press("b")
	e.typeText("13/40")
	e.press("enter")
	if e.m.mode != modeDue || e.m.message == "" {
		t.Error("不正な期限なら入力欄に残ってエラーを出す")
	}
	e.press("esc")
	e.press("b")
	e.typeText("none")
	e.press("enter")
	if got := e.get(1).Due; got != "" {
		t.Errorf("none で外れる: %q", got)
	}
}

func TestCreateWithPrefix(t *testing.T) {
	e := newEnv(t)
	e.press("c")
	if e.m.mode != modeCreate {
		t.Fatal("新規作成が開かない")
	}
	e.typeText("定例")
	e.press("down")
	e.typeText("mee")
	e.press("tab") // 補完
	e.press("down")
	e.typeText("1")
	e.press("down")
	e.typeText("tomorrow")
	e.press("enter")
	if e.m.mode != modeList {
		t.Fatalf("作成後は一覧に戻る: mode=%v message=%q", e.m.mode, e.m.message)
	}
	it := e.get(1)
	if it.Title != "2026-12-04 定例" || !slices.Equal(it.Tags, []string{"meeting"}) || it.Priority != 1 || it.Due != "2026-12-05" {
		t.Errorf("作成された項目: %+v", it)
	}
	e.press("z")
	if !e.get(1).Deleted() {
		t.Error("新規作成を戻すと削除の印が付く")
	}
}

// タグの一覧から新規作成すると、そのタグがはじめから入っている。消したり足したりできる（決定事項 56）。
// 「すべて」「タグなし」の一覧とホームからは入れない。
func TestCreateInTagListPrefillsTag(t *testing.T) {
	e := newEnvAtHome(t)
	// ホーム: すべて, home, meeting, work, タグなし
	e.press("j", "j", "enter") // meeting の一覧
	e.press("c")
	if got := e.m.form.fields[fieldTags].Value(); got != "meeting" {
		t.Fatalf("タグの欄 = %q, want meeting", got)
	}
	e.typeText("定例")
	e.press("enter")
	it := e.get(1)
	if it.Title != "2026-12-04 定例" || !slices.Equal(it.Tags, []string{"meeting"}) {
		t.Errorf("作成された項目: %+v（接頭辞もふつうに付く）", it)
	}
	e.wantIDs(1)

	// 入っているタグに足せる
	e.press("c")
	e.typeText("週報")
	e.press("down")
	e.typeText(",work")
	e.press("enter")
	if it := e.get(2); !slices.Equal(it.Tags, []string{"meeting", "work"}) {
		t.Errorf("tags = %v", it.Tags)
	}

	// ホームでは、カーソルがタグの行にあっても入れない
	e.press("h", "c")
	if e.m.mode != modeCreate || e.m.form.fields[fieldTags].Value() != "" {
		t.Errorf("ホームの c: mode=%v タグの欄=%q", e.m.mode, e.m.form.fields[fieldTags].Value())
	}
	e.press("esc")

	// 「すべて」と「タグなし」の一覧でも入れない
	for _, keys := range [][]string{{"g", "a"}, {"h", "j", "j", "j", "j", "enter"}} {
		e.press(keys...)
		e.press("c")
		if e.m.mode != modeCreate || e.m.form.fields[fieldTags].Value() != "" {
			t.Errorf("%v のあとの c: mode=%v タグの欄=%q", keys, e.m.mode, e.m.form.fields[fieldTags].Value())
		}
		e.press("esc")
	}
}

func TestCreateValidation(t *testing.T) {
	e := newEnv(t)
	e.press("c", "down")
	e.typeText("wrk")
	e.press("up")
	e.typeText("x")
	e.press("enter")
	if e.m.mode != modeCreate || !strings.Contains(e.m.message, "work") {
		t.Errorf("未登録のタグは候補付きのエラーで、フォームに残る: mode=%v %q", e.m.mode, e.m.message)
	}
	if _, err := e.app.Get(1); err == nil {
		t.Error("書き込まれた")
	}
	e.press("esc")
	if e.m.mode != modeList {
		t.Error("Esc で取り消す")
	}
}

func TestCreateWithBodyEditor(t *testing.T) {
	e := newEnv(t)
	e.m.execEditor = fakeEditor("本文の1行目\n2行目\n")
	e.press("c")
	e.typeText("メモ")
	cmd := e.press("ctrl+e")
	e.m.Update(cmd())
	if e.m.mode != modeCreate || !strings.Contains(e.view(), "2行") {
		t.Errorf("エディタを閉じたらフォームに戻り、本文の行数を出す:\n%s", e.view())
	}
	e.press("enter")
	if it := e.get(1); it.Body != "本文の1行目\n2行目" {
		t.Errorf("body = %q", it.Body)
	}
}

func TestEditBody(t *testing.T) {
	e := newEnv(t, titles("a")...)
	e.m.execEditor = fakeEditor("新しい本文\n")
	cmd := e.press("E")
	e.m.Update(cmd())
	if got := e.get(1).Body; got != "新しい本文" {
		t.Errorf("body = %q", got)
	}
	e.press("z")
	if got := e.get(1).Body; got != "" {
		t.Errorf("z で戻らない: %q", got)
	}
}

// fakeEditor はエディタの代わりに、ファイルを content で上書きする。
func fakeEditor(content string) func(path string, done func(error) tea.Msg) tea.Cmd {
	return func(path string, done func(error) tea.Msg) tea.Cmd {
		return func() tea.Msg {
			return done(os.WriteFile(path, []byte(content), 0o600))
		}
	}
}

func TestDetailView(t *testing.T) {
	// a を後に作り、新しい順で先頭に来るようにする（a が id 2）
	e := newEnv(t, app.AddParams{Title: "b"}, app.AddParams{Title: "a", Body: "本文です", Source: "notes/mtg/1204.md"})
	e.press("enter")
	if e.m.mode != modeDetail {
		t.Fatal("詳細が開かない")
	}
	v := e.view()
	for _, s := range []string{"a", "本文です", "notes/mtg/1204.md"} {
		if !strings.Contains(v, s) {
			t.Errorf("詳細に %q がない", s)
		}
	}
	e.press("s") // スターは詳細画面のまま
	if !e.get(2).Star || e.m.mode != modeDetail {
		t.Error("s のあとも詳細画面のまま")
	}
	e.press("e") // 一覧から外れるので一覧に戻り、次の項目へ
	if e.m.mode != modeList || e.cursorID() != 1 {
		t.Errorf("mode=%v cursor=%d", e.m.mode, e.cursorID())
	}
	e.press("o", "u")
	if e.m.mode != modeList {
		t.Error("u で一覧に戻る")
	}
}

func TestHelpAndQuit(t *testing.T) {
	e := newEnv(t, titles("a")...)
	e.press("?")
	if e.m.mode != modeHelp || !strings.Contains(e.view(), "元に戻す") {
		t.Fatal("ヘルプが開かない")
	}
	e.press("esc")
	if e.m.mode != modeList {
		t.Error("Esc でヘルプを閉じる")
	}
	// 入力欄の中の q は文字
	e.press("/")
	e.typeText("q")
	if e.m.search.Value() != "q" {
		t.Errorf("検索欄の q は文字: %q", e.m.search.Value())
	}
}

func TestReloadKeepsCursorAndSelection(t *testing.T) {
	e := newEnv(t, titles("b", "c", "d")...)
	e.press("j", "x") // 新しい順で d, c, b。c を選び、カーソルも c
	// ほかのプロセス（CLI）が書き込んだ
	if _, err := e.app.Add(app.AddParams{Title: "a", Priority: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.Done(1); err != nil {
		t.Fatal(err)
	}
	e.m.Update(reloadMsg{})
	e.wantIDs(4, 3, 2)
	if e.cursorID() != 2 {
		t.Errorf("カーソルは同じ項目に残る: %d", e.cursorID())
	}
	if !e.m.selected[2] || len(e.m.selected) != 1 {
		t.Errorf("選択も残る: %v", e.m.selected)
	}
	// カーソルの項目が消えたら、同じ位置の項目へ
	if _, err := e.app.Done(2); err != nil {
		t.Fatal(err)
	}
	e.m.Update(reloadMsg{})
	if e.cursorID() != 3 || len(e.m.selected) != 0 {
		t.Errorf("cursor=%d selected=%v", e.cursorID(), e.m.selected)
	}
}

func TestErrorsShowInStatusLine(t *testing.T) {
	e := newEnv(t)
	e.press("e") // 項目がない
	if e.m.message != "" {
		t.Errorf("対象がなければ何もしない: %q", e.m.message)
	}
}

func TestWindowSize(t *testing.T) {
	e := newEnv(t, titles(strings.Repeat("長いタイトル", 20))...)
	e.m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	for _, line := range strings.Split(e.view(), "\n") {
		if w := displayWidth(line); w > 40 {
			t.Errorf("画面の幅を超えた行（%d桁）: %q", w, line)
		}
	}
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	var ps []app.AddParams
	for i := range 50 {
		ps = append(ps, app.AddParams{Title: "item" + string(rune('A'+i%26)) + strings.Repeat("x", i/26)})
	}
	e := newEnv(t, ps...)
	e.m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	for range 30 {
		e.press("j")
	}
	cur := e.m.current().Title
	if !strings.Contains(e.view(), cur) {
		t.Errorf("カーソルの項目 %q が画面にない", cur)
	}
}

func TestPasteGoesToActiveInput(t *testing.T) {
	e := newEnv(t, app.AddParams{Title: "見積もり"}, app.AddParams{Title: "週報"})
	// 一覧では何もしない
	e.m.Update(tea.PasteMsg{Content: "e"})
	if e.get(1).Status != model.StatusOpen {
		t.Fatal("一覧での貼り付けを操作として扱った")
	}
	// 検索欄に貼り付けると絞り込む
	e.press("/")
	e.m.Update(tea.PasteMsg{Content: "週報"})
	e.wantIDs(2)
	e.press("esc")
	// 新規作成のフォームに貼り付ける
	e.press("c")
	e.m.Update(tea.PasteMsg{Content: "貼り付けたタイトル"})
	e.press("enter")
	if it := e.get(3); it.Title != "貼り付けたタイトル" {
		t.Errorf("title = %q", it.Title)
	}
	// 期限の入力欄に貼り付ける
	e.press("b")
	e.m.Update(tea.PasteMsg{Content: "tomorrow"})
	e.press("enter")
	if got := e.get(3).Due; got != "2026-12-05" {
		t.Errorf("due = %q", got)
	}
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQuitAsksForConfirmation(t *testing.T) {
	// q は確認してから終了する。y か、もう一度 q で終了し、それ以外のキーは取り消す（決定事項 41）
	for _, scr := range []string{"list", "detail", "help"} {
		e := newEnv(t, titles("a", "b")...)
		switch scr {
		case "detail":
			e.press("enter")
		case "help":
			e.press("?")
		}
		before := e.m.mode
		if isQuit(e.press("q")) {
			t.Fatalf("%s: q ですぐに終了した", scr)
		}
		if !strings.Contains(e.view(), "終了しますか？ (y/n)") {
			t.Errorf("%s: 確認が出ない:\n%s", scr, e.view())
		}
		if !isQuit(e.press("y")) {
			t.Errorf("%s: y で終了しない", scr)
		}

		e.press("q")
		if !isQuit(e.press("q")) {
			t.Errorf("%s: もう一度 q で終了しない", scr)
		}

		// それ以外のキーは取り消すだけで、操作としては扱わない
		e.press("q")
		if isQuit(e.press("e")) {
			t.Errorf("%s: e で終了した", scr)
		}
		if e.get(1).Status != model.StatusOpen {
			t.Errorf("%s: 取り消しのキーを操作として扱った", scr)
		}
		if strings.Contains(e.view(), "終了しますか") || e.m.mode != before {
			t.Errorf("%s: 取り消したあとも確認が残っている、または画面が変わった", scr)
		}
	}

	// Ctrl+C はすぐに終了する
	e := newEnv(t, titles("a")...)
	if !isQuit(e.press("ctrl+c")) {
		t.Error("Ctrl+C ですぐに終了しない")
	}
}

func TestNoticesAfterActions(t *testing.T) {
	// 操作のたびに、何をしたかと元に戻し方を状態行に出す（決定事項 44）
	e := newEnv(t,
		// 新しい順に並ぶので、見積もりを最後に作って先頭にする
		app.AddParams{Title: "週報"},
		app.AddParams{Title: "資料"},
		app.AddParams{Title: "見積もり", Tags: []string{"work"}},
	)
	tests := []struct {
		keys []string
		want string
	}{
		{[]string{"e"}, "完了にしました: 見積もり（z で元に戻す）"},
		{[]string{"z"}, "元に戻しました"},
		{[]string{"x", "j", "x", "e"}, "2件を完了にしました（z で元に戻す）"},
		{[]string{"z"}, "元に戻しました"},
		{[]string{"s"}, "スターを付けました: 見積もり（z で元に戻す）"},
		{[]string{"s"}, "スターを外しました: 見積もり（z で元に戻す）"},
		{[]string{"+"}, "優先度を 3（低）にしました: 見積もり（z で元に戻す）"},
		{[]string{"-"}, "優先度を なし にしました: 見積もり（z で元に戻す）"},
		{[]string{"-"}, "変更はありません"},
		{[]string{"b", "t", "o", "m", "o", "r", "r", "o", "w", "enter"}, "期限を 2026-12-05 にしました: 見積もり（z で元に戻す）"},
		{[]string{"l", "space", "enter"}, "タグを変更しました: 見積もり（z で元に戻す）"},
		{[]string{"#"}, "削除しました: 見積もり（z で元に戻す）"},
		{[]string{"g", "t", "#"}, "復元しました: 見積もり（z で元に戻す）"},
		{[]string{"g", "d", "g", "i", "g", "a"}, ""},
	}
	for _, tt := range tests {
		e.press(tt.keys...)
		if tt.want != "" && e.m.message != tt.want {
			t.Errorf("%v: message = %q, want %q", tt.keys, e.m.message, tt.want)
		}
	}

	// 「変更はありません」の操作は z の対象にしない
	e2 := newEnv(t, app.AddParams{Title: "a", Priority: 1})
	e2.press("+")
	e2.press("z")
	if e2.m.message != "元に戻す操作はありません" {
		t.Errorf("変更のない操作を z の対象にした: %q", e2.m.message)
	}

	// 混ざった一覧での e
	e3 := newEnv(t, titles("a", "b")...)
	e3.app.Done(2)
	e3.press("g", "a", "*", "a", "e")
	if e3.m.message != "2件の完了／未完了を切り替えました（z で元に戻す）" {
		t.Errorf("message = %q", e3.m.message)
	}
}

func TestEnterInDetailEditsBody(t *testing.T) {
	e := newEnv(t, titles("a")...)
	e.m.execEditor = fakeEditor("詳細から書いた本文\n")
	e.press("enter") // 一覧の Enter は詳細を開く
	if e.m.mode != modeDetail {
		t.Fatal("詳細が開かない")
	}
	cmd := e.press("enter") // 詳細の Enter は本文の編集
	if cmd == nil {
		t.Fatal("エディタを開かない")
	}
	e.m.Update(cmd())
	if got := e.get(1).Body; got != "詳細から書いた本文" {
		t.Errorf("body = %q", got)
	}
	if e.m.mode != modeDetail {
		t.Error("編集のあとも詳細画面のまま")
	}
}

func TestEscInListGoesHome(t *testing.T) {
	e := newEnvAtHome(t, app.AddParams{Title: "a", Tags: []string{"work"}})
	e.press("j", "j", "j", "enter") // work の一覧
	e.press("esc")
	if e.m.mode != modeHome {
		t.Error("ホームから開いた一覧の Esc でホームに戻らない")
	}
	e.press("g", "d", "esc")
	if e.m.mode != modeHome {
		t.Error("g → d の一覧の Esc でホームに戻らない")
	}
	// 詳細画面の Esc はこれまでどおり一覧に戻る
	e.press("enter", "enter", "esc")
	if e.m.mode != modeList {
		t.Errorf("詳細画面の Esc は一覧へ: mode=%v", e.m.mode)
	}
}

func TestEditFieldsForm(t *testing.T) {
	// r で本文以外（タイトル・タグ・優先度・期限・スター・source）をまとめて編集する（決定事項 48）
	e := newEnv(t, app.AddParams{Title: "見積もり", Body: "本文", Tags: []string{"work"}, Priority: 2, Due: "2026-12-10", Source: "notes/a.md"})
	e.press("r")
	if e.m.mode != modeEdit {
		t.Fatalf("編集のフォームが開かない: mode=%v", e.m.mode)
	}
	v := e.view()
	for _, s := range []string{"見積もり", "work", "2", "2026-12-10", "なし", "notes/a.md"} {
		if !strings.Contains(v, s) {
			t.Errorf("今の値 %q が入っていない:\n%s", s, v)
		}
	}
	// タイトルの末尾に足す
	e.typeText("を確認")
	// タグ：work のあとに meeting を補完で足す
	e.press("down")
	e.typeText(",mee")
	e.press("tab")
	// 優先度：2 → 1
	e.press("down", "backspace")
	e.typeText("1")
	// 期限：消して外す
	e.press("down", "ctrl+u")
	// スター：スペースで切り替え
	e.press("down", "space")
	if !strings.Contains(e.view(), "★") {
		t.Error("スペースでスターが付かない")
	}
	// source：変えない
	e.press("enter")
	if e.m.mode != modeList {
		t.Fatalf("保存したら一覧に戻る: mode=%v message=%q", e.m.mode, e.m.message)
	}
	it := e.get(1)
	if it.Title != "見積もりを確認" || !slices.Equal(it.Tags, []string{"work", "meeting"}) || it.Priority != 1 ||
		it.Due != "" || !it.Star || it.Source != "notes/a.md" || it.Body != "本文" {
		t.Errorf("編集の結果: %+v", it)
	}
	if it.Title != "見積もりを確認" {
		t.Error("編集では接頭辞を付けない")
	}
	if e.m.message != "変更しました: 見積もりを確認（z で元に戻す）" {
		t.Errorf("message = %q", e.m.message)
	}
	// 1回の z ですべて戻る
	e.press("z")
	back := e.get(1)
	if back.Title != "見積もり" || !slices.Equal(back.Tags, []string{"work"}) || back.Priority != 2 || back.Due != "2026-12-10" || back.Star {
		t.Errorf("z で戻らない: %+v", back)
	}
}

func TestEditFieldsFormErrorsAndCancel(t *testing.T) {
	e := newEnv(t, titles("b", "a")...) // 新しい順で a（id 2）が先頭
	// 未登録のタグはエラーで、フォームに残る
	e.press("r", "down")
	e.typeText("wrk")
	e.press("enter")
	if e.m.mode != modeEdit || !strings.Contains(e.m.message, "work") {
		t.Errorf("mode=%v message=%q", e.m.mode, e.m.message)
	}
	// Esc で取り消す
	e.press("esc")
	if e.m.mode != modeList || len(e.get(2).Tags) != 0 {
		t.Error("Esc で取り消せない")
	}
	// 複数を選択しているときは開かない
	e.press("*", "a", "r")
	if e.m.mode != modeList || !strings.Contains(e.m.message, "1件ずつ") {
		t.Errorf("mode=%v message=%q", e.m.mode, e.m.message)
	}
	// 詳細画面から開いたら、詳細画面に戻る
	e.press("*", "n", "enter", "r")
	e.typeText("!")
	e.press("enter")
	if e.m.mode != modeDetail || e.get(2).Title != "a!" {
		t.Errorf("mode=%v title=%q", e.m.mode, e.get(2).Title)
	}
	// 何も変えずに保存
	e.press("r", "enter")
	if e.m.message != "変更はありません" {
		t.Errorf("message = %q", e.m.message)
	}
}

func TestDetailScrollsLongBody(t *testing.T) {
	// 本文が画面に収まらないときは j/k・↑/↓・PgUp/PgDn でスクロールする（決定事項 49）
	var lines []string
	for i := 1; i <= 100; i++ {
		lines = append(lines, fmt.Sprintf("本文の%03d行目", i))
	}
	e := newEnv(t, app.AddParams{Title: "b"}, app.AddParams{Title: "長い本文", Body: strings.Join(lines, "\n")}) // 新しい順で先頭
	e.m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	e.press("enter")
	v := e.view()
	if !strings.Contains(v, "長い本文") || strings.Contains(v, "本文の100行目") {
		t.Fatalf("最初は先頭から:\n%s", v)
	}
	if !strings.Contains(v, "行") || !strings.Contains(v, "/ 110行") {
		t.Errorf("状態行に位置が出ない:\n%s", v)
	}
	e.press("j", "j")
	if e.m.detailOffset != 2 {
		t.Errorf("j で1行ずつ: offset=%d", e.m.detailOffset)
	}
	e.press("k")
	if e.m.detailOffset != 1 {
		t.Errorf("k で戻る: offset=%d", e.m.detailOffset)
	}
	for range 20 {
		e.press("pgdown")
	}
	v = e.view()
	if !strings.Contains(v, "本文の100行目") {
		t.Errorf("PgDn で最後まで見られない:\n%s", v)
	}
	end := e.m.detailOffset
	e.press("j", "space")
	if e.m.detailOffset != end {
		t.Errorf("末尾より先には進まない: %d → %d", end, e.m.detailOffset)
	}
	e.press("pgup")
	if e.m.detailOffset >= end {
		t.Error("PgUp で戻らない")
	}
	// 一覧に戻ってから開き直すと先頭から
	e.press("u", "enter")
	if e.m.detailOffset != 0 {
		t.Errorf("開き直したら先頭から: %d", e.m.detailOffset)
	}
	// 短い本文では位置を出さず、スクロールもしない
	e.press("u", "j", "enter", "j")
	if e.m.detailOffset != 0 || strings.Contains(e.view(), "/ ") && strings.Contains(e.view(), "行 |") {
		t.Errorf("短い本文でスクロールした: %d", e.m.detailOffset)
	}
}

func TestDetailLinksURLs(t *testing.T) {
	// 詳細画面のタイトル・本文・source の URL はリンクにする。一覧はそのまま（決定事項 50）
	url := "https://example.com/docs/a"
	e := newEnv(t, app.AddParams{Title: "資料 " + url, Body: "参考: " + url + "。", Source: "https://example.org/src"})
	if strings.Contains(e.view(), ansi.SetHyperlink(url)) {
		t.Error("一覧ではリンクにしない")
	}
	e.press("enter")
	v := e.view()
	if strings.Count(v, ansi.SetHyperlink(url)) < 2 {
		t.Errorf("タイトルと本文の URL がリンクになっていない:\n%q", v)
	}
	if !strings.Contains(v, ansi.SetHyperlink("https://example.org/src")) {
		t.Error("source の URL がリンクになっていない")
	}
}

func TestEscAtHomeAsksToQuit(t *testing.T) {
	e := newEnvAtHome(t, titles("a")...)
	if isQuit(e.press("esc")) {
		t.Fatal("ホームの Esc ですぐに終了した")
	}
	if !strings.Contains(e.view(), "終了しますか？ (y/n)") {
		t.Errorf("確認が出ない:\n%s", e.view())
	}
	if !isQuit(e.press("y")) {
		t.Error("y で終了しない")
	}
	// 一覧 → Esc → ホーム → Esc で確認。もう一度 Esc では取り消す
	e.press("enter", "esc", "esc")
	if !strings.Contains(e.view(), "終了しますか？ (y/n)") {
		t.Error("一覧から Esc を2回押しても確認が出ない")
	}
	if isQuit(e.press("esc")) || e.m.mode != modeHome {
		t.Error("確認中の Esc は取り消すだけ")
	}
}
