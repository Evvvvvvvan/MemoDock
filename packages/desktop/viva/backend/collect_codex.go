package backend

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"iter"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"memodock/desktop/backend/internal/zstd"
)

var codexRollout = regexp.MustCompile(`^rollout-\d{4}-\d\d-\d\dT\d\d-\d\d-\d\d-([0-9a-fA-F-]{36})(_[0-9a-fA-F-]{36})?\.jsonl(\.zst)?$`)

// 文件名只用于缩小候选范围。同一线程有多个后继分卷时，无法只凭命名判定哪一条分支仍生效。
func codexPairs(files []string) map[string]string {
	// 跨目录分卷也要先处理前卷，配对成功后才能跳过后卷。
	slices.SortStableFunc(files, func(a, b string) int {
		return strings.Compare(filepath.Base(a), filepath.Base(b))
	})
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
		if child := next[k]; counts[k] == 2 && child != "" && filepath.Base(parent) < filepath.Base(child) {
			pairs[parent] = child
		}
	}
	return pairs
}

// 仅反序列化归档需要的字段。大段工具回执和加密推理内容不进入消息，也不分配对应的字符串。
type codexEvent struct {
	Type, Timestamp string
	Ordinal         any
	Payload         struct {
		Type, Role                 string
		ID, Model, CWD, Originator any
		Message, Content, Summary  any
		SessionID                  any `json:"session_id"`
		ForkedFromID               any `json:"forked_from_id"`
		MemoDockImport             any `json:"memodock_import"`
	}
}

// 只处理本次扫描开始时已存在的字节。单条事件可含内嵌图片，缓冲区按行扩展。
func codexReader(file *os.File, size int64) io.Reader {
	r := io.LimitReader(file, size)
	if strings.HasSuffix(file.Name(), ".zst") {
		return zstd.NewReader(r)
	}
	return r
}

func newCodexScanner(r io.Reader) (*bufio.Scanner, M) {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 64*1024), math.MaxInt)
	if !scan.Scan() {
		return scan, nil
	}
	return scan, codexMeta(scan.Bytes())
}

// 首行已经用于判断分卷和子任务，仍需送入同一个解析器以保留原序号。
func codexEvents(scan *bufio.Scanner) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		for scan.Bytes() != nil {
			if !yield(scan.Bytes()) || !scan.Scan() {
				return
			}
		}
	}
}

func (c *collectChat) readCodex(scan *bufio.Scanner) (bool, error) {
	continuous := c.codexLines(codexEvents(scan))
	if err := scan.Err(); err != nil {
		return false, err
	}
	if len(c.messages) == 0 && c.bad {
		return false, errLogGap
	}
	return continuous, nil
}

func codexMeta(data []byte) M {
	line, _, _ := bytes.Cut(data, []byte("\n"))
	var row M
	if json.Unmarshal(line, &row) != nil || row["type"] != "session_meta" {
		return nil
	}
	return row
}

func codexPrefix(previous io.ReaderAt, header M) (*io.SectionReader, bool) {
	meta := obj(header["payload"])
	link := obj(meta["history_base"])
	session := str(meta["session_id"])
	n, cut := integer(link["end_ordinal_exclusive"]), integer(link["end_byte_offset"])
	if n <= 0 || cut <= 0 || header["ordinal"] != float64(n) || link["end_ordinal_exclusive"] != float64(n) || link["end_byte_offset"] != float64(cut) {
		return nil, false
	}
	var last [1]byte
	if _, err := previous.ReadAt(last[:], int64(cut-1)); err != nil || last[0] != '\n' {
		return nil, false
	}
	scan, prior := newCodexScanner(io.NewSectionReader(previous, 0, int64(cut)))
	source := obj(prior["payload"])
	if session == "" || str(meta["cwd"]) == "" || meta["cwd"] != source["cwd"] || session != source["session_id"] || session != link["thread_id"] || source["history_base"] != nil {
		return nil, false
	}
	// 卷尾可能包含已撤销的事件，必须同时满足明确的字节边界和完整事件序列。
	i := 0
	for line := range codexEvents(scan) {
		if len(line) == 0 {
			continue
		}
		var row struct{ Ordinal *int }
		if json.Unmarshal(line, &row) != nil || row.Ordinal == nil || *row.Ordinal != i {
			return nil, false
		}
		i++
	}
	return io.NewSectionReader(previous, 0, int64(cut)), i == n && scan.Err() == nil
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
	file, e := os.Open(child)
	if e != nil {
		return
	}
	defer file.Close()
	scan, header := newCodexScanner(codexReader(file, info.Size()))
	meta := obj(header["payload"])
	link := obj(meta["history_base"])
	sid := str(meta["session_id"])
	ordinal := integer(header["ordinal"])
	cut := integer(link["end_byte_offset"])
	if sid == "" || link["thread_id"] != sid || str(meta["cwd"]) == "" || !strings.HasSuffix(strings.TrimSuffix(parent, ".zst"), "-"+sid+".jsonl") {
		return
	}
	compressed := strings.HasSuffix(parent, ".zst")
	if (!compressed && int64(cut) > parentInfo.Size()) || (compressed && cut > 256<<20) {
		return
	}
	if ordinal <= 0 || cut <= 0 || link["end_byte_offset"] != float64(cut) || link["end_ordinal_exclusive"] != float64(ordinal) {
		return
	}
	c := &collectChat{agent: "codex", path: child}
	continuous, e := c.readCodex(scan)
	if e != nil || !continuous || c.bad || c.id != sid || c.cwd != meta["cwd"] || len(c.messages) == 0 {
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
		parentFile, e := os.Open(parent)
		if e != nil {
			return
		}
		defer parentFile.Close()
		var previous io.ReaderAt = parentFile
		// 分卷偏移基于解压后的字节，只保留后卷引用的前缀。
		if compressed {
			data, readErr := io.ReadAll(io.LimitReader(zstd.NewReader(parentFile), int64(cut)))
			if readErr != nil || len(data) != cut {
				return
			}
			previous = bytes.NewReader(data)
		}
		prefix, ok := codexPrefix(previous, header)
		if !ok {
			return
		}
		earlier := &collectChat{agent: "codex", path: parent}
		prior, _ := newCodexScanner(prefix)
		_, e = earlier.readCodex(prior)
		if e != nil || earlier.bad || earlier.id != sid || earlier.cwd != c.cwd || len(earlier.messages) == 0 || earlier.last > c.first {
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
