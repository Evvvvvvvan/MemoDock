package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopTargetResolution(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(bin, "memodock.exe")
	if err := os.WriteFile(launcher, []byte("launcher"), 0755); err != nil {
		t.Fatal(err)
	}
	standalone := filepath.Join(root, "Downloads", "MemoDock-0.0.30-windows-x64.exe")
	if err := os.MkdirAll(filepath.Dir(standalone), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(standalone, []byte("standalone"), 0755); err != nil {
		t.Fatal(err)
	}

	// Without adjacent MemoDock.exe or target file, resolution fails.
	if _, err := desktopTarget(launcher); err == nil {
		t.Fatal("expected error when neither adjacent app nor target file exists")
	}

	// Target file resolves standalone versioned executable.
	targetFile := filepath.Join(bin, targetFileName)
	if err := os.WriteFile(targetFile, []byte(standalone+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := desktopTarget(launcher)
	if err != nil || got != standalone {
		t.Fatalf("got %q, %v; want %q", got, err, standalone)
	}

	// Reject relative, non-exe, uncleaned, self, and missing targets.
	for _, bad := range []string{
		"MemoDock-0.0.30-windows-x64.exe",
		root + `\Downloads\..\Downloads\MemoDock-0.0.30-windows-x64.exe`,
		filepath.Join(root, "Downloads", "MemoDock.bat"),
		launcher,
		filepath.Join(root, "Downloads", "missing.exe"),
	} {
		if err := os.WriteFile(targetFile, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := desktopTarget(launcher); err == nil {
			t.Fatalf("expected rejection for target %q", bad)
		}
	}

	// Adjacent MemoDock.exe takes precedence over target file.
	adjacent := filepath.Join(root, "MemoDock.exe")
	if err := os.WriteFile(adjacent, []byte("desktop"), 0755); err != nil {
		t.Fatal(err)
	}
	got, err = desktopTarget(launcher)
	if err != nil || got != adjacent {
		t.Fatalf("adjacent should win: got %q, %v; want %q", got, err, adjacent)
	}
}
