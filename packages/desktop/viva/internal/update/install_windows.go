package update

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const helperName = "apply.exe"

func installedPath(exe string) string { return exe }
func binaryPath(target string) string { return target }

// Windows只替换单个可执行文件，与程序同目录的归档不参与替换。
func checkDataLocation(string, string, bool) error { return nil }
func validTarget(target string) bool {
	info, e := os.Lstat(target)
	return e == nil && info.Mode().IsRegular() && strings.EqualFold(filepath.Ext(target), ".exe")
}
func unpack(file *os.File, dir string, n int64) (string, error) {
	var magic [2]byte
	if _, e := file.ReadAt(magic[:], 0); e != nil || string(magic[:]) != "MZ" {
		return "", ErrInvalid
	}
	path := filepath.Join(dir, "next.exe")
	out, e := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0700)
	if e != nil {
		return "", e
	}
	_, e = io.CopyN(out, io.NewSectionReader(file, 0, n), n)
	return path, errors.Join(e, out.Sync(), out.Close())
}
func replaceApp(target, staged string) (func() error, error) {
	backup := filepath.Join(filepath.Dir(staged), "previous.exe")
	if err := copyProgram(target, backup); err != nil {
		return nil, err
	}
	// Windows在旧进程退出后仍可能短暂持有映像句柄。
	move := func(src string) error {
		var err error
		for i := 0; i < 50; i++ {
			err = os.Rename(src, target)
			if err == nil {
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		return err
	}
	return func() error { return move(backup) }, move(staged)
}
