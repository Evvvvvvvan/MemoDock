package backend

import (
	"context"
	"errors"
	"strings"
	"time"
)

const workSchema = knowledgeSchema + extractionSchema + traceSchema + artifactSchema + taskSchema + `
  CREATE TABLE IF NOT EXISTS work_gaps (
    project TEXT NOT NULL, id TEXT NOT NULL, question TEXT NOT NULL, tool TEXT NOT NULL,
    quality TEXT NOT NULL, state TEXT NOT NULL, misses INTEGER NOT NULL,
    revision INTEGER NOT NULL, updated TEXT NOT NULL, taught TEXT NOT NULL DEFAULT '',
    PRIMARY KEY(project,id)
  );
  CREATE INDEX IF NOT EXISTS work_gaps_recent ON work_gaps(project,updated DESC);
  CREATE TABLE IF NOT EXISTS work_asks (
    project TEXT NOT NULL, gap TEXT NOT NULL, agent TEXT NOT NULL, asked TEXT NOT NULL,
    FOREIGN KEY(project,gap) REFERENCES work_gaps(project,id) ON DELETE CASCADE
  );
  CREATE INDEX IF NOT EXISTS work_asks_gap ON work_asks(project,gap,asked);
`

// 问题只按空白和大小写合并。相同问题在不同查询入口的检索范围不同。
func questionID(tool, q string) string {
	return StableID("question-"+tool, strings.ToLower(strings.Join(strings.Fields(q), " ")))
}

func safeQuestion(q string) string {
	q = strings.Join(strings.Fields(q), " ")
	if _, n := maskSecrets(q); n != 0 || blockedText(q) || memoryLen(q) > 512 || strings.ContainsAny(q, "\x00`") {
		return ""
	}
	return q
}

func (s *Store) rememberSearch(project, agent, tool, query, quality string) error {
	q := safeQuestion(query)
	if q == "" || !contextProject(project) {
		return nil
	}
	id := questionID(tool, q)
	if quality == "hit" {
		return s.Exec(`UPDATE work_gaps SET state='resolved',updated=?,revision=revision+1
			WHERE project=? AND id=? AND state<>'resolved'`, now(), project, id)
	}
	return s.Transaction(func(tx *Store) error {
		ts := now()
		if err := tx.Exec(`INSERT INTO work_gaps(project,id,question,tool,quality,state,misses,revision,updated)
			VALUES(?,?,?,?,?,'open',1,1,?)
			ON CONFLICT(project,id) DO UPDATE SET quality=excluded.quality,state='open',
				misses=misses+1,revision=revision+1,updated=excluded.updated`, project, id, q, tool, quality, ts); err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO work_asks VALUES(?,?,?,?)", project, id, storeClip(safeQuestion(agent), 64), ts); err != nil {
			return err
		}
		return tx.Exec(`DELETE FROM work_asks WHERE rowid IN (SELECT rowid FROM work_asks
			WHERE project=? AND gap=? ORDER BY asked DESC,rowid DESC LIMIT -1 OFFSET 50)`, project, id)
	})
}

func (s *Store) gaps(project, state string, offset int) ([]M, error) {
	if state == "" {
		state = "open"
	}
	return s.Query(`SELECT id,question,tool,quality,state,misses,revision,updated,
		EXISTS(SELECT 1 FROM relay_marks m WHERE m.project=g.project AND m.conversation_id=g.taught AND retired_by='') taught,
		(SELECT group_concat(DISTINCT agent) FROM work_asks WHERE project=g.project AND gap=g.id) agents
		FROM work_gaps g WHERE project=? AND state=? AND updated>=?
		ORDER BY updated DESC,id LIMIT 50 OFFSET ?`, project, state, iso(time.Now().AddDate(0, 0, -90)), max(0, offset))
}

func (s *Store) changeGap(project, id string, revision int, action, answer string) (M, error) {
	result := M{}
	err := s.Transaction(func(tx *Store) error {
		gap, err := tx.One("SELECT question,state FROM work_gaps WHERE project=? AND id=? AND revision=?", project, id, revision)
		if err != nil {
			return err
		}
		if gap == nil {
			return errContextStale
		}
		state, taught := "open", ""
		switch action {
		case "dismiss":
			state = "dismissed"
		case "restore":
		case "teach":
			answer = strings.TrimSpace(answer)
			summary := str(gap["question"]) + "\n" + answer
			if answer == "" || blockedText(answer) || memoryLen(summary) > 2000 || strings.ContainsRune(answer, 0) {
				return errors.New("请填写无敏感信息的答案，问答合计不超过2000字")
			}
			if _, n := maskSecrets(answer); n != 0 {
				return errors.New("请移除敏感信息")
			}
			// 补记与普通项目事实共用原文、审核和忘记机制，避免检索绕过原文有效性检查。
			source, e := tx.Upsert(M{"platform": "custom", "workspaceCwd": project, "sourceKind": "import",
				"externalId": "memodock-question-" + hash(jsonText([]string{project, id, answer})),
				"title":      "MemoDock · " + storeClip(str(gap["question"]), 80),
				"messages":   []M{{"role": "user", "content": summary}}})
			if e != nil {
				return e
			}
			row, e := tx.One(memoryOriginal+" WHERE c.id=? AND m.seq=0", source["id"])
			if e != nil {
				return e
			}
			if row == nil || row["content"] != summary {
				return errContextStale
			}
			if _, e = writeRelay(tx, M{"type": "mark", "project": project, "kind": "fact", "summary": summary,
				"ref": M{"id": row["id"], "stamp": memoryStamp(row)}}); e != nil {
				return e
			}
			taught, state = str(source["id"]), "taught"
			result["conversationId"] = taught
		default:
			return errors.New("未知的问题操作")
		}
		result["state"] = state
		return tx.Exec(`UPDATE work_gaps SET state=?,taught=coalesce(nullif(?,''),taught),
			revision=revision+1,updated=? WHERE project=? AND id=?`, state, taught, now(), project, id)
	})
	return result, err
}

func (s *service) checkGap(ctx context.Context, project, id string) (M, error) {
	g, err := s.One("SELECT question,tool FROM work_gaps WHERE project=? AND id=?", project, id)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, errContextStale
	}
	q, tool := str(g["question"]), str(g["tool"])
	if tool == "context_search" {
		result, e := s.memory.workSearch(ctx, project, M{"query": q})
		if e == nil && result["quality"] == "hit" {
			e = s.rememberSearch(project, "", tool, q, "hit")
		}
		return M{"count": len(maps(result["items"])), "results": result}, e
	}
	var result any
	if tool == "archive.read_project_memory" {
		result, err = s.memory.ReadProjectMemory(ctx, M{"project": project, "query": q})
	} else {
		result, err = s.memory.projectTool(ctx, project, tool, M{"query": q})
	}
	if err != nil {
		return nil, err
	}
	n := len(maps(obj(result)["memories"])) + len(maps(obj(result)["items"]))
	if n > 0 {
		if err = s.rememberSearch(project, "", tool, q, "hit"); err != nil {
			return nil, err
		}
	}
	return M{"count": n, "results": result}, nil
}
