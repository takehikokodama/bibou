package gen

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/takehikokodama/bibou/internal/store"
)

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 4, 21, 0, 0, 0, time.FixedZone("", 9*60*60))
	if err := Write(dir, 1000, now, 1); err != nil {
		t.Fatal(err)
	}
	db, err := store.New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Items) != 1000 || len(db.Warnings) != 0 {
		t.Fatalf("items=%d warnings=%v", len(db.Items), db.Warnings)
	}
	tags := map[string]bool{}
	for _, tg := range db.Tags {
		tags[tg.Name] = true
	}
	var done, deleted, withDue, withTags int
	for i, it := range db.Items {
		if it.ID != int64(i+1) {
			t.Fatalf("id = %d, want %d", it.ID, i+1)
		}
		if it.Title == "" || it.Created.After(now) {
			t.Fatalf("item %+v", it)
		}
		for _, tg := range it.Tags {
			if !tags[tg] {
				t.Fatalf("未登録のタグ %s", tg)
			}
		}
		if it.Status == "done" {
			done++
		}
		if it.DeletedAt != nil {
			deleted++
		}
		if it.Due != "" {
			withDue++
		}
		if len(it.Tags) > 0 {
			withTags++
		}
	}
	// 実際の使い方に近い混ざり方になっていること
	for name, n := range map[string]int{"done": done, "deleted": deleted, "due": withDue, "tags": withTags} {
		if n == 0 || n == 1000 {
			t.Errorf("%s = %d（偏りすぎ）", name, n)
		}
	}

	// 同じ seed なら同じ内容になる
	dir2 := t.TempDir()
	if err := Write(dir2, 1000, now, 1); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(filepath.Join(dir, store.ItemsFile))
	b, _ := os.ReadFile(filepath.Join(dir2, store.ItemsFile))
	if string(a) != string(b) {
		t.Error("同じ seed で内容が変わった")
	}
}

func TestWriteRefusesExistingData(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, store.ItemsFile), []byte("x\n"), 0o600)
	if err := Write(dir, 10, time.Now(), 1); err == nil {
		t.Error("既存のデータを上書きしないこと")
	}
}
