package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/tools/winpkg"
)

func TestInstallerHooksPreserveVivaInstaller(t *testing.T) {
	dir := t.TempDir()
	base, err := (winpkg.Script{
		Name: "MemoDock", ID: "com.memodock.desktop", Version: "0.0.31", Arch: "amd64",
		Executable: "MemoDock.exe", Program: filepath.Join(dir, "MemoDock.exe"), Output: filepath.Join(dir, "setup.exe"),
		Files: []winpkg.ExtraFile{{Source: filepath.Join(dir, "launcher.exe"), Destination: "bin/memodock.exe"}},
	}).Generate()
	if err != nil {
		t.Fatal(err)
	}
	script, err := installerHooks(string(base))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`RequestExecutionLevel user`, `com.memodock.desktop_is1`, `"InstallLocation"`,
		`/VERYSILENT /SUPPRESSMSGBOXES /NORESTART`, `--remove-agent-cli`,
		`WriteUninstaller`, `bin\memodock.exe`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("installer missing %q", want)
		}
	}
	// Inno's x64 install mode writes its uninstall data to the 64-bit registry
	// view. Viva only selects that view after our .onInit hook, so both the
	// directory lookup and the uninstall lookup must select it themselves.
	init := script[strings.Index(script, "Function .onInit"):strings.Index(script, "Function un.onInit")]
	if view, read := strings.Index(init, "SetRegView 64"), strings.Index(init, `"InstallLocation"`); view < 0 || read < 0 || view > read {
		t.Fatal("legacy install lookup runs outside the 64-bit registry view")
	}
	section := script[strings.Index(script, `Section "${APP_NAME}"`):]
	if view, read := strings.Index(section, "SetRegView 64"), strings.Index(section, `"UninstallString"`); view < 0 || read < 0 || view > read {
		t.Fatal("legacy uninstall lookup runs outside the 64-bit registry view")
	}
	if strings.Index(section, "Call EnsureClosed") > strings.Index(section, "ExecWait '$0") ||
		strings.Index(section, "ExecWait '$0") > strings.Index(section, `SetOutPath "$INSTDIR"`) {
		t.Fatal("legacy removal must follow app shutdown and precede file installation")
	}
	uninstall := script[strings.Index(script, `Section "Uninstall"`):]
	if strings.Index(uninstall, "--remove-agent-cli") > strings.Index(uninstall, `Delete "$INSTDIR\${APP_EXE}"`) {
		t.Fatal("CLI cleanup must run before deleting the executable")
	}
	if strings.Contains(script, `RMDir /r "$INSTDIR"`) {
		t.Fatal("uninstallation must preserve unowned files")
	}
}

func TestInstallerHooksRejectChangedVivaTemplate(t *testing.T) {
	for _, script := range []string{"", "Function .onInit\nFunction .onInit\n", "Function .onInit\n"} {
		if _, err := installerHooks(script); err == nil {
			t.Fatal("accepted a missing or ambiguous hook anchor")
		}
	}
}
