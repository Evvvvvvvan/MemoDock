package backend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type auditContextOutput func([]byte) (int, error)

func (f auditContextOutput) Write(b []byte) (int, error) { return f(b) }

// 用客户端入口而非文件属性判断链接指向的会话是否及时更新，以及读取项目上下文期间是否可写。
func TestWindowsArchiveClientActions(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	emit := func(row M) {
		t.Helper()
		raw, e := json.Marshal(row)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("MD27_APP %s", raw)
	}
	t.Run("Hermes", func(t *testing.T) {
		dest := newStoreFixture(t)
		link := hermesDatabase(home)
		original := filepath.Join(filepath.Dir(link), "records.db")
		writer := hermesFixture(t, original)
		if err := os.Symlink(filepath.Base(original), link); err != nil {
			emit(M{"case": "hermes", "symlink": false})
			return
		}
		run := func(sql string) {
			t.Helper()
			if err := writer.Exec(sql); err != nil {
				t.Fatal(err)
			}
		}
		run("PRAGMA wal_autocheckpoint=0")
		run("INSERT INTO sessions(id,source,title,started_at,archived) VALUES('task','cli','Review',1,0)")
		run("INSERT INTO messages(id,session_id,role,content,timestamp) VALUES(1,'task','user','A',2)")
		run("PRAGMA wal_checkpoint(TRUNCATE)")
		originalID := ""
		check := func(stage string, rescan bool) {
			summary, e := dest.syncSources("hermes", dest.Config(), rescan)
			if e != nil {
				t.Fatal(e)
			}
			var warnings, skip int
			for _, result := range maps(summary["results"]) {
				if result["agent"] == "hermes" {
					warnings = len(texts(result["errors"]))
					skip = integer(result["skippedUnchanged"])
				}
			}
			page, e := dest.Search(M{"platform": "hermes"})
			if e != nil {
				t.Fatal(e)
			}
			rows := maps(page["items"])
			row := M{"case": "hermes." + stage, "warnings": warnings, "skipped": skip, "total": len(rows), "symlink": true}
			if len(rows) == 1 {
				id := str(rows[0]["id"])
				if originalID == "" {
					originalID = id
				}
				detail, e := dest.Conversation(id)
				if e != nil {
					t.Fatal(e)
				}
				messages := maps(detail["messages"])
				if len(messages) == 1 {
					row["body"] = messages[0]["content"]
				}
				row["archive"] = rows[0]["sourceArchive"]
				row["sameID"] = originalID == id
			}
			emit(row)
		}
		check("initial", false)
		run("BEGIN IMMEDIATE")
		run("UPDATE sessions SET archived=1")
		run("UPDATE messages SET content='B'")
		run("COMMIT")
		check("ordinary", false)
		check("rescan", true)
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		check("closed", true)
	})
	t.Run("Project", func(t *testing.T) {
		project := t.TempDir()
		source, err := OpenStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		add := func(store *Store, id string) error {
			_, err := store.Upsert(M{"platform": "chatgpt", "externalId": id, "workspaceCwd": project, "title": "Review", "messages": []M{{"role": "user", "content": "Context for " + id}}})
			return err
		}
		if err = add(source, "seed"); err != nil {
			t.Fatal(err)
		}
		if err = source.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			t.Fatal(err)
		}
		if err = source.Close(); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		path := filepath.Join(dir, "memodock.db")
		data, err := os.ReadFile(filepath.Join(source.Dir, "memodock.db"))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) < 20 || data[18] != 2 {
			t.Fatal("未获得已写回的WAL主库")
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		save := func(id string) M {
			store, e := OpenStore(dir)
			stage := "open"
			if e == nil {
				stage = "write"
				e = add(store, id)
				if closeErr := store.Close(); closeErr != nil {
					t.Fatal(closeErr)
				}
			}
			result := M{"ok": e == nil}
			if e != nil {
				result["stage"] = stage
				result["sqliteCode"] = sqliteCode(e)
			}
			return result
		}
		var live M
		err = ProjectCLI(dir, "", []string{project, "context"}, strings.NewReader(""), auditContextOutput(func(b []byte) (int, error) {
			if live == nil {
				live = save("during")
			}
			return len(b), nil
		}))
		if err != nil || live == nil {
			t.Fatal("未得到项目输出", err)
		}
		later := save("released")
		if !truth(later["ok"]) {
			t.Fatal("读取后写入未恢复")
		}
		next, e := OpenSnapshot(dir)
		if e != nil {
			t.Fatal(e)
		}
		defer next.Close()
		row, e := next.One("SELECT count(*) AS n FROM conversations")
		if e != nil {
			t.Fatal(e)
		}
		emit(M{"case": "project", "whileReading": live, "released": later, "total": integer(row["n"])})
	})
}
