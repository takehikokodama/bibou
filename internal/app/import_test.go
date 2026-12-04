package app

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestImport(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "meeting", TagParams{Prefix: ptr("{date} ")})
	e.tag(t, "work", TagParams{})
	e.add(t, AddParams{Title: "既存"})

	in := `{"title":"見積もりを送る","body":"本文\n2行目","tags":["meeting","work","meeting"],"priority":1,"due":"2026-12-10","source":"notes/mtg/1204.md","star":true}

{"title":"資料を探す","id":999,"created":"2020-01-01T00:00:00Z","updated":"2020-01-01T00:00:00Z","status":"done"}
{"title":"null の項目","body":null,"tags":null,"due":null,"source":null}
`
	r, err := e.Import(strings.NewReader(in), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(r.Items); !reflect.DeepEqual(got, []int64{2, 3, 4}) {
		t.Fatalf("ids = %v", got)
	}

	it := e.get(t, 2)
	// 接頭辞は付けない。タグの重複はまとめる
	if it.Title != "見積もりを送る" || it.Body != "本文\n2行目" || !reflect.DeepEqual(it.Tags, []string{"meeting", "work"}) ||
		it.Priority != 1 || it.Due != "2026-12-10" || it.Source != "notes/mtg/1204.md" || !it.Star {
		t.Errorf("got %+v", it)
	}
	// id・created・updated・status はアプリ側で決める
	it = e.get(t, 3)
	if it.Status != "open" || !it.Created.Equal(baseTime) || !it.Updated.Equal(baseTime) {
		t.Errorf("got %+v", it)
	}
	if it := e.get(t, 4); it.Body != "" || len(it.Tags) != 0 || it.Due != "" {
		t.Errorf("got %+v", it)
	}

	// 取り込んだ項目は元に戻せる（削除の印が付く）
	if _, err := e.Undo(r.Undo); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{2, 3, 4} {
		if e.get(t, id).DeletedAt == nil {
			t.Errorf("id %d に削除の印が付いていない", id)
		}
	}
}

func TestImportRejectsAllIfAnyLineIsInvalid(t *testing.T) {
	e := newEnv(t)
	e.tag(t, "meeting", TagParams{})
	before := e.itemsFile(t)

	lines := []string{
		`{"title":"正しい行"}`,                     // 1
		`{"title":"x","tags":["meetng"]}`,      // 2 未登録のタグ
		`{"title":"x","due":"today"}`,          // 3 相対的な期限は受け付けない
		`{"title":"x","due":"2026-02-30"}`,     // 4 存在しない日付
		`{"title":"途中で切れた`,                     // 5 JSONとして読めない
		`{"body":"タイトルがない"}`,                   // 6
		`{"title":"  "}`,                       // 7 空白だけ
		`{"title":"x","priority":5}`,           // 8
		`{"title":"x","priority":"high"}`,      // 9 型が違う
		`{"title":"x","tag":"meeting"}`,        // 10 知らないフィールド
		`{"title":"x","deleted_at":null}`,      // 11 受け付けないフィールド
		`["title","x"]`,                        // 12 オブジェクトではない
		`{"title":"x","star":"yes"}`,           // 13
		`{"title":"x","tags":"meeting"}`,       // 14
		`{"title":"正しい行2","tags":["meeting"]}`, // 15
	}
	_, err := e.Import(strings.NewReader(strings.Join(lines, "\n")), false)
	if err == nil {
		t.Fatal("エラーにならなかった")
	}
	if !IsInput(err) {
		t.Errorf("入力の誤りとして扱うこと: %v", err)
	}
	var ie *ImportError
	if !errors.As(err, &ie) {
		t.Fatalf("ImportError ではない: %T %v", err, err)
	}
	var gotLines []int
	for _, le := range ie.Lines {
		gotLines = append(gotLines, le.Line)
	}
	if want := []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14}; !reflect.DeepEqual(gotLines, want) {
		t.Errorf("不正な行 = %v, want %v", gotLines, want)
	}
	contains := map[int]string{
		2: "meeting", 3: "YYYY-MM-DD", 4: "2026-02-30", 6: "title", 7: "タイトル",
		8: "優先度", 9: "priority", 10: "tag", 11: "deleted_at", 13: "star", 14: "tags",
	}
	for _, le := range ie.Lines {
		if want, ok := contains[le.Line]; ok && !strings.Contains(le.Msg, want) {
			t.Errorf("%d行目: %q に %q が含まれない", le.Line, le.Msg, want)
		}
	}
	if !strings.Contains(err.Error(), "13行") {
		t.Errorf("error = %q", err.Error())
	}
	if e.itemsFile(t) != before {
		t.Error("不正な行があるのに書き込まれた")
	}
}

func TestImportDryRun(t *testing.T) {
	e := newEnv(t)
	e.add(t, AddParams{Title: "既存"})
	before := e.itemsFile(t)
	in := "{\"title\":\"a\"}\n{\"title\":\"b\"}\n"

	r, err := e.Import(strings.NewReader(in), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(r.Items); !reflect.DeepEqual(got, []int64{2, 3}) {
		t.Errorf("作成される予定の id = %v", got)
	}
	if r.Items[0].Title != "a" || !r.Items[0].Created.Equal(baseTime) {
		t.Errorf("got %+v", r.Items[0])
	}
	if e.itemsFile(t) != before {
		t.Error("--dry-run なのに書き込まれた")
	}

	// dry-run でも不正な行はエラーになる
	_, err = e.Import(strings.NewReader(`{"title":"x","tags":["nope"]}`), true)
	var ie *ImportError
	if !errors.As(err, &ie) || len(ie.Lines) != 1 || ie.Lines[0].Line != 1 {
		t.Errorf("err = %v", err)
	}

	// 実際に取り込むと、予定と同じ id になる
	r, err = e.Import(strings.NewReader(in), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(r.Items); !reflect.DeepEqual(got, []int64{2, 3}) {
		t.Errorf("ids = %v", got)
	}
}

func TestImportEmpty(t *testing.T) {
	e := newEnv(t)
	r, err := e.Import(strings.NewReader("\n\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Items) != 0 || e.itemsFile(t) != "" {
		t.Errorf("got %+v", r.Items)
	}
}

func TestImportLongLine(t *testing.T) {
	e := newEnv(t)
	body := strings.Repeat("長い本文", 100000) // 約1.2MB
	r, err := e.Import(strings.NewReader(`{"title":"x","body":"`+body+`"}`), false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Items[0].Body != body {
		t.Error("長い行を読めない")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("読み込みに失敗") }

func TestImportReadError(t *testing.T) {
	e := newEnv(t)
	_, err := e.Import(failingReader{}, false)
	if err == nil || IsInput(err) {
		t.Errorf("入力を読めないのは入力の誤りではない: %v", err)
	}
}

func TestImportUsesCurrentTime(t *testing.T) {
	e := newEnv(t)
	e.advance(time.Hour)
	r, err := e.Import(strings.NewReader(`{"title":"x"}`), false)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Items[0].Created.Equal(baseTime.Add(time.Hour)) {
		t.Errorf("created = %v", r.Items[0].Created)
	}
}
