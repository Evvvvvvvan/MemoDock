package backend

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"memodock/desktop/internal/devicelink"
)

func TestDeviceStandbyRefresh(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	host, err := devicelink.CreateAuto("center", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	hub, stop, err := host.Start(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err := hub.SetVault(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	rand.Read(key)
	code, err := host.SyncInvitation(hub, key)
	if err != nil {
		t.Fatal(err)
	}
	member, _, err := devicelink.JoinSync(ctx, "reader", code)
	if err != nil {
		t.Fatal(err)
	}
	src, dst := newStoreFixture(t), newStoreFixture(t)
	dir := t.TempDir()
	makeStore := func(db *Store, id string) *vaultStore {
		t.Helper()
		st, err := (vaultConfig{Kind: "group", CloudKind: "folder", Path: dir, Key: key, ID: id}).pairStore(db.Dir)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	writer, reader := makeStore(src, host.ID), makeStore(dst, member.ID)

	// 已经直连配对过的电脑断网时，尚无中心清单不能被误判为完整同步。
	if active, _, _, err := writer.syncStandby(ctx, src, map[string]string{}, host, false, false); err != nil || active {
		t.Fatal("没有备用需求时不应上传资料", active, err)
	}
	if _, _, _, err := reader.syncStandby(ctx, dst, map[string]string{}, member, false, false); !errors.Is(err, errStandbyWaiting) {
		t.Fatal("中心未就绪时应等待发布", err)
	}
	// 缺附件的一条保留错误，完整的另一条和新成员名单仍须送达。
	projectDialog(t, src, "", "missing", M{"role": "user", "content": "attachment", "attachments": []M{{"filename": "note.txt", "dataUrl": "data:text/plain;base64,aGVsbG8="}}})
	row, err := src.One("SELECT local_path FROM attachments")
	if err != nil || row == nil {
		t.Fatal(err)
	}
	if err := os.Remove(str(row["local_path"])); err != nil {
		t.Fatal(err)
	}
	projectDialog(t, src, "", "complete", M{"role": "user", "content": "kept message"})
	if active, up, _, err := writer.syncStandby(ctx, src, map[string]string{}, host, true, false); !active || up != 1 || !errors.Is(err, errArchiveRecord) {
		t.Fatal("缺件错误未保留或未提交健康记录", active, up, err)
	}
	// 使用真实同步目录，让名单先于清单和分块落地。
	index := filepath.Join(dir, host.ID+".index")
	parts, err := filepath.Glob(filepath.Join(dir, host.ID+"-*.mdv"))
	if err != nil || len(parts) != 1 {
		t.Fatal("未找到加密分块", err)
	}
	if err := os.Rename(index, index+".waiting"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(parts[0], parts[0]+".waiting"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := reader.syncStandby(ctx, dst, map[string]string{}, member, false, false); !errors.Is(err, errStandbyWaiting) {
		t.Fatal("中心索引尚未送达时应等待发布", err)
	}
	done := make(chan error, 1)
	go func() {
		for _, p := range []string{index, parts[0]} {
			select {
			case <-ctx.Done():
				done <- ctx.Err()
				return
			case <-time.After(1200 * time.Millisecond):
			}
			if err := os.Rename(p+".waiting", p); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	active, _, pulled, err := reader.syncStandby(ctx, dst, map[string]string{}, member, false, true)
	if e := <-done; e != nil || err != nil || !active || pulled != 1 {
		t.Fatal("首次拉取未等待完整归档", pulled, err, e)
	}
	rows, err := dst.Query("SELECT content FROM messages")
	if err != nil || len(rows) != 1 || rows[0]["content"] != "kept message" {
		t.Fatal("未读回完整记录", err)
	}
	// 成员已经直连后，之前留下的网盘请求不能继续触发整库上传。
	if _, err := member.List(ctx); err != nil {
		t.Fatal(err)
	}
	if active, _, _, err := writer.syncStandby(ctx, src, map[string]string{}, host, false, false); active || err != nil {
		t.Fatal("直接连通后仍发布网盘归档", err)
	}
}

func TestStandbyConcurrentRequests(t *testing.T) {
	ctx := t.Context()
	key := make([]byte, 32)
	rand.Read(key)
	box, err := standbyBox(key)
	if err != nil {
		t.Fatal(err)
	}
	base := "mdsync-" + vaultDigest(key)
	for _, kind := range []string{"folder", "webdav"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			cfg := vaultConfig{Kind: kind, Path: dir, ID: rand.Text(), Key: key}
			var dav *httptest.Server
			if kind == "webdav" {
				dav = testVaultDAV(t, dir)
				cfg.Path, cfg.User, cfg.Password = dav.URL+"/my%20drive/", "owner", "app-pass"
			}
			store, err := cfg.storage(t.TempDir(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if dav != nil {
				store.client.Transport = dav.Client().Transport
			}
			a, b := rand.Text(), rand.Text()
			peers := devicelink.Roster{Peers: []devicelink.Peer{{ID: cfg.ID, Online: true}, {ID: a}, {ID: b}}}
			check := func(want bool) {
				t.Helper()
				got, err := store.requested(ctx, box, base, peers)
				if err != nil || got != want {
					t.Fatal("备用请求与实际离线成员不符", got, err)
				}
			}
			request := func(id string, at time.Time) {
				t.Helper()
				member := *store
				member.ID = id
				if err := member.requestStandby(ctx, box, base, at.Unix()); err != nil {
					t.Fatal(err)
				}
			}
			check(false)
			request(a, time.Now())
			request(b, time.Now())
			request(b, time.Unix(0, 0))
			check(true)
			request(b, time.Now())
			peers.Peers[2].Online = true
			check(true)
			peers.Peers[1].Online = true
			check(false)
			peers.Peers[2].Online = false
			check(true)
			request(b, time.Now().Add(-16*time.Minute))
			check(false)
			request(b, time.Now())
			peers.Peers = peers.Peers[:2]
			check(false)
		})
	}
}
