package backend

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"memodock/desktop/internal/devicelink"
)

func TestDeviceCloudPair(t *testing.T) {
	host, err := devicelink.CreateAuto("desktop", "127.0.0.1")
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
	issue := func() string {
		t.Helper()
		invite, err := host.SyncInvitation(hub, key)
		if err != nil {
			t.Fatal(err)
		}
		return invite
	}

	for _, kind := range []string{"folder", "webdav"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			cfg := vaultConfig{Kind: kind, Path: dir, ID: rand.Text(), Key: make([]byte, 32)}
			var dav *httptest.Server
			if kind == "webdav" {
				handler := testVaultDAV(t, dir).Config.Handler
				dav = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.Method {
					case "DELETE":
						name := strings.TrimPrefix(r.URL.Path, "/my drive/")
						if !isPairObject(name) || os.Remove(filepath.Join(dir, name)) != nil {
							w.WriteHeader(http.StatusNotFound)
							return
						}
						w.WriteHeader(http.StatusNoContent)
						return
					case "PUT":
						if r.Header.Get("If-None-Match") != "*" {
							t.Error("云盘配对写入没有保护已有文件")
						}
					}
					handler.ServeHTTP(w, r)
				}))
				defer dav.Close()
				cfg.Path, cfg.User, cfg.Password = dav.URL+"/my%20drive", "owner", "app-pass"
			}
			store, err := cfg.storage(t.TempDir(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if dav != nil {
				store.client.Transport = dav.Client().Transport
				base := "mdsync-" + vaultDigest(host.Pin)
				box, e := standbyBox(key)
				if e != nil {
					t.Fatal(e)
				}
				if use, e := store.requested(t.Context(), box, base, devicelink.Roster{}); use || e != nil {
					t.Fatal("没有备用请求的空网盘不应报错", e)
				}
				for _, name := range []string{base + ".routes", base + ".need.bak", "other.need", cfg.ID + ".index"} {
					if _, e := store.get(t.Context(), name); !errors.Is(e, errVaultNetwork) {
						t.Fatal("误忽略缺失对象", name, e)
					}
				}
			}
			invite := issue()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			if ok, err := cloudAccept(ctx, store, hub, invite); err != nil || ok {
				t.Fatal("尚无申请时错误触发了配对", err)
			}
			done := make(chan error, 1)
			go func() {
				for {
					ok, err := cloudAccept(ctx, store, hub, invite)
					if ok || err != nil {
						done <- err
						return
					}
					select {
					case <-ctx.Done():
						done <- ctx.Err()
						return
					case <-time.After(30 * time.Millisecond):
					}
				}
			}()
			member, got, err := cloudJoin(ctx, store, "peer-"+kind, invite)
			if err != nil {
				cancel()
			}
			if e := <-done; e != nil || err != nil || !bytes.Equal(key, got) || member.ID == "" || member.Token == "" {
				t.Fatal("双向授权配对失败", err, e)
			}
			if _, err := member.List(ctx); err != nil {
				t.Fatal("网盘加入的成员无法连接原设备组", err)
			}
			if items, err := os.ReadDir(dir); err != nil || len(items) != 0 {
				t.Fatal("配对结束后残留临时文件", err)
			}
		})
	}

	t.Run("rollback", func(t *testing.T) {
		dir := t.TempDir()
		store := &vaultStore{vaultConfig: vaultConfig{Kind: "folder", Path: dir}}
		invite := issue()
		pair, err := devicelink.NewCloudPair(invite)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := pair.Request("reply-blocked")
		if err != nil {
			t.Fatal(err)
		}
		name := "mdpair-" + vaultDigest(raw) + ".response"
		if _, err := store.pairFile(t.Context(), "PUT", "mdpair-"+vaultDigest([]byte(invite))+".request", raw); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		if ok, err := cloudAccept(t.Context(), store, hub, invite); ok || err == nil {
			t.Fatal("已存在文件应拒绝覆盖并回滚注册")
		}
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != "existing" {
			t.Fatal("已有文件被改写")
		}
		list, err := host.List(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, peer := range list.Peers {
			if peer.Name == "reply-blocked" {
				t.Fatal("写入失败残留设备")
			}
		}
	})

	t.Run("timeout", func(t *testing.T) {
		dir := t.TempDir()
		store := &vaultStore{vaultConfig: vaultConfig{Kind: "folder", Path: dir}}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		if _, _, err := cloudJoin(ctx, store, "aborted", issue()); !errors.Is(err, errPairTimeout) {
			t.Fatal("没有收到回复应提示超时", err)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatal("超时后残留申请")
		}
		if _, err := store.pairFile(t.Context(), "DELETE", "../archive", nil); !errors.Is(err, errVaultLocation) {
			t.Fatal("不能删除配对目录之外的文件")
		}
		store.PullOnly = true
		if _, _, err := cloudJoin(t.Context(), store, "readonly", issue()); !errors.Is(err, errVaultLocation) {
			t.Fatal("只读网盘不允许配对")
		}
	})
}
