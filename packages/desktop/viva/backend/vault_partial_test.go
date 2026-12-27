package backend

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevicePartial(t *testing.T) {
	type node struct {
		*Store
		*vaultStore
		seen map[string]string
	}
	open := func(t *testing.T, dir, name string) node {
		t.Helper()
		db := newStoreFixture(t)
		cfg := vaultConfig{Kind: "folder", Path: dir, ID: strings.Repeat(name, 26), Key: make([]byte, 32)}
		store, err := cfg.storage(db.Dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		return node{db, store, map[string]string{}}
	}
	run := func(t *testing.T, n node, sent, got int, problem error) {
		t.Helper()
		pushed, pulled, err := n.sync(t.Context(), n.Store, n.seen)
		if pushed != sent || pulled != got || !errors.Is(err, problem) {
			t.Fatalf("上传 %d 接收 %d 错误 %v，预期 %d %d %v", pushed, pulled, err, sent, got, problem)
		}
	}
	add := func(t *testing.T, n node, name string) string {
		t.Helper()
		return projectDialog(t, n.Store, "", name, M{"role": "user", "content": name, "createdAt": "2026-01-01T12:00:00Z"})
	}
	blocks := func(t *testing.T, n node) []string {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(n.Path, n.ID+"-*.mdv"))
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	removeBlocks := func(t *testing.T, n node) {
		t.Helper()
		for _, path := range blocks(t, n) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Run("mutual repair", func(t *testing.T) {
		dir := t.TempDir()
		a, b := open(t, dir, "A"), open(t, dir, "B")
		for _, n := range []node{a, b} {
			add(t, n, n.ID)
			n.PushOnly = true
			run(t, n, 1, 0, nil)
			n.PushOnly = false
			removeBlocks(t, n)
		}
		add(t, a, "新对话")
		run(t, a, 2, 0, errVaultNetwork)
		run(t, b, 1, 2, nil)
		run(t, a, 0, 1, nil)
		run(t, open(t, dir, "C"), 0, 3, nil)
	})
	t.Run("local rejection", func(t *testing.T) {
		dir := t.TempDir()
		a := open(t, dir, "A")
		left, right := add(t, a, "甲"), add(t, a, "乙")
		secret := rand.Text()
		if err := writeAtomic(filepath.Join(a.Dir, "auth-token"), []byte(secret)); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Update(max(left, right), M{"title": secret}); err != nil {
			t.Fatal(err)
		}
		run(t, a, 1, 0, errArchiveSecret)
		a.incremental = true
		run(t, a, 0, 0, errArchiveSecret)
		if len(blocks(t, a)) != 1 {
			t.Fatal("重试产生了无索引的密文")
		}
		b := open(t, dir, "B")
		run(t, b, 0, 1, nil)
		records := archiveTestRecords(t, b.Store)
		if len(records) != 1 || records[min(left, right)] == nil {
			t.Fatal("未单独发布通过校验的记录")
		}
	})
	t.Run("missing attachment", func(t *testing.T) {
		dir := t.TempDir()
		a := open(t, dir, "A")
		file := M{"filename": "note.txt", "dataUrl": "data:text/plain;base64,aGVsbG8="}
		projectDialog(t, a.Store, "", "原件", M{"role": "user", "content": "附件", "attachments": []M{file}})
		row, err := a.One("SELECT local_path FROM attachments")
		if err != nil || row == nil {
			t.Fatal(err)
		}
		if err := os.Remove(str(row["local_path"])); err != nil {
			t.Fatal(err)
		}
		id := add(t, a, "健康记录")
		run(t, a, 1, 0, errArchiveRecord)
		b := open(t, dir, "B")
		run(t, b, 0, 1, nil)
		if archiveTestRecords(t, b.Store)[id] == nil {
			t.Fatal("附件缺失阻断了其他对话")
		}
	})
	t.Run("truncated peer index", func(t *testing.T) {
		dir := t.TempDir()
		a, b := open(t, dir, "A"), open(t, dir, "B")
		id := add(t, a, "before")
		add(t, b, "other")
		run(t, a, 1, 0, nil)
		run(t, b, 1, 1, nil)
		if _, err := a.Update(id, M{"title": "after"}); err != nil {
			t.Fatal(err)
		}
		run(t, a, 1, 1, nil)
		name := filepath.Join(dir, a.ID+".index")
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, raw[:8], 0600); err != nil {
			t.Fatal(err)
		}
		run(t, b, 0, 0, errVaultData)
		if err := os.WriteFile(name, raw, 0600); err != nil {
			t.Fatal(err)
		}
		run(t, open(t, dir, "C"), 0, 2, nil)
	})
	t.Run("stale copy", func(t *testing.T) {
		dir := t.TempDir()
		a, b := open(t, dir, "A"), open(t, dir, "B")
		id := add(t, a, "来源")
		run(t, a, 1, 0, nil)
		run(t, b, 0, 1, nil)
		if _, err := a.Update(id, M{"title": "新标题"}); err != nil {
			t.Fatal(err)
		}
		run(t, a, 1, 0, nil)
		removeBlocks(t, a)
		clear(b.seen)
		add(t, b, "无关的本机记录")
		run(t, b, 1, 0, errVaultNetwork)
		run(t, a, 1, 1, nil)
		run(t, b, 0, 1, nil)
		run(t, open(t, dir, "C"), 0, 2, nil)
	})
	restore := func(t *testing.T, a node) {
		t.Helper()
		snapshot, err := a.Backup()
		if err != nil {
			t.Fatal(err)
		}
		s := newService(t.Context(), a.Store, "")
		s.vault.cfg, s.vault.seen = &a.vaultConfig, a.seen
		if _, err = s.restoreWithDevices(filepath.Base(str(snapshot["path"]))); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("repair across restore", func(t *testing.T) {
		dir := t.TempDir()
		a := open(t, dir, "A")
		add(t, a, "快照中的原件")
		run(t, a, 1, 0, nil)
		restore(t, a)
		run(t, a, 0, 0, nil)
		removeBlocks(t, a)
		run(t, a, 1, 0, nil)
		clear(a.seen)
		removeBlocks(t, a)
		run(t, a, 1, 0, nil)
		run(t, open(t, dir, "B"), 0, 1, nil)
	})
	t.Run("star and revert", func(t *testing.T) {
		dir := t.TempDir()
		a, b := open(t, dir, "Z"), open(t, dir, "A")
		add(t, a, "原件")
		run(t, a, 1, 0, nil)
		run(t, b, 0, 1, nil)
		row, err := b.One("SELECT id FROM conversations")
		if err != nil || row == nil {
			t.Fatal(err)
		}
		for _, star := range []bool{true, false} {
			if _, err = b.ToggleStar(str(row["id"])); err != nil {
				t.Fatal(err)
			}
			run(t, b, 1, 0, nil)
			// 原件所在设备也会收到每次整理。取消收藏后，旧副本不能回传到编辑端或新设备。
			run(t, a, 0, 1, nil)
			for _, n := range []node{a, b} {
				clear(n.seen)
				run(t, n, 0, 0, nil)
				state, err := n.One("SELECT max(starred) starred FROM conversations")
				if err != nil || truth(state["starred"]) != star {
					t.Fatal("旧副本覆盖了收藏状态", state, err)
				}
			}
			c := open(t, dir, "C")
			c.PullOnly = true
			run(t, c, 0, 1, nil)
			clear(c.seen)
			run(t, c, 0, 0, nil)
			state, err := c.One("SELECT count(*) n, max(starred) starred FROM conversations")
			if err != nil || integer(state["n"]) != 1 || truth(state["starred"]) != star {
				t.Fatal("恢复的收藏状态与编辑端不同", state, err)
			}
			if star {
				removeBlocks(t, b)
				fallback := open(t, dir, "D")
				run(t, fallback, 0, 1, errVaultNetwork)
				run(t, b, 1, 0, nil)
				run(t, fallback, 0, 1, nil)
			}
		}
	})
	for _, name := range []string{"tags and star without rename", "independent decisions"} {
		t.Run(name, func(t *testing.T) {
			dir, project := t.TempDir(), t.TempDir()
			a, b, c := open(t, dir, "A"), open(t, dir, "B"), open(t, dir, "C")
			first := M{"role": "user", "content": "共同前文", "createdAt": "2026-01-01T12:00:00Z"}
			id := projectDialog(t, a.Store, project, "shared", first)
			run(t, a, 1, 0, nil)
			run(t, b, 0, 1, nil)
			row, err := b.One("SELECT id,workspace_cwd FROM conversations")
			if err != nil || row == nil {
				t.Fatal(err)
			}
			decisions := name == "independent decisions"
			if decisions {
				archiveDecision(t, b.Store, str(row["workspace_cwd"]), str(row["id"]), "短版决定")
			} else if _, err := b.Update(str(row["id"]), M{"tags": []string{"蓝色"}, "starred": true}); err != nil {
				t.Fatal(err)
			}
			run(t, b, 1, 0, nil)
			projectDialog(t, a.Store, project, "shared", first, M{"role": "assistant", "content": "追加回答"})
			if decisions {
				archiveDecision(t, a.Store, project, id, "长版决定")
			}
			run(t, a, 1, 1, nil)
			c.PullOnly = true
			run(t, c, 0, 2, nil)
			clear(c.seen)
			run(t, c, 0, 0, nil)
			rows, err := c.Query(`SELECT c.message_count,c.tags_json,c.starred,m.summary FROM conversations c
				LEFT JOIN relay_marks m ON m.conversation_id=c.id ORDER BY c.message_count`)
			if err != nil {
				t.Fatal(err)
			}
			if decisions {
				if len(rows) != 2 || integer(rows[0]["message_count"]) != 1 || rows[0]["summary"] != "短版决定" ||
					integer(rows[1]["message_count"]) != 2 || rows[1]["summary"] != "长版决定" {
					t.Fatal("同一条前文的独立决定丢失", rows)
				}
				// 编辑端再次上线时也不能把本机的短版决定覆盖成长版。
				run(t, b, 0, 1, nil)
				clear(b.seen)
				run(t, b, 0, 0, nil)
				if len(archiveTestRecords(t, b.Store)) != 2 {
					t.Fatal("再次同步时短版决定被覆盖")
				}
			} else if len(rows) != 1 || integer(rows[0]["message_count"]) != 2 || !truth(rows[0]["starred"]) ||
				rows[0]["tags_json"] != `["蓝色"]` {
				t.Fatal("追加正文丢失了另一台设备的标签或收藏", rows)
			}
		})
	}
	concurrentTitles := func(t *testing.T, restored bool) {
		dir := t.TempDir()
		for _, label := range []string{"A", "B"} {
			// 两台离线电脑各自发布第一版，再由同步目录汇合。
			n := open(t, t.TempDir(), label)
			if restored && label == "A" {
				restore(t, n)
			}
			id := add(t, n, "同一份会话")
			if _, err := n.Update(id, M{"title": label}); err != nil {
				t.Fatal(err)
			}
			run(t, n, 1, 0, nil)
			for _, path := range append(blocks(t, n), filepath.Join(n.Path, n.ID+".index")) {
				if err := os.Rename(path, filepath.Join(dir, filepath.Base(path))); err != nil {
					t.Fatal(err)
				}
			}
		}
		c := open(t, dir, "C")
		run(t, c, 0, 2, nil)
		clear(c.seen)
		run(t, c, 0, 0, nil)
		rows, err := c.Query("SELECT title FROM conversations ORDER BY title")
		if err != nil || len(rows) != 2 || rows[0]["title"] != "A" || rows[1]["title"] != "B" {
			t.Fatal("并发手工标题未独立保留", rows, err)
		}
	}
	t.Run("concurrent titles", func(t *testing.T) { concurrentTitles(t, false) })
	t.Run("concurrent titles after restore", func(t *testing.T) { concurrentTitles(t, true) })
}
