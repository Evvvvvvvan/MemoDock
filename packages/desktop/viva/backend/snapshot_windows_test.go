package backend

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func snapshotBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func leavePendingWAL(t *testing.T, db *Store, path string) {
	t.Helper()
	main, wal := snapshotBytes(t, path), snapshotBytes(t, path+"-wal")
	if len(wal) <= 32 {
		t.Fatal("缺少已提交的 WAL 帧")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{path: main, path + "-wal": wal} {
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWindowsCodexIndexRecovery(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	store := newStoreFixture(t)
	root := filepath.Join(home, ".codex")
	logPath := filepath.Join(root, "sessions", "known.jsonl")
	writeCollectFixture(t, logPath, []byte(`{"type":"session_meta","payload":{"id":"known"}}
{"type":"response_item","timestamp":"2026-06-09T07:00:00Z","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"known"}]}}`), 100)
	path := filepath.Join(root, "state_5.sqlite")
	db := sessionFixtureDB(t, path, "PRAGMA journal_mode=WAL", "CREATE TABLE threads(id TEXT,archived INTEGER,rollout_path TEXT)")
	if err := db.Exec("INSERT INTO threads VALUES('known',1,?)", logPath); err != nil {
		t.Fatal(err)
	}
	check := func(archive *Store, want string, warnings int) {
		t.Helper()
		result, err := archive.syncSources("codex", M{}, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range maps(result["results"]) {
			if item["agent"] == "codex" {
				problems := texts(item["errors"])
				if len(problems) != warnings || warnings > 0 && !strings.Contains(problems[0], "Codex index:") {
					t.Fatal(problems)
				}
			}
		}
		row, err := archive.One("SELECT archive_state FROM source_inventory WHERE agent='codex' AND source_path=?", logPath)
		if err != nil || row["archive_state"] != want {
			t.Fatal(want, row, err)
		}
	}
	check(store, "archived", 0)
	if err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE); PRAGMA wal_autocheckpoint=0; UPDATE threads SET archived=0"); err != nil {
		t.Fatal(err)
	}
	leavePendingWAL(t, db, path)
	check(store, "archived", 1)
	check(newStoreFixture(t), "unknown", 1)
	sessionFixtureDB(t, path, "SELECT * FROM threads")
	check(store, "active", 0)
}

func TestWindowsSnapshotWAL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "memodock.db")
	db := sessionFixtureDB(t, path, "PRAGMA journal_mode=WAL", "CREATE TABLE items(value)", "INSERT INTO items VALUES(1)", "PRAGMA wal_checkpoint(TRUNCATE)", "PRAGMA wal_autocheckpoint=0", "INSERT INTO items VALUES(2)")
	view, err := OpenSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	row, err := view.One("SELECT count(*) AS total FROM items")
	if closeErr := view.Close(); err != nil || closeErr != nil || integer(row["total"]) != 2 {
		t.Fatal(row, err, closeErr)
	}
	leavePendingWAL(t, db, path)
	files := map[string][]byte{path: snapshotBytes(t, path), path + "-wal": snapshotBytes(t, path+"-wal")}
	for _, size := range []int{-1, 0, 128} {
		if size >= 0 {
			files[path+"-shm"] = make([]byte, size)
			if err := os.WriteFile(path+"-shm", files[path+"-shm"], 0600); err != nil {
				t.Fatal(err)
			}
		}
		if snapshot, err := OpenSnapshot(dir); err == nil {
			snapshot.Close()
			t.Errorf("SHM 大小 %d 时应拒读", size)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != len(files) {
			t.Fatal(entries, err)
		}
		for name, data := range files {
			if !bytes.Equal(data, snapshotBytes(t, name)) {
				t.Fatalf("源文件发生变化: %s", name)
			}
		}
	}
}

func TestWindowsColdArchiveSnapshot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "归档 #100%")
	path := filepath.Join(dir, "memodock.db")
	db := sessionFixtureDB(t, path, "PRAGMA journal_mode=WAL", "CREATE TABLE items(value)", "INSERT INTO items VALUES(42)")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	data := snapshotBytes(t, path)
	for range 3 {
		view, err := OpenSnapshot(dir)
		if err != nil {
			t.Fatal(err)
		}
		row, err := view.One("SELECT value FROM items")
		copyDir := view.conn.temporary
		if closeErr := view.Close(); err != nil || closeErr != nil || integer(row["value"]) != 42 {
			t.Fatal(row, err, closeErr)
		}
		if copyDir != "" {
			if _, err := os.Stat(copyDir); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("快照关闭后仍留下临时副本", err)
			}
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || !bytes.Equal(data, snapshotBytes(t, path)) {
		t.Fatal(files, err)
	}
	// 读取一个稳定视图时，桌面和别的进程仍需能向原库追加。
	view, err := OpenSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	db = sessionFixtureDB(t, path, "INSERT INTO items VALUES(43)")
	for connection, want := range map[*Store]int{view: 1, db: 2} {
		row, err := connection.One("SELECT count(*) AS n FROM items")
		if err != nil || integer(row["n"]) != want {
			t.Fatal(row, err)
		}
	}
}

func TestWindowsSnapshotDiskFull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.db")
	if err := os.WriteFile(path, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	var dir string
	_, err := copySourceSnapshot(path, func(dst io.Writer, src io.Reader) (int64, error) {
		dir = filepath.Dir(dst.(*os.File).Name())
		written, err := io.CopyN(dst, src, 1)
		if err != nil {
			t.Fatal(err)
		}
		return written, diskFull
	})
	if dir == "" || !errors.Is(err, diskFull) || !strings.Contains(err.Error(), "临时空间不足") {
		t.Fatal(dir, err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("残留临时副本", err)
	}
}
