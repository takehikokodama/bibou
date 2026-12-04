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
