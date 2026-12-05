// Package e2e はビルドしたバイナリを別のプロセスとして動かす結合テスト。
// 複数のプロセスからの同時書き込みと、書き込みの途中での強制終了を確かめる。
package e2e

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/takehikokodama/bibou/internal/gen"
	"github.com/takehikokodama/bibou/internal/store"
)

// bin はテストの最初にビルドした bibou のパス。
var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "bibou-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin = filepath.Join(dir, "bibou")
	build := exec.Command("go", "build", "-o", bin, "github.com/takehikokodama/bibou")
	build.Stdout, build.Stderr = os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "ビルドに失敗しました:", err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// command は home をデータディレクトリにして bibou を動かすコマンドを作る。
func command(home string, args ...string) *exec.Cmd {
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "BIBOU_HOME="+home)
	return cmd
}

func runOK(t *testing.T, home string, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := command(home, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bibou %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.String()
}

// loadClean は home のデータを読み、壊れた行がひとつもないことを確かめる。
func loadClean(t *testing.T, home string) *store.DB {
	t.Helper()
	db, err := store.New(home).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Warnings) > 0 {
		t.Fatalf("壊れた行がある: %+v", db.Warnings)
	}
	return db
}

func TestParallelAdd(t *testing.T) {
	home := t.TempDir()
	runOK(t, home, "tag", "create", "work")

	const n = 100
	var wg sync.WaitGroup
	errs := make([]error, n)
	outs := make([][]byte, n)
	for i := range n {
		wg.Go(func() {
			outs[i], errs[i] = command(home, "add", "並列の追加 "+strconv.Itoa(i), "-t", "work").CombinedOutput()
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("%d番目の add が失敗: %v\n%s", i, err, outs[i])
		}
	}

	db := loadClean(t, home)
	if len(db.Items) != n {
		t.Fatalf("件数 = %d, want %d", len(db.Items), n)
	}
	ids := map[int64]bool{}
	titles := map[string]bool{}
	for _, it := range db.Items {
		if ids[it.ID] {
			t.Errorf("id %d が重複している", it.ID)
		}
		ids[it.ID] = true
		titles[it.Title] = true
	}
	for i := range n {
		if !titles["並列の追加 "+strconv.Itoa(i)] {
			t.Errorf("%d番目の項目がない", i)
		}
	}
	for id := int64(1); id <= n; id++ {
		if !ids[id] {
			t.Errorf("id %d がない（1〜%d が1つずつ使われるはず）", id, n)
		}
	}
}

func TestKillDuringWrite(t *testing.T) {
	if testing.Short() {
		t.Skip("-short では省く")
	}
	home := filepath.Join(t.TempDir(), "data")
	const n = 10000
	if err := gen.Write(home, n, time.Now(), 1); err != nil {
		t.Fatal(err)
	}

	// 書き込みにかかる時間の中のいろいろな時点で強制終了する。
	// どの時点で止めても、items.jsonl は壊れず、件数は止める前か後のどちらかになる。
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	want := n
	killed := 0
	for i := range 30 {
		cmd := command(home, "add", "強制終了のテスト "+strconv.Itoa(i))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(r.Intn(30000)) * time.Microsecond)
		if err := cmd.Process.Signal(syscall.SIGKILL); err == nil {
			killed++
		}
		cmd.Wait()

		db := loadClean(t, home)
		switch len(db.Items) {
		case want:
		case want + 1:
			want++
		default:
			t.Fatalf("%d回目: 件数 = %d, want %d か %d", i, len(db.Items), want, want+1)
		}
	}
	t.Logf("30回中 %d回を実行中に止め、%d件が書き込まれた", killed, want-n)

	// 止められたあとでも、ふつうに書き込める
	runOK(t, home, "add", "止められたあとの追加")
	if db := loadClean(t, home); len(db.Items) != want+1 {
		t.Errorf("件数 = %d, want %d", len(db.Items), want+1)
	}
}

func TestNoSlowInitDependencies(t *testing.T) {
	// atotto/clipboard は初期化で PATH を探し回り、WSL では起動が約120ms遅くなる（bubbles の textinput が取り込む）
	out, err := exec.Command("go", "list", "-deps", "github.com/takehikokodama/bibou").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.HasPrefix(dep, "github.com/atotto/clipboard") || strings.HasPrefix(dep, "charm.land/bubbles") {
			t.Errorf("起動を遅くする依存がある: %s", dep)
		}
	}
}
