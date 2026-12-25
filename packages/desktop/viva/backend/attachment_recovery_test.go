package backend

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func fixtureSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		const privilegeNotHeld = syscall.Errno(1314)
		if runtime.GOOS == "windows" && errors.Is(err, privilegeNotHeld) {
			t.Skip("当前 Windows 账号不可创建符号链接", err)
		}
		t.Fatal(err)
	}
}

func recoveryDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestAttachmentRecoverySurvivesRecollection(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	dir := filepath.Join(home, ".gemini/antigravity/brain/session")
	log := filepath.Join(dir, ".system_generated/logs/transcript.jsonl")
	uploads := filepath.Join(dir, ".user_uploaded")
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	w, err := archive.CreateHeader(&zip.FileHeader{Name: "sample.bin", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(make([]byte, collectFileLimit+1)); err != nil {
		t.Fatal(err)
	}
	if err = archive.Close(); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"资料.zip":  data.Bytes(),
		"报告.html": []byte("<!doctype html><title>离线报告</title>"),
		"演示.mp4":  append([]byte("\x00\x00\x00\x14ftypmp42\x00\x00\x00\x00mp42"), make([]byte, collectFileLimit+1)...),
	}
	var media, refs []M
	for name, file := range files {
		path := filepath.Join(uploads, name)
		writeCollectFixture(t, path, file, 1)
		mime := http.DetectContentType(file)
		if strings.HasSuffix(name, ".mp4") {
			mime = "application/octet-stream"
		}
		refs = append(refs, M{"filename": name, "mimeType": mime})
		media = append(media, M{"uri": path, "mime_type": mime})
	}
	body := "核对 " + filepath.Join(uploads, "资料.zip")
	const stamp = "2026-10-01T00:00:00Z"
	// 模拟旧归档中仍含上传路径的消息，重新采集时只应保留文件名。
	_, err = s.Upsert(M{"sourceKind": "agent_collector", "platform": "antigravity", "externalId": "session", "sourcePath": log,
		"messages": []M{{"externalId": "step-3", "createdAt": stamp, "role": "user", "content": body, "attachments": refs}}})
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Query("SELECT id,filename FROM attachments")
	if err != nil || len(before) != len(files) {
		t.Fatal("占位记录不完整", err)
	}
	for _, a := range before {
		name := str(a["filename"])
		file := files[name]
		if err := s.recoverAttachment(str(a["id"]), filepath.Join(uploads, name), int64(len(file)), recoveryDigest(file)); err != nil {
			t.Fatal(err)
		}
	}
	row := M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "step_index": 3, "created_at": stamp, "content": body, "media": media}
	for _, at := range []int64{10, 20} {
		writeCollectFixture(t, log, []byte(jsonText(row)+"\n"), at)
		n, skipped, gap, err := s.collectOne("antigravity", log, true, nil)
		if n != 1 || skipped || gap || err != nil {
			t.Fatal("未执行完整重采", err)
		}
	}
	updated, err := s.One("SELECT content FROM messages WHERE external_id='step-3'")
	if err != nil || updated["content"] != "核对 资料.zip" {
		t.Fatal("重采时只能将同会话附件路径改为文件名", err)
	}
	for _, a := range before {
		id, name := str(a["id"]), str(a["filename"])
		file := files[name]
		stored, err := s.Attachment(id)
		if err != nil || stored["sha256"] != recoveryDigest(file) || integer(stored["sizeBytes"]) != len(file) {
			t.Fatal("重复同步后补回的附件应保持原标识和内容", err)
		}
		dest := str(stored["localPath"])
		st, err := os.Stat(dest)
		if err != nil || !st.Mode().IsRegular() || st.Size() != int64(len(file)) || (runtime.GOOS != "windows" && st.Mode().Perm() != 0600) {
			t.Fatal("归档原件长度或权限不符", err)
		}
		if name != "报告.html" {
			continue
		}
		if filepath.Ext(dest) != ".bin" || stored["mimeType"] != "text/html" {
			t.Fatal("HTML 原件只应作为惰性二进制文件存储")
		}
		response := httptest.NewRecorder()
		if err := (&service{Store: s}).file(response, httptest.NewRequest("GET", "/api/attachments/"+id, nil), id); err != nil {
			t.Fatal(err)
		}
		h := response.Header()
		if h.Get("Content-Type") != "application/octet-stream" || h.Get("Content-Disposition") != `attachment; filename="attachment.bin"` ||
			h.Get("X-Frame-Options") != "DENY" || h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || !bytes.Equal(response.Body.Bytes(), file) {
			t.Fatal("HTML 只能作为下载返回，不能直接渲染")
		}
	}
}

func TestAttachmentRecoveryChecksBeforeWriting(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := newStoreFixture(t)
	const name = "待补.zip"
	const mime = "application/zip"
	msg := M{"role": "user", "content": "核对", "externalId": "ord-1", "attachments": []M{{"filename": name, "mimeType": mime}}}
	in := M{"sourceKind": "agent_collector", "platform": "codex", "externalId": "session", "messages": []M{msg}}
	if _, err := s.Upsert(in); err != nil {
		t.Fatal(err)
	}
	a, err := s.One("SELECT id,sha256 FROM attachments")
	if err != nil {
		t.Fatal(err)
	}
	id := str(a["id"])
	file := filepath.Join(dir, name)
	other := filepath.Join(dir, "另一个.zip")
	link := filepath.Join(dir, "sub", name)
	if err := os.Mkdir(filepath.Dir(link), 0700); err != nil {
		t.Fatal(err)
	}
	bad := []byte("<html>文件头不符</html>")
	writeCollectFixture(t, file, bad, 1)
	if s.recoverAttachment(id, file, int64(len(bad)), recoveryDigest(bad)) == nil {
		t.Fatal("不应接受伪装的文件")
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	if _, err := archive.Create("test.txt"); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	size, digest := int64(buf.Len()), recoveryDigest(buf.Bytes())
	writeCollectFixture(t, file, buf.Bytes(), 2)
	writeCollectFixture(t, other, buf.Bytes(), 2)
	t.Run("symlink", func(t *testing.T) {
		fixtureSymlink(t, file, link)
		if s.recoverAttachment(id, link, size, digest) == nil {
			t.Fatal("不应接受符号链接")
		}
	})
	if s.recoverAttachment(id, other, size, digest) == nil ||
		s.recoverAttachment(id, file, size+1, digest) == nil || s.recoverAttachment(id, file, size, recoveryDigest(bad)) == nil {
		t.Fatal("必须核对文件名、路径、长度和摘要")
	}
	kept, err := s.Attachment(id)
	if err != nil || truth(kept["localPath"]) {
		t.Fatal("拒绝补全后占位项不应改变", err)
	}
	conflict := filepath.Join(s.Dir, "attachments", digest+".zip")
	writeCollectFixture(t, conflict, bad, 3)
	if _, err := s.recoverSelectedAttachment(id, file); err == nil {
		t.Fatal("归档中已有冲突文件时不能继续写入")
	}
	kept, err = s.Attachment(id)
	if err != nil || truth(kept["localPath"]) || kept["sha256"] != a["sha256"] {
		t.Fatal("原件落盘失败时必须回滚附件索引", err)
	}
	if data, err := os.ReadFile(conflict); err != nil || !bytes.Equal(data, bad) {
		t.Fatal("冲突文件被覆盖", err)
	}
	if err := os.Remove(conflict); err != nil {
		t.Fatal(err)
	}
	selected, err := s.recoverSelectedAttachment(id, file)
	if err != nil || selected["id"] != id || selected["sha256"] != digest || int64(integer(selected["sizeBytes"])) != size {
		t.Fatal("手动选择原件后应返回完整附件信息", err)
	}
	if s.recoverAttachment(id, file, size, digest) == nil {
		t.Fatal("不应覆盖已补全的文件")
	}
	if _, err := s.Upsert(in); err != nil {
		t.Fatal(err)
	}
	restored, err := s.Attachment(id)
	if err != nil || restored["sha256"] != digest || !truth(restored["localPath"]) {
		t.Fatal("Codex 仅提供文件名时应保留原件", err)
	}
}
