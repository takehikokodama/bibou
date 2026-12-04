// Package model は項目とタグのデータと、それに関する純粋な規則を扱う。
package model

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// タグ名は英小文字・数字・ハイフン。先頭はハイフン以外（CLIのフラグや label の -タグ と区別するため）。
var reTagName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ValidTagName はタグ名として使えるかを返す。
func ValidTagName(name string) bool {
	return reTagName.MatchString(name)
}

const (
	suggestMaxDistance = 2
	suggestLimit       = 3
)

// Suggest は登録済みのタグ名 names から、input に近いものを最大3件返す。
// 編集距離が2以内のものと、input で始まるものを候補にし、
// 距離の近い順（前方一致だけのものは距離の候補の後）、同じなら名前順に並べる。
func Suggest(input string, names []string) []string {
	if input == "" {
		return nil
	}
	type cand struct {
		name  string
		score int
	}
	var cands []cand
	for _, n := range names {
		d := levenshtein(input, n)
		switch {
		case d <= suggestMaxDistance:
			cands = append(cands, cand{n, d})
		case strings.HasPrefix(n, input):
			cands = append(cands, cand{n, suggestMaxDistance + 1})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score < cands[j].score
		}
		return cands[i].name < cands[j].name
	})
	if len(cands) > suggestLimit {
		cands = cands[:suggestLimit]
	}
	var out []string
	for _, c := range cands {
		out = append(out, c.name)
	}
	return out
}

// levenshtein は文字（rune）単位の編集距離を返す。
func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

var rePlaceholder = regexp.MustCompile(`\{[^{}]*\}`)

const datePlaceholder = "{date}"

// ValidatePrefixTemplate は接頭辞のテンプレートに {date} 以外の {…} がないかを確かめる。
// 対になっていない { や } はそのまま文字として扱う。
func ValidatePrefixTemplate(tmpl string) error {
	for _, p := range rePlaceholder.FindAllString(tmpl, -1) {
		if p != datePlaceholder {
			return fmt.Errorf("接頭辞で使える変数は {date} だけです: %s", p)
		}
	}
	return nil
}

// ApplyPrefix はタイトルの先頭に接頭辞を付ける。templates は付けたタグの順に並べた接頭辞のテンプレート。
//   - {date} は now の日付（YYYY-MM-DD）に置き換える
//   - 展開後に同じ文字列になる接頭辞は1回だけ付ける
//   - タイトルがすでにその接頭辞で始まっていれば付けない
func ApplyPrefix(title string, templates []string, now time.Time) string {
	date := now.Format("2006-01-02")
	seen := make(map[string]bool)
	var b strings.Builder
	for _, tmpl := range templates {
		p := strings.ReplaceAll(tmpl, datePlaceholder, date)
		if p == "" || seen[p] || strings.HasPrefix(title, p) {
			continue
		}
		seen[p] = true
		b.WriteString(p)
	}
	b.WriteString(title)
	return b.String()
}
