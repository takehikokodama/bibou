package app

import (
	"testing"

	"github.com/takehikokodama/bibou/internal/model"
)

func TestToggleDone(t *testing.T) {
	// 未完了と完了が混ざっていれば、項目ごとに切り替える（決定事項 21）
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	e.add(t, AddParams{Title: "b"})
	if _, err := e.Done(2); err != nil {
		t.Fatal(err)
	}
	r, err := e.ToggleDone(1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if e.get(t, 1).Status != model.StatusDone || e.get(t, 2).Status != model.StatusOpen {
		t.Error("項目ごとに切り替わっていない")
	}
	// 1回の z で両方が戻る
	if _, err := e.Undo(r.Undo); err != nil {
		t.Fatal(err)
	}
	if e.get(t, 1).Status != model.StatusOpen || e.get(t, 2).Status != model.StatusDone {
		t.Error("元に戻っていない")
	}
	_, err = e.ToggleDone(1, 99)
	wantInputError(t, err, "99")
}

func TestToggleStar(t *testing.T) {
	// 1件でもスターがなければ全件に付け、全件に付いていれば全件から外す（決定事項 42）
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	e.add(t, AddParams{Title: "b", Star: true})
	if _, err := e.ToggleStar(1, 2); err != nil {
		t.Fatal(err)
	}
	if !e.get(t, 1).Star || !e.get(t, 2).Star {
		t.Error("混ざっているときは全件に付く")
	}
	if _, err := e.ToggleStar(1, 2); err != nil {
		t.Fatal(err)
	}
	if e.get(t, 1).Star || e.get(t, 2).Star {
		t.Error("全件に付いているときは全件から外れる")
	}
	_, err := e.ToggleStar(99)
	wantInputError(t, err, "99")
}

func TestStepPriority(t *testing.T) {
	// 低い順に なし→3→2→1。端ではそれ以上動かない（決定事項 37）
	tests := []struct {
		from     int
		up, down int
	}{
		{0, 3, 0},
		{3, 2, 0},
		{2, 1, 3},
		{1, 1, 2},
	}
	for _, tt := range tests {
		e := newEnv(t)
		e.add(t, AddParams{Title: "a", Priority: tt.from})
		e.add(t, AddParams{Title: "b", Priority: tt.from})
		if _, err := e.StepPriority(true, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := e.StepPriority(false, 2); err != nil {
			t.Fatal(err)
		}
		if got := e.get(t, 1).Priority; got != tt.up {
			t.Errorf("%d を上げる: got %d, want %d", tt.from, got, tt.up)
		}
		if got := e.get(t, 2).Priority; got != tt.down {
			t.Errorf("%d を下げる: got %d, want %d", tt.from, got, tt.down)
		}
	}

	// 複数の項目はそれぞれの優先度から1段ずつ動く
	e := newEnv(t)
	e.add(t, AddParams{Title: "a", Priority: 0})
	e.add(t, AddParams{Title: "b", Priority: 2})
	if _, err := e.StepPriority(true, 1, 2); err != nil {
		t.Fatal(err)
	}
	if e.get(t, 1).Priority != 3 || e.get(t, 2).Priority != 1 {
		t.Error("項目ごとに1段ずつ上がっていない")
	}
}

func TestMatchQuery(t *testing.T) {
	it := &model.Item{Title: "見積もりを確認", Body: "Draft を送る", Source: "notes/mtg/1204.md"}
	for q, want := range map[string]bool{
		"":      true,
		"見積":    true,
		"draft": true,
		"MTG":   true,
		"請求":    false,
	} {
		if got := MatchQuery(it, q); got != want {
			t.Errorf("MatchQuery(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestListWithTags(t *testing.T) {
	// 一覧と、タグの定義（名前順）を1回の読み込みで返す
	e := newEnv(t)
	e.tag(t, "work", TagParams{Color: ptr("blue")})
	e.tag(t, "home", TagParams{})
	e.add(t, AddParams{Title: "a", Tags: []string{"work"}})
	e.add(t, AddParams{Title: "b"})
	items, tags, err := e.ListWithTags(ListParams{Tag: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != 1 {
		t.Errorf("items = %v", ids(items))
	}
	if len(tags) != 2 || tags[0].Name != "home" || tags[1].Name != "work" || tags[1].Color != "blue" {
		t.Errorf("tags = %+v", tags)
	}
	_, _, err = e.ListWithTags(ListParams{Status: "x"})
	wantInputError(t, err, "status")
}

func TestUndoEmpty(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a", Priority: 1})
	res, err := e.StepPriority(true, 1) // すでに 1（高）なので変わらない
	if err != nil {
		t.Fatal(err)
	}
	if !res.Undo.Empty() {
		t.Error("何も変わらなかった操作の Undo は空")
	}
	res, _ = e.StepPriority(false, 1)
	if res.Undo.Empty() {
		t.Error("変わった操作の Undo は空ではない")
	}
	add, _ := e.Add(AddParams{Title: "b"})
	if add.Undo.Empty() {
		t.Error("新規作成の Undo は空ではない")
	}
	var nilUndo *Undo
	if !nilUndo.Empty() {
		t.Error("nil は空")
	}
}

func TestListNoTag(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	e.add(t, AddParams{Title: "a", Tags: []string{"work"}})
	e.add(t, AddParams{Title: "b"})
	e.add(t, AddParams{Title: "c"})
	e.Done(3)
	items, err := e.List(ListParams{NoTag: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(items); len(got) != 1 || got[0] != 2 {
		t.Errorf("タグなしの未完了 = %v, want [2]", got)
	}
	_, err = e.List(ListParams{NoTag: true, Tag: "work"})
	wantInputError(t, err, "タグ")
}

func TestEditAllFields(t *testing.T) {
	// TUI の r：本文以外の変えられるフィールドをまとめて変え、1回の Undo で戻す（決定事項 48）
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	e.tag(t, "meeting", TagParams{Prefix: ptr("{date} ")})
	it := e.add(t, AddParams{Title: "a", Body: "本文", Tags: []string{"work"}, Priority: 2, Due: "2026-12-10", Source: "s"})
	r, err := e.Edit(it.ID, EditParams{
		Title:    ptr("b"),
		Tags:     ptr([]string{"meeting", "work", "meeting"}),
		Priority: ptr(1),
		Due:      ptr("+3d"),
		Star:     ptr(true),
		Source:   ptr("notes/x.md"),
	})
	if err != nil {
		t.Fatal(err)
	}
	got := e.get(t, it.ID)
	if got.Title != "b" || len(got.Tags) != 2 || got.Tags[0] != "meeting" || got.Tags[1] != "work" ||
		got.Priority != 1 || got.Due != "2026-12-07" || !got.Star || got.Source != "notes/x.md" || got.Body != "本文" {
		t.Errorf("got %+v", got)
	}
	if got.Title != "b" {
		t.Error("編集では接頭辞を付けない")
	}
	if _, err := e.Undo(r.Undo); err != nil {
		t.Fatal(err)
	}
	back := e.get(t, it.ID)
	if back.Title != "a" || len(back.Tags) != 1 || back.Priority != 2 || back.Due != "2026-12-10" || back.Star || back.Source != "s" {
		t.Errorf("1回の Undo で戻らない: %+v", back)
	}

	// 期限は空か none で外せる
	for _, d := range []string{"", "none"} {
		e.Edit(it.ID, EditParams{Due: ptr("2026-12-10")})
		if _, err := e.Edit(it.ID, EditParams{Due: ptr(d)}); err != nil {
			t.Fatal(err)
		}
		if e.get(t, it.ID).Due != "" {
			t.Errorf("Due %q で外れない", d)
		}
	}
	// タグを空にできる
	if _, err := e.Edit(it.ID, EditParams{Tags: ptr([]string{})}); err != nil {
		t.Fatal(err)
	}
	if len(e.get(t, it.ID).Tags) != 0 {
		t.Error("タグを空にできない")
	}

	// 不正な値は何も書き込まない
	before := e.itemsFile(t)
	bad := map[string]EditParams{
		"未登録のタグ": {Title: ptr("c"), Tags: ptr([]string{"wrk"})},
		"優先度":    {Title: ptr("c"), Priority: ptr(4)},
		"期限":     {Title: ptr("c"), Due: ptr("13/40")},
		"タイトル":   {Title: ptr(""), Star: ptr(true)},
	}
	for name, p := range bad {
		_, err := e.Edit(it.ID, p)
		if err == nil || !IsInput(err) {
			t.Errorf("%s: 入力の誤りにならない: %v", name, err)
		}
		if e.itemsFile(t) != before {
			t.Errorf("%s: 書き込まれた", name)
		}
	}
	_, err = e.Edit(it.ID, EditParams{Tags: ptr([]string{"wrk"})})
	wantInputError(t, err, "work")
}
