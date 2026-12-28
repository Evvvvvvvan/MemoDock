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
