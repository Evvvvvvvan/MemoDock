package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"memodock/desktop/internal/devicelink"
)

func TestDeviceVaultSync(t *testing.T) {
	ctx := t.Context()
	key := make([]byte, 32)
	rand.Read(key)
	for _, kind := range []string{"group", "folder", "webdav"} {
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
			var dav *httptest.Server
			if kind == "webdav" {
				dav = testVaultDAV(t, dir)
			}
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
				if dav != nil {
					cfg.Path, cfg.User, cfg.Password = dav.URL+"/my%20drive", "owner", "app-pass"
				}
				var peer *devicelink.Config
				if hub != nil {
					var err error
					peer, err = devicelink.Join(ctx, fmt.Sprint("peer", i), center.Invitation(hub))
					check(err)
					cfg.ID = peer.ID
				}
				st, err := cfg.storage(db.Dir, peer)
				check(err)
				if dav != nil {
					st.client.Transport = dav.Client().Transport
				}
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
			if dav != nil {
				fresh.store.Password = "wrong"
				if _, _, err := fresh.store.sync(ctx, fresh.db, fresh.seen); !errors.Is(err, errVaultNetwork) {
					t.Fatal("认证失败时误报同步成功", err)
				}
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

// 用同一组并发归档验证带空格的目录、目录深度、认证和带命名空间的多状态响应。
func testVaultDAV(t *testing.T, dir string) *httptest.Server {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "owner" || password != "app-pass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		name, ok := strings.CutPrefix(r.URL.Path, "/my drive/")
		if !ok || name != "" && (!filepath.IsLocal(name) || filepath.Base(name) != name) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.Method {
		case "PROPFIND":
			files, err := os.ReadDir(dir)
			if name != "" || r.Header.Get("Depth") != "1" || err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusMultiStatus)
			fmt.Fprint(w, `<D:multistatus xmlns:D="DAV:">`)
			for _, f := range files {
				fmt.Fprintf(w, "<D:response><D:href>/my%%20drive/%s</D:href></D:response>", f.Name())
			}
			fmt.Fprint(w, "</D:multistatus>")
		case "GET":
			http.ServeFile(w, r, filepath.Join(dir, name))
		case "PUT":
			body, err := readVaultObject(r.Body)
			if err != nil || writeAtomic(filepath.Join(dir, name), body) != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)
	return server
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

func TestDeviceSyncControls(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	db := newStoreFixture(t)
	s := newService(ctx, db, "")
	s.loadVault()
	projectDialog(t, db, "", "published", M{"role": "user", "content": "before"})
	events := make(chan M, 12)
	s.notify = func(event string, raw any) {
		if event == "vaultChanged" {
			events <- obj(raw)
		}
	}
	call := func(action string) M {
		t.Helper()
		out, err := s.deviceAction(ctx, M{"type": action})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	idle := func() M {
		t.Helper()
		end := time.After(10 * time.Second)
		for {
			select {
			case ev := <-events:
				if !truth(ev["running"]) {
					return ev
				}
			case <-end:
				t.Fatal("同步状态没有送达")
			}
		}
	}
	dir := t.TempDir()
	key := make([]byte, 32)
	rand.Read(key)
	_, err := s.deviceAction(ctx, M{"type": "vaultSave", "kind": "folder", "key": base64.RawURLEncoding.EncodeToString(key), "path": dir})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	call("vaultCancel")
	done := make(chan struct{})
	go func() { defer close(done); s.vaultSchedule() }()
	defer func() { cancel(); <-done }()
	idle()
	out := call("vault")
	if truth(out["running"]) || !truth(out["enabled"]) || !truth(out["problem"]) || truth(out["success"]) {
		t.Fatal("取消后误报已完成或丢失配置")
	}
	call("vaultRun")
	idle()
	out = call("vault")
	if !truth(out["success"]) || out["pushed"] != 1 || truth(out["problem"]) {
		t.Fatal("取消后无法继续")
	}
	if err := os.Rename(dir, dir+"-offline"); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(dir+"-offline", dir)
	call("vaultRun")
	if !truth(idle()["alert"]) || call("vault")["success"] != out["success"] {
		t.Fatal("仅上传失败时没有提醒，或覆盖了上次完整同步时间")
	}
}

func TestDeviceBundle(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	ctx := t.Context()
	folder := t.TempDir()
	for _, label := range []string{"Studio", "Travel"} {
		src := newStoreFixture(t)
		projectDialog(t, src, "", label, M{"role": "user", "content": label})
		cfg := vaultConfig{ID: rand.Text(), Key: key, Kind: "folder", Path: folder, PushOnly: true}
		store, err := cfg.storage(src.Dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := store.sync(ctx, src, map[string]string{}); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	if err := z.AddFS(os.DirFS(folder)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	var full, unchanged atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/archive" || r.Header.Get("Authorization") != "" {
			http.Error(w, "unexpected", 400)
			return
		}
		if r.Header.Get("If-None-Match") == `"edition-one"` {
			unchanged.Add(1)
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"edition-one"`)
		full.Add(1)
		w.Write(buf.Bytes())
	}))
	defer server.Close()
	db := newStoreFixture(t)
	cfg := vaultConfig{ID: rand.Text(), Key: key, Kind: "url", Path: server.URL + "/archive", PullOnly: true}
	v, err := cfg.storage(db.Dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	v.client = server.Client()
	seen := map[string]string{}
	if n, m, err := v.sync(ctx, db, seen); err != nil || n != 0 || m != 2 || full.Load() != 1 {
		t.Fatal(n, m, err)
	}
	v.incremental = true
	if _, _, err = v.sync(ctx, db, seen); !errors.Is(err, errVaultUnchanged) || unchanged.Load() != 1 || full.Load() != 1 {
		t.Fatal("未复用上轮完整响应", err)
	}
	for _, bad := range []string{"http://localhost/archive", "https://test.invalid/a?token=ignored", "https://demo@example.invalid/a"} {
		cfg.Path = bad
		if _, err := cfg.storage(db.Dir, nil); err == nil {
			t.Fatal("接受不合规链接")
		}
	}
}

func TestDeviceIndependentIndexes(t *testing.T) {
	ctx := t.Context()
	key := make([]byte, 32)
	rand.Read(key)
	dir := t.TempDir()
	makePeer := func() (*Store, *vaultStore) {
		db := newStoreFixture(t)
		v, err := (vaultConfig{Kind: "folder", Path: dir, ID: rand.Text(), Key: key}).storage(db.Dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		return db, v
	}
	a, source := makePeer()
	add := func(s *Store) {
		projectDialog(t, s, "", "first", M{"role": "user", "content": "first", "createdAt": "2026-01-01T00:00:00Z"})
	}
	add(a)
	if _, _, err := source.sync(ctx, a, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	source.skipPush, source.incremental = true, true
	for _, suffix := range []string{".index", "-*.mdv"} {
		names, err := filepath.Glob(filepath.Join(dir, source.ID+suffix))
		if err != nil || len(names) == 0 {
			t.Fatal("没有测试归档", err)
		}
		for _, name := range names {
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
		}
		if suffix == ".index" {
			if n, _, err := source.sync(ctx, a, map[string]string{}); err != nil || n != 1 {
				t.Fatal("远端清单丢失后误报成功", n, err)
			}
		}
	}
	b, second := makePeer()
	add(b)
	if n, _, err := second.sync(ctx, b, map[string]string{}); n != 1 || err == nil {
		t.Fatal("本机完好原件未能独立发布", n, err)
	}
	missing := filepath.Join(dir, source.ID+".index")
	if err := os.WriteFile(missing, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	c, receiver := makePeer()
	receiver.PullOnly = true
	if _, got, err := receiver.sync(ctx, c, map[string]string{}); got != 1 || err == nil {
		t.Fatal("损坏清单阻塞其他设备恢复", got, err)
	}
	if n, _, err := source.sync(ctx, a, map[string]string{}); n != 0 || err == nil {
		t.Fatal("不应覆盖无法解密的本机清单", n, err)
	}
	raw, err := os.ReadFile(missing)
	if err != nil || string(raw) != "damaged" {
		t.Fatal("损坏清单未保留", err)
	}
}

func TestDeviceResumeUpload(t *testing.T) {
	db, receiver := newStoreFixture(t), newStoreFixture(t)
	for _, name := range []string{"one", "two"} {
		projectDialog(t, db, "", name, M{"role": "user", "content": name})
	}
	dir := t.TempDir()
	cfg := vaultConfig{Kind: "folder", ID: rand.Text(), Path: dir, Key: make([]byte, 32)}
	rand.Read(cfg.Key)
	v, err := cfg.storage(db.Dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	count := func(want int) {
		t.Helper()
		blocks, err := filepath.Glob(filepath.Join(dir, "*.mdv"))
		if err != nil || len(blocks) != want {
			t.Fatal("重试重复占用空间", len(blocks), want, err)
		}
	}
	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		v.progress = func(stage string, done, total int) {
			if stage == "push" && done == 1 {
				cancel()
			}
		}
		sent, _, err := v.sync(ctx, db, map[string]string{})
		cancel()
		if sent != 0 || !errors.Is(err, context.Canceled) {
			t.Fatal("取消后提交了索引", sent, err)
		}
		count(1)
	}
	v.progress = nil
	if sent, _, err := v.sync(t.Context(), db, map[string]string{}); err != nil || sent != 2 {
		t.Fatal("取消后不能继续", sent, err)
	}
	count(2)
	if files, err := filepath.Glob(filepath.Join(db.Dir, ".device-upload-*")); err != nil || len(files) != 0 {
		t.Fatal("清单完成后仍有未提交记录")
	}
	v.PullOnly = true
	if _, n, err := v.sync(t.Context(), receiver, map[string]string{}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
