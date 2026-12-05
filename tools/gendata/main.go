// gendata は性能の計測用に、架空の項目を n 件持つデータディレクトリを作る。
//
//	go run ./tools/gendata -n 10000 -dir /tmp/bibou-bench
//	BIBOU_HOME=/tmp/bibou-bench bibou ls
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/takehikokodama/bibou/internal/gen"
)

func main() {
	n := flag.Int("n", 10000, "作る項目の件数")
	dir := flag.String("dir", "", "書き出すディレクトリ（空か、まだないこと）")
	seed := flag.Int64("seed", 1, "乱数の種。同じ値なら同じ内容になる")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "gendata: -dir を指定してください")
		os.Exit(1)
	}
	if err := gen.Write(*dir, *n, time.Now(), *seed); err != nil {
		fmt.Fprintln(os.Stderr, "gendata:", err)
		os.Exit(1)
	}
	fmt.Printf("%s に %d 件を書きました\n", *dir, *n)
}
