// bibou は todo とメモを1つの「項目」として扱う、個人用の超軽量ツール。
package main

import (
	"fmt"
	"os"

	"github.com/example/bibou/internal/version"
)

func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println(version.String())
		return
	}
	// コマンドとTUIは以降の段階で実装する。
	fmt.Fprintln(os.Stderr, "bibou: まだ実装されていません")
	os.Exit(1)
}
