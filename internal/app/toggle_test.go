package app

import (
	"testing"

	"github.com/example/bibou/internal/model"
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
