package main

import (
	"fmt"
	"os"

	"memodock/desktop/backend"
)

func main() {
	dir, err := backend.AgentDataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(backend.AgentCLI(dir, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
