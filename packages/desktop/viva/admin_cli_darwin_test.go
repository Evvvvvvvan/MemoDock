package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCLIUserLink(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "bin", "memodock")
	helper := cliHelper(filepath.Join(root, "MemoDock.app/Contents/MacOS/MemoDock"))
	if helper != filepath.Join(root, "MemoDock.app/Contents/Helpers/memodock") {
		t.Fatal(helper)
	}
	for range 2 {
		if err := cliLink(link, helper, true); err != nil {
			t.Fatal(err)
		}
	}
	if target, err := os.Readlink(link); err != nil || target != helper {
		t.Fatal(target, err)
	}
	if err := cliLink(link, helper, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(link, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if cliLink(link, helper, true) == nil {
		t.Fatal("replaced existing command")
	}
	if err := cliLink(link, helper, false); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(link); err != nil || string(data) != "existing" {
		t.Fatal(err)
	}
}
