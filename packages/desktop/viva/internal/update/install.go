package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"memodock/desktop/backend"
	"memodock/desktop/internal/filelock"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const stagePrefix = ".memodock-update-"
const Mode = "--memodock-update"

var (
	ErrDataInApp = errors.New("数据目录位于应用包内，请先移出再升级。")
	ErrReadOnly  = errors.New("应用正在从只读位置运行")
	ErrDiskFull  = errors.New("暂存更新的磁盘空间不足")
	ErrStage     = errors.New("无法在应用目录暂存更新")
	ErrStart     = errors.New("更新助手未能启动")
)

// 助手与桌面进程之间只传递失败阶段，不传递包含本机路径的错误。
const (
	Probe           = "probe"
	rollbackPackage = "rollback-package"
	rollbackSync    = "rollback-sync"
	rollbackBackup  = "rollback-backup"
	rollbackReplace = "rollback-replace"
	rollbackStartup = "rollback-startup"
)

func RollbackMessage(status string) string {
	switch status {
	case rollbackPackage:
		return "更新包校验失败，已重新打开原版本。"
	case rollbackSync:
		return "同步未结束，已重新打开原版本。请稍后再试。"
	case rollbackBackup:
		return "备份失败，已重新打开原版本。请检查磁盘空间和附件原件。"
	case rollbackReplace:
		return "无法替换应用，已重新打开原版本。请关闭占用程序的客户端。"
	case rollbackStartup:
		return "新版未通过启动检查，已重新打开原版本。"
	default:
		return "升级未完成，已重新打开原版本"
	}
}

// 旧助手会先交换应用再启动探测。此时若原库不在原处，必须在建目录、建空库之前通知助手回退。
func CheckProbe(exe, dir string) error {
	if err := checkDataLocation(installedPath(exe), dir, true); err != nil {
		return err
	}
	st, err := os.Lstat(filepath.Join(dir, "memodock.db"))
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return errors.New("未找到升级前的归档")
	}
	return nil
}

type job struct {
	Target, Previous string
	Release          Release
}

func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "GH_TOKEN", "GITHUB_TOKEN", "MEMODOCK_UPDATE_STATUS", "MEMODOCK_UPDATE_FOLDER", "MEMODOCK_DATA_DIR":
			continue
		}
		env = append(env, kv)
	}
	return env
}

// 只读镜像和临时挂载的应用无法原地替换。启动时只查文件系统，真正升级前再核对一次。
func ReadOnlyLocation(exe string) bool {
	return readOnlyVolume(filepath.Dir(installedPath(exe)))
}

func stageDirectory(target string) (string, error) {
	parent := filepath.Dir(target)
	if readOnlyVolume(parent) {
		return "", ErrReadOnly
	}
	dir, err := os.MkdirTemp(parent, stagePrefix)
	if err != nil {
		return "", errors.Join(ErrStage, installError(err))
	}
	return dir, nil
}

// 在程序同一分区准备文件。下载和校验全部完成前，不触碰原程序和归档。
func Prepare(ctx context.Context, r Release, dataDir, previous string) (func() error, func(), error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	target := installedPath(exe)
	if !validTarget(target) || !Newer(r.Version, previous) {
		return nil, nil, ErrInvalid
	}
	if err := checkDataLocation(target, dataDir, false); err != nil {
		return nil, nil, err
	}
	dir, err := stageDirectory(target)
	if err != nil {
		return nil, nil, err
	}
	discard := func() {
		if e := os.RemoveAll(dir); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	}
	path, err := Download(ctx, r, dir)
	if err != nil {
		discard()
		return nil, nil, installError(err)
	}
	helper := filepath.Join(dir, helperName)
	if err = copyProgram(exe, helper); err != nil {
		discard()
		return nil, nil, errors.Join(ErrStage, installError(err))
	}
	if filepath.Dir(path) != dir || filepath.Base(path) != r.Name {
		discard()
		return nil, nil, ErrInvalid
	}
	payload, err := json.Marshal(job{filepath.Base(target), previous, r})
	if err != nil {
		discard()
		return nil, nil, err
	}
	start := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		cmd := exec.Command(helper, Mode)
		cmd.Dir = filepath.Dir(target)
		cmd.Env = append(cleanEnv(), "MEMODOCK_DATA_DIR="+dataDir)
		pipe, err := cmd.StdinPipe()
		if err != nil {
			return errors.Join(ErrStart, err)
		}
		if err := cmd.Start(); err != nil {
			pipe.Close()
			return errors.Join(ErrStart, installError(err))
		}
		_, err = pipe.Write(payload)
		err = errors.Join(err, pipe.Close())
		go cmd.Wait()
		if err != nil {
			return errors.Join(ErrStart, err)
		}
		return nil
	}
	return start, discard, nil
}

func copyProgram(from, to string) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return errors.Join(err, out.Sync(), out.Close())
}

func lock(path string, timeout time.Duration) (*os.File, error) {
	f, err := filelock.Open(path)
	if err != nil {
		return nil, err
	}
	until := time.Now().Add(timeout)
	for {
		ok, err := filelock.Try(f)
		if ok {
			return f, nil
		}
		if err != nil || time.Now().After(until) {
			f.Close()
			return nil, errors.Join(errors.New("归档正在使用中"), err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// 助手只接受标准输入的内部任务，目标限制为其私有暂存目录旁的桌面应用。
func Apply(exe, dataDir string, input io.Reader) error {
	var j job
	dir := filepath.Dir(exe)
	if filepath.Base(exe) != helperName || !strings.HasPrefix(filepath.Base(dir), stagePrefix) ||
		json.NewDecoder(io.LimitReader(input, 4096)).Decode(&j) != nil || filepath.Base(j.Target) != j.Target || !filepath.IsLocal(j.Target) ||
		!Newer(j.Release.Version, j.Previous) || j.Release.Name == "" || j.Release.Name != assetName(j.Release.Version) {
		return ErrInvalid
	}
	target := filepath.Join(filepath.Dir(dir), j.Target)
	if !validTarget(target) {
		return ErrInvalid
	}
	gate, err := lock(filepath.Join(dataDir, "update.lock"), 0)
	if err != nil {
		return err
	}
	defer gate.Close()
	defer func() {
		os.Remove(filepath.Join(dir, j.Release.Name))
		os.Remove(exe)
		os.Remove(dir)
	}()
	desktop, err := lock(filepath.Join(dataDir, "desktop.lock"), 60*time.Second)
	if err != nil {
		return err
	}
	rollback, cleanup, status, err := j.replace(target, dir, dataDir)
	desktop.Close()
	// 旧程序仍可能是唯一的回退副本，仅在升级成功或已恢复时清理。
	if cleanup != nil {
		defer func() {
			if cleanup != nil {
				cleanup()
			}
		}()
	}
	if err == nil {
		if err = launch(target, dataDir, j.Release.Version, dir, Probe); err == nil {
			return nil
		}
		// 只回退本次替换的程序，禁止用旧快照覆盖用户可能刚写入的记录。
		guard, e := lock(filepath.Join(dataDir, "desktop.lock"), 10*time.Second)
		if e != nil {
			cleanup = nil
			return errors.Join(err, e)
		}
		e = rollback()
		guard.Close()
		if e != nil {
			cleanup = nil
			return errors.Join(err, e)
		}
		status = rollbackStartup
	}
	return errors.Join(err, launch(target, dataDir, j.Previous, dir, status))
}

func (j job) replace(target, dir, dataDir string) (func() error, func(), string, error) {
	r := j.Release
	path := filepath.Join(dir, r.Name)
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || r.Size < 1 || r.Size > 128<<20 || info.Size() != r.Size {
		return nil, nil, rollbackPackage, ErrInvalid
	}
	file, e := os.Open(path)
	if e != nil {
		return nil, nil, rollbackPackage, e
	}
	defer file.Close()
	hash := sha256.New()
	n, e := io.Copy(hash, file)
	if e != nil || n != r.Size || hex.EncodeToString(hash.Sum(nil)) != r.SHA256 {
		return nil, nil, rollbackPackage, ErrInvalid
	}
	work, e := os.MkdirTemp(dir, "verified-")
	if e != nil {
		return nil, nil, rollbackReplace, e
	}
	clean := func() {
		if err := os.RemoveAll(work); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	staged, e := unpack(file, work, n)
	if e != nil {
		return nil, clean, rollbackPackage, e
	}
	syncLock, e := lock(filepath.Join(dataDir, "sync.lock"), 30*time.Second)
	if e != nil {
		return nil, clean, rollbackSync, e
	}
	defer syncLock.Close()
	if e = checkDataLocation(target, dataDir, false); e != nil {
		return nil, clean, rollbackBackup, e
	}
	if e = backend.BackupForUpgrade(dataDir); e != nil {
		return nil, clean, rollbackBackup, e
	}
	rollback, e := replaceApp(target, staged)
	if e != nil {
		return nil, clean, rollbackReplace, e
	}
	return rollback, clean, "", nil
}

// 服务回执只表示端口已绑定。还要等桌面窗口处理就绪事件，观察首屏阶段是否崩溃。
func launch(target, dir, version, stage, status string) error {
	cmd := exec.Command(binaryPath(target))
	cmd.Dir = filepath.Dir(target)
	probe := status == Probe
	cmd.Env = append(cleanEnv(), "MEMODOCK_DATA_DIR="+dir, "MEMODOCK_UPDATE_STATUS="+status, "MEMODOCK_UPDATE_FOLDER="+filepath.Base(stage))
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	ready := ReadyPath(dir, pid)
	defer os.Remove(ready)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var stable time.Time
	timeout := time.NewTimer(60 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return errors.Join(errors.New("桌面程序提前退出"), err)
		case <-timeout.C:
			if !probe {
				return errors.New("等待原版重启超时")
			}
			if e := cmd.Process.Kill(); e != nil && !errors.Is(e, os.ErrProcessDone) {
				return e
			}
			<-done
			return errors.New("等待升级后桌面就绪超时")
		case <-tick.C:
			var state struct {
				PID     int
				Version string
			}
			data, e := os.ReadFile(filepath.Join(dir, "runtime.json"))
			if e != nil || json.Unmarshal(data, &state) != nil || state.PID != pid || state.Version != version {
				stable = time.Time{}
				continue
			}
			if !probe {
				return nil
			}
			if b, e := os.ReadFile(ready); e != nil || string(b) != version {
				continue
			}
			if stable.IsZero() {
				stable = time.Now()
			} else if time.Since(stable) >= 3*time.Second {
				return nil
			}
		}
	}
}

func ReadyPath(dir string, pid int) string {
	return filepath.Join(dir, fmt.Sprintf(".update-ready-%d", pid))
}

// Windows不能删除仍在运行的助手。由重启后的桌面仅清理同级暂存目录里的助手文件。
func CleanupAssistant(exe string) {
	name := os.Getenv("MEMODOCK_UPDATE_FOLDER")
	if !strings.HasPrefix(name, stagePrefix) || filepath.Base(name) != name {
		return
	}
	dir := filepath.Join(filepath.Dir(exe), name)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return
	}
	for i := 0; i < 90; i++ {
		time.Sleep(time.Second)
		err = os.Remove(filepath.Join(dir, helperName))
		if err == nil || os.IsNotExist(err) {
			os.Remove(dir)
			return
		}
	}
}
