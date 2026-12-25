package main

import (
	"os"
	"path/filepath"

	"memodock/desktop/backend"
)

func main() {
	dir := os.Getenv("MEMODOCK_DATA_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			os.Stderr.WriteString("Cannot locate home; set MEMODOCK_DATA_DIR.\n")
			os.Exit(1)
		}
		dir = filepath.Join(home, ".memodock")
	}
	os.Exit(backend.AgentCLI(dir, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
