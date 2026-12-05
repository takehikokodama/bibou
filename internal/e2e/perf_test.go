package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/takehikokodama/bibou/internal/gen"
)

// TestPerf はプロセスの起動を含めた時間を、非機能要件の目標と比べる。
// 時間はマシンの負荷に左右されるので、BIBOU_PERF=1 のときだけ動かす。
//
//	BIBOU_PERF=1 go test -run Perf -v ./internal/e2e/
func TestPerf(t *testing.T) {
	if os.Getenv("BIBOU_PERF") == "" {
		t.Skip("BIBOU_PERF=1 のときだけ動かす")
	}
	home := filepath.Join(t.TempDir(), "data")
	if err := gen.Write(home, 10000, time.Now(), 1); err != nil {
		t.Fatal(err)
	}

	const (
		writeTarget = 30 * time.Millisecond
		listTarget  = 25 * time.Millisecond
		runs        = 21
	)
	pri := 0
	tests := []struct {
		name   string
		target time.Duration
		args   func() []string
	}{
		{"ls", listTarget, func() []string { return []string{"ls"} }},
		{"ls --json", listTarget, func() []string { return []string{"ls", "--json"} }},
		{"ls --status all", listTarget, func() []string { return []string{"ls", "--status", "all"} }},
		{"add", writeTarget, func() []string { return []string{"add", "計測", "-t", "work"} }},
		// 毎回値を変えて、必ず書き込みが起きるようにする
		{"pri", writeTarget, func() []string { pri = pri%3 + 1; return []string{"pri", "7", strconv.Itoa(pri)} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ds := make([]time.Duration, runs)
			for i := range ds {
				cmd := command(home, tt.args()...)
				start := time.Now()
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				ds[i] = time.Since(start)
			}
			slices.Sort(ds)
			median := ds[len(ds)/2]
			t.Logf("最小 %v / 中央値 %v / 最大 %v（目標 %v）", ds[0], median, ds[len(ds)-1], tt.target)
			if median > tt.target {
				t.Errorf("中央値 %v が目標 %v を超えた", median, tt.target)
			}
		})
	}
}
