package tui

// 目標（1万件）：TUI の起動から一覧表示まで 100ms 以内、操作への反応は 16ms 以内が目安。
//
//	go test -run x -bench . -benchtime 20x ./internal/tui/

import (
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/gen"
	"github.com/takehikokodama/bibou/internal/store"
)

func benchDir(b *testing.B) string {
	b.Helper()
	dir := filepath.Join(b.TempDir(), "data")
	if err := gen.Write(dir, 10000, time.Now(), 1); err != nil {
		b.Fatal(err)
	}
	return dir
}

func benchApp(b *testing.B) *app.App { return app.New(store.New(benchDir(b))) }

// BenchmarkStartup は、データを読んで最初の画面を描くまで。
func BenchmarkStartup(b *testing.B) {
	dir := benchDir(b)
	for b.Loop() {
		m, err := newModel(app.New(store.New(dir))) // 起動のたびに読み込む
		if err != nil {
			b.Fatal(err)
		}
		m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		_ = m.View()
	}
}

// BenchmarkMoveCursor は j を押して描き直すまで。
func BenchmarkMoveCursor(b *testing.B) {
	m, err := newModel(benchApp(b))
	if err != nil {
		b.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	for b.Loop() {
		m.Update(keyMsg("j"))
		_ = m.View()
	}
}

// BenchmarkSearchKey は検索欄に1文字入力して、絞り込んで描き直すまで。
func BenchmarkSearchKey(b *testing.B) {
	m, err := newModel(benchApp(b))
	if err != nil {
		b.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.Update(keyMsg("/"))
	for i := 0; b.Loop(); i++ {
		if i%2 == 0 {
			m.Update(keyMsg("資"))
		} else {
			m.Update(keyMsg("backspace"))
		}
		_ = m.View()
	}
}

// BenchmarkToggleStar は s を押して書き込み、読み直して描き直すまで。
func BenchmarkToggleStar(b *testing.B) {
	m, err := newModel(benchApp(b))
	if err != nil {
		b.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	for b.Loop() {
		m.Update(keyMsg("s"))
		_ = m.View()
	}
}
