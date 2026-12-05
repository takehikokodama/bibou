// Package bench は非機能要件の性能目標を確かめるベンチマーク。
//
//	go test -bench . -benchtime 20x ./internal/bench/
//
// 目標（1万件）：CLI での追加・更新 30ms 以内、一覧表示 25ms 以内。
// ここで測るのはプロセスの中の処理時間。プロセスの起動を含めた時間は internal/e2e/perf_test.go で測る。
package bench

import (
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/takehikokodama/bibou/internal/cli"
	"github.com/takehikokodama/bibou/internal/gen"
	"github.com/takehikokodama/bibou/internal/store"
)

const items = 10000

// setup は1万件のデータを作り、BIBOU_HOME をそこに向ける。
func setup(b *testing.B) string {
	b.Helper()
	dir := filepath.Join(b.TempDir(), "data")
	if err := gen.Write(dir, items, time.Now(), 1); err != nil {
		b.Fatal(err)
	}
	b.Setenv("BIBOU_HOME", dir)
	return dir
}

func run(b *testing.B, args ...string) {
	if code := cli.Run(args, strings.NewReader(""), io.Discard, io.Discard); code != 0 {
		b.Fatalf("bibou %s: code=%d", strings.Join(args, " "), code)
	}
}

func BenchmarkLoad(b *testing.B) {
	dir := setup(b)
	s := store.New(dir)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.Load(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLs(b *testing.B) {
	setup(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		run(b, "ls")
	}
}

func BenchmarkLsJSON(b *testing.B) {
	setup(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		run(b, "ls", "--json")
	}
}

func BenchmarkAdd(b *testing.B) {
	setup(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		run(b, "add", "計測用の項目", "-t", "work", "-d", "+3d")
	}
}

func BenchmarkDone(b *testing.B) {
	setup(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// 毎回違う項目を変える
		run(b, "done", strconv.Itoa(i%items+1))
	}
}
