package update

import (
	"archive/zip"
	"errors"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const helperName = "apply"

func installedPath(exe string) string { return filepath.Dir(filepath.Dir(filepath.Dir(exe))) }
func binaryPath(target string) string { return filepath.Join(target, "Contents", "MacOS", "MemoDock") }
func validTarget(target string) bool {
	info, e := os.Lstat(target)
	if e != nil || !info.IsDir() || !strings.HasSuffix(target, ".app") {
		return false
	}
	info, e = os.Lstat(binaryPath(target))
	return e == nil && info.Mode().IsRegular()
}

func unpack(file *os.File, dir string, n int64) (string, error) {
	archive, err := zip.NewReader(file, n)
	if err != nil || len(archive.File) > 1024 {
		return "", ErrInvalid
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	remaining := int64(256 << 20)
	for _, f := range archive.File {
		name := strings.TrimSuffix(f.Name, "/")
		if !strings.HasPrefix(f.Name, "MemoDock.app/") || !filepath.IsLocal(name) || filepath.Clean(name) != name || strings.Contains(name, "\\") {
			return "", ErrInvalid
		}
		if f.FileInfo().IsDir() {
			if err = root.MkdirAll(name, 0755); err != nil {
				return "", err
			}
			continue
		}
		if !f.Mode().IsRegular() || f.UncompressedSize64 > uint64(remaining) {
			return "", ErrInvalid
		}
		if err = root.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return "", err
		}
		mode := os.FileMode(0644)
		if name == "MemoDock.app/Contents/MacOS/MemoDock" {
			mode = 0755
		}
		out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return "", err
		}
		in, err := f.Open()
		if err != nil {
			out.Close()
			return "", err
		}
		size, e := io.Copy(out, io.LimitReader(in, remaining+1))
		if err = errors.Join(e, in.Close(), out.Close()); err != nil {
			return "", err
		}
		remaining -= size
		if remaining < 0 {
			return "", ErrInvalid
		}
	}
	app := filepath.Join(dir, "MemoDock.app")
	if !validTarget(app) || exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", app).Run() != nil {
		return "", ErrInvalid
	}
	return app, nil
}

func replaceApp(target, staged string) (func() error, error) {
	// 同卷原子交换，新旧应用始终各有一份，回退时交换回来。
	swap := func() error { return unix.RenamexNp(target, staged, unix.RENAME_SWAP) }
	return swap, swap()
}
