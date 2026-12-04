// bibou は todo とメモを1つの「項目」として扱う、個人用の超軽量ツール。
package main

import (
	"os"

	"github.com/example/bibou/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
