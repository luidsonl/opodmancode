package main

import (
	"fmt"
	"os"

	"opodmancode/cmd"
)

const version = "dev"

func main() {
	if err := cmd.NewRootCmd(version).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
