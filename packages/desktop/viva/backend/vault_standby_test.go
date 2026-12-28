package backend

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDeviceStandby(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	start := func() *service {
		t.Helper()
		life, stop := context.WithCancel(ctx)
		s := newService(life, newStoreFixture(t), "app")
		s.loadVault()
		var tasks sync.WaitGroup
		tasks.Go(s.vaultSchedule)
		t.Cleanup(func() {
			stop()
			tasks.Wait()
			s.group.mu.Lock()
			defer s.group.mu.Unlock()
			if s.group.stop != nil {
				s.group.stop()
			}
		})
		return s
	}
	call := func(s *service, req M) M {
		t.Helper()
		result, err := s.deviceAction(ctx, req)
		if err != nil {
			t.Fatal(req["type"], err)
		}
		return result
	}
	wait := func(s *service, rejected bool) M {
		t.Helper()
		for {
			state := call(s, M{"type": "vault"})
			if state["running"] != true {
				if truth(state["problem"]) != rejected {
					t.Fatal("备用同步结果与预期不符", state["problem"])
				}
				return state
			}
			select {
			case <-ctx.Done():
				t.Fatal("等待备用同步超时")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	run := func(s *service) M {
		t.Helper()
		call(s, M{"type": "vaultRun"})
		return wait(s, false)
	}
	check := func(s *service) {
		t.Helper()
		rows, err := s.Query("SELECT content FROM messages ORDER BY content")
		if err != nil || len(rows) != 2 || rows[0]["content"] != "cloud message" || rows[1]["content"] != "host message" {
			t.Fatalf("原文丢失、重复或误接收无权访问的内容 %v %v", rows, err)
		}
	}
	host, direct, cloud := start(), start(), start()
	projectDialog(t, host.Store, "", "from-host", M{"role": "user", "content": "host message"})
	projectDialog(t, cloud.Store, "", "from-cloud", M{"role": "assistant", "content": "cloud message"})
	created, err := host.manageGroup(ctx, M{"type": "host", "automatic": true}, func() string { return "127.0.0.1" })
	if err != nil {
		t.Fatal(err)
	}
	wait(host, false)
	call(direct, M{"type": "join", "automatic": true, "invite": created["invite"]})
	wait(direct, false)
	for _, s := range []*service{host, direct} {
		call(s, M{"type": "standby", "cloudKind": "folder", "path": dir})
		if wait(s, false)["viaCloud"] == true {
			t.Fatal("直连正常时启动了备用归档")
		}
	}
	base := "mdsync-" + vaultDigest(host.group.cfg.Pin)
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != base+".routes" {
		t.Fatal("直连正常时网盘应只含加密寻址文件", err)
	}
	directStore, err := direct.vault.cfg.pairStore(direct.Dir)
	if err != nil {
		t.Fatal(err)
	}
	oldBox, err := standbyBox(host.vault.cfg.Key)
	if err != nil {
		t.Fatal(err)
	}
	// 直连恢复后即使成员随后休眠，中心也不能继续根据这轮旧请求上传资料。
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	unreachable := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	direct.group.mu.Lock()
	connected := direct.group.cfg
	cut := connected.SnapshotRoutes()
	cut.Endpoint = unreachable
	direct.group.cfg = cut
	direct.group.mu.Unlock()
	call(direct, M{"type": "vaultRun"})
	if wait(direct, true)["problem"] != errStandbyWaiting.Error() {
		t.Fatal("直连中断后应请求备用同步")
	}
	direct.group.mu.Lock()
	direct.group.cfg = connected
	direct.group.mu.Unlock()
	if run(direct)["viaCloud"] == true {
		t.Fatal("未切回直连")
	}
	name := standbyRequestName(base, connected.ID)
	raw, err := directStore.get(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := openVault(oldBox, name, raw)
	if err != nil || string(plain) != jsonText(standbyDemand{ID: connected.ID}) {
		t.Fatal("直连恢复后未撤回旧的备用请求", err)
	}

	call(host, M{"type": "standby", "cloudKind": ""})
	wait(host, false)
	if _, err := directStore.readRoutes(ctx, direct.group.cfg, oldBox, base); !errors.Is(err, errStandby) {
		t.Fatal("中心停用后旧目录仍然允许成员写入", err)
	}

	// 两端共用同一份邀请，仅把中心端口替换为已关闭的回环端口，保留真实证书和一次性授权。
	fields := strings.Split(str(call(host, M{"type": "invite", "automatic": true})["invite"]), "/")
	if len(fields) != 4 || fields[0] != "MD3" {
		t.Fatal("回环邀请格式错误")
	}
	fields[1] = base64.RawURLEncoding.EncodeToString([]byte(unreachable))
	invite := strings.Join(fields, "/")
	join := M{"type": "join", "automatic": true, "invite": invite}
	if _, err := cloud.deviceAction(ctx, join); !errors.Is(err, errDirectUnavailable) || cloud.group.cfg != nil {
		t.Fatal("直连失败时未等待用户授权网盘", err)
	}
	call(host, M{"type": "standby", "cloudKind": "folder", "path": dir, "invite": invite})
	wait(host, false)
	join["cloudKind"], join["path"] = "folder", dir
	joined := call(cloud, join)
	if joined["role"] != "member" || joined["syncEnabled"] != true || joined["cloudKind"] != "folder" {
		t.Fatal("网盘配对没有完成设备登记和同步授权")
	}
	wait(host, false)
	if wait(cloud, false)["viaCloud"] != true {
		t.Fatal("网盘入组后首次同步未自动接收")
	}
	check(cloud)
	for _, s := range []*service{host, cloud, host, cloud} {
		if run(s)["viaCloud"] != true {
			t.Fatal("直连中断后未执行备用同步")
		}
		check(s)
	}
	run(direct)
	check(direct)

	// 同一网盘里可能残留旧成员以原恢复码生成的有效密文，只有本轮名单中的设备可提供索引。
	old := newStoreFixture(t)
	projectDialog(t, old, "", "from-old", M{"role": "user", "content": "non-member message"})
	cfg := vaultConfig{Kind: "folder", Path: dir, ID: rand.Text(), Key: host.vault.cfg.Key, PushOnly: true}
	store, err := cfg.storage(old.Dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sent, _, err := store.sync(ctx, old, map[string]string{}); err != nil || sent == 0 {
		t.Fatal("未能构造旧成员的网盘记录", err)
	}
	for _, s := range []*service{host, cloud} {
		run(s)
		check(s)
	}

	// 确认有尚未接收的内容后，用中心私钥构造已过期和不含本机的名单，拒绝时不得拉取。
	projectDialog(t, host.Store, "", "late", M{"role": "user", "content": "later message"})
	if run(host)["viaCloud"] != true {
		t.Fatal("中心未向备用位置上传新内容")
	}
	box, err := standbyBox(host.vault.cfg.Key)
	if err != nil {
		t.Fatal(err)
	}
	reject := func() {
		t.Helper()
		call(cloud, M{"type": "vaultRun"})
		if state := wait(cloud, true); state["problem"] != errStandby.Error() {
			t.Fatal("未按设备授权拒绝备用同步", state["problem"])
		}
		check(cloud)
	}
	for _, msg := range []standbyRoutes{
		{At: time.Now().Add(-25 * time.Hour).Unix(), Members: []string{cloud.group.cfg.ID}},
		{At: time.Now().Unix(), Members: []string{host.group.cfg.ID}},
	} {
		msg.Endpoints = host.group.cfg.Routes()
		body := []byte(jsonText(msg))
		c := host.group.cfg
		packet := standbyNotice{c.DER, body, ed25519.Sign(c.Key, body)}
		raw := sealVault(box, base+".routes", []byte(jsonText(packet)))
		if err := writeAtomic(filepath.Join(dir, base+".routes"), raw); err != nil {
			t.Fatal(err)
		}
		reject()
	}
	// 先恢复有效名单，再撤销并等待自动刷新，避免上一轮的伪造文件掩盖未刷新名单的问题。
	run(host)
	memberStore, err := cloud.vault.cfg.pairStore(cloud.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := memberStore.readRoutes(ctx, cloud.group.cfg, box, base); err != nil {
		t.Fatal("撤销前未恢复有效名单", err)
	}
	call(host, M{"type": "revoke", "id": cloud.group.cfg.ID})
	if wait(host, false)["viaCloud"] == true {
		t.Fatal("被撤销的成员仍能请求中心写入备用存储")
	}
	reject()
	savedKey := base64.RawURLEncoding.EncodeToString(host.vault.cfg.Key)
	if state := call(host, M{"type": "vaultStop"}); state["enabled"] != false || truth(state["problem"]) {
		t.Fatal("关闭同步未能撤回旧目录授权")
	}
	if _, err := directStore.readRoutes(ctx, direct.group.cfg, oldBox, base); !errors.Is(err, errStandby) {
		t.Fatal("停止同步后，旧目录仍然向直连成员授权", err)
	}

	// 用户无法再访问旧目录时，本机仍可停用，告知用户需要另行撤销共享。
	call(host, M{"type": "vaultSave", "kind": "group", "key": savedKey})
	wait(host, false)
	for _, action := range []string{"standby", "vaultStop"} {
		lost := t.TempDir()
		call(host, M{"type": "standby", "cloudKind": "folder", "path": lost})
		wait(host, false)
		if err := os.Rename(lost, lost+"-offline"); err != nil {
			t.Fatal(err)
		}
		state := call(host, M{"type": action, "cloudKind": ""})
		if action == "standby" {
			if state["cloudIssue"] != standbyStopWarning || truth(state["cloudKind"]) {
				t.Fatal("本机未停用备用或未提示原目录不可用")
			}
			wait(host, false)
		} else if state["problem"] != standbyStopWarning || state["enabled"] != false {
			t.Fatal("本机未停止同步或未提示原目录不可用")
		}
	}
}
