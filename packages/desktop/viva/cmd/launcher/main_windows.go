package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	launcher, err := os.Executable()
	if err == nil {
		desktop := filepath.Join(filepath.Dir(filepath.Dir(launcher)), "MemoDock.exe")
		command := exec.Command(desktop, append([]string{"--agent-cli"}, os.Args[1:]...)...)
		command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
		err = command.Run()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, `{"ok":false,"error":{"code":"launcher_failed","message":"Reinstall MemoDock Desktop."}}`)
		os.Exit(1)
	}
}
