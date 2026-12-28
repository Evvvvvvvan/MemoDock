package backend

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocationMoveAndRestore(t *testing.T) {
	t.Run("device-group", testMoveDeviceGroup)
	home := t.TempDir()
	testMoveAndRestore(t, home, t.TempDir())
}

func testMoveAndRestore(t *testing.T, home, parent string) {
	t.Helper()
	setFixtureHome(t, home)
	v, err := openLocation(home, "")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	old := v.Directory
	s, err := OpenStore(old)
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	id := projectDialog(t, s, project, "road", M{"role": "user", "content": "Atlas is blue", "attachments": []M{{"filename": "说明.txt", "dataUrl": "data:text/plain;base64,aGVsbG8="}}})
	if err = s.rememberSearch(project, "tool", "read_project_memory", "Atlas theme", "empty"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.changeGap(project, questionID("read_project_memory", "Atlas theme"), 1, "teach", "Blue."); err != nil {
		t.Fatal(err)
	}
	service := newService(t.Context(), s, "")
	owner := workAccess{Project: project, Role: "owner", Name: "Atlas"}
	grant, err := service.grantAccess(owner, M{"name": "Reviewer", "role": "reader"})
	if err != nil {
		t.Fatal(err)
	}
	document, err := s.indexDocument(t.Context(), project, "guide.md", "", owner.Name, []byte("Atlas blue route"), false)
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := s.putArtifact(owner, "route.txt", []byte("Atlas map"))
	if err != nil {
		t.Fatal(err)
	}
	backup, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(old, "desktop-layout.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(parent, "新 磁盘")
	if err = os.Mkdir(to, 0700); err != nil {
		t.Fatal(err)
	}
	dst, err := v.Destination(to)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Move(dst); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(old, "memodock.db")); err != nil {
		t.Fatal("原库未保留", err)
	}
	for _, override := range []string{"", old, dst} {
		resolved, e := openLocation(home, override)
		if e != nil || resolved.Directory != dst {
			t.Fatal(override, resolved, e)
		}
		if _, e = resolved.Destination(old); e == nil {
			t.Fatal("不应把新库放入待清理的历史目录")
		}
		resolved.Close()
	}
	db, err := OpenStore(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := 0; i < 2; i++ {
		if i == 1 {
			if _, err = db.Restore(filepath.Base(str(backup["path"]))); err != nil {
				t.Fatal(err)
			}
		}
		chat, e := db.Conversation(id)
		if e != nil || len(maps(chat["messages"])) != 1 {
			t.Fatal(chat, e)
		}
		file := maps(maps(chat["messages"])[0]["attachments"])[0]
		name := str(file["localPath"])
		raw, e := os.ReadFile(name)
		if e != nil || string(raw) != "hello" || filepath.Dir(name) != filepath.Join(dst, "attachments") {
			t.Fatal(name, e)
		}
		result, e := NewMemory(db).projectTool(t.Context(), project, "read_project_memory", M{"query": "Atlas theme"})
		if e != nil || len(maps(obj(result)["memories"])) != 1 {
			t.Fatal(result, e)
		}
		if rows, e := db.knowledgeMatches(project, "route", false); e != nil || len(rows) != 1 || rows[0]["documentId"] != document["id"] {
			t.Fatal("文档索引无法使用", e)
		}
		if file, e := db.getArtifact(owner, str(artifact["id"])); e != nil || file["digest"] != artifact["digest"] {
			t.Fatal("交付物未恢复", e)
		}
		if member, ok := newService(t.Context(), db, "").workPermission(project, str(grant["token"]), false); !ok || member.Role != "reader" {
			t.Fatal("本机授权未跟随目录迁移")
		}
	}
	if err = os.WriteFile(filepath.Join(dst, volumeMarker), []byte("another-volume"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = openLocation(home, ""); !errors.Is(err, errUnavailable) {
		t.Fatal("错误磁盘不能启动空库", err)
	}
}

func TestLocationRefusesConflictingMove(t *testing.T) {
	home := t.TempDir()
	v, err := openLocation(home, "")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	s, err := OpenStore(v.Directory)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	vault := t.TempDir()
	child := filepath.Join(vault, "nested")
	if err = os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(v.Directory, "device-sync.json")
	if err = os.WriteFile(config, []byte(jsonText(vaultConfig{Kind: "folder", Path: vault, Key: make([]byte, 32), ID: strings.Repeat("A", 26)})), 0600); err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{vault, child} {
		if _, e := v.Destination(parent); e == nil {
			t.Fatal("不能将未加密的资料库迁入设备同步目录")
		}
	}
	if _, e := v.Destination(filepath.Dir(vault)); e != nil {
		t.Fatal("同级目录被错误拒绝", e)
	}
	// 设备组可以同时启用直连和网盘备用目录。备用目录同样只允许存放加密对象。
	standby := M{"Kind": "group", "CloudKind": "folder", "Path": vault}
	if err = os.WriteFile(config, []byte(jsonText(standby)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := v.Destination(child); !errors.Is(e, errVaultLocation) {
		t.Fatal("允许将原库迁入设备组备用网盘", e)
	}
	if _, e := v.Destination(filepath.Dir(vault)); e != nil {
		t.Fatal("设备组备用网盘的同级目录被拒绝", e)
	}
	if _, err = v.Destination(filepath.Join(v.Directory, "attachments")); err == nil {
		t.Fatal("递归路径")
	}
	dst, err := v.Destination(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	client, err := openLocation(home, v.Directory)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err = v.Move(dst); !errors.Is(err, errBusyLocation) {
		t.Fatal(err)
	}
	if _, err = os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("并发占用时写入了目标", err)
	}
	if err = os.Mkdir(dst, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Destination(filepath.Dir(dst)); err == nil {
		t.Fatal("接受了已有目标")
	}
	if _, err = os.Stat(filepath.Join(home, locationFile)); !os.IsNotExist(err) {
		t.Fatal("失败后错误切换资料库")
	}
	custom, err := openLocation(home, t.TempDir())
	if err != nil || custom.CanMove() {
		t.Fatal("环境变量目录不应修改默认位置", err)
	}
}

func TestLocationFailedCopyPreservesSource(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	location, err := openLocation(home, "")
	if err != nil {
		t.Fatal(err)
	}
	defer location.Close()
	db, err := OpenStore(location.Directory)
	if err != nil {
		t.Fatal(err)
	}
	projectDialog(t, db, t.TempDir(), "proof", M{"role": "user", "content": "Atlas", "attachments": []M{{"filename": "test.txt", "dataUrl": "data:text/plain;base64,YWJj"}}})
	entry, err := db.One("SELECT local_path FROM attachments")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(str(entry["local_path"]), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	target, err := location.Destination(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = location.Move(target); err == nil {
		t.Fatal("附件摘要错误时不应完成迁移")
	}
	if _, err = os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("目标不应包含不完整的库", err)
	}
	after, err := openLocation(home, "")
	if err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	if after.Directory != location.Directory {
		t.Fatal("原目录已被切换")
	}
}
