package backend

import (
	"crypto/rand"
	"encoding/json"
	"net/netip"
	"os"
	"slices"
	"testing"

	"memodock/desktop/internal/devicelink"
)

func TestDeviceRoutePersistence(t *testing.T) {
	db := newStoreFixture(t)
	s := newService(t.Context(), db, "app")
	old := devicelink.Config{ID: rand.Text(), Name: "member", Token: rand.Text(), Endpoint: "10.10.0.2:43210", Pin: make([]byte, 32)}
	if err := writeAtomic(s.groupPath(), []byte(jsonText(old))); err != nil {
		t.Fatal(err)
	}
	s.loadGroup()
	c := s.group.current()
	if c == nil {
		t.Fatal("旧成员配置无法载入")
	}
	next := []string{"10.10.0.2:43210", "[fd00:1234::2]:43210"}
	if err := c.UpdateRoutes(next); err != nil {
		t.Fatal(err)
	}
	s.saveMemberRoutes(c)
	restarted := newService(t.Context(), db, "app")
	restarted.loadGroup()
	loaded := restarted.group.current()
	if loaded == nil || loaded.ID != old.ID || loaded.Token != old.Token || !slices.Equal(loaded.Routes(), next) {
		t.Fatal("更新地址后身份或候选列表未保留")
	}
	s.group.cfg = nil
	if err := os.Remove(s.groupPath()); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateRoutes(next[1:]); err != nil {
		t.Fatal(err)
	}
	s.saveMemberRoutes(c)
	if _, err := os.Stat(s.groupPath()); !os.IsNotExist(err) {
		t.Fatal("离组后迟到的心跳恢复了旧配置")
	}

	center, err := devicelink.CreatePublicAuto("fixture", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	var saved devicelink.Config
	if err = json.Unmarshal([]byte(jsonText(center)), &saved); err != nil || saved.Public || !saved.Auto {
		t.Fatal("本轮临时公网授权不应随配置落盘", err)
	}
	for _, ip := range []string{"100.64.1.2", "10.2.0.2", "fd01::2"} {
		if !groupPrivate(netip.MustParseAddr(ip)) {
			t.Fatal("没有识别自有组网地址", ip)
		}
	}
}
