package backend

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const mediaTestPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
const mediaTestGIF = "R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=="

func TestCollectMediaCodexArchive(t *testing.T) {
	header := "# Files mentioned by the user:\n\n## 截图 一.png: /fixture/截图 一.png\nImage attachment: true\n## samplearchive.zip: /fixture/samplearchive.zip\n## samplearchive.zip: /fixture/samplearchive.zip\n## fake.txt: /fixture/other.txt\n## web.txt: https://example.invalid/web.txt\n\n## My request:\n核对附件"
	image := M{"type": "input_image", "image_url": "data:image/png;base64," + mediaTestPNG}
	content := []M{
		{"type": "input_text", "text": header},
		{"type": "input_text", "text": `<image name="[Image #1]" path="/fixture/截图 一.png">`},
		image, image,
		{"type": "input_text", "text": "</image>"},
		{"type": "input_text", "text": `<image path="/fixture/second.gif">`},
		{"type": "input_image", "image_url": "data:image/gif;base64," + mediaTestGIF},
	}
	data := jsonText(M{"type": "response_item", "ordinal": 15, "payload": M{"type": "message", "role": "user", "content": content}}) + "\n" +
		jsonText(M{"type": "response_item", "ordinal": 16, "payload": M{"type": "message", "role": "assistant", "id": "answer", "content": []M{{"type": "output_text", "text": "结论"}}}})
	c := collectChat{agent: "codex"}
	if !c.codex([]byte(data)) || c.bad || len(c.messages) != 2 {
		t.Fatal("采集破坏了原消息顺序")
	}
	first := c.messages[0]
	if first["content"] != "核对附件" || first["externalId"] != "ord-15" || c.messages[1]["externalId"] != "answer" || c.messages[1]["attachments"] != nil {
		t.Fatal("附件混入正文或污染下一条消息")
	}
	files := maps(first["attachments"])
	if len(files) != 3 || files[0]["filename"] != "截图 一.png" || files[0]["dataUrl"] != image["image_url"] || files[2]["filename"] != "second.gif" {
		t.Fatal("多图、同名清单和重复块合并有误")
	}
	if f := files[1]; len(f) != 2 || f["filename"] != "samplearchive.zip" || f["mimeType"] != "application/zip" || strings.Contains(jsonText(files), "/fixture") {
		t.Fatal("文件清单应仅保留显示名和类型")
	}
	s := newStoreFixture(t)
	record := M{"platform": "codex", "externalId": "media", "sourceKind": "agent_collector", "messages": c.messages}
	for range 2 {
		if _, err := s.Upsert(record); err != nil {
			t.Fatal(err)
		}
	}
	hits, err := s.Matches(StableID("codex", "media"), "samplearchive")
	if err != nil || !slices.Equal(hits, []int{0}) {
		t.Fatal("附件搜索未定位到原消息", hits, err)
	}
	stored, err := os.ReadDir(filepath.Join(s.Dir, "attachments"))
	if err != nil || len(stored) != 2 {
		t.Fatal("只有两张内嵌图片应落盘", err)
	}
}

func TestCollectMediaCodexScope(t *testing.T) {
	body := "引用样例\n# Files mentioned by the user:\n## example.zip: /fixture/example.zip\n## My request:\n示例"
	valid := M{"type": "input_image", "image_url": "data:image/png;base64," + mediaTestPNG}
	message := func(id string, blocks ...M) string {
		return jsonText(M{"type": "response_item", "payload": M{"type": "message", "role": "user", "id": id, "content": blocks}}) + "\n"
	}
	data := message("plain", M{"type": "input_text", "text": body}) +
		message("single", valid) +
		message("named", M{"type": "input_text", "text": "# Files mentioned by the user:\r\n## shot.png: /fixture/shot.png\r\n## My request:\r\n查看"}, valid) +
		message("bad", M{"type": "input_text", "text": "保留原文"}, M{"type": "input_image", "image_url": "file:///fixture/test.png"}, M{"type": "input_image", "image_url": "https://example.invalid/file.png"}, M{"type": "input_image", "image_url": "data:image/png;base64,%%%"}) +
		jsonText(M{"type": "response_item", "payload": M{"type": "function_call_output", "content": []M{valid}}})
	c := collectChat{agent: "codex"}
	c.codex([]byte(data))
	if c.bad || len(c.messages) != 4 || c.messages[0]["content"] != body || c.messages[0]["attachments"] != nil || c.messages[3]["content"] != "保留原文" || c.messages[3]["attachments"] != nil {
		t.Fatal("普通路径、工具输出或损坏附件不应生效")
	}
	named := maps(c.messages[2]["attachments"])
	if c.messages[1]["content"] != "[图片消息]" || len(maps(c.messages[1]["attachments"])) != 1 || len(named) != 1 || named[0]["filename"] != "shot.png" || named[0]["dataUrl"] != valid["image_url"] {
		t.Fatal("纯图或无 image 标签的文件清单未关联到消息")
	}
}

func TestCollectMediaClaude(t *testing.T) {
	image := M{"type": "image", "source": M{"type": "base64", "media_type": "image/png", "data": mediaTestPNG}}
	pdf := M{"type": "document", "title": "/fixture/文档", "source": M{"type": "base64", "media_type": "application/pdf", "data": base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n%%EOF"))}}
	lines := []M{
		{"type": "user", "isMeta": true, "message": M{"content": []M{image}}},
		{"type": "user", "isSidechain": true, "message": M{"content": []M{image}}},
		{"type": "user", "message": M{"content": []M{{"type": "tool_result", "content": []M{image}}}}},
		{"type": "user", "uuid": "first", "message": M{"content": []M{{"type": "text", "text": "检查"}, image, pdf, pdf}}},
		{"type": "assistant", "message": M{"id": "stream", "content": []M{{"type": "thinking", "thinking": "思考"}}}},
		{"type": "assistant", "uuid": "reply", "message": M{"id": "stream", "content": []M{{"type": "text", "text": "答复"}}}},
		{"type": "user", "uuid": "picture", "message": M{"content": []M{image}}},
		{"type": "user", "uuid": "document", "message": M{"content": []M{pdf}}},
	}
	var data strings.Builder
	for _, line := range lines {
		data.WriteString(jsonText(line) + "\n")
	}
	c := collectChat{agent: "claude_code"}
	c.claude([]byte(data.String()))
	if c.bad || len(c.messages) != 4 || c.messages[0]["externalId"] != "first" || c.messages[0]["content"] != "检查" || c.messages[1]["externalId"] != "reply" || c.messages[1]["thinking"] != "思考" {
		t.Fatal("Claude 消息定位或思考内容变化")
	}
	files := maps(c.messages[0]["attachments"])
	if len(files) != 2 || files[0]["mimeType"] != "image/png" || files[1]["filename"] != "文档.pdf" || files[1]["mimeType"] != "application/pdf" || c.messages[2]["content"] != "[图片消息]" || c.messages[3]["content"] != "[附件消息]" {
		t.Fatal("Claude 结构化图片或文档采集异常")
	}
}

func TestCollectMediaValidationAndLimits(t *testing.T) {
	var m collectMedia
	for _, bad := range []string{"data:image/svg+xml;base64,PHN2Zy8+", "data:image/jpeg;base64," + mediaTestPNG, "data:image/png;base64,", "data:image/png;base64,PGh0bWw+"} {
		m.codexImage("fake.png", bad)
	}
	m.claudeBlock(M{"type": "image", "source": M{"type": "url", "media_type": "image/png", "data": mediaTestPNG}})
	m.claudeBlock(M{"type": "document", "source": M{"type": "base64", "media_type": "application/pdf", "data": mediaTestPNG}})
	if len(m.files) != 0 {
		t.Fatal("伪装附件不能进入归档")
	}
	text := base64.StdEncoding.EncodeToString([]byte("一份文本"))
	m.inline("report.md", "text/plain", text)
	m.inline("report.md", "text/markdown", text)
	if len(m.files) != 1 {
		t.Fatal("同名同内容的不同类型声明会产生重复的归档 ID")
	}
	m = collectMedia{}
	m.size = collectMessageLimit - 1
	m.inline("x.png", "image/png", mediaTestPNG)
	if len(m.files) != 0 {
		t.Fatal("超出消息预算的附件被保留")
	}
	m = collectMedia{}
	for i := range collectFileCount + 1 {
		m.inline(`C:\fixture\`+strconv.Itoa(i)+".png", "image/png", mediaTestPNG)
	}
	if len(m.files) != collectFileCount || m.files[0]["filename"] != "0.png" || collectFilename("bad\u202epng.txt") != "" {
		t.Fatal("数量限制或文件名过滤失效")
	}
}
