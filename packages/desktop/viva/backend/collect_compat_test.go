package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestZCodeSplitHistory(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	path := filepath.Join(home, ".zcode", "cli", "db", "db.sqlite")
	db := sessionFixtureDB(t, path,
		"CREATE TABLE session(id TEXT PRIMARY KEY,title TEXT,directory TEXT,time_created INTEGER,time_updated INTEGER,time_deleted INTEGER)",
		"CREATE TABLE message(id TEXT PRIMARY KEY,session_id TEXT,time_created INTEGER,data TEXT,sequence INTEGER)",
		"CREATE TABLE part(id TEXT PRIMARY KEY,session_id TEXT,message_id TEXT,data TEXT,sequence INTEGER)",
		"INSERT INTO session VALUES('s','Test','/demo',1711000000000,1711000001000,NULL),('d','Deleted','/hidden',1,2,3)",
		`INSERT INTO message VALUES('b','s',11,'{"role":"user"}',1),('a','s',10,'{"role":"assistant","modelID":"demo"}',2),('x','d',1,'{"role":"user"}',1)`,
		`INSERT INTO part VALUES('2','s','b','{"type":"text","text":"two"}',2),('8','s','b','{"type":"text","text":"one"}',1),
			('3','s','b','{"type":"text","text":"prompt","synthetic":true}',3),('4','s','a','{"type":"tool","text":"skip"}',1),
			('5','s','a','{"type":"reasoning","text":"thought"}',2),('6','s','a','{"type":"text","text":"answer"}',3),
			('7','d','x','{"type":"text","text":"deleted"}',1)`)
	_, stamp, err := collectStat("zcode", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSourceScanMtime(path, stamp, "empty"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{1, 0} {
		report, err := s.Sync("zcode", s.Config())
		if err != nil || report["totalSynced"] != want {
			t.Fatalf("旧缓存重读及重复同步异常 %v %v", report, err)
		}
	}
	detail, err := s.Conversation(StableID("zcode", "zcode-s"))
	rows := maps(detail["messages"])
	if err != nil || detail["model"] != "demo" || len(rows) != 2 || rows[0]["content"] != "one\ntwo" || rows[1]["content"] != "answer" || rows[1]["thinking"] != "thought" {
		t.Fatalf("分表顺序、思考或工具过滤错误 %v %v", detail, err)
	}
	if err := db.Exec(`INSERT INTO message VALUES('c','s',13,'{"role":"user"}',3)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO part VALUES('9','s','c','{"type":"text","text":"follow-up"}',1)`); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSourceScanMtime(path, stamp-500, "synced"); err != nil {
		t.Fatal(err)
	}
	report, err := s.Sync("zcode", s.Config())
	if err != nil || report["totalSynced"] != 1 {
		t.Fatal("新增消息未同步", err, report)
	}
	next, err := s.Conversation(str(detail["id"]))
	now := maps(next["messages"])
	if err != nil || len(now) != 3 || now[0]["id"] != rows[0]["id"] || now[2]["content"] != "follow-up" {
		t.Fatal("追加后原文标识不稳定", err)
	}
	for _, sql := range []string{
		`INSERT INTO session VALUES('valid','Other','/demo',1,2,NULL)`,
		`INSERT INTO message VALUES('e','valid',1,'{"role":"user"}',1)`,
		`INSERT INTO part VALUES('10','valid','e','{"type":"text","text":"other"}',1)`,
		`UPDATE part SET data='{' WHERE id='2'`,
	} {
		if err := db.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetSourceScanMtime(path, stamp-900, "synced"); err != nil {
		t.Fatal(err)
	}
	report, err = s.Sync("zcode", s.Config())
	cache, readErr := s.SourceRecord(path)
	if err != nil || readErr != nil || report["totalSynced"] != 1 || cache["status"] != "partial" {
		t.Fatal("一个损坏会话阻塞了整个库或未报告缺口", err, readErr, report)
	}
	otherID := StableID("zcode", "zcode-valid")
	other, err := s.Conversation(otherID)
	if err != nil || other == nil {
		t.Fatal("正常会话未被收录", err)
	}
	kept, err := s.Conversation(str(detail["id"]))
	if err != nil || maps(kept["messages"])[0]["content"] != "one\ntwo" {
		t.Fatal("不完整的会话覆盖了原归档", err)
	}
	if err := db.Exec(`UPDATE part SET data='{"type":"text","text":"fixed"}' WHERE id='2'`); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSourceScanMtime(path, stamp-1000, "partial"); err != nil {
		t.Fatal(err)
	}
	report, err = s.Sync("zcode", s.Config())
	check, readErr := s.Conversation(otherID)
	if err != nil || readErr != nil || report["totalSynced"] != 1 || check["syncedAt"] != other["syncedAt"] {
		t.Fatal("只修改一条会话不应重写整库", err, readErr, report)
	}
	fixed, err := s.Conversation(str(detail["id"]))
	if err != nil || maps(fixed["messages"])[0]["content"] != "one\nfixed" {
		t.Fatal("同长度的会话修改未同步", err)
	}
}

func TestWorkBuddyTitleRecovery(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	path := filepath.Join(home, ".workbuddy", "projects", "test", "demo.jsonl")
	prefix := `<system-reminder data-role="system">` + strings.Repeat("context ", 30) + "\n</system-reminder>"
	msg := func(id, text string) string {
		return jsonText(M{"type": "message", "role": "user", "id": id, "sessionId": "demo", "content": []M{{"type": "input_text", "text": text}}}) + "\n"
	}
	data := msg("a", prefix) + msg("b", prefix+"\n"+prefix+"\n整理接口文档")
	writeCollectFixture(t, path, []byte(data), 100)
	id := StableID("workbuddy", "demo")
	check := func(title string) {
		t.Helper()
		report, err := s.Sync("workbuddy", s.Config())
		if err != nil {
			t.Fatal(err)
		}
		item, err := s.Conversation(id)
		if err != nil || item["title"] != title || item["preview"] != "整理接口文档" || maps(item["messages"])[0]["content"] != prefix {
			t.Fatalf("标题或原文异常 %v %v %v", err, item["title"], report)
		}
	}
	check("整理接口文档")
	if _, err := s.Update(id, M{"title": collectTitle(prefix, "")}); err != nil {
		t.Fatal(err)
	}
	if err := s.Exec("UPDATE conversations SET preview=? WHERE id=?", storeClip(prefix, 180), id); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".bak"); err != nil {
		t.Fatal(err)
	}
	check("整理接口文档")
	if _, err := s.Update(id, M{"title": "本机改名"}); err != nil {
		t.Fatal(err)
	}
	writeCollectFixture(t, path, []byte(data+msg("c", "新的提问")), 101)
	check("本机改名")
	if name := workBuddyTitle("<system-reminder data-role=", []M{{"role": "user", "content": "标题被截断后的首问"}}); name != "标题被截断后的首问" {
		t.Fatal("截断的系统标题没有跳过", name)
	}
}

func TestWorkBuddyQueryTitle(t *testing.T) {
	for _, tag := range []string{"user_query", "query"} {
		t.Run(tag, func(t *testing.T) {
			home := t.TempDir()
			setFixtureHome(t, home)
			s := newStoreFixture(t)
			body := "检查离线数据与地图"
			envelope := "<" + tag + ">\n" + body + "\n</" + tag + ">"
			raw := "<system-reminder data-role=\"system\">忽略</system-reminder>\n" + envelope
			path := filepath.Join(home, ".workbuddy", "projects", "test", "demo.jsonl")
			line := jsonText(M{"type": "message", "role": "user", "sessionId": "query", "id": "u", "content": raw}) + "\n"
			writeCollectFixture(t, path, []byte(line), 10)
			id := StableID("workbuddy", "query")
			check := func(title string) {
				t.Helper()
				if _, err := s.Sync("workbuddy", s.Config()); err != nil {
					t.Fatal(err)
				}
				c, err := s.Conversation(id)
				if err != nil || c["title"] != title || c["preview"] != body || maps(c["messages"])[0]["content"] != raw {
					t.Fatal("自动标题、预览或原文异常", c["title"], c["preview"], err)
				}
			}
			check(body)
			if err := os.Rename(path, path+".bak"); err != nil {
				t.Fatal(err)
			}
			if err := s.Exec("UPDATE conversations SET title=?,preview=? WHERE id=?", collectTitle(envelope, ""), envelope, id); err != nil {
				t.Fatal(err)
			}
			check(body)
			manual := "<query>手动命名</query>"
			if _, err := s.Update(id, M{"title": manual}); err != nil {
				t.Fatal(err)
			}
			check(manual)
			writeCollectFixture(t, path, []byte(line), 11)
			check(manual)
		})
	}
	if workBuddyTitle("", []M{{"role": "user", "content": "示例 <query>SQL</query>"}}) != "示例 <query>SQL</query>" {
		t.Fatal("不应从普通正文中去掉标签")
	}
}
