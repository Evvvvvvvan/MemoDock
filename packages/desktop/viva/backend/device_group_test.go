package backend

import (
	"net"
	"testing"

	"memodock/desktop/internal/devicelink"
)

func TestDeviceGroupStorage(t *testing.T) {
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
	member, err := devicelink.Join(ctx, "peer", str(call(M{"type": "invite"})["invite"]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.deviceAction(ctx, M{"type": "storage", "storageEnabled": true, "storageLimit": 12}); err == nil {
		t.Fatal("接受了无效的托管上限")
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
