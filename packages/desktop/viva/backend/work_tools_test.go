package backend

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestWorkToolTraceAndDeliverables(t *testing.T) {
	db := newStoreFixture(t)
	s := newService(t.Context(), db, "")
	a := workAccess{Project: t.TempDir(), Role: "agent", Name: "Codex"}
	team := workAccess{Project: a.Project, Role: "reader", Name: "reader"}
	call := func(who workAccess, name string, fields M, success bool) M {
		t.Helper()
		fields["session"], fields["turn"] = "Atlas", "turn-1"
		res, done := s.workRPC(t.Context(), who, M{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": M{"name": name, "arguments": fields}})
		if done != nil {
			done(true)
		}
		value := obj(res["result"])
		if ok := res["error"] == nil && !truth(value["isError"]); ok != success {
			t.Fatal(name, res)
		}
		if !success {
			return nil
		}
		var body M
		if err := json.Unmarshal([]byte(str(maps(value["content"])[0]["text"])), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	if len(projectTools()) != 6 || len(maps(contract()["tools/list"]["tools"])) != 10 {
		t.Fatal("旧MCP工具列表发生变化")
	}
	call(a, "turn_note", M{"stage": "plan", "note": "Review the Atlas design."}, true)
	call(a, "context_search", M{"query": "Atlas paint"}, true)
	if rows, e := db.gaps(a.Project, "open", 0); e != nil || len(rows) != 1 {
		t.Fatal(rows, e)
	}
	upload := base64.StdEncoding.EncodeToString([]byte("private-bytes"))
	t.Run("device-credentials", func(t *testing.T) {
		invite := "MD3/ZW5kcG9pbnQ/" + strings.Repeat("H", 43) + "/" + strings.Repeat("F", 26)
		for _, token := range []string{invite, "mdwo." + strings.Repeat("a", 64)} {
			if _, err := s.putArtifact(a, "sensitive.txt", []byte(token)); err == nil {
				t.Fatal("交付物中包含完整凭据")
			}
			if _, err := s.indexDocument(t.Context(), a.Project, "sensitive.txt", "", "", []byte(token), false); err == nil {
				t.Fatal("知识库中包含完整凭据")
			}
		}
	})
	first := call(a, "artifact_put", M{"contentBase64": upload, "name": "design.txt"}, true)
	second := call(a, "artifact_put", M{"contentBase64": upload, "name": "design2.txt"}, true)
	if first["id"] != second["id"] {
		t.Fatal("内容重复保存")
	}
	if got := call(a, "artifact_get", M{"id": first["id"]}, true); got["contentBase64"] != upload {
		t.Fatal(got)
	}
	call(a, "artifact_put", M{"contentBase64": upload, "name": "../path.txt"}, false)
	call(team, "artifact_get", M{"id": first["id"]}, false)
	call(team, "artifact_put", M{"name": "x.txt", "contentBase64": upload}, false)
	call(team, "read_project_memory", M{}, false)
	call(team, "context_search", M{"project": a.Project, "query": "Atlas paint"}, false)
	other := a
	other.Project = t.TempDir()
	call(other, "artifact_get", M{"id": first["id"]}, false)
	call(a, "turn_note", M{"stage": "result", "note": "Design uploaded."}, true)
	trace, e := s.trace(a.Project, M{"agent": "Codex", "session": "Atlas", "turn": "turn-1"})
	if e != nil || len(maps(trace["calls"])) != 7 || integer(obj(trace["metrics"])["errors"]) != 1 || strings.Contains(jsonText(trace), upload) {
		t.Fatal(trace, e)
	}
	if len(maps(maps(trace["calls"])[2]["refs"])) != 1 {
		t.Fatal("交付文件引用丢失")
	}
	if e = db.Exec("UPDATE work_calls SET created='2025-01-01'"); e != nil {
		t.Fatal(e)
	}
	if e = db.pruneWork(); e != nil {
		t.Fatal(e)
	}
	if rows, e := db.Query("SELECT call FROM work_refs"); e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
}

func TestWorkUnsharedDuplicates(t *testing.T) {
	s := newService(t.Context(), newStoreFixture(t), "")
	owner := workAccess{Project: t.TempDir(), Role: "owner", Name: "MemoDock"}
	editor := owner
	editor.Role = "editor"
	reader := editor
	reader.Role = "reader"
	for tool, kind := range map[string]string{"knowledge_put": "document", "artifact_put": "artifact"} {
		upload := func(a workAccess, name string, shouldPass bool) M {
			t.Helper()
			args := M{"contentBase64": base64.StdEncoding.EncodeToString([]byte("Same content")), "name": name}
			response, done := s.workRPC(t.Context(), a, M{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": M{"name": tool, "arguments": args}})
			if done != nil {
				done(true)
			}
			result := obj(response["result"])
			if (response["error"] == nil && !truth(result["isError"])) != shouldPass {
				t.Fatal(response)
			}
			if a.team() && strings.Contains(jsonText(response), "private.txt") {
				t.Fatal("重复上传泄露私有文件名")
			}
			if !shouldPass {
				return nil
			}
			var data M
			if e := json.Unmarshal([]byte(str(maps(result["content"])[0]["text"])), &data); e != nil {
				t.Fatal(e)
			}
			return data
		}
		upload(reader, "read-only.txt", false)
		private := upload(owner, "private.txt", true)
		shared := upload(editor, "public.txt", true)
		if private["id"] == shared["id"] || shared["name"] != "public.txt" {
			t.Fatal(private, shared)
		}
		if _, e := s.workAction(t.Context(), owner, "share", M{"type": kind, "id": shared["id"], "enabled": false}); e != nil {
			t.Fatal(e)
		}
		upload(editor, "retry.txt", false)
	}
}
