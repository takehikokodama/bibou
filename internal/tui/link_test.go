package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestFindURLs(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"資料は https://example.com/a?b=1#c を見る", []string{"https://example.com/a?b=1#c"}},
		{"http://example.com と https://example.org/x", []string{"http://example.com", "https://example.org/x"}},
		// 文末の句読点や閉じ括弧はURLに含めない
		{"(https://example.com/a).", []string{"https://example.com/a"}},
		{"詳細はhttps://example.com/a。次へ", []string{"https://example.com/a"}},
		{"「https://example.com/a」", []string{"https://example.com/a"}},
		{"https://example.com/wiki/Go_(言語)", []string{"https://example.com/wiki/Go_(言語)"}},
		{"ftp://example.com や example.com はリンクにしない", nil},
	}
	for _, tt := range tests {
		var got []string
		for _, sp := range findURLs(tt.in) {
			got = append(got, tt.in[sp.start:sp.end])
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("findURLs(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestWrapLinked(t *testing.T) {
	url := "https://example.com/" + strings.Repeat("a", 30)
	line := "見て " + url + " ね"
	got := wrapLinked(line, 20)
	if len(got) < 3 {
		t.Fatalf("折り返されていない: %q", got)
	}
	var plain []string
	for _, l := range got {
		if w := displayWidth(l); w > 20 {
			t.Errorf("幅を超えた（%d桁）: %q", w, l)
		}
		plain = append(plain, ansi.Strip(l))
	}
	if strings.Join(plain, "") != line {
		t.Errorf("文字が欠けた: %q", plain)
	}
	// 折り返したURLのどの部分も、URL全体へのリンクになる
	n := 0
	for _, l := range got {
		if strings.Contains(l, ansi.SetHyperlink(url)) {
			n++
		}
	}
	if n < 2 {
		t.Errorf("折り返したURLの両方がリンクになっていない: %q", got)
	}
	// URLのない行はそのまま
	if got := wrapLinked("ふつうの行", 20); len(got) != 1 || got[0] != "ふつうの行" {
		t.Errorf("got %q", got)
	}
	if got := wrapLinked("", 20); len(got) != 1 || got[0] != "" {
		t.Errorf("空行: %q", got)
	}
}
