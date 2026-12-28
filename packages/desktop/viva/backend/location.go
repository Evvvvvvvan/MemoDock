package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// 定位文件留在用户目录，实际资料放在用户选择的磁盘。标记用于识别盘符复用或卷未挂载。
type DataLocation struct {
	Directory string   `json:"directory"`
	Previous  []string `json:"previous"`
	ID        string   `json:"id"`
	home      string
	lock      *Store
}

const locationFile = ".memodock-location.json"
const volumeMarker = ".memodock-volume"

var errUnavailable = errors.New("无法核对资料目录，请连接原磁盘并检查 .memodock-location.json。未创建空库。Data folder unavailable. Reconnect the drive and check .memodock-location.json.")
var errBusyLocation = errors.New("资料库正在使用，请先退出其他MemoDock进程和MCP客户端。Close other MemoDock processes and MCP clients first.")

// Go和Node均通过独立空文件上的SQLite事务互斥。读锁不会固定业务库的WAL，进程退出后系统自动释放。
func lockLocation(home string, exclusive bool) (*Store, error) {
	path := filepath.Join(home, ".memodock-location.lock")
	if st, e := os.Lstat(path); e == nil {
		if !st.Mode().IsRegular() || st.Size() != 0 {
			return nil, errUnavailable
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	lock, err := openSQLite(home, path, false)
	if err != nil {
		return nil, err
	}
	statement := "BEGIN; SELECT count(*) FROM sqlite_schema"
	if exclusive {
		statement = "BEGIN EXCLUSIVE"
	}
	if err = lock.Exec("PRAGMA busy_timeout=0; PRAGMA trusted_schema=OFF;" + statement); err != nil {
		if sqliteCode(err) == 5 || sqliteCode(err) == 6 {
			err = errBusyLocation
		}
		return nil, errors.Join(err, lock.Close())
	}
	return lock, nil
}

func sameDirectory(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func readLocation(home string) (DataLocation, error) {
	v := DataLocation{home: home}
	data, err := os.ReadFile(filepath.Join(home, locationFile))
	if errors.Is(err, os.ErrNotExist) {
		v.Directory = filepath.Join(home, ".memodock")
		return v, nil
	}
	if err != nil || json.Unmarshal(data, &v) != nil || !contextProject(v.Directory) || !memoryMatch("^[a-f0-9]{32}$", v.ID) {
		return v, errUnavailable
	}
	for _, previous := range v.Previous {
		if !contextProject(previous) {
			return v, errUnavailable
		}
	}
	return v, nil
}

func (v DataLocation) managed(path string) bool {
	if path == "" || sameDirectory(path, v.Directory) || sameDirectory(path, filepath.Join(v.home, ".memodock")) {
		return true
	}
	for _, old := range v.Previous {
		if sameDirectory(path, old) {
			return true
		}
	}
	return false
}

func (v DataLocation) available() error {
	if v.ID == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(v.Directory, volumeMarker))
	info, e := os.Lstat(filepath.Join(v.Directory, "memodock.db"))
	if err != nil || string(raw) != v.ID || e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errUnavailable
	}
	return nil
}

// 所有使用默认库的桌面、命令行和Stdio进程共用读锁。独立测试目录不创建用户级文件。
func OpenLocation() (*DataLocation, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return openLocation(home, os.Getenv("MEMODOCK_DATA_DIR"))
}

func openLocation(home, override string) (*DataLocation, error) {
	v, err := readLocation(home)
	if err != nil {
		return nil, err
	}
	if !v.managed(override) {
		return &DataLocation{Directory: override}, nil
	}
	lock, err := lockLocation(home, false)
	if err != nil {
		return nil, err
	}
	v, err = readLocation(home)
	if err == nil {
		err = v.available()
	}
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	v.lock = lock
	return &v, nil
}

func (v *DataLocation) Close() error {
	if v.lock == nil {
		return nil
	}
	f := v.lock
	v.lock = nil
	return f.Close()
}

func (v *DataLocation) CanMove() bool { return v != nil && v.lock != nil }

// 只允许新建专用目录。通过目录身份检查嵌套和别名，防止把目标递归复制进自身。
func (v *DataLocation) Destination(parent string) (string, error) {
	if !v.CanMove() || !filepath.IsAbs(parent) || runtime.GOOS == "windows" && len(filepath.VolumeName(parent)) != 2 {
		return "", errors.New("请选择本机磁盘上的文件夹")
	}
	base, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	src, err := os.Lstat(v.Directory)
	if err != nil {
		return "", err
	}
	if !src.IsDir() {
		return "", errors.New("原资料目录不是本机普通文件夹，请先检查链接或挂载点")
	}
	to := filepath.Join(base, "MemoDock")
	// 设备同步目录只应保存加密对象，不能把本机原始库、授权和恢复码一起放进去。
	var syncFolder os.FileInfo
	raw, err := os.ReadFile(filepath.Join(v.Directory, "device-sync.json"))
	if err == nil {
		var cfg struct{ Kind, CloudKind, Path string }
		if json.Unmarshal(raw, &cfg) != nil {
			return "", errVaultLocation
		}
		if cfg.Kind == "folder" || cfg.Kind == "group" && cfg.CloudKind == "folder" {
			if !filepath.IsAbs(cfg.Path) {
				return "", errVaultLocation
			}
			if rel, e := filepath.Rel(to, cfg.Path); e == nil && filepath.IsLocal(rel) {
				return "", errVaultLocation
			}
			syncFolder, err = os.Stat(cfg.Path)
			if err != nil && !os.IsNotExist(err) {
				return "", err
			}
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	// 用目录身份识别短路径、大小写别名以及系统目录链接。已清理的旧副本不必重新挂载。
	var retained []os.FileInfo
	for _, old := range v.Previous {
		if st, e := os.Stat(old); e == nil && st.IsDir() {
			retained = append(retained, st)
		}
	}
	for p := base; ; p = filepath.Dir(p) {
		st, e := os.Stat(p)
		if e != nil {
			return "", e
		}
		if !st.IsDir() || os.SameFile(src, st) {
			return "", errors.New("目标不能位于当前资料目录内")
		}
		if syncFolder != nil && os.SameFile(syncFolder, st) {
			return "", errVaultLocation
		}
		for _, old := range retained {
			if os.SameFile(old, st) {
				return "", errors.New("目标不能位于待清理的旧资料目录内")
			}
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	if _, err = os.Lstat(to); err == nil {
		return "", errors.New("目标下已有MemoDock，请选择其他文件夹，原有数据不会被覆盖")
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return to, nil
}

func walkData(dir string, visit func(string, fs.FileInfo) error) error {
	return filepath.Walk(dir, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, e := filepath.Rel(dir, path)
		if e != nil {
			return e
		}
		if rel == "." && !info.IsDir() {
			return errUnavailable
		}
		if strings.HasPrefix(rel, ".workspace-owner-") && info.Mode().IsRegular() {
			return nil
		}
		switch rel {
		case ".", "runtime.json", "sync.lock", "desktop.lock", "update.lock", "memodock.db-shm", "memodock.db-wal", "memodock.db-journal", volumeMarker:
			return nil
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("不支持链接或特殊文件 %s", rel)
		}
		return visit(rel, info)
	})
}

func (v *DataLocation) Size() (int64, error) {
	size := storeFileSize(filepath.Join(v.Directory, "memodock.db-wal"))
	err := walkData(v.Directory, func(_ string, info fs.FileInfo) error { size += info.Size(); return nil })
	return size, err
}

// 只替换由资料库持有的附件路径，导入来源和用户工作目录始终保持原值。
func (s *Store) relocateAttachments(old, newDir string) error {
	prefix := filepath.Join(old, "attachments") + string(os.PathSeparator)
	target := filepath.Join(newDir, "attachments") + string(os.PathSeparator)
	return s.Exec(`UPDATE attachments SET local_path=? || substr(local_path,length(?)+1)
		WHERE substr(local_path,1,length(?))=?`, target, prefix, prefix, prefix)
}

func (s *Store) rebaseSnapshot() error {
	if _, err := os.Stat(filepath.Join(s.Dir, volumeMarker)); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	location, err := readLocation(home)
	if err != nil {
		return err
	}
	if !sameDirectory(location.Directory, s.Dir) {
		return nil
	}
	for _, previous := range location.Previous {
		if err = s.relocateAttachments(previous, s.Dir); err != nil {
			return err
		}
	}
	return nil
}

func (v *DataLocation) copyArchive(stage, target string) (result error) {
	src, e := OpenStartupSnapshot(v.Directory)
	if e != nil {
		return e
	}
	defer func() { result = errors.Join(result, src.Close()) }()
	dst, e := openSQLite(stage, filepath.Join(stage, "memodock.db"), false)
	if e != nil {
		return e
	}
	defer func() { result = errors.Join(result, dst.Close()) }()
	if e = dst.copyDatabaseFrom(src); e != nil {
		return e
	}
	if e = dst.Exec("PRAGMA trusted_schema=OFF"); e != nil {
		return e
	}
	if e = dst.relocateAttachments(v.Directory, target); e != nil {
		return e
	}
	if e = dst.quickCheck(); e != nil {
		return e
	}
	rows, e := src.Query("SELECT DISTINCT local_path,sha256 FROM attachments WHERE local_path!=''")
	if e != nil {
		return e
	}
	sums := map[string]string{}
	for _, row := range rows {
		file := str(row["local_path"])
		if !sameDirectory(filepath.Dir(file), filepath.Join(v.Directory, "attachments")) {
			return errors.New("存在不属于资料库的附件路径")
		}
		sums[filepath.Join("attachments", filepath.Base(file))] = str(row["sha256"])
	}
	err := walkData(v.Directory, func(rel string, info fs.FileInfo) error {
		if rel == "memodock.db" {
			return nil
		}
		to := filepath.Join(stage, rel)
		if info.IsDir() {
			return os.Mkdir(to, 0700)
		}
		if err := copyUpgradeFile(filepath.Join(v.Directory, rel), to, sums[rel]); err != nil {
			return err
		}
		delete(sums, rel)
		return os.Chtimes(to, info.ModTime(), info.ModTime())
	})
	if err != nil {
		return err
	}
	if len(sums) != 0 {
		return fmt.Errorf("有%d个已登记附件缺失，请先检查原目录", len(sums))
	}
	return nil
}

// 只在桌面服务、同步和布局写入全部结束后迁移。最后切换定位文件，保留原库供用户核对。
func (v *DataLocation) Move(target string) error {
	expected, err := v.Destination(filepath.Dir(target))
	if err != nil {
		return err
	}
	if expected != target {
		return errUnavailable
	}
	if err = v.Close(); err != nil {
		return err
	}
	f, err := lockLocation(v.home, true)
	if err != nil {
		return err
	}
	defer f.Close()
	current, err := readLocation(v.home)
	if err != nil || current.Directory != v.Directory || current.ID != v.ID {
		return errUnavailable
	}
	if err = current.available(); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".memodock-move-")
	if err != nil {
		return err
	}
	defer func() {
		if stage != "" {
			os.RemoveAll(stage)
		}
	}()
	marker, err := os.OpenFile(filepath.Join(stage, volumeMarker), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	next := DataLocation{Directory: target, ID: recallRandom(16), Previous: append([]string{v.Directory}, v.Previous...)}
	free, err := zipAvailableSpace(marker)
	if err == nil {
		_, err = marker.WriteString(next.ID)
	}
	if err = errors.Join(err, marker.Sync(), marker.Close()); err != nil {
		return err
	}
	size, err := v.Size()
	if err != nil {
		return err
	}
	if uint64(size) > free {
		return errors.New("目标磁盘空间不足")
	}
	if err = v.copyArchive(stage, target); err != nil {
		return err
	}
	if _, err = os.Lstat(target); !os.IsNotExist(err) {
		return errors.New("目标目录已变化，请重新选择")
	}
	if err = os.Rename(stage, target); err != nil {
		return err
	}
	stage = ""
	if err = next.available(); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(v.home, locationFile), []byte(jsonText(next)))
}
