package backend

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"memodock/desktop/internal/devicelink"
)

type vaultState struct {
	mu             sync.Mutex
	wake           chan struct{}
	cfg            *vaultConfig
	seen           map[string]string
	running        bool
	last, problem  string
	pushed, pulled int
	success, stage string
	done, total    int
	cancel         context.CancelFunc
	interrupt      bool
	etag, revision string
}

func (s *service) vaultPath() string {
	return filepath.Join(s.Dir, "device-sync.json")
}

func (s *service) loadVault() {
	v := &s.vault
	v.mu.Lock()
	defer v.mu.Unlock()
	v.wake = make(chan struct{}, 1)
	data, err := os.ReadFile(s.vaultPath())
	if os.IsNotExist(err) {
		return
	}
	var cfg vaultConfig
	if err != nil || json.Unmarshal(data, &cfg) != nil || len(cfg.Key) != 32 {
		v.problem = "无法读取同步配置，请检查本机配置文件"
		return
	}
	v.cfg, v.seen = &cfg, map[string]string{}
	v.running = true
	v.wake <- struct{}{}
}

// 恢复会替换归档。新一轮保留恢复前的远端条目，重新核对本机和其他设备的版本。
func (s *service) restoreWithDevices(name string) (M, error) {
	v := &s.vault
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.running {
		return nil, errors.New("请等待当前同步结束")
	}
	epoch := filepath.Join(s.Dir, "device-restore-id")
	var previous []byte
	reset := v.cfg != nil && !v.cfg.PullOnly
	if reset {
		var err error
		previous, err = os.ReadFile(epoch)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err := writeAtomic(epoch, []byte(rand.Text())); err != nil {
			return nil, err
		}
	}
	out, err := s.Restore(name)
	if err != nil && reset {
		if previous == nil {
			return nil, errors.Join(err, os.Remove(epoch))
		}
		return nil, errors.Join(err, writeAtomic(epoch, previous))
	}
	if err == nil {
		clear(v.seen)
		v.last, v.problem, v.success = "", "", ""
		v.etag, v.revision = "", ""
	}
	return out, err
}

func (s *service) vaultUsesGroup() bool {
	s.vault.mu.Lock()
	defer s.vault.mu.Unlock()
	return s.vault.cfg != nil && s.vault.cfg.Kind == "group"
}

func (s *service) vaultAction(ctx context.Context, req M) (M, error) {
	action := str(req["type"])
	if action == "vaultKey" {
		var key [32]byte
		rand.Read(key[:])
		return M{"key": base64.RawURLEncoding.EncodeToString(key[:])}, nil
	}
	if action == "vaultSave" && req["kind"] == "group" {
		s.group.mu.Lock()
		defer s.group.mu.Unlock()
	}
	v := &s.vault
	v.mu.Lock()
	defer v.mu.Unlock()
	switch action {
	case "vaultStop":
		if v.running {
			return nil, errors.New("请等待当前同步结束")
		}
		if v.cfg != nil {
			if err := os.Remove(s.vaultPath()); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			v.cfg, v.seen, v.last, v.problem = nil, nil, "", ""
			v.pushed, v.pulled, v.success = 0, 0, ""
			v.etag, v.revision = "", ""
		}
	case "vaultSave":
		if v.wake == nil {
			return nil, errors.New("升级确认中，请稍后再试")
		}
		if v.cfg != nil || v.problem != "" {
			return nil, errors.New("请先停用已有同步设置")
		}
		key, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimSpace(str(req["key"])))
		if err != nil || len(key) != 32 {
			return nil, errors.New("请填写完整的恢复码")
		}
		cfg := &vaultConfig{ID: rand.Text(), Key: key, Kind: str(req["kind"]), Path: strings.TrimSpace(str(req["path"])),
			PullOnly: truth(req["pullOnly"]), PushOnly: truth(req["pushOnly"])}
		if cfg.Kind == "webdav" {
			cfg.User, cfg.Password = str(req["user"]), str(req["password"])
		}
		if cfg.Kind == "group" {
			if s.group.cfg == nil {
				return nil, errGroup
			}
			cfg.ID, cfg.Path = s.group.cfg.ID, ""
			if _, err = cfg.storage(s.Dir, s.group.cfg); err != nil {
				return nil, err
			}
		} else if _, err = cfg.storage(s.Dir, nil); err != nil {
			return nil, err
		}
		if err := writeAtomic(s.vaultPath(), []byte(jsonText(cfg))); err != nil {
			return nil, err
		}
		v.cfg, v.seen = cfg, map[string]string{}
		fallthrough
	case "vaultRun":
		if v.cfg == nil || v.wake == nil {
			return nil, errors.New("请先配置自动同步")
		}
		if !v.running {
			v.running = true
			v.wake <- struct{}{}
		}
	case "vaultCancel":
		if v.running {
			v.interrupt = true
			if v.cancel != nil {
				v.cancel()
			}
		}
	case "vault":
	default:
		return nil, errors.New("未知的同步操作")
	}
	state := M{"stage": v.stage, "done": v.done, "total": v.total, "success": v.success, "interrupt": v.interrupt, "enabled": v.cfg != nil, "last": v.last, "problem": v.problem, "running": v.running, "pushed": v.pushed, "pulled": v.pulled}
	if c := v.cfg; c != nil {
		state["kind"], state["path"], state["user"] = c.Kind, c.Path, c.User
		state["pullOnly"], state["pushOnly"] = c.PullOnly, c.PushOnly
	}
	return state, nil
}

// 同一台机器只有一个同步任务。设备各写自己的清单，离线后按上次成功合入的摘要补拉。
func (s *service) vaultSchedule() {
	v := &s.vault
	timer := time.NewTimer(5 * time.Minute)
	defer timer.Stop()
	for {
		manual := false
		select {
		case <-s.ctx.Done():
			return
		case <-timer.C:
			v.mu.Lock()
			if v.cfg == nil || v.running {
				v.mu.Unlock()
				timer.Reset(5 * time.Minute)
				continue
			}
			v.running = true
			v.mu.Unlock()
		case <-v.wake:
			manual = true
		}
		v.mu.Lock()
		cfg, seen := *v.cfg, v.seen
		etag, revision := v.etag, v.revision
		ctx, cancel := context.WithCancel(s.ctx)
		v.cancel, v.stage = cancel, "connect"
		if v.interrupt {
			cancel()
		}
		v.mu.Unlock()
		if s.notify != nil {
			s.notify("vaultChanged", M{"running": true})
		}
		pushed, pulled := 0, 0
		var group *devicelink.Config
		if cfg.Kind == "group" {
			group = s.group.current()
		}
		store, err := cfg.storage(s.Dir, group)
		if err == nil {
			_, err = s.readConfig()
		}
		var current string
		if err == nil && !cfg.PullOnly {
			// total_changes覆盖同一连接的提交，data_version覆盖其他进程。开始前取值，传输中有新写入时下一轮仍会处理。
			var row M
			row, err = s.One("SELECT total_changes() writes, data_version AS revision FROM pragma_data_version")
			if err == nil {
				current = jsonText(row)
			}
		}
		if err == nil {
			store.incremental = !manual && (cfg.PullOnly || revision != "")
			store.etag = etag
			store.skipPush = !manual && current != "" && current == revision
			store.progress = func(stage string, done, total int) {
				v.mu.Lock()
				v.stage, v.done, v.total = stage, done, total
				v.mu.Unlock()
			}
			pushed, pulled, err = store.sync(ctx, s.Store, seen)
			if errors.Is(err, errVaultUnchanged) {
				err = nil
			}
		}
		cancel()
		v.mu.Lock()
		before := v.problem
		v.last, v.pushed, v.pulled, v.problem, v.running = now(), pushed, pulled, "", false
		if v.interrupt {
			v.revision = ""
			v.problem = "本轮同步已取消，下次将自动重试"
		} else if err != nil {
			v.revision = ""
			v.problem = err.Error()
		} else {
			v.success = v.last
			v.etag, v.revision = store.etag, current
		}
		alert := v.problem != "" && !v.interrupt && (manual || before != v.problem)
		v.interrupt, v.cancel, v.stage, v.done, v.total = false, nil, "", 0, 0
		v.mu.Unlock()
		if pulled > 0 {
			s.broadcast(M{"type": "sync_completed", "totalSynced": pulled})
		}
		if s.notify != nil && s.ctx.Err() == nil {
			s.notify("vaultChanged", M{"pulled": pulled, "alert": alert})
		}
		timer.Reset(5 * time.Minute)
	}
}
