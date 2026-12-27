package update

import (
	"archive/zip"
	"debug/macho"
	"encoding/binary"
	"errors"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const helperName = "apply"

func readOnlyVolume(dir string) bool {
	var fs unix.Statfs_t
	return unix.Statfs(dir, &fs) == nil && fs.Flags&unix.MNT_RDONLY != 0
}

func installError(err error) error {
	switch {
	case errors.Is(err, unix.EROFS):
		return errors.Join(ErrReadOnly, err)
	case errors.Is(err, unix.ENOSPC), errors.Is(err, unix.EDQUOT):
		return errors.Join(ErrDiskFull, err)
	}
	return err
}

func installedPath(exe string) string { return filepath.Dir(filepath.Dir(filepath.Dir(exe))) }
func binaryPath(target string) string { return filepath.Join(target, "Contents", "MacOS", "MemoDock") }
func validTarget(target string) bool {
	info, e := os.Lstat(target)
	if e != nil || !info.IsDir() || !strings.HasSuffix(target, ".app") {
		return false
	}
	info, e = os.Lstat(binaryPath(target))
	if e != nil || !info.Mode().IsRegular() {
		return false
	}
	// 升级前核对实际架构，防止同版分包误命名后跨架构替换。
	file, err := os.Open(binaryPath(target))
	if err != nil {
		return false
	}
	defer file.Close()
	var header macho.FileHeader
	return binary.Read(file, binary.LittleEndian, &header) == nil &&
		header.Magic == macho.Magic64 && header.Type == macho.TypeExec &&
		(runtime.GOARCH == "arm64" && header.Cpu == macho.CpuArm64 ||
			runtime.GOARCH == "amd64" && header.Cpu == macho.CpuAmd64)
}

// Mac会交换整个应用包。即使数据目录通过外部符号链接进入包内，也不能把用户数据一起换走。
func checkDataLocation(target, dir string, probe bool) error {
	rel, err := bundleDataPath(target, dir)
	if err != nil || rel == "" {
		return err
	}
	if probe {
		if _, err := os.Stat(dir); os.IsNotExist(err) && filepath.IsLocal(rel) {
			return errors.Join(ErrDataInApp, prepareRollbackLock(target, rel))
		}
	}
	return ErrDataInApp
}

// 交换后指向原库的链接可能已悬空。沿祖先目录核对文件身份，并保留尚不存在的路径后缀。
func bundleDataPath(target, dir string) (string, error) {
	app, err := os.Stat(target)
	if err != nil {
		return "", err
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for links := 0; links < 40; links++ {
		alias := ""
		for parent := path; ; parent = filepath.Dir(parent) {
			info, err := os.Lstat(parent)
			if err != nil && !os.IsNotExist(err) {
				return "", err
			}
			if err == nil && os.SameFile(info, app) {
				return filepath.Rel(parent, path)
			}
			if err == nil && info.Mode()&os.ModeSymlink != 0 {
				alias = parent
			}
			if parent == filepath.Dir(parent) {
				break
			}
		}
		if alias == "" {
			return "", nil
		}
		dest, err := os.Readlink(alias)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(filepath.Dir(alias), dest)
		}
		rel, err := filepath.Rel(alias, path)
		if err != nil {
			return "", err
		}
		path = filepath.Join(dest, rel)
	}
	return "", ErrDataInApp
}

// 0.0.2助手回退前会重新打开desktop.lock。仅在暂存的旧包内确有对应原库时，
// 在将被换下的新包里准备空的锁目录，防止旧助手因父目录消失而无法执行回退。
func prepareRollbackLock(target, rel string) error {
	name := os.Getenv("MEMODOCK_UPDATE_FOLDER")
	if !strings.HasPrefix(name, stagePrefix) || filepath.Base(name) != name {
		return nil
	}
	stage := filepath.Join(filepath.Dir(target), name)
	dirs, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if !d.IsDir() || !strings.HasPrefix(d.Name(), "verified-") {
			continue
		}
		old, err := os.OpenRoot(filepath.Join(stage, d.Name()))
		if err != nil {
			return err
		}
		db, err := old.Lstat(filepath.Join("MemoDock.app", rel, "memodock.db"))
		old.Close()
		if err != nil || !db.Mode().IsRegular() || db.Size() == 0 {
			continue
		}
		app, err := os.OpenRoot(target)
		if err != nil {
			return err
		}
		defer app.Close()
		return app.MkdirAll(rel, 0700)
	}
	return nil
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
