// winpackage uses Viva's Windows packager, with MemoDock's legacy-install and
// CLI cleanup hooks. It runs on the build host, independently of the target.
package main

import (
	"debug/pe"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/tools/manifest"
	"github.com/vivaui/viva/tools/winpkg"
	"github.com/vivaui/viva/tools/winres"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("winpackage", flag.ContinueOnError)
	source := flags.String("source", "", "directory containing MemoDock.exe and Resources")
	version := flags.String("version", "", "version from desktop/package.json")
	output := flags.String("out", "", "installer output (empty patches and checks the program only)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *source == "" || *version == "" || flags.NArg() != 0 {
		return errors.New("--source and --version are required")
	}
	directory, err := filepath.Abs(*source)
	if err != nil {
		return err
	}
	config, err := manifest.Load(".")
	if err != nil {
		return err
	}
	if err := manifest.ValidateAppVersion(*version); err != nil {
		return err
	}
	program := filepath.Join(directory, "MemoDock.exe")
	if *output == "" {
		return patchProgram(program, filepath.Join(directory, "Resources", "icon.ico"), *version)
	}
	dest, err := filepath.Abs(*output)
	if err != nil {
		return err
	}
	windows, err := winpkg.ProgramWindows(program)
	if err != nil {
		return err
	}
	var extras []winpkg.ExtraFile
	for _, name := range []string{"Resources", "bin"} {
		err := filepath.WalkDir(filepath.Join(directory, name), func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("package contains a symlink: %s", path)
			}
			if !entry.IsDir() {
				rel, err := filepath.Rel(directory, path)
				if err != nil {
					return err
				}
				extras = append(extras, winpkg.ExtraFile{Source: path, Destination: filepath.ToSlash(rel)})
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	base, err := (winpkg.Script{
		Name: config.App.Name, ID: config.App.ID, Version: *version,
		Publisher: config.Windows.Publisher, URL: config.Windows.URL, Scope: config.Windows.InstallScope(),
		Executable: "MemoDock.exe", Program: program, Icon: filepath.Join(directory, "Resources", "icon.ico"),
		Output: dest, Arch: "amd64", Files: extras, Windows: windows,
	}).Generate()
	if err != nil {
		return err
	}
	script, err := installerHooks(string(base))
	if err != nil {
		return err
	}
	compiler, err := winpkg.Find()
	if err != nil {
		return err
	}
	scratch, err := os.MkdirTemp("", "memodock-nsis-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	path := filepath.Join(scratch, "installer.nsi")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		return err
	}
	command := exec.Command(compiler, "-INPUTCHARSET", "UTF8", "-NOCD", "-V2", path)
	command.Env = append(os.Environ(), "SOURCE_DATE_EPOCH=315532800")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

func patchProgram(program, icon, version string) error {
	file, err := pe.Open(program)
	if err != nil {
		return err
	}
	defer file.Close()
	header, ok := file.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || file.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		return errors.New("expected a Windows x64 GUI executable")
	}
	symbols, err := file.ImportedSymbols()
	if err != nil {
		return err
	}
	for _, name := range symbols {
		if strings.HasSuffix(strings.ToLower(name), ":sqlite3.dll") {
			return errors.New("SQLite must be linked statically")
		}
	}
	// Close before replacing the file on Windows.
	if err := file.Close(); err != nil {
		return err
	}
	data, err := os.ReadFile(program)
	if err != nil {
		return err
	}
	ico, err := os.ReadFile(icon)
	if err != nil {
		return err
	}
	patched, err := winres.Patch(data, ico, winres.Info{
		Name: "MemoDock", Description: "MemoDock", Version: version, Publisher: "MemoDock", File: "MemoDock.exe",
	})
	if err != nil {
		return err
	}
	return os.WriteFile(program, patched, 0755)
}

// Viva has no application-specific NSIS callbacks. Keep its generated installer
// and insert only these hooks; fail if a future Viva version changes the anchors.
func installerHooks(script string) (string, error) {
	for _, hook := range []struct{ anchor, body string }{
		{"Function .onInit\n", `  ; Reuse a previous Inno installation's custom directory.
  SetRegView 64
  ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\com.memodock.desktop_is1" "InstallLocation"
  ${If} $0 == ""
    SetRegView 32
    ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\com.memodock.desktop_is1" "InstallLocation"
  ${EndIf}
  SetRegView 64
  ${If} $0 != ""
  ${AndIf} $INSTDIR == "$LOCALAPPDATA\Programs\${APP_NAME}"
    StrCpy $INSTDIR $0
  ${EndIf}
`},
		{"  Call EnsureClosed\n", `  ; Remove the previous installer and its registration before writing new files.
  SetRegView 64
  ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\com.memodock.desktop_is1" "UninstallString"
  ${If} $0 == ""
    SetRegView 32
    ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\com.memodock.desktop_is1" "UninstallString"
  ${EndIf}
  SetRegView 64
  ${If} $0 != ""
    ClearErrors
    ExecWait '$0 /VERYSILENT /SUPPRESSMSGBOXES /NORESTART' $1
    ${If} ${Errors}
      Abort "Could not run the previous MemoDock uninstaller."
    ${EndIf}
    ${If} $1 != 0
      Abort "The previous MemoDock installation could not be removed."
    ${EndIf}
  ${EndIf}
`},
		{"  Call un.EnsureClosed\n", `  ; Use the app's ownership checks before removing its CLI and user PATH entry.
  ${If} ${FileExists} "$INSTDIR\${APP_EXE}"
    ClearErrors
    ExecWait '"$INSTDIR\${APP_EXE}" --remove-agent-cli' $0
    ${If} ${Errors}
      Abort "Could not clean up the MemoDock command line entry."
    ${EndIf}
    ${If} $0 != 0
      Abort "Could not clean up the MemoDock command line entry."
    ${EndIf}
  ${EndIf}
`},
	} {
		if strings.Count(script, hook.anchor) != 1 {
			return "", fmt.Errorf("Viva installer hook anchor changed: %q", hook.anchor)
		}
		script = strings.Replace(script, hook.anchor, hook.anchor+hook.body, 1)
	}
	return script, nil
}
