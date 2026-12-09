package model

import (
	"reflect"
	"testing"
	"time"
)

func TestValidTagName(t *testing.T) {
	valid := []string{"work", "project-a", "a", "2026", "q4-review", "x-", "a--b"}
	invalid := []string{"", "-work", "Work", "work_a", "work a", "ワーク", "work!", "--x", "+work"}
	for _, s := range valid {
		if !ValidTagName(s) {
			t.Errorf("ValidTagName(%q) = false, want true", s)
		}
	}
	for _, s := range invalid {
		if ValidTagName(s) {
			t.Errorf("ValidTagName(%q) = true, want false", s)
		}
	}
}

func TestSuggest(t *testing.T) {
	names := []string{"meeting", "project-a", "project-b", "work", "home", "idea"}
	tests := []struct {
		input string
		want  []string
	}{
		{"meetng", []string{"meeting"}},              // 1文字の脱落
		{"meetign", []string{"meeting"}},             // 2文字の入れ替え（距離2）
		{"wrok", []string{"work"}},                   // 距離2
		{"proj", []string{"project-a", "project-b"}}, // 前方一致
		{"project-c", []string{"project-a", "project-b"}},
		{"hme", []string{"home"}},
		{"xyz", nil},
		{"", nil},
		// 距離の近いものが先、同じ距離なら名前順、最大3件
		{"proje", []string{"project-a", "project-b"}},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := Suggest(tt.input, names)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Suggest(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestSuggestOrderAndLimit(t *testing.T) {
	names := []string{"ab", "abc", "abcd", "abcde", "xb"}
	// "ab" 自身(0) → abc(1)・xb(1) → abcd(2) …の順で、3件まで
	got := Suggest("ab", names)
	want := []string{"ab", "abc", "xb"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Suggest = %v, want %v", got, want)
	}
	// 距離で選ばれたものが、前方一致だけのものより先に来る
	names = []string{"task-long-name", "tsak"}
	got = Suggest("task", names)
	want = []string{"tsak", "task-long-name"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Suggest = %v, want %v", got, want)
	}
}

func TestValidatePrefixTemplate(t *testing.T) {
	valid := []string{"", "{date} ", "[会議] ", "{date}-{date} ", "{ ", "} ", "{date"}
	invalid := []string{"{time} ", "{Date} ", "{} ", "{date}{foo}"}
	for _, s := range valid {
		if err := ValidatePrefixTemplate(s); err != nil {
			t.Errorf("ValidatePrefixTemplate(%q) = %v, want nil", s, err)
		}
	}
	for _, s := range invalid {
		if err := ValidatePrefixTemplate(s); err == nil {
			t.Errorf("ValidatePrefixTemplate(%q) = nil, want error", s)
		}
	}
}

func TestApplyPrefix(t *testing.T) {
	now := time.Date(2026, 12, 4, 21, 0, 0, 0, time.FixedZone("TEST", 9*60*60))
	tests := []struct {
		name      string
		title     string
		templates []string // 付けたタグの順に並べた接頭辞テンプレート
		want      string
	}{
		{"接頭辞なし", "定例", nil, "定例"},
		{"空の接頭辞は無視", "定例", []string{"", ""}, "定例"},
		{"{date}を展開", "定例", []string{"{date} "}, "2026-12-04 定例"},
		{"固定の文字列", "見積もり", []string{"[客先] "}, "[客先] 見積もり"},
		{"指定した順に付ける", "定例", []string{"{date} ", "[客先] "}, "2026-12-04 [客先] 定例"},
		{"順番を入れ替えると結果も入れ替わる", "定例", []string{"[客先] ", "{date} "}, "[客先] 2026-12-04 定例"},
		{"同じ文字列は1回だけ", "定例", []string{"{date} ", "{date} "}, "2026-12-04 定例"},
		{"展開後に同じなら1回だけ", "定例", []string{"{date} ", "2026-12-04 "}, "2026-12-04 定例"},
		{"タイトルがすでに接頭辞で始まっていれば付けない", "2026-12-04 定例", []string{"{date} "}, "2026-12-04 定例"},
		{"別の日付なら付ける", "2026-12-01 定例", []string{"{date} "}, "2026-12-04 2026-12-01 定例"},
		{"一部だけすでに付いている", "[客先] 定例", []string{"{date} ", "[客先] "}, "2026-12-04 [客先] 定例"},
		{"{date}を複数回使う", "x", []string{"{date}/{date} "}, "2026-12-04/2026-12-04 x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ApplyPrefix(tt.title, tt.templates, now)
			if got != tt.want {
				t.Errorf("ApplyPrefix(%q, %q) = %q, want %q", tt.title, tt.templates, got, tt.want)
			}
		})
	}
}

// order はタグの並び（決定事項 63）。0（なし）なら書き出さない。
func TestTagOrderRoundTrip(t *testing.T) {
	in := `{"name":"work","description":"","color":"","prefix":"","order":3}`
	var tg Tag
	if err := tg.UnmarshalJSON([]byte(in)); err != nil {
		t.Fatal(err)
	}
	if tg.Order != 3 {
		t.Errorf("Order = %d", tg.Order)
	}
	out, _ := Encode(&tg)
	if string(out) != in {
		t.Errorf("got  %s\nwant %s", out, in)
	}
	out, _ = Encode(&Tag{Name: "work"})
	if string(out) != `{"name":"work","description":"","color":"","prefix":""}` {
		t.Errorf("order がなければ書かない: %s", out)
	}
}

// SortTags は order のあるタグを order の順に、そのあとに order のないタグを名前順に並べる。
func TestSortTags(t *testing.T) {
	tags := []*Tag{{Name: "b"}, {Name: "z", Order: 2}, {Name: "a"}, {Name: "y", Order: 1}}
	SortTags(tags)
	var got []string
	for _, tg := range tags {
		got = append(got, tg.Name)
	}
	if want := []string{"y", "z", "a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
