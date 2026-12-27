package backend

import (
	"errors"
	"slices"
	"strings"
)

type relayScope struct {
	origins                                          map[string]string
	folders                                          projectFolders
	members                                          []string
	project                                          string
	projects, conversations, loose, marks, proposals []M
	all, scope, byStamp                              map[string]M
	ids                                              string
}

func loadRelayScope(tx *Store, req M) (*relayScope, error) {
	return readRelayScope(tx, req, false)
}

func readRelayScope(tx *Store, req M, projectOnly bool) (*relayScope, error) {
	folders, err := loadProjectFolders(tx)
	if err != nil {
		return nil, err
	}
	origins, err := folders.sharedConversations(tx)
	if err != nil {
		return nil, err
	}
	fields := "c.id,c.platform,c.workspace_cwd cwd,l.project linked,c.external_id LIKE 'memodock-exchange-%' imported"
	if !projectOnly {
		fields += ",c.title,c.url,c.tags_json tags"
	}
	rows, err := tx.Query("SELECT " + fields + " FROM conversations c LEFT JOIN relay_links l ON l.conversation_id=c.id ORDER BY c.updated_at DESC,c.id")
	if err != nil {
		return nil, err
	}
	s := &relayScope{folders: folders, origins: origins, project: folders.root(str(req["project"])), all: map[string]M{}, scope: map[string]M{}, byStamp: map[string]M{}, projects: []M{}, conversations: []M{}, loose: []M{}}
	counts := map[string]int{}
	order := []string{}
	for _, c := range rows {
		id := str(c["id"])
		folder := pickText(memoryProject(c), origins[id])
		origins[id] = folder
		project := folders.root(folder)
		if projectOnly && (project != s.project || project == "") {
			continue
		}
		c["project"] = project
		c["imported"] = truth(c["imported"])
		c["manual"] = memoryRoot(str(c["cwd"])) == "" && str(c["linked"]) != ""
		delete(c, "cwd")
		delete(c, "linked")
		s.all[str(c["id"])] = c
		if project == "" {
			s.loose = append(s.loose, c)
			continue
		}
		if counts[project] == 0 {
			order = append(order, project)
		}
		counts[project]++
	}
	// 主目录本身暂时没有对话时，仍保留管理目录和解除关联的入口。
	if !projectOnly && folders != nil {
		// 只有多目录会话时，仍可从项目列表选择主目录，再明确关联其他成员。
		paths, err := tx.Query("SELECT DISTINCT folder FROM conversation_folders UNION SELECT project folder FROM project_folders")
		if err != nil {
			return nil, err
		}
		var empty []string
		for _, row := range paths {
			p := folders.root(str(row["folder"]))
			if !contextProject(p) {
				continue
			}
			if _, ok := counts[p]; !ok {
				counts[p] = 0
				empty = append(empty, p)
			}
		}
		slices.Sort(empty)
		order = append(order, empty...)
	}
	for _, p := range order {
		s.projects = append(s.projects, M{"key": p, "count": counts[p]})
	}
	if focus := str(req["focusId"]); focus != "" && req["type"] == "read" {
		row, err := tx.One("SELECT conversation_id FROM messages WHERE id=?", focus)
		if err != nil {
			return nil, err
		}
		if project := str(s.all[str(row["conversation_id"])]["project"]); project != "" {
			s.project = project
		}
	}
	if s.project == "" && len(order) > 0 {
		s.project = order[0]
	}
	ids := []string{}
	for _, c := range rows {
		if s.project != "" && c["project"] == s.project {
			id := str(c["id"])
			s.scope[id] = c
			ids = append(ids, id)
			s.conversations = append(s.conversations, c)
		}
	}
	s.ids = jsonText(ids)
	s.members = folders.members(s.project)
	where := " WHERE project IN (SELECT value FROM json_each(?)) AND conversation_id IN (SELECT value FROM json_each(?))"
	s.marks, err = tx.Query("SELECT project,conversation_id conversationId,message_id id,stamp,kind,summary,retired_by retiredBy,changed_at changedAt FROM relay_marks"+where+" ORDER BY changed_at DESC,stamp", jsonText(s.members), s.ids)
	if err != nil {
		return nil, err
	}
	stale := func(m M) bool { return s.origins[str(m["conversationId"])] != m["project"] }
	s.marks = slices.DeleteFunc(s.marks, stale)
	for _, m := range s.marks {
		s.byStamp[str(m["stamp"])] = m
	}
	s.proposals, err = tx.Query("SELECT project,conversation_id conversationId,id,message_id messageId,stamp,kind,summary,created_at createdAt FROM relay_proposals"+where+" ORDER BY created_at DESC", jsonText(s.members), s.ids)
	s.proposals = slices.DeleteFunc(s.proposals, stale)
	return s, err
}

func (s *relayScope) original(tx *Store, id string) (M, error) {
	row, err := tx.One(relaySelect+" WHERE m.id=?", s.project, id)
	if err != nil {
		return nil, err
	}
	if s.scope[str(row["conversationId"])] == nil {
		return nil, nil
	}
	return row, nil
}
func (s *relayScope) validate(tx *Store, ref M) (M, M, error) {
	row, err := s.original(tx, str(ref["id"]))
	if err != nil {
		return nil, nil, err
	}
	if row == nil || memoryStamp(row) != ref["stamp"] {
		return nil, nil, errors.New("原文已变化或不属于当前项目，请刷新后重选")
	}
	mark := s.byStamp[str(ref["stamp"])]
	if mark == nil {
		mark = M{"id": row["id"], "stamp": ref["stamp"], "kind": "note", "summary": "", "retiredBy": "", "changedAt": ""}
	}
	return row, mark, nil
}

func writeRelay(tx *Store, req M) (bool, error) {
	project := str(req["project"])
	if project == "" || memoryRoot(project) != project {
		return false, errors.New("请先选择项目目录")
	}
	s, err := loadRelayScope(tx, req)
	if err != nil {
		return false, err
	}
	project = s.project
	ts := now()
	const insert = "INSERT INTO relay_marks VALUES (?,?,?,?,?,?,?,?)"
	switch str(req["type"]) {
	case "attach", "detach":
		id := str(req["conversationId"])
		c := s.all[id]
		if req["type"] == "attach" {
			if c == nil || c["project"] != "" {
				return false, errors.New("此对话已有工作目录或关联已变化，请刷新")
			}
			return false, tx.Exec("INSERT INTO relay_links VALUES (?,?)", id, project)
		}
		if c == nil || !truth(c["manual"]) || c["project"] != project {
			return false, errors.New("此对话已有工作目录或关联已变化，请刷新")
		}
		if err = tx.Exec("DELETE FROM personal_rules WHERE project=? AND message_id IN (SELECT id FROM messages WHERE conversation_id=?)", s.origins[id], id); err != nil {
			return false, err
		}
		if err = tx.Exec("DELETE FROM relay_links WHERE conversation_id=?", id); err != nil {
			return false, err
		}
		return len(s.conversations) == 1, tx.Exec("DELETE FROM relay_cursor WHERE conversation_id=?", id)
	case "confirmRules":
		rules := maps(req["rules"])
		if len(rules) == 0 || len(rules) > 40 {
			return false, errors.New("请选择1至40条用户要求")
		}
		existing, pending := map[string]bool{}, map[string]bool{}
		for _, mark := range s.marks {
			existing[str(mark["summary"])] = true
		}
		for _, p := range s.proposals {
			pending[str(p["stamp"])] = true
		}
		for _, ref := range rules {
			row, mark, err := s.validate(tx, ref)
			if err != nil {
				return false, err
			}
			if err := s.fillEntries(tx, []M{row}); err != nil {
				return false, err
			}
			suggestion := suggestMemory(row, texts(row["files"]))
			summary := str(ref["summary"])
			if row["role"] != "user" || mark["changedAt"] != "" || suggestion["kind"] != "rule" || suggestion["summary"] != summary || existing[summary] || pending[str(ref["stamp"])] {
				return false, errors.New("建议已变化或存在其他候选，请刷新后核对")
			}
			if err = tx.Exec(insert, s.origins[str(row["conversationId"])], ref["stamp"], row["conversationId"], row["id"], "rule", summary, "", ts); err != nil {
				return false, err
			}
			existing[summary] = true
		}
	case "review":
		ids := texts(req["ids"])
		if len(ids) == 0 || len(ids) > 100 {
			return false, errors.New("请选择1至100条候选")
		}
		pending := map[string]M{}
		for _, p := range s.proposals {
			pending[str(p["id"])] = p
		}
		seen := map[string]bool{}
		for _, id := range ids {
			p := pending[id]
			if p == nil {
				return false, errors.New("候选已处理，请刷新")
			}
			if truth(req["approve"]) {
				row, mark, err := s.validate(tx, M{"id": p["messageId"], "stamp": p["stamp"]})
				if err != nil {
					return false, err
				}
				stamp := str(p["stamp"])
				if mark["changedAt"] != "" || seen[stamp] {
					return false, errors.New("该原文已有标记或候选冲突，请逐条核对")
				}
				summary := str(p["summary"])
				if len(ids) == 1 && req["summary"] != nil {
					summary = strings.TrimSpace(str(req["summary"]))
				}
				if summary == "" || memoryLen(summary) > 2000 {
					return false, errors.New("请检查记忆摘要")
				}
				summary, _ = maskSecrets(summary)
				if err = tx.Exec(insert, p["project"], stamp, row["conversationId"], row["id"], p["kind"], summary, "", ts); err != nil {
					return false, err
				}
				seen[stamp] = true
			}
			if err = tx.Exec("DELETE FROM relay_proposals WHERE id=? AND project=?", id, p["project"]); err != nil {
				return false, err
			}
		}
	case "mark", "retire":
		row, mark, err := s.validate(tx, obj(req["ref"]))
		if err != nil {
			return false, err
		}
		project = s.origins[str(row["conversationId"])]
		if req["type"] == "mark" {
			summary, valid := req["summary"].(string)
			if memoryLabels[str(req["kind"])] == "" || !valid || memoryLen(summary) > 2000 {
				return false, errors.New("请检查记忆类型及摘要长度")
			}
			mark["kind"] = req["kind"]
			mark["summary"], _ = maskSecrets(strings.TrimSpace(summary))
		} else {
			mark["retiredBy"] = ""
			if req["replacement"] != nil {
				_, next, err := s.validate(tx, obj(req["replacement"]))
				if err != nil {
					return false, err
				}
				if next["retiredBy"] != "" || next["stamp"] == mark["stamp"] || next["kind"] != "decision" || mark["kind"] != "decision" {
					return false, errors.New("请选择另一条有效决定")
				}
				mark["retiredBy"] = next["stamp"]
			}
		}
		if err = tx.Exec("DELETE FROM personal_rules WHERE project=? AND message_id=?", project, row["id"]); err != nil {
			return false, err
		}
		if mark["kind"] == "note" && mark["summary"] == "" && mark["retiredBy"] == "" {
			// 忘掉主动保存的摘要时，同一原话不应立即被自动装载。
			if err = tx.Exec("INSERT OR IGNORE INTO project_hidden(project,item) VALUES(?,?)", project, itemKey(project, str(row["id"]), str(row["content"]))); err != nil {
				return false, err
			}
			return false, tx.Exec("DELETE FROM relay_marks WHERE project=? AND stamp=?", project, mark["stamp"])
		}
		return false, tx.Exec(insert+" ON CONFLICT(project,stamp) DO UPDATE SET kind=excluded.kind,summary=excluded.summary,retired_by=excluded.retired_by,changed_at=excluded.changed_at", project, mark["stamp"], row["conversationId"], row["id"], mark["kind"], mark["summary"], mark["retiredBy"], ts)
	case "save":
		refs := maps(req["refs"])
		goal, valid := req["goal"].(string)
		if len(refs) == 0 || len(refs) > 40 || !valid || memoryLen(goal) > 1000 {
			return false, errors.New("请选择1至40条原文，目标不超过1000字")
		}
		goal, _ = maskSecrets(strings.TrimSpace(goal))
		if err = tx.Exec("INSERT INTO relay_progress(project,goal,created_at) VALUES (?,?,?)", project, goal, ts); err != nil {
			return false, err
		}
		id, err := tx.One("SELECT last_insert_rowid() id")
		if err != nil {
			return false, err
		}
		for _, ref := range refs {
			_, mark, err := s.validate(tx, ref)
			if err != nil {
				return false, err
			}
			if mark["retiredBy"] != "" {
				return false, errors.New("已替代的决定不能加入接力")
			}
			if err = tx.Exec("INSERT INTO relay_items VALUES (?,?,?,?)", id["id"], ref["id"], ref["stamp"], mark["kind"]); err != nil {
				return false, err
			}
		}
		// 用已看到的消息序号记录进度，晚到的旧对话也属于增量。
		return false, tx.Exec(`INSERT OR REPLACE INTO relay_cursor SELECT ?, c.id, COALESCE(MAX(m.seq),-1) FROM conversations c LEFT JOIN messages m ON m.conversation_id=c.id WHERE c.id IN (SELECT value FROM json_each(?)) GROUP BY c.id`, project, s.ids)
	default:
		return false, errors.New("未知的接力请求")
	}
	return false, nil
}
