// Command purrmit is a plain-language permissions center for AI agent extensions.
package main

import (
	"fmt"
	"os"

	"github.com/gitua-dev/purrmit/internal/cli"
	"github.com/gitua-dev/purrmit/internal/env"
)

func main() {
	e, err := env.Real()
	if err != nil {
		fmt.Fprintln(os.Stderr, "purrmit:", err)
		os.Exit(cli.ExitError)
	}
	if e.OutTerminal {
		e.OutWidth = cli.TerminalWidth(os.Stdout)
	}
	os.Exit(cli.Run(os.Args[1:], e, os.Stdout, os.Stderr))
}
