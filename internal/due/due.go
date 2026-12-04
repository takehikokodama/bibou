// Package due は期限の書き方を解釈する。
//
// 受け付ける書き方：2026-12-10、12/10、today、tomorrow、+3d、mon〜sun。
// 結果は基準の日時と同じタイムゾーンの0時で返す。
package due

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

const layout = "2006-01-02"

var (
	reISO = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reMD  = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})$`)
	// +Nd の N は5桁まで（約270年）。桁あふれを防ぐ。
	reOffset = regexp.MustCompile(`^\+(\d{1,5})d$`)
)

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

// Parse は期限の文字列を解釈し、now と同じタイムゾーンの0時として返す。
//   - 12/10：今年のその日が過ぎていれば来年
//   - mon〜sun：次に来るその曜日。今日がその曜日なら7日後
func Parse(s string, now time.Time) (time.Time, error) {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	switch {
	case s == "today":
		return today, nil
	case s == "tomorrow":
		return today.AddDate(0, 0, 1), nil
	case reISO.MatchString(s):
		return ParseISO(s, loc)
	}

	if m := reMD.FindStringSubmatch(s); m != nil {
		month, _ := strconv.Atoi(m[1])
		d, _ := strconv.Atoi(m[2])
		year := today.Year()
		if month < int(today.Month()) || (month == int(today.Month()) && d < today.Day()) {
			year++
		}
		t := time.Date(year, time.Month(month), d, 0, 0, 0, 0, loc)
		if t.Year() != year || int(t.Month()) != month || t.Day() != d {
			return time.Time{}, fmt.Errorf("存在しない日付です: %s（%d年）", s, year)
		}
		return t, nil
	}

	if m := reOffset.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		return today.AddDate(0, 0, n), nil
	}

	if wd, ok := weekdays[s]; ok {
		n := (int(wd) - int(today.Weekday()) + 7) % 7
		if n == 0 {
			n = 7
		}
		return today.AddDate(0, 0, n), nil
	}

	return time.Time{}, fmt.Errorf("期限を解釈できません: %q（使える書き方: 2026-12-10, 12/10, today, tomorrow, +3d, mon〜sun）", s)
}

// ParseISO は YYYY-MM-DD だけを受け付け、loc の0時として返す。import で使う。
func ParseISO(s string, loc *time.Location) (time.Time, error) {
	if !reISO.MatchString(s) {
		return time.Time{}, fmt.Errorf("期限は YYYY-MM-DD の形式で指定してください: %q", s)
	}
	t, err := time.ParseInLocation(layout, s, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("存在しない日付です: %s", s)
	}
	return t, nil
}

// Format は日付を YYYY-MM-DD にする。
func Format(t time.Time) string {
	return t.Format(layout)
}
