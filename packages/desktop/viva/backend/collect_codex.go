package backend

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var codexRollout = regexp.MustCompile(`^rollout-\d{4}-\d\d-\d\dT\d\d-\d\d-\d\d-([0-9a-fA-F-]{36})(_[0-9a-fA-F-]{36})?\.jsonl$`)

// 文件名只用于缩小候选范围。同一线程有多个后继分卷时，无法只凭命名判定哪一条分支仍生效。
func codexPairs(files []string) map[string]string {
	base := map[string]string{}
	next := map[string]string{}
	counts := map[string]int{}
	for _, file := range files {
		match := codexRollout.FindStringSubmatch(filepath.Base(file))
		if match == nil {
			continue
		}
		counts[match[1]]++
		if match[2] == "" {
			base[match[1]] = file
		} else {
			next[match[1]] = file
		}
	}
	pairs := map[string]string{}
	for k, parent := range base {
		if child := next[k]; counts[k] == 2 && child != "" && parent < child {
			pairs[parent] = child
		}
	}
	return pairs
}

func codexMeta(data []byte) M {
	line, _, _ := bytes.Cut(data, []byte("\n"))
	var row M
	if json.Unmarshal(line, &row) != nil || row["type"] != "session_meta" {
		return nil
	}
	return row
}

func codexPrefix(previous []byte, header M) ([]byte, bool) {
	meta := obj(header["payload"])
	link := obj(meta["history_base"])
	session := str(meta["session_id"])
	prior := codexMeta(previous)
	source := obj(prior["payload"])
	if session == "" || str(meta["cwd"]) == "" || meta["cwd"] != source["cwd"] || session != source["session_id"] || session != link["thread_id"] || source["history_base"] != nil {
		return nil, false
	}
	n, cut := integer(link["end_ordinal_exclusive"]), integer(link["end_byte_offset"])
	if n <= 0 || cut <= 0 || cut > len(previous) || previous[cut-1] != '\n' || header["ordinal"] != float64(n) || link["end_ordinal_exclusive"] != float64(n) || link["end_byte_offset"] != float64(cut) {
		return nil, false
	}
	prefix := previous[:cut]
	// 卷尾可能包含已撤销的事件，必须同时满足明确的字节边界和完整事件序列。
	i := 0
	for line := range bytes.SplitSeq(prefix, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var row struct{ Ordinal *int }
		if json.Unmarshal(line, &row) != nil || row.Ordinal == nil || *row.Ordinal != i {
			return nil, false
		}
		i++
	}
	return prefix, i == n
}

// 已归档的分卷仍走普通增量跳过。后卷更新时复用原归档的消息锚点，不再扫描前卷。
func (s *Store) codexPair(parent, child string) (handled bool, updated, skipped int, err error) {
	parentInfo, before, e := collectStat("codex", parent)
	if e != nil {
		return
	}
	info, mtime, e := collectStat("codex", child)
	if e != nil {
		return
	}
	first, e := s.SourceRecord(parent)
	if e != nil {
		return false, 0, 0, e
	}
	last, e := s.SourceRecord(child)
	if e != nil {
		return false, 0, 0, e
	}
	same := math.Abs(num(first["mtimeMs"])-before) < 1 && math.Abs(num(last["mtimeMs"])-mtime) < 1
	unchanged := first["status"] == mediaSynced && math.Abs(num(first["mtimeMs"])-before) < 1
	if same && unchanged && last["status"] == mediaSynced {
		return true, 0, 2, nil
	}
	data, e := os.ReadFile(child)
	if e != nil {
		return
	}
	header := codexMeta(data)
	meta := obj(header["payload"])
	link := obj(meta["history_base"])
	sid := str(meta["session_id"])
	ordinal := integer(header["ordinal"])
	cut := integer(link["end_byte_offset"])
	if sid == "" || link["thread_id"] != sid || str(meta["cwd"]) == "" || !strings.HasSuffix(parent, "-"+sid+".jsonl") {
		return
	}
	if ordinal <= 0 || cut <= 0 || int64(cut) > parentInfo.Size() || link["end_byte_offset"] != float64(cut) || link["end_ordinal_exclusive"] != float64(ordinal) {
		return
	}
	c := &collectChat{agent: "codex", path: child}
	if !c.codex(data) || c.bad || c.id != sid || c.cwd != meta["cwd"] || len(c.messages) == 0 {
		return
	}
	prev, e := s.One(`SELECT id,workspace_cwd,source_path,title,created_at FROM conversations WHERE id=?`, StableID("codex", sid))
	if e != nil {
		return false, 0, 0, e
	}
	if prev != nil && prev["workspace_cwd"] != c.cwd {
		return
	}
	var anchor M
	if unchanged && prev["source_path"] == child {
		anchor, e = s.One(`SELECT seq FROM messages WHERE conversation_id=? AND external_id=? AND role=? AND content=? AND seq>0 LIMIT 1`, prev["id"], c.messages[0]["externalId"], c.messages[0]["role"], c.messages[0]["content"])
		if e != nil {
			return false, 0, 0, e
		}
	}
	if anchor != nil {
		c.title = str(prev["title"])
		c.first = str(prev["created_at"])
		skipped = 1
	} else {
		raw, e := os.ReadFile(parent)
		if e != nil {
			return
		}
		prefix, ok := codexPrefix(raw, header)
		if !ok {
			return
		}
		earlier := &collectChat{agent: "codex", path: parent}
		earlier.codex(prefix)
		if earlier.bad || earlier.id != sid || earlier.cwd != c.cwd || len(earlier.messages) == 0 || earlier.last > c.first {
			return
		}
		seen := map[string]bool{}
		for _, items := range [][]M{earlier.messages, c.messages} {
			for _, m := range items {
				key := str(m["externalId"])
				if key == "" || seen[key] {
					return
				}
				seen[key] = true
			}
		}
		c.messages = append(earlier.messages, c.messages...)
		c.first = earlier.first
		if unchanged {
			skipped = 1
		}
	}
	if _, stamp, e := collectStat("codex", parent); e != nil || stamp != before {
		return true, 0, 0, errLogGap
	}
	if _, stamp, e := collectStat("codex", child); e != nil || stamp != mtime {
		return true, 0, 0, errLogGap
	}
	err = s.Transaction(func(tx *Store) error {
		input := c.record(info, mtime)
		updated = 1
		if same && (last["status"] == "synced" || last["status"] == mediaSynced) {
			updated, e = tx.backfillMedia(input)
			if e != nil {
				return e
			}
		} else if _, e := tx.Upsert(input); e != nil {
			return e
		}
		if e := tx.SetSourceScanMtime(parent, before, mediaSynced); e != nil {
			return e
		}
		return tx.SetSourceScanMtime(child, mtime, mediaSynced)
	})
	if err != nil {
		return true, 0, 0, err
	}
	return true, updated, skipped, nil
}
