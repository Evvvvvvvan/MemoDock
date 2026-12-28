package backend

import (
	"bytes"
	"context"
	"encoding/base64"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"memodock/desktop/internal/devicelink"
)

func TestDeviceGroupStorage(t *testing.T) {
	t.Run("automatic", testAutomaticDeviceGroup)
	ctx := t.Context()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := ln.Addr().String()
	if err = ln.Close(); err != nil {
		t.Fatal(err)
	}
	db := newStoreFixture(t)
	host := newService(ctx, db, "app")
	defer func() {
		if host.group.stop != nil {
			host.group.stop()
		}
	}()
	call := func(req M) M {
		t.Helper()
		got, err := host.deviceAction(ctx, req)
		if err != nil || got["problem"] != nil {
			t.Fatal(err, got["problem"])
		}
		return got
	}
	call(M{"type": "host", "name": "center", "listen": address, "endpoint": address,
		"storageEnabled": true, "storageLimit": devicelink.DefaultVaultLimit})
	if _, err := host.deviceAction(ctx, M{"type": "invite", "automatic": true}); err == nil {
		t.Fatal("只开启托管的中心不能签发同步邀请")
	}
	member, err := devicelink.Join(ctx, "peer", str(call(M{"type": "invite"})["invite"]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.deviceAction(ctx, M{"type": "storage", "storageEnabled": true, "storageLimit": 12}); err == nil {
		t.Fatal("接受了无效的托管上限")
	}
	host.group.stop()
	ln, err = net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	host = newService(ctx, db, "app")
	host.loadGroup()
	blocked, loadErr := host.deviceAction(ctx, M{"type": "group"})
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if loadErr != nil || !truth(blocked["problem"]) || host.group.hub != nil {
		t.Fatal("原端口被占用时未保留中心启动错误", loadErr)
	}
	recovered := call(M{"type": "group"})
	roster, err := member.List(ctx)
	if err != nil || recovered["listen"] != address || recovered["id"] != blocked["id"] ||
		len(roster.Peers) != 2 || !roster.StorageEnabled {
		t.Fatal("端口释放后刷新未在原地址恢复监听、成员和托管", err)
	}
	restart := func(enabled bool, limit int64) {
		t.Helper()
		host.group.stop()
		host = newService(ctx, db, "app")
		host.loadGroup()
		got := call(M{"type": "group"})
		roster, err := member.List(ctx)
		if err != nil || len(roster.Peers) != 2 || roster.StorageEnabled != enabled ||
			got["storageLimit"] != limit || got["storageEnabled"] != enabled {
			t.Fatal("重启后成员或托管设置未恢复", err)
		}
	}
	restart(true, devicelink.DefaultVaultLimit)
	call(M{"type": "storage", "storageEnabled": true, "storageLimit": 1 << 30})
	restart(true, 1<<30)
	call(M{"type": "storage", "storageEnabled": false})
	restart(false, 0)
	var names []string
	if err := member.Vault(ctx, "vaultList", "", nil, &names); err == nil {
		t.Fatal("已关闭托管仍可访问备份")
	}
	if _, err := member.Send(ctx, []string{host.group.cfg.ID}, []byte("hello")); err != nil {
		t.Fatal("停止托管不应影响临时投递", err)
	}
}

func testAutomaticDeviceGroup(t *testing.T) {
	ctx := t.Context()
	start := func(db *Store) (*service, func()) {
		life, cancel := context.WithCancel(ctx)
		s := newService(life, db, "app")
		s.loadGroup()
		s.loadVault()
		var tasks sync.WaitGroup
		tasks.Go(s.vaultSchedule)
		stop := sync.OnceFunc(func() {
			cancel()
			tasks.Wait()
			if s.group.stop != nil {
				s.group.stop()
			}
		})
		t.Cleanup(stop)
		return s, stop
	}
	call := func(s *service, req M) M {
		t.Helper()
		out, err := s.deviceAction(ctx, req)
		if err != nil || truth(out["problem"]) {
			t.Fatal(req["type"], err, out["problem"])
		}
		return out
	}
	reject := func(s *service, req M) {
		t.Helper()
		if _, err := s.deviceAction(ctx, req); err == nil {
			t.Fatal("错误放行", req["type"])
		}
	}
	idle := func(s *service) {
		t.Helper()
		end := time.Now().Add(10 * time.Second)
		for call(s, M{"type": "vault"})["running"] == true {
			if time.Now().After(end) {
				t.Fatal("同步没有结束")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	check := func(s *service) {
		t.Helper()
		idle(s)
		state := call(s, M{"type": "group"})
		if state["syncEnabled"] != true || state["syncRunning"] != false || state["otherSync"] != false ||
			state["syncProblem"] != "" || !truth(state["syncLast"]) || state["key"] != nil || state["invite"] != nil {
			t.Fatal("设备组没有完成双向同步或回显了凭据")
		}
		rows, err := s.Query("SELECT content FROM messages ORDER BY content")
		if err != nil || len(rows) != 2 || rows[0]["content"] != "from host" || rows[1]["content"] != "from member" {
			t.Fatal("两端原文不完整或重复", err)
		}
	}
	hostDB, memberDB := newStoreFixture(t), newStoreFixture(t)
	projectDialog(t, hostDB, "", "first", M{"role": "user", "content": "from host"})
	projectDialog(t, memberDB, "", "second", M{"role": "assistant", "content": "from member"})
	host, stop := start(hostDB)
	member, _ := start(memberDB)
	create := M{"type": "host", "automatic": true, "listen": "0.0.0.0:80", "endpoint": "invalid", "storageLimit": 12, "storageEnabled": true}
	if _, err := host.manageGroup(ctx, create, func() string { return "" }); err == nil {
		t.Fatal("没有局域网地址仍建立了中心")
	}
	loopback := func() string { return "127.0.0.1" }
	blocked, _ := start(newStoreFixture(t))
	_, err := blocked.manageGroup(ctx, create, func() string {
		if err := os.WriteFile(blocked.vaultPath(), []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		return loopback()
	})
	if err == nil || blocked.group.cfg != nil || blocked.group.hub != nil || blocked.vault.cfg != nil {
		t.Fatal("同步设置落盘失败仍保留了自动配对")
	}
	if _, err := os.Stat(blocked.groupPath()); !os.IsNotExist(err) {
		t.Fatal("配对失败后仍有设备组配置")
	}
	if raw, err := os.ReadFile(blocked.vaultPath()); err != nil || string(raw) != "existing" {
		t.Fatal("覆盖了配对期间出现的同步配置", err)
	}
	out, err := host.manageGroup(ctx, create, loopback)
	if err != nil || !strings.HasPrefix(str(out["endpoint"]), "127.0.0.1:") || out["listen"] != out["endpoint"] ||
		out["storageLimit"] != devicelink.DefaultVaultLimit || out["syncEnabled"] != true || out["syncRunning"] != true ||
		!strings.HasPrefix(str(out["invite"]), "MD3/") || out["key"] != nil {
		t.Fatal("自动建组没有使用指定网卡、默认托管或同步邀请", err)
	}
	idle(host)
	reveal := M{"type": "vaultReveal"}
	key := str(call(host, reveal)["key"])
	if decoded, err := base64.RawURLEncoding.Strict().DecodeString(key); err != nil || len(decoded) != 32 || strings.Contains(jsonText(out), key) {
		t.Fatal("恢复码格式或保密性异常")
	}

	join := M{"type": "join", "automatic": true, "invite": out["invite"]}
	other, _ := start(newStoreFixture(t))
	call(other, M{"type": "vaultSave", "kind": "folder", "path": t.TempDir(), "key": call(other, M{"type": "vaultKey"})["key"]})
	idle(other)
	before, err := os.ReadFile(other.vaultPath())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.manageGroup(ctx, create, loopback); err == nil {
		t.Fatal("已有同步位置仍自动建组")
	}
	reject(other, join)
	reject(other, reveal)
	if after, err := os.ReadFile(other.vaultPath()); err != nil || !bytes.Equal(before, after) || call(other, M{"type": "group"})["otherSync"] != true {
		t.Fatal("覆盖了原有同步设置", err)
	}
	joined := call(member, join)
	if joined["name"] == out["name"] || joined["syncRunning"] != true || call(member, reveal)["key"] != key || strings.Contains(jsonText(joined), key) {
		t.Fatal("同名设备未区分、同步未启动或恢复码异常")
	}
	check(member)
	reject(member, M{"type": "leave"})
	reject(member, M{"type": "invite", "automatic": true})
	stop()
	host, _ = start(hostDB)
	check(host)
	if call(host, reveal)["key"] != key {
		t.Fatal("重启后恢复码变化")
	}

	plain := call(host, M{"type": "invite"})["invite"]
	legacy, _ := start(newStoreFixture(t))
	reject(legacy, M{"type": "join", "automatic": true, "invite": plain})
	if state := call(legacy, M{"type": "join", "autoName": true, "invite": plain}); state["syncEnabled"] != false || !devicelink.ValidName(str(state["name"])) {
		t.Fatal("普通邀请未自动命名或意外开启同步")
	}
	reject(legacy, reveal)
	call(legacy, M{"type": "leave"})
	invite := M{"type": "invite", "automatic": true}
	const warning = "归档缺少附件原件：sample.txt"
	host.vault.mu.Lock()
	host.vault.problem = warning
	host.vault.mu.Unlock()
	issued := call(host, invite)
	if !strings.HasPrefix(str(issued["invite"]), "MD3/") || !truth(issued["syncProblem"]) ||
		strings.Contains(jsonText(issued), "sample.txt") || strings.Contains(jsonText(issued), key) {
		t.Fatal("单文件警告阻断了同步邀请、被清除或泄露了详情")
	}
	if state, err := host.deviceAction(ctx, M{"type": "vault"}); err != nil || state["problem"] != warning {
		t.Fatal("生成邀请后未保留同步警告", err)
	}
	join["invite"] = issued["invite"]
	call(host, M{"type": "vaultStop"})
	reject(host, invite)
	reject(host, reveal)
	reject(legacy, join)
	call(host, M{"type": "vaultSave", "kind": "group", "key": key, "pushOnly": true})
	idle(host)
	reject(host, invite)
	reject(host, reveal)
	if call(host, M{"type": "group"})["otherSync"] != true {
		t.Fatal("单向备份误报为双向同步")
	}
}
