package backend

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// 所有输入来自临时样本。比较的是读取前后的文件名和内容，不根据打开成功推断只读。
func TestWindowsArchiveReadComparison(t *testing.T) {
	read := func(p string) []byte {
		t.Helper()
		v, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	files := func(p string) map[string][32]byte {
		t.Helper()
		m := map[string][32]byte{}
		for _, s := range []string{"", "-wal", "-shm", "-journal"} {
			if _, err := os.Stat(p + s); err == nil {
				m[s] = sha256.Sum256(read(p + s))
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		return m
	}
	save := func(key string, v M) {
		t.Helper()
		v["case"] = key
		v["platform"] = runtime.GOOS
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("MD27_MATRIX %s", b)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "seed.db")
	db := sessionFixtureDB(t, src, "PRAGMA page_size=1024", "PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", "CREATE TABLE items(n INTEGER,body BLOB)", "INSERT INTO items VALUES(1,zeroblob(64))", "PRAGMA wal_checkpoint(TRUNCATE)", "INSERT INTO items VALUES(2,zeroblob(5500000))")
	main, wal, shm := read(src), read(src+"-wal"), read(src+"-shm")
	if len(shm) < 65536 || len(wal) < 5000000 {
		t.Fatal("未生成多页共享索引")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	cold := read(src)
	makeDB := func(snapshot, log, index []byte) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "memodock.db")
		for s, v := range map[string][]byte{"": snapshot, "-wal": log, "-shm": index} {
			if v != nil {
				if err := os.WriteFile(p+s, v, 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		return p
	}
	for _, kind := range []string{"external", "archive"} {
		for _, c := range []struct {
			name           string
			main, wal, shm []byte
		}{
			{"cold", cold, nil, nil}, {"missing", main, wal, nil}, {"zero", main, wal, []byte{}},
			{"short", main, wal, shm[:128]}, {"onePage", main, wal, shm[:32768]}, {"complete", main, wal, shm},
			{"alias", main, wal, shm},
		} {
			if c.name == "alias" && kind == "archive" {
				continue
			}
			p := makeDB(c.main, c.wal, c.shm)
			input := p
			if c.name == "alias" {
				input = filepath.Join(filepath.Dir(p), "link.db")
				if e := os.Symlink(filepath.Base(p), input); e != nil {
					save(kind+"."+c.name, M{"linkAvailable": false})
					continue
				}
			}
			repeat := 1
			if c.name == "cold" {
				repeat = 3
			}
			for iteration := 1; iteration <= repeat; iteration++ {
				pre := files(p)
				start := time.Now()
				var view *Store
				var err error
				if kind == "external" {
					view, err = OpenSourceDB(input)
				} else {
					view, err = OpenSnapshot(filepath.Dir(input))
				}
				result := M{"read": false, "count": -1, "privateBytes": int64(0), "residue": false, "round": iteration}
				if err == nil {
					tmp := view.conn.temporary
					if tmp != "" {
						entries, e := os.ReadDir(tmp)
						if e != nil {
							t.Fatal(e)
						}
						var size int64
						for _, file := range entries {
							if filepath.Ext(file.Name()) == ".db" {
								st, e := file.Info()
								if e != nil {
									t.Fatal(e)
								}
								size += st.Size()
							}
						}
						result["privateBytes"] = size
					}
					row, e := view.One("SELECT COUNT(*) AS n FROM items")
					if e == nil {
						result["count"] = integer(row["n"])
						result["read"] = true
					}
					if e := view.Close(); e != nil {
						t.Fatal(e)
					}
					if tmp != "" {
						_, e := os.Stat(tmp)
						result["residue"] = !os.IsNotExist(e)
					}
				}
				result["micros"] = time.Since(start).Microseconds()
				post := files(p)
				changed := []string{}
				for _, s := range []string{"", "-wal", "-shm", "-journal"} {
					if pre[s] != post[s] {
						if s == "" {
							s = "main"
						}
						changed = append(changed, s)
					}
				}
				result["changed"] = changed
				if c.name == "alias" {
					result["extraAtAlias"] = len(files(input)) - 1
				}
				save(kind+"."+c.name, result)
			}
		}
	}
	// 读取只针对测试库。另一个进程执行真实提交，并回查关闭快照后能否继续写入。
	p := makeDB(cold, nil, nil)
	view, e := OpenSnapshot(filepath.Dir(p))
	if e != nil {
		t.Fatal(e)
	}
	write := func() string {
		t.Helper()
		const script = `const {DatabaseSync}=require("node:sqlite");let db;try{db=new DatabaseSync(process.argv[1]);db.exec("PRAGMA busy_timeout=250;INSERT INTO items VALUES(3,zeroblob(5))");process.stdout.write("ok")}catch(err){process.stdout.write(String(err.errcode||err.code||"error"))}finally{db?.close()}`
		cmd := exec.CommandContext(t.Context(), "node", "--no-warnings", "-e", script, p)
		out, e := cmd.Output()
		if e != nil {
			t.Fatal(e)
		}
		return string(out)
	}
	held := write()
	row, e := view.One("SELECT COUNT(*) AS n FROM items")
	if e != nil {
		t.Fatal(e)
	}
	if err := view.Close(); err != nil {
		t.Fatal(err)
	}
	released := write()
	final, e := OpenSnapshot(filepath.Dir(p))
	if e != nil {
		t.Fatal(e)
	}
	defer final.Close()
	last, e := final.One("SELECT COUNT(*) AS n FROM items")
	if e != nil {
		t.Fatal(e)
	}
	save("archive.writer", M{"held": held, "released": released, "snapshot": integer(row["n"]), "final": integer(last["n"])})
	if released != "ok" || integer(row["n"]) != 2 {
		t.Fatal(fmt.Sprint("读取不完整或锁未释放 ", released))
	}
}
