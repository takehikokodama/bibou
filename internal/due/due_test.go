package due

import (
	"testing"
	"time"
)

// テストでは固定のタイムゾーンを使い、実行環境のTZに左右されないようにする。
var loc = time.FixedZone("TEST", 9*60*60)

func day(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		now   string // 基準の日時（ローカル）
		input string
		want  string // YYYY-MM-DD
	}{
		// YYYY-MM-DD
		{"完全な日付", "2026-12-04 21:00", "2026-12-10", "2026-12-10"},
		{"過去の完全な日付もそのまま", "2026-12-04 21:00", "2026-01-01", "2026-01-01"},
		{"うるう日", "2026-12-04 21:00", "2028-02-29", "2028-02-29"},

		// MM/DD
		{"今年の未来の日付", "2026-12-04 21:00", "12/10", "2026-12-10"},
		{"1桁の月日", "2026-03-01 09:00", "4/5", "2026-04-05"},
		{"当日は今年", "2026-12-20 09:00", "12/20", "2026-12-20"},
		{"過ぎた日付は来年", "2026-12-20 09:00", "12/10", "2027-12-10"},
		{"年またぎ", "2026-12-20 09:00", "1/5", "2027-01-05"},
		{"過ぎた2/29は次の年がうるう年なら有効", "2027-03-01 09:00", "2/29", "2028-02-29"},

		// today / tomorrow
		{"today", "2026-12-04 21:00", "today", "2026-12-04"},
		{"todayは深夜0時直後でも当日", "2026-12-05 00:01", "today", "2026-12-05"},
		{"tomorrow", "2026-12-04 21:00", "tomorrow", "2026-12-05"},
		{"tomorrowの月末", "2026-11-30 21:00", "tomorrow", "2026-12-01"},
		{"tomorrowの年末", "2026-12-31 23:59", "tomorrow", "2027-01-01"},

		// +Nd
		{"+3d", "2026-12-04 21:00", "+3d", "2026-12-07"},
		{"+0dは今日", "2026-12-04 21:00", "+0d", "2026-12-04"},
		{"+3dの年またぎ", "2026-12-31 09:00", "+3d", "2027-01-03"},
		{"+30dの月末", "2027-01-31 09:00", "+30d", "2027-03-02"},
		{"+30dのうるう年", "2028-01-31 09:00", "+30d", "2028-03-01"},

		// 曜日（2026-12-04は金曜）
		{"mon", "2026-12-04 21:00", "mon", "2026-12-07"},
		{"tue", "2026-12-04 21:00", "tue", "2026-12-08"},
		{"wed", "2026-12-04 21:00", "wed", "2026-12-09"},
		{"thu", "2026-12-04 21:00", "thu", "2026-12-10"},
		{"当日と同じ曜日は7日後", "2026-12-04 21:00", "fri", "2026-12-11"},
		{"sat", "2026-12-04 21:00", "sat", "2026-12-05"},
		{"sun", "2026-12-04 21:00", "sun", "2026-12-06"},
		{"曜日の年またぎ", "2026-12-31 09:00", "mon", "2027-01-04"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input, day(tt.now))
			if err != nil {
				t.Fatalf("Parse(%q) error: %v", tt.input, err)
			}
			if s := Format(got); s != tt.want {
				t.Errorf("Parse(%q) = %s, want %s", tt.input, s, tt.want)
			}
			if got.Location() != loc || got.Hour() != 0 || got.Minute() != 0 {
				t.Errorf("Parse(%q) = %v, 基準と同じタイムゾーンの0時であること", tt.input, got)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	now := day("2026-12-04 21:00")
	inputs := []string{
		"",
		" ",
		"2026-02-30",
		"2026-13-01",
		"2026-12-1",
		"26-12-10",
		"13/40",
		"2/30",
		"0/10",
		"12/0",
		"12/10/2026",
		"2/29", // 2026-12時点では2027-02-29になり存在しない
		"+d",
		"+3",
		"3d",
		"-3d",
		"+3w",
		"+999999d",
		"monday",
		"Mon",
		"TODAY",
		"yesterday",
		"none", // 期限を外す指定は呼び出し側で扱う
		"today ",
	}
	for _, in := range inputs {
		t.Run(in, func(t *testing.T) {
			if got, err := Parse(in, now); err == nil {
				t.Errorf("Parse(%q) = %s, want error", in, Format(got))
			}
		})
	}
}

func TestParseISO(t *testing.T) {
	got, err := ParseISO("2026-12-10", loc)
	if err != nil {
		t.Fatal(err)
	}
	if Format(got) != "2026-12-10" || got.Location() != loc {
		t.Errorf("ParseISO = %v", got)
	}
	// import では相対的な書き方を受け付けない
	for _, in := range []string{"today", "12/10", "+3d", "mon", "2026-02-30", ""} {
		if _, err := ParseISO(in, loc); err == nil {
			t.Errorf("ParseISO(%q) want error", in)
		}
	}
}
