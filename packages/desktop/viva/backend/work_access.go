package backend

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type workGrant struct {
	workAccess
	ID      string    `json:"id"`
	Digest  string    `json:"digest,omitempty"`
	Expires time.Time `json:"expires"`
}

type workSessions struct {
	sync.Mutex
	owners  map[string]workGrant
	running map[string]context.CancelFunc
	models  map[string]*modelRun
	jobs    sync.WaitGroup
}

func (s *service) owner(project string, life time.Duration) (string, error) {
	if !contextProject(project) {
		return "", errContextProject
	}
	folders, e := loadProjectFolders(s.Store)
	if e != nil {
		return "", e
	}
	if folders.root(project) != project {
		return "", errFolderConflict
	}
	token := "mdwo." + recallRandom(32)
	s.work.Lock()
	defer s.work.Unlock()
	if s.work.owners == nil {
		s.work.owners = map[string]workGrant{}
	}
	for key, session := range s.work.owners {
		if time.Now().After(session.Expires) {
			delete(s.work.owners, key)
		}
	}
	s.work.owners[hash(token)] = workGrant{workAccess: workAccess{project, "owner", "MemoDock", folders.scope(project)}, Expires: time.Now().Add(life)}
	return token, nil
}

func (s *service) workURL(project string) (string, error) {
	token, e := s.owner(project, time.Minute)
	if e != nil {
		return "", e
	}
	s.work.Lock()
	entry := s.work.owners[hash(token)]
	entry.ID = "once"
	s.work.owners[hash(token)] = entry
	s.work.Unlock()
	return fmt.Sprintf("http://127.0.0.1:%d/work/#%s", s.port, token), nil
}

// 长期访问凭据仅保存摘要，按项目和目录集合授权，不将授权放入数据库或跨设备同步。
func (s *service) workMembers(project string) string {
	return filepath.Join(s.Dir, "work-members", StableID("project", project))
}

func (s *service) grantAccess(owner workAccess, args M) (M, error) {
	label, role := workLabel(str(args["name"])), str(args["role"])
	if owner.Role != "owner" || label == "" || role != "agent" && role != "reader" && role != "editor" {
		return nil, errWorkDenied
	}
	id := recallRandom(12)
	token := "mdw1." + StableID("project", owner.Project) + "." + id + "." + recallRandom(32)
	g := workGrant{workAccess: workAccess{owner.Project, role, label, owner.Scope}, ID: id, Digest: hash(token), Expires: time.Now().AddDate(0, 0, memoryLimit(args["days"], 30, 1, 365))}
	dir := s.workMembers(owner.Project)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	if e := writeAtomic(filepath.Join(dir, id), []byte(jsonText(g))); e != nil {
		return nil, e
	}
	return M{"id": id, "token": token, "name": label, "role": role, "expires": g.Expires}, nil
}

func (s *service) workMemberList(a workAccess) ([]M, error) {
	dir := s.workMembers(a.Project)
	files, e := os.ReadDir(dir)
	out := []M{}
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil {
		return nil, e
	}
	for _, f := range files {
		if !f.Type().IsRegular() || !memoryMatch("^[0-9a-f]{24}$", f.Name()) {
			continue
		}
		body, e := os.ReadFile(filepath.Join(dir, f.Name()))
		if e != nil {
			return nil, e
		}
		var g workGrant
		if json.Unmarshal(body, &g) != nil || g.Project != a.Project {
			return nil, errWorkDenied
		}
		out = append(out, M{"name": g.Name, "id": f.Name(), "role": g.Role, "expires": g.Expires, "active": time.Now().Before(g.Expires) && g.Scope == a.Scope})
	}
	return out, nil
}

func (s *service) revokeAccess(a workAccess, id string) error {
	if a.Role != "owner" || !memoryMatch("^[0-9a-f]{24}$", id) {
		return errWorkDenied
	}
	e := os.Remove(filepath.Join(s.workMembers(a.Project), id))
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}

func (s *service) workPermission(project, token string, exchange bool) (workAccess, bool) {
	var g workGrant
	switch {
	case strings.HasPrefix(token, "mdwo."):
		key := hash(token)
		s.work.Lock()
		g = s.work.owners[key]
		if g.ID == "once" && exchange {
			delete(s.work.owners, key)
		}
		s.work.Unlock()
		if (g.ID == "once") != exchange || g.Role != "owner" || project != "" && g.Project != project {
			return workAccess{}, false
		}
	case memoryMatch(`^mdw1\.[a-f0-9]{24}\.[a-f0-9]{24}\.[a-f0-9]{64}$`, token) && !exchange:
		parts := strings.Split(token, ".")
		id := parts[2]
		file := readLocalMedia(s.Dir, filepath.Join(s.Dir, "work-members", parts[1], id), 16384)
		if json.Unmarshal(file, &g) != nil || project != "" && g.Project != project || StableID("project", g.Project) != parts[1] || g.ID != id || g.Role != "agent" && g.Role != "reader" && g.Role != "editor" ||
			subtle.ConstantTimeCompare([]byte(g.Digest), []byte(hash(token))) != 1 {
			return workAccess{}, false
		}
	default:
		return workAccess{}, false
	}
	if !time.Now().Before(g.Expires) || !contextProject(g.Project) {
		return workAccess{}, false
	}
	folders, e := loadProjectFolders(s.Store)
	return g.workAccess, e == nil && folders.root(g.Project) == g.Project && folders.scope(g.Project) == g.Scope
}
