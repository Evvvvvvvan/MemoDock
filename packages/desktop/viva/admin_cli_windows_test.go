package main

import "testing"

func TestCLIPathChange(t *testing.T) {
	const bin = "C:/Program Files/MemoDock/bin"
	directory := cliHelper("C:/Program Files/MemoDock/MemoDock.exe")
	if directory != `C:\Program Files\MemoDock\bin\memodock.exe` {
		t.Fatal(directory)
	}
	const native = `C:\Program Files\MemoDock\bin`
	original := `%USERPROFILE%\bin;D:\other;`
	added := cliPathChange(original, native, true)
	if added != original+";"+native || cliPathChange(added, native, true) != added || cliPathChange(added, native, false) != original {
		t.Fatal(added)
	}
	if cliPathChange(bin, native, true) != bin || cliPathChange("", native, true) != native || cliPathChange(native, native, false) != "" {
		t.Fatal("path normalization")
	}
}
