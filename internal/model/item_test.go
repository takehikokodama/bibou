package model

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

var jst = time.FixedZone("", 9*60*60)

func TestItemMarshalFieldOrder(t *testing.T) {
	created := time.Date(2026, 12, 4, 21, 0, 0, 0, jst)
	it := &Item{
		ID: 42, Title: "2026-12-04 定例", Body: "a<b>&c\n2行目", Tags: []string{"meeting", "project-a"},
		Priority: 1, Status: StatusOpen, Due: "2026-12-10",
		Created: created, Updated: created, Source: "notes/mtg/1204.md",
	}
	got, err := Encode(it)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":42,"title":"2026-12-04 定例","body":"a<b>&c\n2行目","tags":["meeting","project-a"],"priority":1,"status":"open","star":false,"due":"2026-12-10","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","deleted_at":null,"source":"notes/mtg/1204.md"}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestItemMarshalEmptyValues(t *testing.T) {
	created := time.Date(2026, 12, 4, 21, 0, 0, 0, jst)
	deleted := time.Date(2026, 12, 5, 8, 30, 0, 0, jst)
	it := &Item{ID: 1, Title: "t", Status: StatusDone, Star: true, Created: created, Updated: created, DeletedAt: &deleted}
	got, _ := Encode(it)
	want := `{"id":1,"title":"t","body":"","tags":[],"priority":0,"status":"done","star":true,"due":null,"created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","deleted_at":"2026-12-05T08:30:00+09:00","source":""}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestItemUnknownFieldsRoundTrip(t *testing.T) {
	in := `{"id":3,"title":"x","zeta":[1,2],"priority":2,"status":"open","star":false,"created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","alpha":{"k":"v"}}`
	var it Item
	if err := json.Unmarshal([]byte(in), &it); err != nil {
		t.Fatal(err)
	}
	it.Title = "changed"
	out, err := Encode(&it)
	if err != nil {
		t.Fatal(err)
	}
	// 知らないフィールドは既知のフィールドの後に、キーの名前順で残る
	if !strings.HasSuffix(string(out), `"source":"","alpha":{"k":"v"},"zeta":[1,2]}`) {
		t.Errorf("unknown fields lost or misplaced: %s", out)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("出力がJSONとして読めない: %v", err)
	}
}

func TestItemUnmarshalDefaults(t *testing.T) {
	// 必須でないフィールドがない行や、新しいフィールドがない古い行も読める
	in := `{"id":7,"title":"old","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00"}`
	var it Item
	if err := json.Unmarshal([]byte(in), &it); err != nil {
		t.Fatal(err)
	}
	if it.Status != StatusOpen || it.Priority != 0 || it.Star || it.Due != "" || it.DeletedAt != nil || it.Body != "" || len(it.Tags) != 0 {
		t.Errorf("defaults not applied: %+v", it)
	}
	if !it.Created.Equal(time.Date(2026, 12, 4, 21, 0, 0, 0, jst)) {
		t.Errorf("created = %v", it.Created)
	}
}

func TestItemUnmarshalNulls(t *testing.T) {
	in := `{"id":7,"title":"t","body":null,"tags":null,"due":null,"deleted_at":null,"source":null,"status":"done","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00"}`
	var it Item
	if err := json.Unmarshal([]byte(in), &it); err != nil {
		t.Fatal(err)
	}
	if it.Status != StatusDone || it.Body != "" || it.Due != "" || it.DeletedAt != nil {
		t.Errorf("got %+v", it)
	}
}

func TestItemUnmarshalInvalid(t *testing.T) {
	bad := []string{
		`{"title":"idがない"}`,
		`{"id":0,"title":"idが0"}`,
		`{"id":-1,"title":"idが負"}`,
		`{"id":"1","title":"idが文字列"}`,
		`{"id":1.5,"title":"idが小数"}`,
		`{"id":1,"title":2}`,
		`{"id":1,"title":"t","tags":"work"}`,
		`{"id":1,"title":"t","created":"昨日"}`,
		`{"id":1,"title":"t","status":"wip"}`,
		`[1,2]`,
		`null`,
	}
	for _, in := range bad {
		var it Item
		if err := json.Unmarshal([]byte(in), &it); err == nil {
			t.Errorf("Unmarshal(%s) want error, got %+v", in, it)
		}
	}
}

func TestTagRoundTrip(t *testing.T) {
	in := `{"name":"meeting","description":"会議・議事録","color":"yellow","prefix":"{date} ","icon":"pen"}`
	var tg Tag
	if err := json.Unmarshal([]byte(in), &tg); err != nil {
		t.Fatal(err)
	}
	want := Tag{Name: "meeting", Description: "会議・議事録", Color: "yellow", Prefix: "{date} "}
	got := tg
	got.extra = nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", tg)
	}
	out, _ := Encode(&tg)
	if string(out) != in {
		t.Errorf("got  %s\nwant %s", out, in)
	}

	// 名前だけのタグ
	out, _ = Encode(&Tag{Name: "work"})
	if string(out) != `{"name":"work","description":"","color":"","prefix":""}` {
		t.Errorf("got %s", out)
	}

	for _, in := range []string{`{"description":"名前がない"}`, `{"name":"Bad Name"}`, `{"name":1}`} {
		var tg Tag
		if err := json.Unmarshal([]byte(in), &tg); err == nil {
			t.Errorf("Unmarshal(%s) want error", in)
		}
	}
}

func TestEncodeDoesNotEscapeHTML(t *testing.T) {
	got, err := Encode(&Tag{Name: "x", Prefix: "<&>"})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"name":"x","description":"","color":"","prefix":"<&>"}` {
		t.Errorf("got %s", got)
	}
}

func TestItemUnmarshalTolerant(t *testing.T) {
	// 手で編集された行などでも、読めるものは読む（v1 の encoding/json と同じ振る舞い）
	tests := []struct {
		name, in, title string
	}{
		{"同じキーが2回あれば後のもの", `{"id":1,"title":"a","title":"b"}`, "b"},
		{"不正なUTF-8は置き換える", "{\"id\":1,\"title\":\"a\xffb\"}", "a�b"},
		{"キーの大文字小文字は区別する", `{"id":1,"title":"a","Title":"b"}`, "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var it Item
			if err := json.Unmarshal([]byte(tt.in), &it); err != nil {
				t.Fatal(err)
			}
			if it.Title != tt.title {
				t.Errorf("title = %q, want %q", it.Title, tt.title)
			}
		})
	}
}

func TestEncodeEscapes(t *testing.T) {
	it := &Item{ID: 1, Title: "\"\\\n\t<&>", Status: StatusOpen, Created: time.Date(2026, 12, 4, 21, 0, 0, 0, jst), Updated: time.Date(2026, 12, 4, 21, 0, 0, 0, jst)}
	b, err := Encode(it)
	if err != nil {
		t.Fatal(err)
	}
	var back Item
	if err := json.Unmarshal(b, &back); err != nil || back.Title != it.Title {
		t.Errorf("往復できない: %s (%v)", b, err)
	}
	if !strings.Contains(string(b), `"title":"\"\\\n\t<&>"`) {
		t.Errorf("got %s", b)
	}
}

func TestModifiedAndRaw(t *testing.T) {
	in := `{"id":3, "title":"x","tags":["a"],"created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00"}`
	load := func() *Item {
		var it Item
		if err := json.Unmarshal([]byte(in), &it); err != nil {
			t.Fatal(err)
		}
		return &it
	}
	it := load()
	if it.Modified() {
		t.Error("読んだだけで変更ありになった")
	}
	// 変わっていなければ、読んだときの行をそのまま返す（書き戻しで元の行を保つ）
	if got := string(it.UnchangedLine()); got != in {
		t.Errorf("UnchangedLine = %q", got)
	}

	changes := map[string]func(*Item){
		"id":       func(it *Item) { it.ID = 4 },
		"title":    func(it *Item) { it.Title = "y" },
		"body":     func(it *Item) { it.Body = "y" },
		"tags追加":   func(it *Item) { it.Tags = append(it.Tags, "b") },
		"tags置換":   func(it *Item) { it.Tags = []string{"b"} },
		"priority": func(it *Item) { it.Priority = 2 },
		"status":   func(it *Item) { it.Status = StatusDone },
		"star":     func(it *Item) { it.Star = true },
		"due":      func(it *Item) { it.Due = "2026-12-10" },
		"created":  func(it *Item) { it.Created = it.Created.Add(time.Second) },
		"updated":  func(it *Item) { it.Updated = it.Updated.Add(time.Second) },
		"deleted":  func(it *Item) { now := time.Now(); it.DeletedAt = &now },
		"source":   func(it *Item) { it.Source = "s" },
	}
	for name, change := range changes {
		it := load()
		change(it)
		if !it.Modified() {
			t.Errorf("%s を変えたのに変更なしになった", name)
		}
		if it.UnchangedLine() != nil {
			t.Errorf("%s を変えたのに元の行を返した", name)
		}
	}

	// 変えてから元の値に戻したら変更なし
	it = load()
	it.Title = "y"
	it.Title = "x"
	if it.Modified() {
		t.Error("元の値に戻したのに変更ありになった")
	}

	// 新しく作った項目は変更あり
	if !(&Item{ID: 1, Title: "new"}).Modified() || (&Item{ID: 1}).UnchangedLine() != nil {
		t.Error("読み込んでいない項目は変更ありとみなす")
	}

	// 読んだあとに元のバイト列が書き換えられても影響しない
	buf := []byte(in)
	var it2 Item
	if err := it2.UnmarshalJSON(buf); err != nil {
		t.Fatal(err)
	}
	buf[0] = 'X'
	if string(it2.UnchangedLine()) != in {
		t.Error("元のバイト列を共有している")
	}
}

func TestEncodeItemsLines(t *testing.T) {
	// 並列に書き出しても、1件ずつ Encode して改行でつないだものと同じになる
	created := time.Date(2026, 12, 4, 21, 0, 0, 0, jst)
	for _, n := range []int{0, 1, 3, 2000} {
		items := make([]*Item, n)
		var want []byte
		for i := range items {
			items[i] = &Item{ID: int64(i + 1), Title: strings.Repeat("あ", i%7), Status: StatusOpen, Created: created, Updated: created}
			b, _ := Encode(items[i])
			want = append(append(want, b...), '\n')
		}
		got, err := EncodeItems(items)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("n=%d: 並列に書き出した結果が違う", n)
		}
	}
}
