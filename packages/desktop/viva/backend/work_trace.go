package backend

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const traceSchema = `
  CREATE TABLE IF NOT EXISTS work_calls(
    id INTEGER PRIMARY KEY, project TEXT NOT NULL, agent TEXT NOT NULL, session TEXT NOT NULL, turn TEXT NOT NULL,
    tool TEXT NOT NULL, detail TEXT NOT NULL, status TEXT NOT NULL, quality TEXT NOT NULL, elapsed INTEGER NOT NULL,
    hits INTEGER NOT NULL, tokens INTEGER NOT NULL, baseline INTEGER NOT NULL, created TEXT NOT NULL
  );
  CREATE INDEX IF NOT EXISTS work_calls_recent ON work_calls(project,created DESC);
  CREATE INDEX IF NOT EXISTS work_calls_turn ON work_calls(project,session,turn,id);
  CREATE TABLE IF NOT EXISTS work_refs(
    call INTEGER NOT NULL REFERENCES work_calls(id) ON DELETE CASCADE,
    position INTEGER NOT NULL, source TEXT NOT NULL, item TEXT NOT NULL, part INTEGER NOT NULL,
    PRIMARY KEY(call,position)
  );
`

func workLabel(value string) string {
	v := strings.TrimSpace(value)
	if !memoryMatch(`^[\p{L}\p{N}._ -]{1,80}$`, v) {
		return ""
	}
	if _, n := maskSecrets(v); n != 0 {
		return ""
	}
	return v
}

func (s *Store) recordCall(project, agent, tool string, args M, data any, elapsed time.Duration, callErr error) error {
	detail := safeQuestion(str(args["query"]))
	res := obj(data)
	items := maps(res["items"])
	if tool == "read_project_memory" || tool == "archive.read_project_memory" {
		items = maps(res["memories"])
	}
	quality := str(res["quality"])
	status := "ok"
	tokens, baseline := 0, 0
	if callErr != nil {
		status = "error"
		detail = ""
		items = nil
		quality = ""
	} else {
		switch tool {
		case "turn_note":
			detail = str(args["note"])
			status = str(args["stage"])
		case "read_project_memory", "archive.read_project_memory", "search_project_evidence":
			if detail != "" {
				quality = "empty"
				if len(items) > 0 {
					quality = "hit"
				}
			}
		case "get_project_context", "get_project_changes":
			context, _ := data.(ProjectContext)
			for _, item := range context.Items {
				if item.Level != "personal" && item.ConversationID != "" {
					items = append(items, M{"source": "memory", "conversationId": item.ConversationID, "seq": item.Seq})
				}
			}
		case "get_project_source":
			items = []M{res}
		case "knowledge_chunk":
			items = []M{{"source": "knowledge", "documentId": res["documentId"], "part": res["part"]}}
		case "knowledge_put":
			items = []M{{"source": "knowledge", "documentId": res["id"], "part": 1}}
		case "artifact_put", "artifact_get":
			items = []M{{"source": "artifact", "documentId": res["id"]}}
		case "propose_project_memory", "archive.propose_project_memory":
			items = []M{{"source": "proposal", "conversationId": args["conversationId"], "seq": args["seq"]}}
		}
		if quality != "" {
			tokens = EstimateTokens(jsonText(items))
			baseline = integer(res["candidateTokens"])
		}
	}
	session, turn := workLabel(str(args["session"])), workLabel(str(args["turn"]))
	who := workLabel(agent)
	if who == "" {
		who = "mcp"
	}
	// 仅保留本次交付的引用，不保存整份参数、结果、文件内容或思考过程。
	return s.Transaction(func(tx *Store) error {
		if err := tx.Exec(`INSERT INTO work_calls(project,agent,session,turn,tool,detail,status,quality,elapsed,hits,tokens,baseline,created)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, project, who, session, turn, tool, detail, status, quality, elapsed.Milliseconds(), len(items), tokens, baseline, now()); err != nil {
			return err
		}
		row, e := tx.One("SELECT last_insert_rowid() id")
		if e != nil {
			return e
		}
		for i, item := range items {
			source := str(item["source"])
			if source == "" {
				source = "conversation"
				if tool == "read_project_memory" || tool == "archive.read_project_memory" {
					source = "memory"
				}
			}
			id, seq := str(item["conversationId"]), integer(item["seq"])
			if id == "" {
				id, seq = str(item["documentId"]), integer(item["part"])
			}
			if id == "" {
				continue
			}
			if e = tx.Exec("INSERT INTO work_refs VALUES(?,?,?,?,?)", row["id"], i+1, source, id, seq); e != nil {
				return e
			}
		}
		if quality != "" && detail != "" && str(args["source"]) == "" && str(args["kind"]) == "" && str(args["platform"]) == "" {
			return tx.rememberSearch(project, who, tool, detail, quality)
		}
		return nil
	})
}

// 只记录已经写出响应的请求，客户端断开时不计入命中或缺口。
func (s *service) projectReceipt(project, caller, tool string, input M, result any, start time.Time, callErr error) func(bool) {
	return func(ok bool) {
		if !ok {
			return
		}
		if err := s.recordCall(project, caller, tool, input, result, time.Since(start), callErr); err != nil {
			fmt.Fprintln(os.Stderr, "项目取用记录写入失败", err)
		}
	}
}

func (s *Store) trace(project string, args M) (M, error) {
	since := iso(time.Now().AddDate(0, 0, -memoryLimit(args["days"], 7, 1, 90)))
	where := "project=? AND created>=?"
	params := []any{project, since}
	for _, key := range []string{"agent", "session", "turn"} {
		if val := str(args[key]); val != "" {
			if workLabel(val) == "" {
				return nil, errors.New("请检查记录筛选项")
			}
			where += " AND " + key + "=?"
			params = append(params, val)
		}
	}
	result := M{}
	err := s.View(func(tx *Store) error {
		metrics, e := tx.One(`SELECT count(*) calls,coalesce(sum(status='error'),0) errors,coalesce(sum(quality<>''),0) searches,
			coalesce(sum(quality='hit'),0) hits,coalesce(sum(quality='empty'),0) empty,coalesce(sum(quality='weak'),0) weak,
			coalesce(round(avg(elapsed)),0) avgMs,coalesce(sum(tokens),0) tokens,coalesce(sum(max(0,baseline-tokens)),0) avoided
			FROM work_calls WHERE `+where, params...)
		if e != nil {
			return e
		}
		byAgent, e := tx.Query("SELECT agent,count(*) calls,sum(tokens) tokens,sum(quality='hit') hits FROM work_calls WHERE "+where+" GROUP BY agent ORDER BY calls DESC LIMIT 50", params...)
		if e != nil {
			return e
		}
		rows, e := tx.Query(`SELECT id,agent,tool,session,turn,detail,status,quality,elapsed,hits,tokens,baseline,created FROM work_calls WHERE `+where+
			" ORDER BY id DESC LIMIT 50 OFFSET ?", append(params, max(0, integer(args["offset"])))...)
		if e != nil {
			return e
		}
		ids := []int{}
		index := map[int]M{}
		for _, row := range rows {
			id := integer(row["id"])
			ids = append(ids, id)
			index[id] = row
			row["refs"] = []M{}
		}
		refs, e := tx.Query("SELECT call,position,source,item,part FROM work_refs WHERE call IN (SELECT value FROM json_each(?)) ORDER BY call,position", jsonText(ids))
		if e != nil {
			return e
		}
		for _, ref := range refs {
			row := index[integer(ref["call"])]
			row["refs"] = append(maps(row["refs"]), ref)
		}
		result = M{"metrics": metrics, "agents": byAgent, "calls": rows}
		return nil
	})
	return result, err
}

func (s *Store) pruneWork() error {
	cutoff := iso(time.Now().AddDate(0, 0, -90))
	for _, statement := range []string{"DELETE FROM work_calls WHERE created<?", "DELETE FROM work_gaps WHERE updated<?", "DELETE FROM work_asks WHERE asked<?"} {
		if err := s.Exec(statement, cutoff); err != nil {
			return err
		}
	}
	return nil
}
