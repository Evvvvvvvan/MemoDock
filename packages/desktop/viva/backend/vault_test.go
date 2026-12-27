package backend

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"memodock/desktop/internal/devicelink"
)

func TestDeviceVaultSync(t *testing.T) {
	ctx := t.Context()
	key := make([]byte, 32)
	rand.Read(key)
	for _, kind := range []string{"group", "folder"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			var center *devicelink.Config
			var hub *devicelink.Hub
			if kind == "group" {
				ln, err := net.Listen("tcp4", "127.0.0.1:0")
				check(err)
				addr := ln.Addr().String()
				check(ln.Close())
				center, err = devicelink.Create("hub", addr, addr)
				check(err)
				var stop func()
				hub, stop, err = center.Start(nil)
				check(err)
				t.Cleanup(stop)
				check(hub.SetVault(dir))
			}
			type node struct {
				db    *Store
				store *vaultStore
				seen  map[string]string
			}
			makeNode := func(i int) node {
				db := newStoreFixture(t)
				cfg := vaultConfig{Kind: kind, Path: dir, ID: rand.Text(), Key: key}
				var peer *devicelink.Config
				if hub != nil {
					var err error
					peer, err = devicelink.Join(ctx, fmt.Sprint("peer", i), center.Invitation(hub))
					check(err)
					cfg.ID = peer.ID
				}
				st, err := cfg.storage(db.Dir, peer)
				check(err)
				return node{db, st, map[string]string{}}
			}
			nodes := []node{makeNode(0), makeNode(1), makeNode(2)}
			var projects []string
			for i, n := range nodes {
				projects = append(projects, t.TempDir())
				projectDialog(t, n.db, projects[i], fmt.Sprint("topic", i), M{"role": "user", "content": fmt.Sprint("unpublished-", i), "createdAt": "2026-01-01T12:00:00Z"})
			}
			// 三台同时发布自己的归档，再取其余设备的版本。任意完成顺序都不能覆盖其他设备。
			round := func(active []node) {
				var wg sync.WaitGroup
				for _, n := range active {
					wg.Go(func() {
						if _, _, err := n.store.sync(ctx, n.db, n.seen); err != nil {
							t.Error(err)
						}
					})
				}
				wg.Wait()
			}
			count := func(n node, want int) {
				stats, err := n.db.Stats()
				check(err)
				if integer(stats["totalConversations"]) != 3 || integer(stats["totalMessages"]) != want {
					t.Fatal("设备间归档不一致", stats["totalConversations"], stats["totalMessages"], want)
				}
			}
			round(nodes)
			round(nodes)
			for _, n := range nodes {
				count(n, 3)
				sent, received, err := n.store.sync(ctx, n.db, n.seen)
				check(err)
				if sent != 0 || received != 0 {
					t.Fatal("已合入记录发生回流", sent, received)
				}
			}
			for i, n := range nodes[:2] {
				projectDialog(t, n.db, projects[i], fmt.Sprint("topic", i),
					M{"role": "user", "content": fmt.Sprint("unpublished-", i), "createdAt": "2026-01-01T12:00:00Z"},
					M{"role": "assistant", "content": fmt.Sprint("answer-", i), "createdAt": "2026-01-01T12:00:01Z"})
			}
			round(nodes[:2])
			count(nodes[2], 3)
			round(nodes)
			for _, n := range nodes {
				count(n, 5)
			}
			fresh := makeNode(3)
			fresh.store.PullOnly = true
			round([]node{fresh})
			count(fresh, 5)
			rows, err := fresh.db.Query("SELECT DISTINCT content FROM messages ORDER BY content")
			check(err)
			if len(rows) != 5 || rows[0]["content"] != "answer-0" || rows[4]["content"] != "unpublished-2" {
				t.Fatal("新机缺少其他设备的原文")
			}
			files, err := os.ReadDir(dir)
			check(err)
			for _, f := range files {
				b, err := os.ReadFile(filepath.Join(dir, f.Name()))
				check(err)
				if bytes.Contains(b, []byte("unpublished")) || bytes.Contains(b, key) || bytes.Contains(b, []byte(projects[0])) {
					t.Fatal("存储出现明文或恢复码")
				}
			}
			wrong := makeNode(4)
			wrong.store.Key = make([]byte, 32)
			if _, _, err := wrong.store.sync(ctx, wrong.db, wrong.seen); err == nil {
				t.Fatal("错误恢复码也能同步")
			}
			if hub != nil {
				check(hub.Revoke(fresh.store.ID))
				if _, _, err := fresh.store.sync(ctx, fresh.db, fresh.seen); err == nil {
					t.Fatal("撤销后仍能读取备份")
				}
			}
		})
	}
}

func TestDeviceVaultRecovery(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	dst := newStoreFixture(t)
	src := newStoreFixture(t)
	projectDialog(t, src, "", "large", M{"role": "user", "content": strings.Repeat("M", vaultChunk+1)})
	key := make([]byte, 32)
	rand.Read(key)
	v, err := (vaultConfig{Kind: "folder", Path: dir, ID: rand.Text(), Key: key}).storage(src.Dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, _, err := v.sync(ctx, src, map[string]string{}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.mdv"))
	if err != nil || len(files) != 2 {
		t.Fatal("未分块", len(files), err)
	}
	original, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	bad := bytes.Clone(original)
	bad[len(bad)-1] ^= 1
	if err := os.WriteFile(files[0], bad, 0600); err != nil {
		t.Fatal(err)
	}
	v.PullOnly = true
	seen := map[string]string{}
	if _, _, err := v.sync(ctx, dst, seen); err == nil || len(seen) != 0 {
		t.Fatal("损坏分块不应合入")
	}
	v.PullOnly = false
	if n, _, err := v.sync(ctx, src, map[string]string{}); err != nil || n != 1 {
		t.Fatal("原端未修复损坏块", n, err)
	}
	v.PullOnly = true
	if _, got, err := v.sync(ctx, dst, seen); err != nil || got != 1 {
		t.Fatal("修复后没有补拉", got, err)
	}
}

func TestDeviceSchedule(t *testing.T) {
	root := t.TempDir()
	key := make([]byte, 32)
	rand.Read(key)
	run := func(db *Store, request M) {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		s := newService(ctx, db, "")
		s.loadVault()
		done := make(chan struct{})
		go func() { defer close(done); s.vaultSchedule() }()
		defer func() { cancel(); <-done }()
		if request != nil {
			if _, err := s.deviceAction(ctx, request); err != nil {
				t.Fatal(err)
			}
		}
		end := time.Now().Add(10 * time.Second)
		for {
			result, err := s.deviceAction(ctx, M{"type": "vault"})
			if err != nil || truth(result["problem"]) || time.Now().After(end) {
				t.Fatal(err, result["problem"])
			}
			if !truth(result["running"]) {
				if !truth(result["enabled"]) || result["key"] != nil || result["password"] != nil || !truth(result["last"]) {
					t.Fatal("状态不正确")
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	a, b := newStoreFixture(t), newStoreFixture(t)
	projectDialog(t, a, "", "automatic", M{"role": "user", "content": "first"})
	req := M{"type": "vaultSave", "kind": "folder", "path": root, "key": base64.RawURLEncoding.EncodeToString(key)}
	run(a, req)
	run(b, req)
	projectDialog(t, b, "", "reverse", M{"role": "assistant", "content": "second"})
	run(b, nil)
	run(a, nil)
	stats, err := a.Stats()
	if err != nil || integer(stats["totalMessages"]) != 2 {
		t.Fatal("重启未补齐远端变化", err, stats["totalMessages"])
	}
}

// CI由Mac生成一份仅含示例内容的密文，交给另一台Windows运行器从空库恢复。
func TestDevicePortableBackup(t *testing.T) {
	dir := os.Getenv("MEMODOCK_TEST_DEVICE_BACKUP")
	if dir == "" {
		t.Skip("仅在跨系统构建流程中传递备份")
	}
	key := sha256.Sum256([]byte("MemoDock public archive test fixture"))
	db := newStoreFixture(t)
	cfg := vaultConfig{ID: rand.Text(), Kind: "folder", Path: dir, Key: key[:], PullOnly: runtime.GOOS == "windows"}
	if !cfg.PullOnly {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		project := t.TempDir()
		id := projectDialog(t, db, project, "Atlas", M{"role": "user", "content": "保留离线路线", "attachments": []M{{"filename": "atlas.txt", "dataUrl": "data:text/plain;base64,YXRsYXM="}}}, M{"role": "assistant", "content": "已核对", "thinking": "顺序"})
		m, err := db.One(memoryOriginal+"WHERE c.id=? AND m.seq=0", id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := NewMemory(db).Relay(t.Context(), M{"type": "mark", "project": project, "ref": M{"id": m["id"], "stamp": memoryStamp(m)}, "kind": "decision", "summary": "保留离线路线"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	v, err := cfg.storage(db.Dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	sent, received, err := v.sync(t.Context(), db, map[string]string{})
	if err != nil || sent+received != 1 {
		t.Fatal("跨系统传递失败", sent, received, err)
	}
	row, err := db.One("SELECT m.content,a.local_path,r.summary FROM messages m JOIN relay_marks r ON m.id=r.message_id JOIN attachments a ON a.message_id=m.id")
	if err != nil || row["summary"] != "保留离线路线" || row["content"] != row["summary"] {
		t.Fatal("标记与原文不一致", err)
	}
	raw, err := os.ReadFile(str(row["local_path"]))
	if err != nil || string(raw) != "atlas" {
		t.Fatal("附件未落地", err)
	}
	thought, err := db.One("SELECT thinking FROM messages WHERE seq=1")
	if err != nil || thought["thinking"] != "顺序" {
		t.Fatal("消息丢失", err)
	}
	t.Log("已核对原文、思考、附件字节及决定引用", runtime.GOOS, sent, received)
}

func TestDeviceUpgrade(t *testing.T) {
	t.Setenv("MEMODOCK_UPDATE_STATUS", "probe")
	ctx, cancel := context.WithCancel(t.Context())
	db := newStoreFixture(t)
	cfg := vaultConfig{Kind: "folder", Path: t.TempDir(), ID: rand.Text(), Key: make([]byte, 32)}
	rand.Read(cfg.Key)
	raw := []byte(jsonText(cfg))
	file := filepath.Join(db.Dir, "device-sync.json")
	if err := writeAtomic(file, raw); err != nil {
		t.Fatal(err)
	}
	requests, replies := make(chan []byte, 4), make(chan Reply, 16)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, db.Dir, "app", 20, requests, replies) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	call := func(id int, method, action string) Reply {
		requests <- []byte(jsonText(M{"id": id, "method": method, "args": []M{{"type": action}}}))
		timeout := time.After(10 * time.Second)
		for {
			select {
			case r := <-replies:
				if int(r.ID) == id {
					return r
				}
			case <-timeout:
				t.Fatal("未收到设备响应")
			}
		}
	}
	if call(1, "device", "vaultStop").Error == "" {
		t.Fatal("升级确认前允许修改配置")
	}
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("配置被覆盖")
	}
	if call(2, "resumeDevices", "").Error != "" || call(3, "resumeDevices", "").Error != "" {
		t.Fatal("不能恢复设备")
	}
	if r := call(4, "device", "vault"); r.Error != "" || !bytes.Contains(r.Result, []byte(`"enabled":true`)) {
		t.Fatal("原有配置没有加载", r.Error)
	}
}

func TestDeviceRestore(t *testing.T) {
	ctx := t.Context()
	db := newStoreFixture(t)
	s := newService(ctx, db, "")
	snapshot, err := db.Backup()
	if err != nil {
		t.Fatal(err)
	}
	store := vaultConfig{ID: rand.Text(), Kind: "folder", Path: t.TempDir(), Key: make([]byte, 32)}
	rand.Read(store.Key)
	v, err := store.storage(db.Dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.vault.cfg = &store
	s.vault.seen = map[string]string{}
	projectDialog(t, db, "", "local", M{"role": "user", "content": "local"})
	if _, _, err := v.sync(ctx, db, s.vault.seen); err != nil {
		t.Fatal(err)
	}
	other := newStoreFixture(t)
	projectDialog(t, other, "", "peer", M{"role": "user", "content": "peer"})
	peer := *v
	peer.ID = rand.Text()
	if _, _, err := peer.sync(ctx, other, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if _, n, err := v.sync(ctx, db, s.vault.seen); err != nil || n != 1 {
		t.Fatal("拉取失败", n, err)
	}
	name := filepath.Base(str(snapshot["path"]))
	s.vault.running = true
	if _, err := s.restoreWithDevices(name); err == nil {
		t.Fatal("正在传输时允许恢复")
	}
	s.vault.running = false
	if _, err := s.restoreWithDevices("absent.db"); err == nil {
		t.Fatal("接受了不存在的备份")
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "device-restore-id")); !os.IsNotExist(err) {
		t.Fatal("恢复失败后修改了同步标记")
	}
	if _, err := s.restoreWithDevices(name); err != nil {
		t.Fatal(err)
	}
	if n, m, err := v.sync(ctx, db, s.vault.seen); err != nil || n != 0 || m != 2 {
		t.Fatal("旧快照恢复后没有补齐两台机器的记录", n, m, err)
	}
	if n, m, err := v.sync(ctx, db, s.vault.seen); err != nil || n != 0 || m != 0 {
		t.Fatal("重试发生回流", n, m, err)
	}
}
