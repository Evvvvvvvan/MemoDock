package main

import (
	"encoding/json"
	"memodock/desktop/backend"
	"strings"
	"testing"
)

func TestHandoffNavigation(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	decode := func(value, dst any) {
		t.Helper()
		raw, err := json.Marshal(value)
		check(err)
		check(json.Unmarshal(raw, dst))
	}
	db, err := backend.OpenStore(t.TempDir())
	check(err)
	defer db.Close()

	// 附件在早期提问中，两个关键词直到最后一条才同时出现。
	const filename = "route-test.txt"
	messages := []backend.M{
		{"role": "user", "content": "Atlas的测试说明是txt文件"},
		{"role": "assistant", "content": "需要测试重连"},
		{"role": "user", "content": "步骤见附件", "attachments": []backend.M{
			{"filename": filename, "mimeType": "text/plain", "dataUrl": "data:text/plain;base64,T0s="},
		}},
	}
	for range readerPageSize {
		messages = append(messages, backend.M{"role": "assistant", "content": "测试中"})
	}
	messages = append(messages, backend.M{"role": "assistant", "content": "Atlas 重连完成"})
	data, err := json.Marshal(backend.M{"conversations": []backend.M{
		{"platform": "antigravity", "externalId": "atlas", "messages": messages},
		{"platform": "antigravity", "externalId": "other", "messages": []backend.M{{"role": "user", "content": "另一项任务"}}},
	}})
	check(err)
	counts, err := db.Import("handoff.json", "auto", data)
	check(err)
	if counts["imported"] != 2 {
		t.Fatal(counts)
	}
	load := func(id string) detail {
		t.Helper()
		row, err := db.Conversation(backend.StableID("antigravity", id))
		check(err)
		var d detail
		decode(row, &d)
		return d
	}
	chat := load("atlas")
	for _, tc := range []struct {
		query, field string
		index        int
	}{
		{filename, "attachment", 2},
		{"Atlas 重连", "content", len(messages) - 1},
	} {
		page, err := db.Search(backend.M{"q": tc.query})
		check(err)
		var items []summary
		decode(page["items"], &items)
		if len(items) != 1 || items[0].ID != chat.ID || items[0].MatchedField != tc.field || !strings.Contains(items[0].Snippet, tc.query) {
			t.Fatalf("%q 摘要指向了错误内容 %+v", tc.query, items)
		}
		seqs, err := db.Matches(chat.ID, tc.query)
		check(err)
		if hits := readerHits(chat.Messages, tc.query, seqs); len(hits) != 1 || hits[0] != tc.index {
			t.Fatalf("%q 阅读器定位与摘要不符 %v", tc.query, hits)
		}
	}

	m := &model{reader: chat, selected: chat.ID, pane: "attachments"}
	m.prepareReaderDetails()
	m.readLatest()
	m.reading.draft = &continueDraft{prompt: "手写稿", hideSource: true}
	m.attachQuery, m.attachKind = filename, "doc"
	files, err := db.Attachments(backend.M{"q": m.attachQuery, "kind": m.attachKind})
	check(err)
	decode(files["items"], &m.attachList)
	if len(m.attachList) != 1 || m.attachList[0].LocalPath == "" {
		t.Fatal("未找到导入的附件原件")
	}
	m.locatingAttachment = &m.attachList[0]
	m.finishAttachmentSource(m.locatingAttachment, load("atlas"), nil)
	if d := m.reading.draft; m.reading.target != 2 || m.reading.start != 2 || d == nil || d.prompt != "手写稿" || !d.hideSource {
		t.Fatal("查看附件原文应离开末页并保留同一会话的手写稿和隐私选项")
	}
	m.goBack()
	if m.pane != "attachments" || m.attachQuery != filename || m.attachKind != "doc" {
		t.Fatal("返回时丢失了附件查询或类型")
	}
	m.showLoadedMessage(load("other"), 0)
	if m.reading.target != 0 || m.reading.draft != nil {
		t.Fatal("跳转到另一会话时应隔离草稿")
	}
}
