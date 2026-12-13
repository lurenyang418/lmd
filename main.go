package main

import (
	"os"

	"leafmark/internal/cli"
	"leafmark/internal/desktop"
)

func main() {
	handled, code := cli.Run(os.Args[1:], "", os.Stdin, os.Stdout, os.Stderr, func(files []string) {
		desktop.RunWithFiles(files)
	})
	if handled && code != 0 {
		os.Exit(code)
	}
}
