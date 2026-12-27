package backend

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// 两段问题不同、回答相同，观察旧回答的附件和已确认标记是否被带到新问题上。
func TestWindowsControlNameReuse(t *testing.T) {
	for _, name := range []string{"stable", "fallback", "upgrade", "downgrade", "renumber", "none"} {
		s := newStoreFixture(t)
		r := NewMemory(s)
		project := t.TempDir()
		syncWindow := func(start, end int) M {
			t.Helper()
			var messages []M
			for i := start; i < end; i++ {
				role := []string{"user", "assistant"}[i%2]
				row := M{"role": role, "content": fmt.Sprintf("Fixture message %d with a distinct detail that persists on scroll.", i)}
				switch {
				case name == "stable" || name == "upgrade" && start != 0 || name == "downgrade" && start == 0:
					row["externalId"] = fmt.Sprintf("id-%d", i)
				case name == "renumber":
					row["externalId"] = fmt.Sprintf("conversation-turn-%d", i-start)
				case name != "none":
					row["externalId"] = "response-" + role
				}
				if i%2 == 1 {
					row["content"] = "OK"
				}
				if start == 0 && i == 1 {
					row["attachments"] = []M{{"filename": fmt.Sprintf("file-%d.txt", i), "mimeType": "text/plain", "dataUrl": "data:text/plain;base64,YWJj"}}
					row["thinking"] = "only-for-a"
				}
				messages = append(messages, row)
			}
			v, e := s.Upsert(M{"platform": "chatgpt", "externalId": "archive-" + name, "workspaceCwd": project, "sourceKind": "web_dom", "title": "QA", "messages": messages})
			if e != nil {
				t.Fatal(e)
			}
			conv, e := s.Conversation(str(v["id"]))
			if e != nil {
				t.Fatal(e)
			}
			return conv
		}
		load := func(input M) M {
			t.Helper()
			input["project"] = project
			result, err := r.Relay(t.Context(), input, nil)
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
		seed := syncWindow(0, 2)
		if integer(seed["messageCount"]) != 2 || integer(seed["attachmentCount"]) != 1 {
			t.Fatal("原始样本不完整")
		}
		old := maps(seed["messages"])
		ref := old[1]
		ref["stamp"] = memoryStamp(ref)
		load(M{"type": "mark", "ref": ref, "kind": "decision", "summary": "approved sample"})
		load(M{"type": "save", "refs": []M{ref}, "goal": "QA"})
		initial := load(M{"type": "read"})
		if integer(initial["invalid"]) != 0 || len(maps(initial["saved"])) != 1 {
			t.Fatal("原始标记失效")
		}
		detail := syncWindow(2, 4)
		current := load(M{"type": "read"})
		bytes, thoughts := 0, 0
		for _, msg := range maps(detail["messages"]) {
			for _, file := range maps(msg["attachments"]) {
				if data, err := os.ReadFile(str(file["localPath"])); err == nil {
					bytes += len(data)
				}
			}
			if str(msg["thinking"]) != "" {
				thoughts++
			}
		}
		refreshed, e := s.Search(M{"q": "Fixture message 0 with a distinct detail"})
		if e != nil {
			t.Fatal(e)
		}
		mem, e := r.ReadProjectMemory(t.Context(), M{"project": project})
		if e != nil {
			t.Fatal(e)
		}
		result := M{"memory": len(maps(mem["memories"])), "case": name, "messages": integer(detail["messageCount"]), "files": integer(detail["attachmentCount"]), "bytes": bytes, "thoughts": thoughts, "invalid": integer(current["invalid"]), "saved": len(maps(current["saved"])), "firstSearch": integer(refreshed["total"])}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("MD27_ALIAS %s", data)
	}
}
