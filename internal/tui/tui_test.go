package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/takehikokodama/bibou/internal/store"
)

func TestWatchNotifiesOnRename(t *testing.T) {
	dir := t.TempDir()
	changed := make(chan struct{}, 10)
	stop, err := watch(dir, func() { changed <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	// 関係のないファイル（ロックなど）では知らせない
	os.WriteFile(filepath.Join(dir, ".lock"), nil, 0o600)
	select {
	case <-changed:
		t.Fatal(".lock の変更で知らせた")
	case <-time.After(3 * debounce):
	}

	// 一時ファイルからの rename（store の書き込み方）で知らせる。続けて変わっても1回にまとめる
	for range 3 {
		tmp := filepath.Join(dir, "items.jsonl.tmp-1")
		os.WriteFile(tmp, []byte("{}\n"), 0o600)
		if err := os.Rename(tmp, filepath.Join(dir, store.ItemsFile)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("items.jsonl の変更を知らせない")
	}
	select {
	case <-changed:
		t.Error("続けて起きた変更を1回にまとめていない")
	case <-time.After(3 * debounce):
	}
}
