package backend

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
)

func (b ProjectContext) find(id string) (ContextItem, error) {
	for _, list := range [][]ContextItem{b.Items, b.Review} {
		for _, item := range list {
			if id != "" && item.ID == id {
				return item, nil
			}
		}
	}
	return ContextItem{}, errContextStale
}

// 只有本机的项目页可以允许跨项目复用。分享的是已核对过的规则，改写以后需要再次选择。
func (r *Memory) setContext(ctx context.Context, project, action, id string, enabled bool) error {
	if !contextProject(project) {
		return errContextProject
	}
	return r.store.Transaction(func(tx *Store) error {
		folders, err := loadProjectFolders(tx)
		if err != nil {
			return err
		}
		project = folders.root(project)
		switch action {
		case "automatic":
			return tx.Exec(`INSERT INTO project_options(project,automatic) SELECT value,? FROM json_each(?) WHERE true
				ON CONFLICT(project) DO UPDATE SET automatic=excluded.automatic`, enabled, jsonText(folders.members(project)))
		case "personal":
			return tx.Exec("INSERT INTO project_options(project,personal) VALUES(?,?) ON CONFLICT(project) DO UPDATE SET personal=excluded.personal", project, enabled)
		case "unshare":
			return tx.Exec("DELETE FROM personal_rules WHERE project IN (SELECT value FROM json_each(?))", jsonText(folders.members(project)))
		case "resetHidden":
			return tx.Exec("DELETE FROM project_hidden WHERE project IN (SELECT value FROM json_each(?))", jsonText(folders.members(project)))
		}
		view, err := NewMemory(tx).projectContext(ctx, project, "", true)
		if err != nil {
			return err
		}
		item, err := view.find(id)
		if err != nil {
			return err
		}
		if item.folder == "" {
			return errContextStale
		}
		origin := item.folder
		switch action {
		case "hide":
			if item.Level == "confirmed" || item.Level == "personal" || item.Saved {
				return errContextStale
			}
			return tx.Exec("INSERT OR IGNORE INTO project_hidden(project,item) VALUES(?,?)", origin, itemKey(origin, item.message, item.source))
		case "share":
			if item.Level != "confirmed" || item.Kind != "rule" {
				return errContextStale
			}
			if !enabled {
				return tx.Exec("DELETE FROM personal_rules WHERE project=? AND message_id=?", origin, item.message)
			}
			if highImpact.MatchString(item.Summary) || blockedText(item.Summary) || memoryLen(item.Summary) > 300 || strings.ContainsAny(item.Summary, "<>{}") {
				return errors.New("请只选择简短、无敏感信息的个人偏好")
			}
			return tx.Exec("INSERT INTO personal_rules(project,message_id,approved_hash) VALUES(?,?,?) ON CONFLICT(project,message_id) DO UPDATE SET approved_hash=excluded.approved_hash", origin, item.message, hash(item.Summary))
		case "keep":
			if item.Level != "automatic" {
				return errContextStale
			}
			row, err := tx.One(memoryOriginal+"WHERE m.id=?", item.message)
			if err != nil {
				return err
			}
			if row == nil || str(row["content"]) != item.source {
				return errContextStale
			}
			_, err = writeRelay(tx, M{"type": "mark", "project": project, "ref": M{"id": item.message, "stamp": memoryStamp(row)}, "kind": item.Kind, "summary": item.Summary})
			return err
		}
		return errors.New("未知的记忆操作")
	})
}

func (s *service) contextPanel(ctx context.Context, req M) (any, error) {
	project, action := str(req["project"]), str(req["action"])
	if !contextProject(project) {
		return nil, errContextProject
	}
	switch action {
	case "read":
	case "addFolder", "removeFolder":
		if err := s.changeFolder(project, str(req["folder"]), str(req["scope"]), action == "addFolder"); err != nil {
			return nil, err
		}
	case "entry":
		// 自动项可能早于项目动态的首屏。按当前项目重新定位原文，不依赖页面缓存。
		var row M
		err := s.View(func(tx *Store) error {
			b, e := NewMemory(tx).projectContext(ctx, project, "", true)
			if e != nil {
				return e
			}
			item, e := b.find(str(req["id"]))
			if e != nil || item.Level == "personal" {
				return errContextStale
			}
			scope, e := loadRelayScope(tx, M{"project": project})
			if e != nil {
				return e
			}
			row, e = scope.original(tx, item.message)
			if e != nil {
				return e
			}
			if row == nil || str(row["content"]) != item.source {
				return errContextStale
			}
			if e = scope.fillEntries(tx, []M{row}); e != nil {
				return e
			}
			delete(row, "thinking")
			delete(row, "files")
			return nil
		})
		return row, err
	case "export":
		return s.memory.ExportContext(ctx, project)
	case "import":
		path := str(req["path"])
		if !collectRegular(path) {
			return nil, errMemoryFile
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, exchangeLimit+1))
		if err != nil {
			return nil, err
		}
		return s.memory.ImportContext(project, data)
	case "antigravityHook":
		return s.antigravityHook(project, str(req["scope"]), str(req["path"]), str(req["node"]))
	case "config":
		return s.projectConfig(), nil
	case "grant", "revoke":
		return s.projectAccess(project, action == "grant")
	default:
		if err := s.memory.setContext(ctx, project, action, str(req["id"]), truth(req["enabled"])); err != nil {
			return nil, err
		}
	}
	return s.memory.projectContext(ctx, project, "", true)
}
