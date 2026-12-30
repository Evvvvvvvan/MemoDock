package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const targetFileName = "memodock.target"

func desktopTarget(launcher string) (string, error) {
	adjacent := filepath.Join(filepath.Dir(filepath.Dir(launcher)), "MemoDock.exe")
	if info, err := os.Lstat(adjacent); err == nil && info.Mode().IsRegular() {
		if self, err := os.Lstat(launcher); err == nil && os.SameFile(self, info) {
			return "", errors.New("self target")
		}
		return adjacent, nil
	}
	targetFile := filepath.Join(filepath.Dir(launcher), targetFileName)
	meta, err := os.Lstat(targetFile)
	if err != nil || !meta.Mode().IsRegular() || meta.Size() == 0 || meta.Size() > 4096 {
		return "", errors.New("missing target")
	}
	raw, err := os.ReadFile(targetFile)
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(raw), "\n")
	target := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	if !filepath.IsAbs(target) || len(filepath.VolumeName(target)) != 2 || strings.Contains(target[2:], ":") || filepath.Clean(target) != target || !strings.EqualFold(filepath.Ext(target), ".exe") {
		return "", errors.New("invalid target")
	}
	if strings.EqualFold(filepath.Clean(launcher), target) {
		return "", errors.New("self target")
	}
	info, err := os.Lstat(target)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("missing target")
	}
	if self, err := os.Lstat(launcher); err == nil && os.SameFile(self, info) {
		return "", errors.New("self target")
	}
	return target, nil
}

func main() {
	launcher, err := os.Executable()
	if err == nil {
		var desktop string
		desktop, err = desktopTarget(launcher)
		if err == nil {
			command := exec.Command(desktop, append([]string{"--agent-cli"}, os.Args[1:]...)...)
			command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
			err = command.Run()
		}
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
