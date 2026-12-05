package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExamplesImport は examples/ のサンプルが、README の手順どおりにそのまま取り込めることを確かめる。
// tags.jsonl をデータディレクトリに置き、items.jsonl を import する。
func TestExamplesImport(t *testing.T) {
	e := newEnv(t)
	tags, err := os.ReadFile(filepath.Join("..", "..", "examples", "tags.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.dir, "tags.jsonl"), tags, 0o600); err != nil {
		t.Fatal(err)
	}
	items, err := os.ReadFile(filepath.Join("..", "..", "examples", "items.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	n := strings.Count(strings.TrimSpace(string(items)), "\n") + 1

	r := e.runIn(string(items), "import", "--dry-run")
	if r.code != 0 {
		t.Fatalf("dry-run が失敗: %+v", r)
	}
	if e.itemsFile() != "" {
		t.Error("dry-run で書き込んだ")
	}
	r = e.runIn(string(items), "import", "--json")
	if r.code != 0 {
		t.Fatalf("import が失敗: %+v", r)
	}
	if got := strings.Count(e.mustRun("ls", "--status", "all", "--json"), "\n"); got != n {
		t.Errorf("取り込んだ件数 = %d, want %d", got, n)
	}
	// tag ls でタグの定義が読める
	if r := e.run("tag", "ls"); r.code != 0 || !strings.Contains(r.stdout, "project-a") {
		t.Errorf("tag ls: %+v", r)
	}
}
