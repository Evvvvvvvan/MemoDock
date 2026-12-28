package backend

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkCommands(t *testing.T) {
	project, dir := t.TempDir(), t.TempDir()
	file := filepath.Join(project, "Atlas 指南.md")
	if err := os.WriteFile(file, []byte("# Atlas\nBlue hiking trail"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(body string, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := ProjectCLI(dir, "MemoDock", append([]string{project}, args...), strings.NewReader(body), &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if v := run("", "upload", file, file); strings.Count(v, "\n") != 2 || !strings.Contains(v, `"duplicate":true`) {
		t.Fatal(v)
	}
	if v := run("", "ask", "Blue hiking trail"); !strings.Contains(v, `"refs":[1]`) || !strings.Contains(v, "Atlas 指南.md") {
		t.Fatal(v)
	}
	run("", "ask", "MissingYellowStone")
	if v := run("", "gaps"); !strings.Contains(v, "MissingYellowStone") {
		t.Fatal(v)
	}
	var reply M
	list := `{"jsonrpc":"2.0","id":7,"method":"tools/list"}` + "\n"
	for op, count := range map[string]int{"stdio": 6, "work-stdio": 14} {
		out := run(list, op)
		if json.Unmarshal([]byte(out), &reply) != nil || len(maps(obj(reply["result"])["tools"])) != count || strings.Contains(out, "sync_and_stats") {
			t.Fatal(op, out)
		}
	}
	out := run(`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"context_search","arguments":{"query":"Blue hiking","session":"atlas","turn":"7"}}}`+"\n", "work-stdio")
	if !strings.Contains(out, "Atlas 指南.md") {
		t.Fatal(out)
	}
	var sink bytes.Buffer
	if e := ProjectCLI(dir, "MemoDock", []string{project, "extract"}, strings.NewReader(""), &sink); e == nil || sink.Len() != 0 {
		t.Fatal("未授权提炼")
	}
}
