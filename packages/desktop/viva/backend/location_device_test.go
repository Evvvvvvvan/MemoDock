package backend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// 用三个独立归档验证中心迁移后仍能服务原设备，并且新的同步邀请能取回迁移前的加密备份。
func testMoveDeviceGroup(t *testing.T) {
	ctx := t.Context()
	home, project := t.TempDir(), t.TempDir()
	setFixtureHome(t, home)
	start := func(dir string) (*service, func()) {
		t.Helper()
		db, e := OpenStore(dir)
		if e != nil {
			t.Fatal(e)
		}
		life, cancel := context.WithCancel(ctx)
		s := newService(life, db, "app")
		s.loadGroup()
		s.loadVault()
		var work sync.WaitGroup
		work.Go(s.deviceSchedule)
		work.Go(s.vaultSchedule)
		stop := sync.OnceFunc(func() {
			cancel()
			work.Wait()
			if e := db.Close(); e != nil {
				t.Error(e)
			}
		})
		t.Cleanup(stop)
		return s, stop
	}
	call := func(s *service, req M) M {
		t.Helper()
		out, e := s.deviceAction(ctx, req)
		if e != nil || truth(out["problem"]) {
			t.Fatal(req["type"], e, out["problem"])
		}
		return out
	}
	idle := func(s *service) {
		t.Helper()
		until := time.Now().Add(10 * time.Second)
		for {
			state := call(s, M{"type": "vault"})
			if !truth(state["running"]) && truth(state["success"]) {
				return
			}
			if time.Now().After(until) {
				t.Fatal("同步超时")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	location, e := openLocation(home, "")
	if e != nil {
		t.Fatal(e)
	}
	defer location.Close()
	host, stop := start(location.Directory)
	projectDialog(t, host.Store, project, "map", M{"role": "user", "content": "Atlas", "attachments": []M{{"filename": "route.txt", "dataUrl": "data:text/plain;base64,Ymx1ZQ=="}}})
	if _, e = host.indexDocument(ctx, project, "private.md", "", "owner", []byte("local notes"), false); e != nil {
		t.Fatal(e)
	}
	state, e := host.manageGroup(ctx, M{"type": "host", "automatic": true}, func() string { return "127.0.0.1" })
	if e != nil || !strings.HasPrefix(str(state["invite"]), "MD3/") {
		t.Fatal("中心未建立", e)
	}
	idle(host)
	for _, secret := range []string{str(state["invite"]), str(call(host, M{"type": "vaultReveal"})["key"])} {
		if _, err := host.putArtifact(workAccess{Project: project, Role: "agent"}, "data.bin", []byte(secret)); err != errArchiveSecret {
			t.Fatal("交付物未阻止本机设备凭据", err)
		}
		if _, err := host.indexDocument(ctx, project, "example.txt", "", "owner", []byte(secret), true); err != errArchiveSecret {
			t.Fatal("共享文档未阻止本机设备凭据", err)
		}
	}
	first, _ := start(t.TempDir())
	projectDialog(t, first.Store, project, "station", M{"role": "user", "content": "Orion"})
	call(first, M{"type": "join", "automatic": true, "invite": state["invite"]})
	idle(first)
	stop()
	target, e := location.Destination(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = location.Move(target); e != nil {
		t.Fatal(e)
	}
	reopened, e := openLocation(home, location.Directory)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	host, _ = start(reopened.Directory)
	idle(host)
	restored := call(host, M{"type": "group"})
	if restored["id"] != state["id"] || restored["endpoint"] != state["endpoint"] || restored["syncEnabled"] != true || !truth(restored["storageEnabled"]) || num(restored["storageBytes"]) <= 0 {
		t.Fatal("中心身份、监听地址或备份托管丢失")
	}
	if _, e := first.group.current().List(ctx); e != nil {
		t.Fatal("原成员无法重新连接", e)
	}
	invite := call(host, M{"type": "invite", "automatic": true})
	second, _ := start(t.TempDir())
	projectDialog(t, second.Store, project, "trail", M{"role": "user", "content": "Vega"})
	call(second, M{"type": "join", "automatic": true, "invite": invite["invite"]})
	idle(second)
	for _, s := range []*service{host, first} {
		call(s, M{"type": "vaultRun"})
		idle(s)
	}
	for i, s := range []*service{host, first, second} {
		rows, e := s.Query("SELECT content FROM messages ORDER BY content")
		if e != nil || len(rows) != 3 || rows[0]["content"] != "Atlas" || rows[1]["content"] != "Orion" || rows[2]["content"] != "Vega" {
			t.Fatal("迁移后存在重复或缺失", i, e)
		}
		files, e := s.Query("SELECT local_path FROM attachments")
		if e != nil || len(files) != 1 || filepath.Dir(str(files[0]["local_path"])) != filepath.Join(s.Dir, "attachments") {
			t.Fatal("附件没有指向本机资料目录", i, e)
		}
		if b, e := os.ReadFile(str(files[0]["local_path"])); e != nil || string(b) != "blue" {
			t.Fatal("附件原件不完整", e)
		}
		if docs, e := s.documents(project, false, 0); e != nil || i == 0 && len(docs) != 1 || i > 0 && len(docs) != 0 {
			t.Fatal("本机工作台资料丢失或超范围同步", i, e)
		}
	}
}
