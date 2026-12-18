package backend

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/jpeg"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func agentPhoto(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestCollectAntigravityUploads(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	session := filepath.Join(home, ".gemini/antigravity/brain/session")
	log := filepath.Join(session, ".system_generated/logs/transcript.jsonl")
	root := filepath.Join(session, ".user_uploaded")
	pic := filepath.Join(root, "截图.png")
	doc := filepath.Join(root, "说明 文档.md")
	writeCollectFixture(t, pic, agentPhoto(t), 2)
	writeCollectFixture(t, doc, []byte("# 本地资料"), 2)
	upload := func(uri, mime string) M { return M{"uri": uri, "mime_type": mime} }
	image := upload(pic, "image/png")
	rows := []M{
		{"type": "USER_INPUT", "source": "USER_EXPLICIT", "content": "检查 " + pic, "media": []M{image}},
		{"type": "USER_INPUT", "source": "SYSTEM_SDK", "content": "排除", "media": []M{image}},
		{"type": "USER_INPUT", "source": "USER_EXPLICIT", "content": "\uFFFC", "media": []M{image}},
		{"type": "PLANNER_RESPONSE", "source": "MODEL", "content": "答复", "media": []M{image}},
		{"type": "USER_INPUT", "source": "USER_EXPLICIT", "step_index": 16, "media": []M{upload((&url.URL{Scheme: "file", Path: doc}).String(), "text/markdown")}},
	}
	var data []byte
	for _, row := range rows {
		data = append(data, []byte(jsonText(row)+"\n")...)
	}
	writeCollectFixture(t, log, data, 3)
	writeCollectFixture(t, filepath.Join(filepath.Dir(log), "transcript_full.jsonl"), data, 3)
	c := collectChat{agent: "antigravity", path: log}
	if err := c.antigravity(data); err != nil || len(c.messages) != 4 {
		t.Fatal("显式用户附件消息未完整保留", err)
	}
	for i, id := range []string{"step-0", "step-media-2", "step-1", "step-16"} {
		if c.messages[i]["externalId"] != id {
			t.Fatalf("第 %d 条消息标识变化", i)
		}
	}
	if strings.Contains(jsonText(c.messages), home) || c.messages[1]["content"] != "[图片消息]" || c.messages[3]["content"] != "[附件消息]" || c.messages[2]["attachments"] != nil {
		t.Fatal("路径、工具来源过滤或纯附件占位错误")
	}
	for i, mime := range map[int]string{0: "image/jpeg", 1: "image/jpeg", 3: "text/markdown"} {
		files := maps(c.messages[i]["attachments"])
		if len(files) != 1 || files[0]["mimeType"] != mime || !strings.HasPrefix(str(files[0]["dataUrl"]), "data:"+mime+";base64,") {
			t.Fatalf("第 %d 条未根据原件识别格式", i)
		}
	}
	s := newStoreFixture(t)
	for range 2 {
		if _, err := s.Sync("antigravity", nil); err != nil {
			t.Fatal(err)
		}
	}
	rec, err := s.One("SELECT COUNT(*) AS n,COUNT(DISTINCT sha256) AS stored FROM attachments WHERE local_path<>''")
	if err != nil || integer(rec["n"]) != 3 || integer(rec["stored"]) != 2 {
		t.Fatal("归档后附件未按内容复用或缺失", err)
	}
}

func TestCollectAntigravityUntrustedMedia(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	brain := filepath.Join(home, ".gemini/antigravity/brain")
	log := filepath.Join(brain, "current/.system_generated/logs/transcript.jsonl")
	root := filepath.Join(brain, "current/.user_uploaded")
	writeCollectFixture(t, log, []byte("{}"), 1)
	pic, peer := filepath.Join(root, "a.jpg"), filepath.Join(brain, "peer/.user_uploaded/b.jpg")
	writeCollectFixture(t, pic, agentPhoto(t), 1)
	writeCollectFixture(t, peer, agentPhoto(t), 1)
	link := filepath.Join(root, "alias.jpg")
	if err := os.Symlink(peer, link); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(root, "bad.jpg")
	writeCollectFixture(t, bad, []byte("<html>只做缺失标记</html>"), 1)
	large := filepath.Join(root, "large.jpg")
	writeCollectFixture(t, large, agentPhoto(t), 1)
	if err := os.Truncate(large, collectFileLimit+1); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{peer, link, large, bad, root + "/../.user_uploaded/a.jpg", "file://remote/" + strings.TrimPrefix(filepath.ToSlash(pic), "/"), "https://example.invalid/a.jpg", filepath.Join(root, "missing.jpg")} {
		var media collectMedia
		media.antigravityUpload(log, "", M{"uri": path, "mime_type": "image/jpeg"})
		if len(media.files) != 1 || len(media.files[0]) != 2 || media.files[0]["dataUrl"] != nil || strings.Contains(jsonText(media.files), home) {
			t.Fatal("不安全或不可读的原件只能保留名称和类型")
		}
	}
	if err := os.Rename(root, root+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root+"-moved", root); err != nil {
		t.Fatal(err)
	}
	var media collectMedia
	media.antigravityUpload(log, "", M{"uri": pic, "mime_type": "image/jpeg"})
	if len(media.files) != 1 || media.files[0]["dataUrl"] != nil {
		t.Fatal("不能读取符号链接目录")
	}
}

func TestCollectUploadDocumentType(t *testing.T) {
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for _, name := range []string{"[Content_Types].xml", "xl/workbook.xml"} {
		if _, err := archive.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if collectDocumentType("表格.xlsx", buf.Bytes()) != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		collectDocumentType("资料.zip", buf.Bytes()) != "application/zip" || collectDocumentType("错误.docx", buf.Bytes()) != "" ||
		collectDocumentType("错误.md", []byte("<html>")) != "" || collectDocumentType("网页.html", []byte("<html>")) != "" {
		t.Fatal("文档后缀与文件签名必须匹配")
	}
}

func TestCollectDSHUserUploads(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	log := filepath.Join(home, ".dsh/sessions/partition/main/session.v4.jsonl")
	pic := agentPhoto(t)
	sum := sha256.Sum256(pic)
	digest := hex.EncodeToString(sum[:])
	object := filepath.Join(home, ".dsh/attachments/v1/objects", digest[:2], digest)
	writeCollectFixture(t, object, pic, 1)
	attachment := M{"attachmentId": "sha256:" + digest, "mediaType": "image/jpeg", "bytes": len(pic), "name": "local/截图.jpg"}
	block := M{"type": "image", "attachment": attachment}
	rows := []M{
		{"type": "session", "version": 4, "id": "main"},
		{"type": "user/message", "surfaceOp": "append", "seq": 0, "data": M{"source": M{"kind": "user"}, "id": "first", "content": []M{block}}},
		{"type": "tool/result", "surfaceOp": "append", "seq": 1, "data": M{"content": []M{block}}},
		{"type": "user/message", "surfaceOp": "append", "seq": 2, "data": M{"source": M{"kind": "system"}, "content": []M{block}}},
		{"type": "user/message", "surfaceOp": "append", "seq": 3, "data": M{"source": M{"kind": "user"}, "content": []M{{"type": "text", "text": "请检查"}, block}}},
	}
	var data []byte
	for _, row := range rows {
		data = append(data, []byte(jsonText(row)+"\n")...)
	}
	writeCollectFixture(t, log, data, 2)
	check := func(valid bool) {
		t.Helper()
		c := collectChat{path: log}
		if err := c.dsh(data); err != nil || c.bad || len(c.messages) != 2 || c.messages[0]["externalId"] != "first" || c.messages[1]["externalId"] != "dsh-u-3" {
			t.Fatal("DSH 图片消息身份或来源错误", err)
		}
		for _, msg := range c.messages {
			files := maps(msg["attachments"])
			if len(files) != 1 || files[0]["filename"] != "截图.jpg" || (files[0]["dataUrl"] != nil) != valid {
				t.Fatal("DSH 附件内容与摘要不一致")
			}
		}
	}
	check(true)
	for _, tt := range []struct {
		session, mime string
		delta         int
		valid         bool
	}{
		{"main", "image/jpeg", 0, true},
		{"other", "image/jpeg", 0, false},
		{"main", "image/png", 0, false},
		{"main", "image/jpeg", 1, false},
	} {
		var media collectMedia
		media.dshUpload(log, tt.session, "image", M{
			"attachmentId": "sha256:" + digest, "mediaType": tt.mime, "bytes": float64(len(pic) + tt.delta), "name": "截图.html",
		})
		if len(media.files) != 1 || (media.files[0]["dataUrl"] != nil) != tt.valid || tt.valid && media.files[0]["filename"] != "截图.jpg" {
			t.Fatal("DSH 原件必须校验会话、长度和文件头，图片不能沿用危险扩展名")
		}
	}
	pic[len(pic)-1] ^= 1
	writeCollectFixture(t, object, pic, 3)
	check(false)
}
