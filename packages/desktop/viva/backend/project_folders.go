package backend

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// 成员指向主目录，禁止链式合并。原对话、标记、提案仍按来源目录保存。
type projectFolders map[string]string

var errFolderConflict = errors.New("目录已关联或项目已变化，请刷新后重试")
var errFolderPath = errors.New("请选择另一个有效的项目目录，不能选择主目录、用户目录或资料库")

func loadProjectFolders(tx *Store) (projectFolders, error) {
	// 旧版本的只读快照可能还没有关联表，按独立目录处理。
	if tx.Readonly {
		row, err := tx.One("SELECT 1 FROM sqlite_schema WHERE type='table' AND name='project_folders'")
		if err != nil || row == nil {
			return nil, err
		}
	}
	rows, err := tx.Query("SELECT folder,project FROM project_folders")
	if err != nil {
		return nil, err
	}
	folders := projectFolders{}
	for _, row := range rows {
		folders[str(row["folder"])] = str(row["project"])
	}
	return folders, nil
}

func (f projectFolders) root(path string) string {
	if root := f[path]; root != "" {
		return root
	}
	return path
}

func (f projectFolders) members(path string) []string {
	root := f.root(path)
	list := []string{root}
	for folder, owner := range f {
		if owner == root {
			list = append(list, folder)
		}
	}
	slices.Sort(list[1:])
	return list
}

func (f projectFolders) scope(path string) string {
	members := f.members(path)
	if len(members) == 1 {
		return ""
	}
	return hash(jsonText(members))
}

func (s *service) changeFolder(project, folder, expected string, add bool) error {
	if !contextProject(project) || !contextProject(folder) || folder == project {
		return errFolderPath
	}
	if add {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		for _, path := range []string{project, folder} {
			info, err := os.Stat(path)
			if err != nil || !info.IsDir() || path == filepath.Clean(home) || path == filepath.Clean(s.Dir) {
				return errFolderPath
			}
		}
	}
	s.projectMu.Lock()
	defer s.projectMu.Unlock()
	err := s.Transaction(func(tx *Store) error {
		folders, err := loadProjectFolders(tx)
		if err != nil {
			return err
		}
		if folders.root(project) != project || folders.scope(project) != expected {
			return errFolderConflict
		}
		if add {
			if folders.root(folder) != folder || len(folders.members(folder)) != 1 {
				return errFolderConflict
			}
			return tx.Exec("INSERT INTO project_folders(folder,project) VALUES(?,?)", folder, project)
		}
		if folders[folder] != project {
			return errFolderConflict
		}
		return tx.Exec("DELETE FROM project_folders WHERE folder=? AND project=?", folder, project)
	})
	if err == nil {
		s.memory.mu.Lock()
		s.memory.current = nil
		s.memory.search++
		s.memory.mu.Unlock()
	}
	return err
}
