package backend

import "testing"

func TestAttachmentKeepsRelayEvidence(t *testing.T) {
	s := newStoreFixture(t)
	r := NewMemory(s)
	project := t.TempDir()
	const when = "2026-12-18T04:00:00Z"
	original := []M{
		collectMessage("a", "user", "第一版", "", when),
		collectMessage("b", "user", "第二版", "", when),
		collectMessage("c", "assistant", "原始答复", "", when),
	}
	input := M{"externalId": "test", "platform": "antigravity", "workspaceCwd": project, "messages": original, "sourceKind": "agent_collector"}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	result, err := s.Upsert(input)
	check(err)
	id := str(result["id"])
	load := func(req M) M {
		t.Helper()
		req["project"] = project
		v, err := r.Relay(t.Context(), req, nil)
		check(err)
		return v
	}
	old, err := s.Conversation(id)
	check(err)
	msgs := maps(old["messages"])
	for _, m := range msgs[:2] {
		m["stamp"] = memoryStamp(m)
		load(M{"type": "mark", "ref": m, "kind": "decision", "summary": m["content"]})
	}
	load(M{"type": "retire", "ref": msgs[0], "replacement": msgs[1]})
	load(M{"type": "save", "refs": []M{msgs[1]}, "goal": "保留进度"})
	propose := func(seq int) string {
		t.Helper()
		p, err := r.ProposeProjectMemory(M{"project": project, "conversationId": id, "seq": seq, "summary": "检查结果", "kind": "skill"})
		check(err)
		return str(p["id"])
	}
	pending := propose(2)
	photo := collectMessage("p", "user", "[图片消息]", "", when)
	photo["attachments"] = []M{{"filename": "a.png", "mimeType": "image/png"}}
	input["messages"] = []M{original[0], photo, original[1], original[2]}
	_, err = s.Upsert(input)
	check(err)
	b := load(M{"type": "read"})
	if len(maps(b["saved"])) != 1 || integer(b["invalid"]) != 0 || propose(3) != pending {
		t.Fatal("接力进度或候选未保留")
	}
	current, err := s.Conversation(id)
	check(err)
	newStamp := memoryStamp(maps(current["messages"])[2])
	row, err := s.One("SELECT retired_by FROM relay_marks WHERE message_id=?", msgs[0]["id"])
	check(err)
	if row["retired_by"] != newStamp {
		t.Fatal("替代决定指向错误的原文")
	}
	for _, item := range maps(b["entries"]) {
		if truth(item["fresh"]) {
			t.Fatal("旧消息误计为增量")
		}
	}
	memories := func() []M {
		result, err := r.ReadProjectMemory(t.Context(), M{"project": project})
		check(err)
		return maps(result["memories"])
	}
	if m := memories(); len(m) != 1 || integer(m[0]["seq"]) != 2 {
		t.Fatal("已确认记忆未随原文移动")
	}
	load(M{"type": "review", "ids": []string{pending}, "approve": true})
	if len(memories()) != 2 {
		t.Fatal("原候选不能继续审核")
	}
	original[1]["content"] = "真正变化的内容"
	_, err = s.Upsert(input)
	check(err)
	if len(memories()) != 1 {
		t.Fatal("原文改变后旧记忆仍生效")
	}
}
