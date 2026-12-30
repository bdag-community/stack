package main

import (
	"fmt"
	"os"

	"bdag.community/bdagrig/internal/cli"
)

func main() {
	if err := cli.NewRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "bdagrig:", err)
		os.Exit(1)
	}
}
