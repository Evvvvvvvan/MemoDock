package backend

import (
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
)

// 每个客户端只读一次会话索引。只采纳本机文件 URI，不将部分可解析的目录当成完整工作区。
func (scan *sourceScan) antigravityIndex(roots []string) error {
	scan.workspaces = map[string][]string{}
	for _, root := range roots {
		if isOrcaJournal("antigravity", root) {
			continue
		}
		dir := filepath.Dir(root)
		path := filepath.Join(dir, "conversation_summaries.db")
		if !sourceRegular(path) {
			continue
		}
		db, err := OpenSourceDB(path)
		if err != nil {
			return err
		}
		rows, err := db.Query("SELECT conversation_id,workspace_uris FROM conversation_summaries WHERE app_data_dir=?", filepath.Base(dir))
		if err = errors.Join(err, db.Close()); err != nil {
			return err
		}
		for _, row := range rows {
			id := str(row["conversation_id"])
			var uris []string
			if !filepath.IsLocal(id) || filepath.Base(id) != id || id == "." {
				continue
			}
			if json.Unmarshal([]byte(str(row["workspace_uris"])), &uris) != nil {
				scan.workspaces[filepath.Join(root, id)] = []string{}
				continue
			}
			var folders []string
			for _, raw := range uris {
				u, e := url.Parse(raw)
				if e != nil || u.Scheme != "file" || u.Host != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !contextProject(filepath.Clean(collectFilePath(u.Path))) {
					folders = []string{}
					break
				}
				folders = append(folders, filepath.Clean(collectFilePath(u.Path)))
			}
			slices.Sort(folders)
			scan.workspaces[filepath.Join(root, id)] = slices.Compact(folders)
		}
	}
	return nil
}

func (c *collectChat) workspaceMessage(row M, raw string) {
	if row["source"] == "SYSTEM_SDK" {
		c.folders = append(c.folders, texts(row["workspacePaths"])...)
		for _, match := range collectRoot.FindAllStringSubmatch(raw, -1) {
			c.folders = append(c.folders, match[1])
		}
	}
	for _, match := range collectWorkspace.FindAllStringSubmatch(raw, -1) {
		c.folders = append(c.folders, pickText(match[1], match[2]))
	}
}

// 多目录对话保留完整成员关系。关联或移除目录时重新判断归属，不改动正文。
func (c *collectChat) setWorkspaces(folders []string) {
	c.cwd = ""
	c.folders = memoryUnique(folders)
	slices.Sort(c.folders)
	if len(c.folders) == 1 {
		c.cwd = c.folders[0]
	}
}

func (s *Store) saveWorkspaces(id string, folders []string) error {
	if err := s.Exec("DELETE FROM conversation_folders WHERE conversation_id=?", id); err != nil {
		return err
	}
	if len(folders) == 1 {
		return s.Exec("UPDATE conversations SET workspace_cwd=? WHERE id=? AND workspace_cwd<>?", folders[0], id, folders[0])
	}
	if err := s.Exec("UPDATE conversations SET workspace_cwd='' WHERE id=?", id); err != nil {
		return err
	}
	for _, folder := range folders {
		if err := s.Exec("INSERT INTO conversation_folders(conversation_id,folder) VALUES(?,?)", id, folder); err != nil {
			return err
		}
	}
	return nil
}

func (f projectFolders) sharedConversations(tx *Store) (map[string]string, error) {
	if len(f) == 0 {
		return map[string]string{}, nil
	}
	rows, err := tx.Query("SELECT conversation_id,folder FROM conversation_folders")
	if err != nil {
		return nil, err
	}
	shared := map[string]string{}
	for _, row := range rows {
		id := str(row["conversation_id"])
		project := f.root(str(row["folder"]))
		if prior, ok := shared[id]; ok && prior != project {
			shared[id] = ""
		} else {
			shared[id] = project
		}
	}
	return shared, nil
}

// 目录变更不一定改写正文。只更新仍存在的归档，避免重新导入用户已经删除的对话。
func (s *Store) refreshWorkspaces(index map[string][]string) (map[string]bool, error) {
	if len(index) == 0 {
		return nil, nil
	}
	changed := map[string]bool{}
	err := s.Transaction(func(tx *Store) error {
		rows, err := tx.Query(`SELECT c.id,c.source_path,c.workspace_cwd,
			(SELECT json_group_array(folder) FROM (SELECT folder FROM conversation_folders WHERE conversation_id=c.id ORDER BY folder)) folders
			FROM conversations c WHERE c.platform='antigravity' AND c.source_path<>''`)
		if err != nil {
			return err
		}
		for _, row := range rows {
			folders, ok := index[agConversationDir(str(row["source_path"]))]
			if !ok {
				continue
			}
			cwd, multi := "", "[]"
			if len(folders) == 1 {
				cwd = folders[0]
			} else if len(folders) > 1 {
				multi = memoryJSON(folders)
			}
			if row["workspace_cwd"] == cwd && row["folders"] == multi {
				continue
			}
			if err := tx.saveWorkspaces(str(row["id"]), folders); err != nil {
				return err
			}
			changed[str(row["source_path"])] = true
		}
		return nil
	})
	return changed, err
}

func agConversationDir(path string) string {
	return filepath.Dir(filepath.Dir(agLogsDir(path)))
}
