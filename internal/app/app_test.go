package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

var loc = time.FixedZone("TEST", 9*60*60)

// 2026-12-04 は金曜日
var baseTime = time.Date(2026, 12, 4, 21, 0, 0, 0, loc)

type testEnv struct {
	*App
	dir string
	now time.Time
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	e := &testEnv{dir: dir, now: baseTime}
	e.App = New(store.New(dir))
	e.App.Now = func() time.Time { return e.now }
	return e
}

func (e *testEnv) advance(d time.Duration) { e.now = e.now.Add(d) }

func (e *testEnv) tag(t *testing.T, name string, p TagParams) {
	t.Helper()
	if _, err := e.TagCreate(name, p); err != nil {
		t.Fatal(err)
	}
}

func (e *testEnv) add(t *testing.T, p AddParams) *model.Item {
	t.Helper()
	r, err := e.Add(p)
	if err != nil {
		t.Fatal(err)
	}
	return r.Items[0]
}

func (e *testEnv) get(t *testing.T, id int64) *model.Item {
	t.Helper()
	it, err := e.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func (e *testEnv) itemsFile(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, store.ItemsFile))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func (e *testEnv) tagsFile(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, store.TagsFile))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func ptr[T any](v T) *T { return &v }

// sameJSON は保存される形で比べる（読み直した時刻は Location が変わるため DeepEqual では比べられない）。
func sameJSON(a, b *model.Item) bool {
	ja, err1 := model.Encode(a)
	jb, err2 := model.Encode(b)
	return err1 == nil && err2 == nil && string(ja) == string(jb)
}

func ids(items []*model.Item) []int64 {
	out := []int64{}
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func wantInputError(t *testing.T, err error, contains string) {
	t.Helper()
	if err == nil {
		t.Fatalf("エラーにならなかった（want %q）", contains)
	}
	if !IsInput(err) {
		t.Fatalf("入力の誤りではない: %v", err)
	}
	if !strings.Contains(err.Error(), contains) {
		t.Errorf("エラー %q に %q が含まれない", err.Error(), contains)
	}
}

// ---- add ----

func TestAdd(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	it := e.add(t, AddParams{Title: "見積もり", Body: "本文", Tags: []string{"work"}, Priority: 2, Due: "mon"})
	want := &model.Item{
		ID: 1, Title: "見積もり", Body: "本文", Tags: []string{"work"}, Priority: 2,
		Status: model.StatusOpen, Due: "2026-12-07", Created: baseTime, Updated: baseTime,
	}
	if !sameJSON(it, want) {
		t.Errorf("got  %+v\nwant %+v", it, want)
	}
	if got := e.get(t, 1); !sameJSON(got, want) {
		t.Errorf("保存された項目 = %+v", got)
	}
	if it2 := e.add(t, AddParams{Title: "次"}); it2.ID != 2 {
		t.Errorf("id = %d", it2.ID)
	}
}

func TestAddValidation(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "meeting", TagParams{})
	tests := []struct {
		name     string
		p        AddParams
		contains string
	}{
		{"タイトルが空", AddParams{Title: ""}, "タイトル"},
		{"タイトルが空白だけ", AddParams{Title: "  \t"}, "タイトル"},
		{"優先度が範囲外", AddParams{Title: "x", Priority: 4}, "優先度"},
		{"優先度が負", AddParams{Title: "x", Priority: -1}, "優先度"},
		{"期限が不正", AddParams{Title: "x", Due: "someday"}, "期限"},
		{"未登録のタグ", AddParams{Title: "x", Tags: []string{"meetng"}}, "meetng"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := e.Add(tt.p)
			wantInputError(t, err, tt.contains)
		})
	}
	if got := e.itemsFile(t); got != "" {
		t.Errorf("エラーなのに書き込まれた: %s", got)
	}
}

func TestUnknownTagSuggestsCandidates(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "meeting", TagParams{})
	_, err := e.Add(AddParams{Title: "x", Tags: []string{"meetng"}})
	wantInputError(t, err, "meeting")
}

func TestAddDuplicateTagsAreMerged(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "a", TagParams{})
	e.tag(t, "b", TagParams{})
	it := e.add(t, AddParams{Title: "x", Tags: []string{"b", "a", "b"}})
	if !reflect.DeepEqual(it.Tags, []string{"b", "a"}) {
		t.Errorf("tags = %v", it.Tags)
	}
}

// ---- 接頭辞 ----

func TestPrefixOnAdd(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "meeting", TagParams{Prefix: ptr("{date} ")})
	e.tag(t, "client", TagParams{Prefix: ptr("[客先] ")})
	e.tag(t, "work", TagParams{})

	tests := []struct {
		tags []string
		want string
	}{
		{[]string{"meeting"}, "2026-12-04 定例"},
		{[]string{"work"}, "定例"},
		{[]string{"meeting", "client"}, "2026-12-04 [客先] 定例"},
		{[]string{"client", "work", "meeting"}, "[客先] 2026-12-04 定例"},
	}
	for _, tt := range tests {
		it := e.add(t, AddParams{Title: "定例", Tags: tt.tags})
		if it.Title != tt.want {
			t.Errorf("tags %v: title = %q, want %q", tt.tags, it.Title, tt.want)
		}
	}
}

func TestNoPrefixOnLabelAndEdit(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "meeting", TagParams{Prefix: ptr("{date} ")})
	it := e.add(t, AddParams{Title: "定例"})

	if _, err := e.Label([]string{"meeting"}, nil, it.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.get(t, it.ID).Title; got != "定例" {
		t.Errorf("label で接頭辞が付いた: %q", got)
	}
	if _, err := e.Edit(it.ID, EditParams{Title: ptr("定例2")}); err != nil {
		t.Fatal(err)
	}
	if got := e.get(t, it.ID).Title; got != "定例2" {
		t.Errorf("edit で接頭辞が付いた: %q", got)
	}
}

// ---- edit ----

func TestEdit(t *testing.T) {
	e := newEnv(t)
	it := e.add(t, AddParams{Title: "a", Body: "b"})
	e.advance(time.Hour)
	if _, err := e.Edit(it.ID, EditParams{Body: ptr("新しい本文\n2行目")}); err != nil {
		t.Fatal(err)
	}
	got := e.get(t, it.ID)
	if got.Title != "a" || got.Body != "新しい本文\n2行目" || !got.Updated.Equal(baseTime.Add(time.Hour)) || !got.Created.Equal(baseTime) {
		t.Errorf("got %+v", got)
	}
	_, err := e.Edit(it.ID, EditParams{Title: ptr(" ")})
	wantInputError(t, err, "タイトル")
	_, err = e.Edit(99, EditParams{Title: ptr("x")})
	wantInputError(t, err, "99")
}

// ---- done / reopen ----

func TestDoneReopen(t *testing.T) {
	e := newEnv(t)
	a := e.add(t, AddParams{Title: "a"})
	b := e.add(t, AddParams{Title: "b"})
	e.advance(time.Minute)
	r, err := e.Done(a.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids(r.Items), []int64{1, 2}) {
		t.Errorf("result ids = %v", ids(r.Items))
	}
	for _, id := range []int64{1, 2} {
		if it := e.get(t, id); it.Status != model.StatusDone || !it.Updated.Equal(baseTime.Add(time.Minute)) {
			t.Errorf("id %d: %+v", id, it)
		}
	}
	if _, err := e.Reopen(a.ID); err != nil {
		t.Fatal(err)
	}
	if e.get(t, 1).Status != model.StatusOpen || e.get(t, 2).Status != model.StatusDone {
		t.Error("reopen の結果が違う")
	}
}

func TestNoChangeKeepsUpdated(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	e.advance(time.Hour)
	if _, err := e.Reopen(1); err != nil { // すでに未完了
		t.Fatal(err)
	}
	if it := e.get(t, 1); !it.Updated.Equal(baseTime) {
		t.Errorf("変更がないのに updated が変わった: %v", it.Updated)
	}
}

func TestMultipleIDsAllOrNothing(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	e.add(t, AddParams{Title: "b"})
	before := e.itemsFile(t)

	ops := map[string]func() (*Result, error){
		"done":    func() (*Result, error) { return e.Done(1, 2, 99) },
		"reopen":  func() (*Result, error) { return e.Reopen(1, 99) },
		"star":    func() (*Result, error) { return e.Star(1, 99, 2) },
		"unstar":  func() (*Result, error) { return e.Unstar(99) },
		"rm":      func() (*Result, error) { return e.Remove(1, 99) },
		"restore": func() (*Result, error) { return e.Restore(99, 1) },
	}
	for name, op := range ops {
		_, err := op()
		wantInputError(t, err, "99")
		if e.itemsFile(t) != before {
			t.Errorf("%s: 一部だけ書き込まれた", name)
		}
	}
	_, err := e.Done()
	wantInputError(t, err, "id")
}

// ---- pri / due / star ----

func TestSetPriority(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	for _, p := range []int{1, 2, 3, 0} {
		if _, err := e.SetPriority(p, 1); err != nil {
			t.Fatal(err)
		}
		if got := e.get(t, 1).Priority; got != p {
			t.Errorf("priority = %d, want %d", got, p)
		}
	}
	_, err := e.SetPriority(4, 1)
	wantInputError(t, err, "優先度")
}

func TestSetDue(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	if _, err := e.SetDue("+3d", 1); err != nil {
		t.Fatal(err)
	}
	if got := e.get(t, 1).Due; got != "2026-12-07" {
		t.Errorf("due = %q", got)
	}
	if _, err := e.SetDue("none", 1); err != nil {
		t.Fatal(err)
	}
	if got := e.get(t, 1).Due; got != "" {
		t.Errorf("due = %q, want none", got)
	}
	_, err := e.SetDue("2026-02-30", 1)
	wantInputError(t, err, "2026-02-30")
}

func TestStar(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	e.add(t, AddParams{Title: "b"})
	if _, err := e.Star(1, 2); err != nil {
		t.Fatal(err)
	}
	if !e.get(t, 1).Star || !e.get(t, 2).Star {
		t.Error("star が付いていない")
	}
	if _, err := e.Unstar(2); err != nil {
		t.Fatal(err)
	}
	if !e.get(t, 1).Star || e.get(t, 2).Star {
		t.Error("unstar の結果が違う")
	}
}

// ---- label ----

func TestLabel(t *testing.T) {
	e := newEnv(t)
	for _, n := range []string{"a", "b", "c"} {
		e.tag(t, n, TagParams{})
	}
	e.add(t, AddParams{Title: "x", Tags: []string{"a", "b"}})
	if _, err := e.Label([]string{"c", "a"}, []string{"b"}, 1); err != nil {
		t.Fatal(err)
	}
	if got := e.get(t, 1).Tags; !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("tags = %v", got)
	}
	// 付いていないタグを外すのは何もしない
	if _, err := e.Label(nil, []string{"b"}, 1); err != nil {
		t.Fatal(err)
	}

	before := e.itemsFile(t)
	_, err := e.Label([]string{"zzz"}, nil, 1)
	wantInputError(t, err, "zzz")
	_, err = e.Label(nil, []string{"zzz"}, 1)
	wantInputError(t, err, "zzz")
	_, err = e.Label([]string{"a"}, []string{"a"}, 1)
	wantInputError(t, err, "a")
	_, err = e.Label(nil, nil, 1)
	wantInputError(t, err, "タグ")
	if e.itemsFile(t) != before {
		t.Error("エラーなのに書き込まれた")
	}
}

// ---- rm / restore ----

func TestRemoveAndRestore(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "open"})
	e.add(t, AddParams{Title: "done"})
	if _, err := e.Done(2); err != nil {
		t.Fatal(err)
	}
	e.advance(time.Hour)
	if _, err := e.Remove(1, 2); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2} {
		it := e.get(t, id)
		if it.DeletedAt == nil || !it.DeletedAt.Equal(baseTime.Add(time.Hour)) {
			t.Errorf("id %d: deleted_at = %v", id, it.DeletedAt)
		}
	}
	for _, st := range []string{"open", "done", "all"} {
		items, err := e.List(ListParams{Status: st})
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 0 {
			t.Errorf("--status %s に削除済みが出た: %v", st, ids(items))
		}
	}
	items, _ := e.List(ListParams{Status: "deleted"})
	if !reflect.DeepEqual(ids(items), []int64{2, 1}) {
		t.Errorf("--status deleted = %v", ids(items))
	}

	// 削除済みのまま操作できる
	if _, err := e.SetPriority(1, 1); err != nil {
		t.Fatal(err)
	}

	if _, err := e.Restore(1, 2); err != nil {
		t.Fatal(err)
	}
	if it := e.get(t, 1); it.DeletedAt != nil || it.Status != model.StatusOpen {
		t.Errorf("id 1: %+v", it)
	}
	if it := e.get(t, 2); it.DeletedAt != nil || it.Status != model.StatusDone {
		t.Errorf("id 2 は削除前の done に戻ること: %+v", it)
	}
}

func TestRemoveTwiceKeepsFirstDeletedAt(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	e.Remove(1)
	e.advance(time.Hour)
	e.Remove(1)
	if it := e.get(t, 1); !it.DeletedAt.Equal(baseTime) {
		t.Errorf("deleted_at = %v", it.DeletedAt)
	}
}

// ---- get ----

func TestGet(t *testing.T) {
	e := newEnv(t)
	_, err := e.Get(1)
	wantInputError(t, err, "1")
}

// ---- list ----

func TestListFiltersAndSort(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	e.tag(t, "home", TagParams{})
	// 基準日は 2026-12-04（金）
	add := func(p AddParams) {
		e.add(t, p)
		e.advance(time.Minute) // 作成日時をずらす
	}
	add(AddParams{Title: "b 優先度なし", Tags: []string{"work"}})                                            // 1
	add(AddParams{Title: "a 高・期限切れ", Priority: 1, Due: "2026-12-01", Tags: []string{"work"}})           // 2
	add(AddParams{Title: "c 低・今日", Priority: 3, Due: "today", Body: "Report を書く"})                      // 3
	add(AddParams{Title: "d 高・来週", Priority: 1, Due: "2026-12-10", Tags: []string{"home"}, Star: true}) // 4
	add(AddParams{Title: "e 中・6日後", Priority: 2, Due: "2026-12-10"})                                    // 5
	add(AddParams{Title: "f 中・期限なし", Priority: 2, Source: "notes/REPORT.md"})                           // 6
	add(AddParams{Title: "g 高・期限なし", Priority: 1})                                                      // 7
	add(AddParams{Title: "h 完了", Priority: 1})                                                          // 8
	add(AddParams{Title: "i 削除", Priority: 1})                                                          // 9
	e.Done(8)
	e.Remove(9)
	add(AddParams{Title: "j 7日後", Due: "2026-12-11"}) // 10

	tests := []struct {
		name string
		p    ListParams
		want []int64
	}{
		// 既定：未完了のみ、優先度(1→2→3→0)→期限(近い順、なしは最後)→id の降順（決定事項 55）
		{"既定", ListParams{}, []int64{2, 4, 7, 5, 6, 3, 10, 1}},
		{"逆順", ListParams{Reverse: true}, []int64{1, 10, 3, 6, 5, 7, 4, 2}},
		{"done", ListParams{Status: "done"}, []int64{8}},
		{"deleted", ListParams{Status: "deleted"}, []int64{9}},
		{"all は同じ優先度・期限なら新しい順", ListParams{Status: "all"}, []int64{2, 4, 8, 7, 5, 6, 3, 10, 1}},
		{"タグ", ListParams{Tag: "work"}, []int64{2, 1}},
		{"検索は大文字小文字を区別せず本文とsourceも探す", ListParams{Query: "report"}, []int64{6, 3}},
		{"タイトルの検索", ListParams{Query: "期限なし"}, []int64{7, 6}},
		{"due today", ListParams{Due: "today"}, []int64{3}},
		{"due overdue", ListParams{Due: "overdue"}, []int64{2}},
		{"due week は期限切れ＋今日〜6日後", ListParams{Due: "week"}, []int64{2, 4, 5, 3}},
		{"star", ListParams{Star: true}, []int64{4}},
		{"sort due", ListParams{Sort: "due"}, []int64{2, 3, 4, 5, 10, 7, 6, 1}},
		{"sort created", ListParams{Sort: "created"}, []int64{1, 2, 3, 4, 5, 6, 7, 10}},
		{"sort title", ListParams{Sort: "title"}, []int64{2, 1, 3, 4, 5, 6, 7, 10}},
		{"sort pri は既定と同じ", ListParams{Sort: "pri"}, []int64{2, 4, 7, 5, 6, 3, 10, 1}},
		{"組み合わせ", ListParams{Status: "all", Due: "week", Sort: "due", Reverse: true}, []int64{5, 4, 3, 2}},
		{"組み合わせ2", ListParams{Tag: "work", Due: "overdue", Query: "高"}, []int64{2}},
		{"該当なし", ListParams{Tag: "home", Due: "today"}, []int64{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, err := e.List(tt.p)
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(items); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// 優先度と期限が同じものは id の降順（新しい順）に並ぶ。ほかの並び順でも、同じ値なら最後は id の降順（決定事項 55）。
func TestListTiesNewestFirst(t *testing.T) {
	e := newEnv(t)
	add := func(p AddParams) {
		e.add(t, p)
		e.advance(time.Minute)
	}
	add(AddParams{Title: "同じ", Priority: 1})                    // 1
	add(AddParams{Title: "同じ", Priority: 1})                    // 2
	add(AddParams{Title: "同じ", Priority: 1, Due: "2026-12-10"}) // 3
	add(AddParams{Title: "同じ", Priority: 1, Due: "2026-12-10"}) // 4
	add(AddParams{Title: "同じ", Priority: 0})                    // 5
	add(AddParams{Title: "同じ", Priority: 0})                    // 6
	add(AddParams{Title: "同じ", Priority: 1, Due: "2026-12-08"}) // 7
	tests := []struct {
		name string
		p    ListParams
		want []int64
	}{
		{"既定", ListParams{}, []int64{7, 4, 3, 2, 1, 6, 5}},
		{"逆順は全体を逆にする", ListParams{Reverse: true}, []int64{5, 6, 1, 2, 3, 4, 7}},
		{"sort due", ListParams{Sort: "due"}, []int64{7, 4, 3, 2, 1, 6, 5}},
		{"sort title は同じタイトルなら既定の順", ListParams{Sort: "title"}, []int64{7, 4, 3, 2, 1, 6, 5}},
		{"sort created は作成日の古い順のまま", ListParams{Sort: "created"}, []int64{1, 2, 3, 4, 5, 6, 7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, err := e.List(tt.p)
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(items); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestListInvalidParams(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	for _, tt := range []struct {
		p        ListParams
		contains string
	}{
		{ListParams{Status: "wip"}, "wip"},
		{ListParams{Due: "month"}, "month"},
		{ListParams{Sort: "id"}, "id"},
		{ListParams{Tag: "wrok"}, "work"},
	} {
		_, err := e.List(tt.p)
		wantInputError(t, err, tt.contains)
	}
}

// ---- タグ ----

func TestTagCreateAndList(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{Description: ptr("仕事"), Color: ptr("blue")})
	e.tag(t, "meeting", TagParams{Color: ptr("214"), Prefix: ptr("{date} ")})
	e.tag(t, "home", TagParams{Color: ptr("bright-green")})
	e.add(t, AddParams{Title: "a", Tags: []string{"work"}})
	e.add(t, AddParams{Title: "b", Tags: []string{"work", "meeting"}})
	e.Remove(2)

	usages, err := e.Tags()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, u := range usages {
		got = append(got, u.Tag.Name+":"+string(rune('0'+u.Count)))
	}
	// 名前順。件数には削除済みの項目も含める
	if strings.Join(got, ",") != "home:0,meeting:1,work:2" {
		t.Errorf("tags = %v", got)
	}
	if usages[2].Tag.Description != "仕事" || usages[2].Tag.Color != "blue" {
		t.Errorf("work = %+v", usages[2].Tag)
	}
}

func TestTagCreateValidation(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	tests := []struct {
		name     string
		tag      string
		p        TagParams
		contains string
	}{
		{"重複", "work", TagParams{}, "work"},
		{"大文字", "Work", TagParams{}, "Work"},
		{"先頭がハイフン", "-x", TagParams{}, "-x"},
		{"空", "", TagParams{}, "タグ名"},
		{"不明な色", "x", TagParams{Color: ptr("pink")}, "pink"},
		{"範囲外の色番号", "x", TagParams{Color: ptr("256")}, "256"},
		{"16進の色は使えない", "x", TagParams{Color: ptr("#ff8800")}, "#ff8800"},
		{"未知の変数", "x", TagParams{Prefix: ptr("{time} ")}, "{time}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := e.TagCreate(tt.tag, tt.p)
			wantInputError(t, err, tt.contains)
		})
	}
	for _, c := range []string{"", "0", "255", "red", "bright-white", "black"} {
		if err := validateColor(c); err != nil {
			t.Errorf("validateColor(%q) = %v", c, err)
		}
	}
}

func TestTagEdit(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{Description: ptr("仕事"), Color: ptr("blue")})
	if _, err := e.TagEdit("work", TagParams{Color: ptr("red"), Prefix: ptr("[w] ")}); err != nil {
		t.Fatal(err)
	}
	usages, _ := e.Tags()
	tg := usages[0].Tag
	if tg.Description != "仕事" || tg.Color != "red" || tg.Prefix != "[w] " {
		t.Errorf("tag = %+v", tg)
	}
	// 空文字で消せる
	if _, err := e.TagEdit("work", TagParams{Description: ptr("")}); err != nil {
		t.Fatal(err)
	}
	usages, _ = e.Tags()
	if usages[0].Tag.Description != "" {
		t.Errorf("description = %q", usages[0].Tag.Description)
	}

	_, err := e.TagEdit("wrok", TagParams{Color: ptr("red")})
	wantInputError(t, err, "work")
	_, err = e.TagEdit("work", TagParams{Color: ptr("pink")})
	wantInputError(t, err, "pink")
	_, err = e.TagEdit("work", TagParams{Prefix: ptr("{x}")})
	wantInputError(t, err, "{x}")
}

func TestTagRemove(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	e.tag(t, "old", TagParams{})
	e.add(t, AddParams{Title: "a", Tags: []string{"work"}})
	e.Remove(1)

	// 削除済みの項目が使っていても消せない
	_, err := e.TagRemove("work")
	wantInputError(t, err, "work")
	_, err = e.TagRemove("nope")
	wantInputError(t, err, "nope")

	removed, err := e.TagRemove("old")
	if err != nil {
		t.Fatal(err)
	}
	if removed.Name != "old" {
		t.Errorf("消したタグを返すこと: %+v", removed)
	}
	usages, _ := e.Tags()
	if len(usages) != 1 || usages[0].Tag.Name != "work" {
		t.Errorf("tags = %+v", usages)
	}
}

// ---- undo ----

func TestUndoRestoresOnlyChangedFields(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	e.add(t, AddParams{Title: "a"})

	r, err := e.Done(1)
	if err != nil {
		t.Fatal(err)
	}
	// その間に別のプロセス（CLI）が同じ項目の別のフィールドを変えた
	other := New(store.New(e.dir))
	other.Now = e.App.Now
	if _, err := other.SetPriority(1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Label([]string{"work"}, nil, 1); err != nil {
		t.Fatal(err)
	}

	if _, err := e.Undo(r.Undo); err != nil {
		t.Fatal(err)
	}
	it := e.get(t, 1)
	if it.Status != model.StatusOpen {
		t.Errorf("status = %s, want open", it.Status)
	}
	if it.Priority != 1 || !reflect.DeepEqual(it.Tags, []string{"work"}) {
		t.Errorf("ほかの変更が消えた: %+v", it)
	}
}

func TestUndoEachOperation(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "work", TagParams{})
	e.tag(t, "home", TagParams{})
	e.add(t, AddParams{Title: "a", Body: "b", Tags: []string{"work"}, Priority: 2, Due: "2026-12-10"})
	original := *e.get(t, 1)

	ops := map[string]func() (*Result, error){
		"edit":    func() (*Result, error) { return e.Edit(1, EditParams{Title: ptr("x"), Body: ptr("y")}) },
		"done":    func() (*Result, error) { return e.Done(1) },
		"pri":     func() (*Result, error) { return e.SetPriority(3, 1) },
		"due":     func() (*Result, error) { return e.SetDue("none", 1) },
		"star":    func() (*Result, error) { return e.Star(1) },
		"label":   func() (*Result, error) { return e.Label([]string{"home"}, []string{"work"}, 1) },
		"rm":      func() (*Result, error) { return e.Remove(1) },
		"restore": func() (*Result, error) { e.Remove(1); return e.Restore(1) },
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			r, err := op()
			if err != nil {
				t.Fatal(err)
			}
			if name == "restore" {
				// Remove → Restore のうち Restore だけを戻すと、削除済みになる
				if _, err := e.Undo(r.Undo); err != nil {
					t.Fatal(err)
				}
				if e.get(t, 1).DeletedAt == nil {
					t.Error("restore を戻したら削除済みになること")
				}
				e.Restore(1)
				return
			}
			if _, err := e.Undo(r.Undo); err != nil {
				t.Fatal(err)
			}
			got := *e.get(t, 1)
			got.Updated = original.Updated
			if !sameJSON(&got, &original) {
				t.Errorf("戻っていない:\ngot  %+v\nwant %+v", got, original)
			}
		})
	}
}

func TestUndoAdd(t *testing.T) {
	e := newEnv(t)
	r, err := e.Add(AddParams{Title: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Undo(r.Undo); err != nil {
		t.Fatal(err)
	}
	// 新規作成を戻すと削除の印が付く（idは再利用しない）
	if e.get(t, 1).DeletedAt == nil {
		t.Error("削除の印が付いていない")
	}
	if it := e.add(t, AddParams{Title: "b"}); it.ID != 2 {
		t.Errorf("id = %d", it.ID)
	}
}

func TestUndoMultipleItems(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	e.add(t, AddParams{Title: "b"})
	e.Done(2)
	r, err := e.Done(1, 2) // 2 はすでに完了
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Undo(r.Undo); err != nil {
		t.Fatal(err)
	}
	if e.get(t, 1).Status != model.StatusOpen || e.get(t, 2).Status != model.StatusDone {
		t.Error("変わった項目だけを戻すこと")
	}
}

func TestUndoReturnsRedo(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	r, _ := e.Star(1)
	r2, err := e.Undo(r.Undo)
	if err != nil {
		t.Fatal(err)
	}
	if e.get(t, 1).Star {
		t.Fatal("戻っていない")
	}
	if _, err := e.Undo(r2.Undo); err != nil {
		t.Fatal(err)
	}
	if !e.get(t, 1).Star {
		t.Error("undo の undo でやり直せること")
	}
}

func TestUndoMissingItem(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	r, _ := e.Star(1)
	// ファイルから項目が消えていた（手で編集されたなど）
	os.WriteFile(filepath.Join(e.dir, store.ItemsFile), nil, 0o600)
	_, err := e.Undo(r.Undo)
	wantInputError(t, err, "1")
}

func TestWarningsAreReported(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "a"})
	f, _ := os.OpenFile(filepath.Join(e.dir, store.ItemsFile), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("{broken\n")
	f.Close()
	var warns []store.Warning
	e.App.Warn = func(w store.Warning) { warns = append(warns, w) }
	if _, err := e.List(ListParams{}); err != nil {
		t.Fatal(err)
	}
	if len(warns) != 1 || warns[0].Line != 2 {
		t.Errorf("warnings = %v", warns)
	}
}

func TestIOErrorIsNotInputError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root では確かめられない")
	}
	e := newEnv(t)
	os.Chmod(e.dir, 0o500)
	t.Cleanup(func() { os.Chmod(e.dir, 0o700) })
	_, err := e.Add(AddParams{Title: "a"})
	if err == nil || IsInput(err) || !store.IsIO(err) {
		t.Errorf("err = %v", err)
	}
}

// ---- タグの並び（決定事項 63） ----

func tagOrder(t *testing.T, e *testEnv) string {
	t.Helper()
	usages, err := e.Tags()
	if err != nil {
		t.Fatal(err)
	}
	_, tags, err := e.ListWithTags(ListParams{})
	if err != nil {
		t.Fatal(err)
	}
	var a, b []string
	for _, u := range usages {
		a = append(a, u.Tag.Name)
	}
	for _, tg := range tags {
		b = append(b, tg.Name)
	}
	if strings.Join(a, ",") != strings.Join(b, ",") {
		t.Errorf("Tags と ListWithTags で順番が違う: %v %v", a, b)
	}
	return strings.Join(a, ",")
}

func TestMoveTag(t *testing.T) {
	e := newEnv(t)
	for _, n := range []string{"c", "a", "b"} {
		e.tag(t, n, TagParams{})
	}
	// 並べ替えるまでは名前順。並びは保存しない
	if got := tagOrder(t, e); got != "a,b,c" {
		t.Fatalf("はじめは名前順: %s", got)
	}
	if strings.Contains(e.tagsFile(t), "order") {
		t.Error("並べ替えるまでは order を書かない")
	}

	// b を上へ。初めて動かしたときに、すべてのタグに今の並びで order を振る
	res, err := e.MoveTag("b", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := tagOrder(t, e); got != "b,a,c" {
		t.Errorf("b を上へ: %s", got)
	}
	if n := strings.Count(e.tagsFile(t), `"order"`); n != 3 {
		t.Errorf("order が %d 個", n)
	}
	// c を上へ、2回
	e.MoveTag("c", true)
	e.MoveTag("c", true)
	if got := tagOrder(t, e); got != "c,b,a" {
		t.Errorf("c を2回上へ: %s", got)
	}
	// 端ではそれ以上動かず、戻すものもない
	r, err := e.MoveTag("c", true)
	if err != nil || !r.Undo.Empty() {
		t.Errorf("先頭で上へ: err=%v undo=%v", err, r.Undo)
	}
	r, err = e.MoveTag("a", false)
	if err != nil || !r.Undo.Empty() {
		t.Errorf("末尾で下へ: err=%v", err)
	}
	// 新しいタグは最後に加わる
	e.tag(t, "aa", TagParams{})
	if got := tagOrder(t, e); got != "c,b,a,aa" {
		t.Errorf("新しいタグ: %s", got)
	}
	// 消したタグがあっても動かせる
	if _, err := e.TagRemove("b"); err != nil {
		t.Fatal(err)
	}
	e.MoveTag("aa", true)
	if got := tagOrder(t, e); got != "c,aa,a" {
		t.Errorf("消したあと: %s", got)
	}

	_, err = e.MoveTag("nope", true)
	wantInputError(t, err, "nope")

	// 最初の移動を戻すと、order のない名前順に戻る
	e2 := newEnv(t)
	for _, n := range []string{"c", "a", "b"} {
		e2.tag(t, n, TagParams{})
	}
	res, _ = e2.MoveTag("b", true)
	redo, err := e2.Undo(res.Undo)
	if err != nil {
		t.Fatal(err)
	}
	if got := tagOrder(t, e2); got != "a,b,c" {
		t.Errorf("戻す: %s", got)
	}
	if strings.Contains(e2.tagsFile(t), "order") {
		t.Error("戻したら order も消える")
	}
	// 戻した操作をやり直せる
	if _, err := e2.Undo(redo.Undo); err != nil {
		t.Fatal(err)
	}
	if got := tagOrder(t, e2); got != "b,a,c" {
		t.Errorf("やり直し: %s", got)
	}
}
