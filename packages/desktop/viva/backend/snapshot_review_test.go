package backend

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func reviewRead(t *testing.T, path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func reviewWrite(t *testing.T, path string, b []byte) {
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func reviewPath(t *testing.T) string { return filepath.Join(t.TempDir(), "memodock.db") }
func TestWindowsReviewWAL(t *testing.T) {
	src := reviewPath(t)
	sessionFixtureDB(t, src, "PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", "CREATE TABLE events (label TEXT)", "INSERT INTO events VALUES('checkpoint')", "PRAGMA wal_checkpoint(TRUNCATE)", "INSERT INTO events VALUES('live')")
	main := reviewRead(t, src)
	wal := reviewRead(t, src+"-wal")
	if len(wal) <= 32 || main[18] != 2 {
		t.Fatal("WAL fixture missing")
	}
	for _, name := range []string{"live", "cold", "emptyWal", "shmOnly", "missingIndex", "emptyIndex", "coldSecondRead"} {
		t.Run(name, func(t *testing.T) {
			input := src
			if name != "live" {
				input = reviewPath(t)
				reviewWrite(t, input, main)
				switch name {
				case "emptyWal":
					reviewWrite(t, input+"-wal", nil)
				case "shmOnly":
					reviewWrite(t, input+"-shm", reviewRead(t, src+"-shm"))
				case "missingIndex", "emptyIndex":
					reviewWrite(t, input+"-wal", wal)
					if name == "emptyIndex" {
						reviewWrite(t, input+"-shm", nil)
					}
				}
			}
			info := func(ext string) int64 {
				stat, e := os.Stat(input + ext)
				if e != nil {
					return -1
				}
				return stat.Size()
			}
			w0, i0 := info("-wal"), info("-shm")
			s, err := OpenSnapshot(filepath.Dir(input))
			cnt := -1
			var copied int64
			var temp string
			if err == nil {
				temp = s.conn.temporary
				if temp != "" {
					f, e := os.Stat(filepath.Join(temp, "snapshot.db"))
					if e != nil {
						t.Fatal(e)
					}
					copied = f.Size()
				}
				row, e := s.One("SELECT count(*) AS n FROM events")
				if e != nil {
					t.Fatal(e)
				}
				cnt = integer(row["n"])
				if e = s.Exec("INSERT INTO events VALUES('unexpected')"); e == nil {
					t.Fatal("write accepted")
				}
				if e = s.Close(); e != nil {
					t.Fatal(e)
				}
				if temp != "" {
					if _, e = os.Stat(temp); !os.IsNotExist(e) {
						t.Fatal("temporary file remains")
					}
				}
			}
			w1, i1 := info("-wal"), info("-shm")
			t.Logf("REVIEW %s accepted=%t rows=%d dbBytes=%d copiedBytes=%d wal=%d/%d shm=%d/%d", name, err == nil, cnt, len(main), copied, w0, w1, i0, i1)
			if !bytes.Equal(main, reviewRead(t, input)) {
				t.Fatal("source changed")
			}
			if runtime.GOOS == "windows" {
				switch name {
				case "live":
					if cnt != 2 || temp != "" {
						t.Fatal("live WAL not visible")
					}
				case "missingIndex":
					if err == nil || i1 != -1 {
						t.Fatal("missing index")
					}
				case "emptyIndex":
					if err == nil || i0 != i1 || w0 != w1 {
						t.Fatal("stale")
					}
				default:
					if cnt != 1 || w0 != w1 || i0 != i1 {
						t.Fatal("cold snapshot")
					}
				}
			}
		})
	}
}
func TestWindowsReviewIndex(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	file := filepath.Join(home, ".codex", "sessions", "known.jsonl")
	writeCollectFixture(t, file, []byte(`{"type":"session_meta","payload":{"id":"known"}}
{"type":"response_item","timestamp":"2026-06-09T07:00:00Z","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Test river"}]}}`), 100)
	path := filepath.Join(home, ".codex", "state_5.sqlite")
	index := sessionFixtureDB(t, path, "PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", "CREATE TABLE threads(id TEXT PRIMARY KEY,archived INTEGER,rollout_path TEXT,source TEXT)")
	if err := index.Exec("INSERT INTO threads VALUES('known',1,?,'cli')", file); err != nil {
		t.Fatal(err)
	}
	if err := index.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	if err := index.Exec("INSERT INTO threads VALUES('extra',0,'extra.jsonl','cli')"); err != nil {
		t.Fatal(err)
	}
	show := func(stage string) string {
		result, err := s.syncSources("codex", M{}, true)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, r := range maps(result["results"]) {
			if r["agent"] == "codex" {
				count = len(texts(r["errors"]))
			}
		}
		row, err := s.Conversation(StableID("codex", "known"))
		if err != nil || row == nil {
			t.Fatal("conversation unavailable", err)
		}
		status := str(row["sourceArchive"])
		t.Logf("REVIEW archive %s state=%s warnings=%d", stage, status, count)
		return status
	}
	if show("healthy") != "archived" {
		t.Fatal("fixture")
	}
	m, b := reviewRead(t, path), reviewRead(t, path+"-wal")
	if err := index.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+"-shm", filepath.Join(home, "saved.index")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	reviewWrite(t, path, m)
	reviewWrite(t, path+"-wal", b)
	if _, e := os.Stat(path + "-shm"); !os.IsNotExist(e) {
		t.Fatal("unexpected index")
	}
	if got := show("withoutSHM"); runtime.GOOS == "windows" && got != "archived" {
		t.Fatal(got)
	}
}

func TestWindowsReviewColdSize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "memodock.db")
	db := sessionFixtureDB(t, path, "PRAGMA journal_mode=WAL", "CREATE TABLE payloads(data BLOB)", "INSERT INTO payloads VALUES(zeroblob(33554432))")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	f, e := os.Stat(path)
	if e != nil {
		t.Fatal(e)
	}
	for i := 1; i <= 3; i++ {
		start := time.Now()
		s, e := OpenSnapshot(dir)
		if e != nil {
			t.Fatal(e)
		}
		var size int64
		temp := s.conn.temporary
		if temp != "" {
			copied, e := os.Stat(filepath.Join(temp, "snapshot.db"))
			if e != nil {
				t.Fatal(e)
			}
			size = copied.Size()
		}
		if e = s.Close(); e != nil {
			t.Fatal(e)
		}
		if temp != "" {
			if _, e = os.Stat(temp); !os.IsNotExist(e) {
				t.Fatal("copy retained")
			}
		}
		if runtime.GOOS == "windows" && size != 0 {
			t.Fatal("重复复制本机冷归档", size)
		}
		t.Logf("REVIEW snapshot attempt=%d dbBytes=%d tempBytes=%d closedAndClean=true elapsedMs=%d", i, f.Size(), size, time.Since(start).Milliseconds())
	}
}

// 辅助文件按整页截断时仍可能满足大小对齐条件。用实际提交产生多页WAL索引，检查外部文件是否改变。
func TestWindowsReviewSharedIndex(t *testing.T) {
	src := reviewPath(t)
	db := sessionFixtureDB(t, src, "PRAGMA page_size=1024", "PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0",
		"CREATE TABLE reports (value BLOB)", "INSERT INTO reports VALUES(zeroblob(1))", "PRAGMA wal_checkpoint(TRUNCATE)",
		"INSERT INTO reports VALUES(zeroblob(5242880))")
	main, wal, shm := reviewRead(t, src), reviewRead(t, src+"-wal"), reviewRead(t, src+"-shm")
	if len(shm) < 65536 || len(wal) < 5242880 {
		t.Fatal("测试库未生成多页索引", len(shm), len(wal))
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		bytes []byte
	}{
		{"empty", nil}, {"partial", shm[:128]}, {"onePage", shm[:32768]}, {"complete", shm},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := reviewPath(t)
			reviewWrite(t, path, main)
			reviewWrite(t, path+"-wal", wal)
			reviewWrite(t, path+"-shm", tc.bytes)
			view, err := OpenSourceDB(path)
			rows := -1
			if err == nil {
				r, e := view.One("SELECT count(*) AS total FROM reports")
				if e == nil {
					rows = integer(r["total"])
				}
				if e = view.Close(); e != nil {
					t.Fatal(e)
				}
			}
			after := reviewRead(t, path+"-shm")
			changed := !bytes.Equal(after, tc.bytes)
			entries, e := os.ReadDir(filepath.Dir(path))
			if e != nil || len(entries) != 3 || !bytes.Equal(main, reviewRead(t, path)) || !bytes.Equal(wal, reviewRead(t, path+"-wal")) {
				t.Fatal("主库、日志或目录变化", e)
			}
			t.Logf("REVIEW external %s accepted=%t rows=%d shm=%d/%d changed=%t", tc.name, err == nil, rows, len(tc.bytes), len(after), changed)
			if rows == 1 {
				t.Error("返回了不含最新提交的旧数据")
			}
			if runtime.GOOS == "windows" && changed {
				t.Error("读取改变了外部SHM文件")
			}
		})
	}
}
