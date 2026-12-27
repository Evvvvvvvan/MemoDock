package devicelink

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDeviceVault(t *testing.T) {
	host, peer, old := rand.Text(), rand.Text(), rand.Text()
	id, other, retired := rand.Text(), rand.Text(), rand.Text()
	members := []Member{{ID: id, Name: "center", Hash: hubHash(host)}, {ID: other, Name: "work", Hash: hubHash(peer)}, {ID: retired, Name: "old", Hash: hubHash(old)}}
	h := NewHub(members, nil)
	defer h.Close()
	server := httptest.NewTLSServer(h)
	defer server.Close()
	client := server.Client()
	client.Timeout = time.Second * 10
	request := func(token, path string, raw []byte, want int) []byte {
		t.Helper()
		r, err := http.NewRequest(http.MethodPost, server.URL+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("%s: status=%d want %d err=%v", path, resp.StatusCode, want, err)
		}
		return body
	}
	dir := filepath.Join(t.TempDir(), "vault")
	request(host, "/vaultList", nil, 404)
	if err := h.SetVault(dir); err != nil {
		t.Fatal(err)
	}
	// 模拟整组同时上线。占满的传输槽很快释放时，下一台设备应在本轮读取清单。
	for range cap(h.vaultSlots) {
		h.vaultSlots <- struct{}{}
	}
	time.AfterFunc(100*time.Millisecond, func() { <-h.vaultSlots })
	request(peer, "/vaultList", nil, 200)
	for range cap(h.vaultSlots) - 1 {
		<-h.vaultSlots
	}
	block, err := aes.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	seal := func(content []byte) []byte { return aead.Seal([]byte(vaultMagic), nil, content, nil) }
	batch := seal(bytes.Repeat([]byte("offline backup"), 16000))
	index := seal([]byte("index"))
	revised := seal([]byte("next"))
	file := retired + "-" + hubHash(string(batch)) + ".mdv"
	const put = "/vaultPut?name="
	const get = "/vaultGet?name="
	request(old, put+file, batch, 204)
	request(old, put+file, batch, 204)
	request(old, put+file, index, 400)
	request(old, put+retired+".index", index, 204)
	request(peer, put+other+".index", index, 204)
	request(peer, put+other+".index", revised, 204)
	want := int64(len(batch) + len(index) + len(revised))
	if used, limit := h.VaultUsage(); used != want || limit != DefaultVaultLimit {
		t.Fatalf("重复块或替换索引计量有误，已用 %d，上限 %d", used, limit)
	}
	if err := h.ConfigureVault(dir, want); err != nil {
		t.Fatal(err)
	}
	request(old, put+file, batch, 204)
	request(peer, put+other+".index", revised, 204)
	request(host, put+id+".index", index, 507)
	request(peer, put+other+".index", batch, 507)
	if used, limit := h.VaultUsage(); used != want || limit != want {
		t.Fatal("重复上传或超过上限的请求改变了已用容量")
	}
	request(peer, put+retired+".index", revised, 403)
	request(peer, put+file, batch, 403)
	request(host, put+id+".index", bytes.Repeat([]byte("plaintext"), 8), 400)
	request(peer, put+other+".index", make([]byte, vaultMaxSize+1), 413)
	request(host, put+"../"+id+".index", index, 400)
	request(host, get+"%2e%2e%2f"+file, nil, 400)
	request(host, get+"secret.txt", nil, 400)
	request(host, "/vaultDelete?name="+file, nil, 404)
	request(rand.Text(), get+file, nil, 401)
	if err := h.Revoke(retired); err != nil {
		t.Fatal(err)
	}
	request(old, get+file, nil, 401)
	if !bytes.Equal(request(peer, get+file, nil, 200), batch) || !bytes.Equal(request(host, get+other+".index", nil, 200), revised) {
		t.Fatal("密文未完整保留")
	}
	before, err := os.ReadDir(dir)
	if err != nil || len(before) != 3 {
		t.Fatal("保留了不完整的备份文件", err)
	}
	outside := filepath.Join(t.TempDir(), "foreign")
	if err := os.WriteFile(outside, index, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, id+".index")); err == nil {
		request(host, get+id+".index", nil, 404)
	}
	var names []string
	if json.Unmarshal(request(peer, "/vaultList", nil, 200), &names) != nil || len(names) != 2 || !slices.Contains(names, other+".index") || !slices.Contains(names, retired+".index") {
		t.Fatal("索引受无效文件影响或丢失旧设备")
	}
	if err := h.SetVault(""); err != nil {
		t.Fatal(err)
	}
	request(peer, get+file, nil, 404)
	var roster Roster
	if json.Unmarshal(request(peer, "/list", nil, 200), &roster) != nil || roster.StorageEnabled || len(roster.Peers) != 2 {
		t.Fatal("停止托管后应继续允许注册成员查看设备")
	}
	if err := h.SetVault(dir); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(request(host, get+file, nil, 200), batch) {
		t.Fatal("重新启用后密文不可用")
	}
	if used, limit := h.VaultUsage(); used != want || limit != DefaultVaultLimit {
		t.Fatal("重新启用后未准确统计保留的密文")
	}
}
