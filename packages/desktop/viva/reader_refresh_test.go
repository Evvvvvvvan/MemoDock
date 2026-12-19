package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
)

type readerResponse struct {
	status int
	body   string
}

func (r readerResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: r.status, Body: io.NopCloser(strings.NewReader(r.body))}, nil
}

func TestReaderReloadErrors(t *testing.T) {
	m := &model{ctx: t.Context(), selected: "chat", readID: 2}
	m.service.APIBaseURL = "http://localhost"
	m.reader.summary = summary{ID: "chat", SyncedAt: "v1"}
	m.prepareReaderDetails()
	d := &continueDraft{goal: "目标", prompt: "手写稿", original: "原稿", editing: true}
	m.reading.panel, m.reading.draft = "continue", d
	for _, response := range []readerResponse{
		{500, `{"error":"本地服务忙"}`}, {503, ""}, {200, `{"id":"chat"`}, {200, `{"id":"other"}`},
	} {
		m.client = &http.Client{Transport: response}
		var conversation detail
		err := m.request(m.ctx, "GET", readerPath("chat"), &conversation)
		m.finishRead(m.readID, "chat", -1, conversation, err)
		if m.reader.ID != "chat" || m.selected != "chat" || m.reading.draft != d || m.reading.panel != "continue" || !d.editing {
			t.Fatalf("暂时读不到同一会话时不应退出编辑：%+v", response)
		}
	}
	m.client = &http.Client{Transport: readerResponse{404, `{"error":"Conversation not found"}`}}
	err := m.request(m.ctx, "GET", readerPath("chat"), &detail{})
	m.finishRead(m.readID-1, "chat", -1, detail{}, err)
	if m.reading.draft != d || m.reader.ID != "chat" {
		t.Fatal("过期的删除响应不应清除新选中会话")
	}
	m.finishRead(m.readID, "chat", -1, detail{}, err)
	if m.selected != "" || m.reader.ID != "" || m.reading.draft != nil || m.reading.panel != "" {
		t.Fatal("明确删除的原文不应继续显示或参与续聊")
	}
}

func TestFilteredDraftRefresh(t *testing.T) {
	m := &model{ctx: t.Context(), connected: make(chan struct{}), delivery: new(app.Delivery)}
	m.filter, m.selected = "codex", "older"
	m.reader.summary = summary{ID: m.selected, SyncedAt: "v1"}
	m.prepareReaderDetails()
	m.reading.draft = &continueDraft{mode: 12, original: "自动稿", prompt: "手写稿", draftReady: true}
	m.reading.draft.tab, m.reading.panel = "续聊稿", "continue"
	m.rows = []summary{{ID: "newer"}}
	m.syncReaderSelection(true)
	if m.selected != "older" || m.readID != 1 || m.reading.draft == nil {
		t.Fatal("刷新挤出当前页时应重读原会话")
	}
	m.reader.SyncedAt = "v2"
	m.prepareReaderDetails()
	if m.reading.draft == nil || m.reading.draft.prompt != "手写稿" || m.reading.panel != "continue" {
		t.Fatal("刷新丢失了正在编辑的内容")
	}
	m.syncReaderSelection(false)
	if m.selected != "newer" || m.reading.draft != nil {
		t.Fatal("用户主动切换列表时不应把旧稿带到另一会话")
	}
}

func TestReaderReopenFilteredRow(t *testing.T) {
	m := &model{ctx: t.Context(), connected: make(chan struct{}), delivery: new(app.Delivery), query: "重连"}
	m.reader.summary = summary{ID: "atlas"}
	m.reader.Messages = make([]message, readerPageSize+3)
	m.prepareReader()
	r := &m.reading
	m.searchInside("", false)
	m.readLatest()
	m.openReaderRow(m.reader.ID)
	if !r.searching || r.text != m.query || r.openLatest {
		t.Fatal("回到最新后再选同一行应重新定位列表关键词")
	}
	revision := r.searchRevision
	m.prepareReader()
	m.finishReaderSearch([]int{1, 2})
	m.jumpReader(2)
	m.openReaderRow(m.reader.ID)
	m.prepareReader()
	if r.searchRevision != revision || r.target != 2 {
		t.Fatal("已定位时不应重复查询或退回首个命中")
	}
}

func TestReaderRefreshSearch(t *testing.T) {
	// 请求停在连接就绪前，分开检查重查发起和结果到达后的阅读状态。
	m := &model{ctx: t.Context(), connected: make(chan struct{}), delivery: new(app.Delivery)}
	m.reader.summary = summary{ID: "atlas", SyncedAt: "v1"}
	m.reader.Messages = []message{{ID: "a", Seq: 1}, {ID: "b", Seq: 2}}
	m.prepareReader()
	m.findReader()
	m.searchInside("视角", false)
	m.finishReaderSearch([]int{0, 1})
	m.jumpReader(1)
	r := &m.reading
	r.position.offset = 180
	m.reader.Messages = append([]message{{ID: "earlier"}}, m.reader.Messages...)
	m.reader.SyncedAt = "v2"
	m.prepareReader()
	if r.panel != "find" || r.text != "视角" || !r.searching {
		t.Fatal("同步后应保留查找面板并重查当前对话内的关键词")
	}
	m.finishReaderSearch([]int{1, 2})
	if r.target != 2 || r.start != 2 || r.position.offset != 180 {
		t.Fatal("插入旧消息后应按当前命中的消息标识恢复定位")
	}
	m.reader.SyncedAt = "v3"
	m.prepareReader()
	m.finishReaderSearch([]int{1})
	if r.target != 1 {
		t.Fatal("原消息不再匹配时应回到有效命中")
	}
	m.reader.SyncedAt = "v4"
	m.prepareReader()
	m.focusReader(2)
	m.prepareReader()
	if r.text != "" || r.panel != "" || r.searching || r.target != 2 || r.stopSearch != nil {
		t.Fatal("明确跳转原文后不得重启同步前的检索")
	}
}
