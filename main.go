// bibou は todo とメモを1つの「項目」として扱う、個人用の超軽量ツール。
package main

import (
	"os"
	"runtime/debug"

	"github.com/takehikokodama/bibou/internal/cli"
)

func main() {
	// CLI は数十ミリ秒で終わる短命のプロセスなので、GC を止めて速さを優先する。
	// 大きなデータで使いすぎないよう、メモリの上限に近づいたときだけ GC を動かす。
	// GOGC が指定されていればそちらに従う。
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(-1)
		if os.Getenv("GOMEMLIMIT") == "" {
			debug.SetMemoryLimit(256 << 20)
		}
	}
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
