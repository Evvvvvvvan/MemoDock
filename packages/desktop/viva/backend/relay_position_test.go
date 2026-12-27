package backend

import (
	"slices"
	"testing"
)

func TestWebHistoryKeepsRelayEvidence(t *testing.T) {
	s := newStoreFixture(t)
	r := NewMemory(s)
	project := t.TempDir()
	var turns []M
	for i, text := range []string{"问题一", "回答一", "问题二", "回答二", "原话", "决定", "补充", "依据"} {
		turns = append(turns, M{"role": []string{"user", "assistant"}[i%2], "content": text})
	}
	sync := func(visible []M) []M {
		t.Helper()
		res, err := s.Upsert(M{"externalId": "thread", "platform": "gemini", "sourceKind": "web_dom", "workspaceCwd": project, "messages": visible})
		if err != nil {
			t.Fatal(err)
		}
		detail, err := s.Conversation(str(res["id"]))
		if err != nil {
			t.Fatal(err)
		}
		return maps(detail["messages"])
	}
	load := func(req M) M {
		t.Helper()
		req["project"] = project
		b, err := r.Relay(t.Context(), req, nil)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := slices.Clone(turns[4:])
	first[2] = M{"role": "user", "content": "补充", "thinking": "补充的依据", "attachments": []M{{"filename": "proof.txt"}}}
	ref := sync(first)[1]
	ref["stamp"] = memoryStamp(ref)
	load(M{"type": "mark", "ref": ref, "kind": "decision", "summary": "决定"})
	load(M{"type": "save", "refs": []M{ref}, "goal": "保留进度"})
	var numbered []M
	for i, name := range []string{"u1", "a1", "u2", "a2", "u3", "a3", "u4", "a4"} {
		numbered = append(numbered, M{"role": turns[i]["role"], "content": turns[i]["content"], "externalId": name})
	}
	for _, visible := range [][]M{numbered[2:6], turns[:4], numbered, turns} {
		sync(visible)
		b := load(M{"type": "read"})
		if integer(b["invalid"]) != 0 || len(maps(b["saved"])) != 1 {
			t.Fatal("补齐历史后标记或进度已失效")
		}
		for _, entry := range maps(b["entries"]) {
			if truth(entry["fresh"]) {
				t.Fatal("旧消息误计为增量")
			}
		}
	}
	all := sync(turns)
	for i, msg := range all {
		if msg["externalId"] != numbered[i]["externalId"] {
			t.Fatal("编号暂时缺失时，网页原始编号没有保留")
		}
	}
	if res, err := r.ReadProjectMemory(t.Context(), M{"project": project}); err != nil || len(maps(res["memories"])) != 1 || integer(maps(res["memories"])[0]["seq"]) != 5 {
		t.Fatal("项目记忆没有跟随原文", err)
	}
	other := all[6]
	other["stamp"] = memoryStamp(other)
	load(M{"type": "mark", "ref": other, "kind": "fact", "summary": "补充"})
	turns[5]["content"] = "实际改写的决定"
	tail := sync(turns)[6]
	if tail["id"] != other["id"] || tail["thinking"] != "补充的依据" || len(maps(tail["attachments"])) != 1 {
		t.Fatal("中间原话改写后，未改写的后续原话丢失了引用、思考或附件")
	}
	if res, err := r.ReadProjectMemory(t.Context(), M{"project": project}); err != nil || len(maps(res["memories"])) != 1 || integer(maps(res["memories"])[0]["seq"]) != 6 {
		t.Fatal("只有实际改写的标记应当失效", err)
	}
}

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
