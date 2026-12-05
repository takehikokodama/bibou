package tui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// 詳細画面の URL をリンク（OSC 8）にする（決定事項 50）。Windows Terminal では Ctrl+クリックで開ける。

// urlPattern は http:// と https:// で始まる URL。空白、引用符、全角の括弧と句読点で終わる。
var urlPattern = regexp.MustCompile(`https?://[^\s<>"'「」『』（）【】、。，．]+`)

type span struct{ start, end int } // バイト位置

// findURLs は s の中の URL の位置を返す。文末の句読点と、対になっていない閉じ括弧は URL に含めない。
func findURLs(s string) []span {
	var out []span
	for _, m := range urlPattern.FindAllStringIndex(s, -1) {
		start, end := m[0], m[1]
		for end > start {
			c := s[end-1]
			if strings.IndexByte(".,;:!?", c) >= 0 {
				end--
				continue
			}
			if c == ')' && strings.Count(s[start:end], "(") < strings.Count(s[start:end], ")") {
				end--
				continue
			}
			break
		}
		if end-start > len("https://") {
			out = append(out, span{start, end})
		}
	}
	return out
}

// wrapLinked は line を width 桁ごとに折り返し、URL の部分をリンクにする。
// 折り返して2行に分かれた URL も、どちらの部分も URL 全体へのリンクになる。
func wrapLinked(line string, width int) []string {
	spans := findURLs(line)
	if line == "" || width <= 0 {
		return []string{line}
	}
	urlAt := func(i int) string {
		for _, sp := range spans {
			if i >= sp.start && i < sp.end {
				return line[sp.start:sp.end]
			}
		}
		return ""
	}

	var out []string
	var b strings.Builder
	w := 0
	link := "" // 今開いているリンク
	closeLink := func() {
		if link != "" {
			b.WriteString(ansi.ResetHyperlink())
			link = ""
		}
	}
	for i, r := range line {
		rw := ansi.StringWidth(string(r))
		if w+rw > width && w > 0 {
			closeLink()
			out = append(out, b.String())
			b.Reset()
			w = 0
		}
		if u := urlAt(i); u != link {
			closeLink()
			if u != "" {
				b.WriteString(ansi.SetHyperlink(u))
				link = u
			}
		}
		b.WriteRune(r)
		w += rw
	}
	closeLink()
	return append(out, b.String())
}
