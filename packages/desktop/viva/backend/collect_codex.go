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
func codexGroups(files []string) map[string][]string {
	// 跨目录分卷也要先处理前卷，配对成功后才能跳过后卷。
	slices.SortStableFunc(files, func(a, b string) int {
		return strings.Compare(filepath.Base(a), filepath.Base(b))
	})
	groups := map[string][]string{}
	for _, file := range files {
		if match := codexRollout.FindStringSubmatch(filepath.Base(file)); match != nil {
			key := filepath.Dir(codexSessionRoot(file)) + "\x00" + match[1]
			groups[key] = append(groups[key], file)
		}
	}
	result := map[string][]string{}
	for _, paths := range groups {
		if len(paths) > 1 {
			result[paths[0]] = paths
		}
	}
	return result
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
	scan.Buffer(make([]byte, 64*1024), 256<<20)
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

// 分卷偏移基于解压后的字节，只保留后卷引用的前缀。
// 边解析边核对行界限，不为几百 MiB 的压缩前卷分配同等大小的缓冲区。
func codexPrefix(previous io.Reader, header M) (*collectChat, bool) {
	meta := obj(header["payload"])
	link := obj(meta["history_base"])
	session := str(meta["session_id"])
	n, cut := integer(link["end_ordinal_exclusive"]), integer(link["end_byte_offset"])
	if n <= 0 || cut <= 0 || header["ordinal"] != float64(n) || link["end_ordinal_exclusive"] != float64(n) || link["end_byte_offset"] != float64(cut) {
		return nil, false
	}
	// 卷尾可能包含已撤销的事件，必须同时满足明确的字节边界和完整事件序列。
	used, lines, want := 0, 0, n
	end := cut
	var settings bool
	scan := bufio.NewScanner(previous)
	scan.Buffer(make([]byte, 64*1024), 256<<20)
	scan.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if lines >= want {
			return 0, nil, io.EOF
		}
		advance, token, err := bufio.ScanLines(data, atEOF)
		if advance > 0 {
			used += advance
			lines++
			if data[advance-1] != '\n' || used > max(cut, end) {
				return 0, nil, errLogGap
			}
			if lines == want && used != cut && used == end {
				var event struct {
					Type    string
					Payload struct{ Type string }
				}
				settings = json.Unmarshal(token, &event) == nil && event.Type == "event_msg" && event.Payload.Type == "thread_settings_applied"
			}
		}
		return advance, token, err
	})
	if !scan.Scan() {
		return nil, false
	}
	prior := codexMeta(scan.Bytes())
	source := obj(prior["payload"])
	if session == "" || str(meta["cwd"]) == "" || meta["cwd"] != source["cwd"] || session != source["session_id"] || str(link["thread_id"]) == "" {
		return nil, false
	}
	want -= integer(prior["ordinal"])
	// 切换服务商后首行的 model_provider 可能被重写。只在差值恰好等于字段长度差、
	// 截止事件是设置回执且所有序号连续时接受偏移，绝不向后寻找任意换行。
	before, after := str(source["model_provider"]), str(meta["model_provider"])
	if before != "" && after != "" {
		end += len(before) - len(after)
	}
	earlier := &collectChat{agent: "codex"}
	continuous, err := earlier.readCodex(scan)
	return earlier, err == nil && continuous && !earlier.bad && lines == want && (used == cut || used == end && settings)
}

// 分卷缓存须标识上一次验证过的卷头。即使首条消息相同，卷头中的父卷或截点也可能变化。
const codexVolumePrefix = mediaSynced + ":codex:"

type codexVolume struct {
	path, thread    string
	cached, current string
	info            os.FileInfo
	mtime           float64
	synced          bool
	header          M
	parent          *codexVolume
	hasChild        bool
}

func (v *codexVolume) open() (*os.File, io.Reader, error) {
	f, err := os.Open(v.path)
	if err != nil {
		return nil, nil, err
	}
	return f, codexReader(f, v.info.Size()), nil
}

// 分卷首行中的 thread_id 指向上一卷的文件标识，第三卷起它通常不同于整个会话的 session_id。
func (v *codexVolume) connect(volumes map[string]*codexVolume, sid string) error {
	f, r, err := v.open()
	if err != nil {
		return err
	}
	defer f.Close()
	scan, header := newCodexScanner(r)
	if scan.Err() != nil {
		return scan.Err()
	}
	meta := obj(header["payload"])
	if str(meta["session_id"]) != sid || obj(meta["source"])["subagent"] != nil {
		return errLogGap
	}
	v.header = header
	v.current = codexVolumePrefix + hash(string(scan.Bytes()))
	if meta["history_base"] == nil {
		return nil
	}
	link := obj(meta["history_base"])
	prev := volumes[str(link["thread_id"])]
	if prev == nil || prev == v || prev.hasChild {
		return errLogGap
	}
	v.parent, prev.hasChild = prev, true
	return nil
}

// 已归档的分卷仍走普通增量跳过。后卷更新时复用原归档的消息锚点，不再扫描前卷。
func (s *Store) codexHistory(last *codexVolume, id string, unchanged bool) (*collectChat, error) {
	f, r, err := last.open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scan, header := newCodexScanner(r)
	c := &collectChat{agent: "codex", path: last.path}
	continuous, err := c.readCodex(scan)
	if err != nil {
		return nil, err
	}
	if !continuous || c.bad || c.id != obj(header["payload"])["session_id"] {
		return nil, errLogGap
	}
	c.id = id
	if last.parent == nil {
		return c, nil
	}
	if unchanged && len(c.messages) > 0 {
		first := c.messages[0]
		anchor, err := s.One(`SELECT c.title,c.created_at FROM conversations c JOIN messages m ON m.conversation_id=c.id
			WHERE c.id=? AND c.workspace_cwd=? AND c.source_path=? AND m.external_id=? AND m.role=? AND m.content=? AND m.seq>0 LIMIT 1`,
			StableID("codex", id), c.cwd, last.path, first["externalId"], first["role"], first["content"])
		if err != nil {
			return nil, err
		}
		if anchor != nil {
			c.title, c.first = str(anchor["title"]), str(anchor["created_at"])
			return c, nil
		}
	}
	for child := last; child.parent != nil; child = child.parent {
		parent := child.parent
		file, reader, err := parent.open()
		if err != nil {
			return nil, err
		}
		earlier, ok := codexPrefix(reader, child.header)
		file.Close()
		if !ok || earlier.cwd != c.cwd || earlier.last != "" && c.first != "" && earlier.last > c.first {
			return nil, errLogGap
		}
		c.messages = append(earlier.messages, c.messages...)
		c.first = pickText(earlier.first, c.first)
		c.model = pickText(c.model, earlier.model)
	}
	seen := map[string]bool{}
	for _, message := range c.messages {
		key := str(message["externalId"])
		if key == "" || seen[key] {
			return nil, errLogGap
		}
		seen[key] = true
	}
	return c, nil
}

func (s *Store) codexGroup(paths []string, scan *sourceScan) (int, int, error) {
	volumes := map[string]*codexVolume{}
	var sid string
	skipped := 0
	for _, path := range paths {
		match := codexRollout.FindStringSubmatch(filepath.Base(path))
		sid = match[1]
		thread := pickText(strings.TrimPrefix(match[2], "_"), sid)
		if volumes[thread] != nil {
			return 0, 0, errLogGap
		}
		info, mtime, err := collectStat("codex", path)
		if err != nil {
			return 0, 0, err
		}
		cache, err := s.SourceRecord(path)
		if err != nil {
			return 0, 0, err
		}
		status := str(cache["status"])
		synced := !scan.needsRead(path) && strings.HasPrefix(status, codexVolumePrefix) && math.Abs(num(cache["mtimeMs"])-mtime) < 1
		if synced {
			skipped++
		}
		volumes[thread] = &codexVolume{path: path, thread: thread, cached: status, info: info, mtime: mtime, synced: synced}
	}
	if skipped == len(paths) {
		return 0, skipped, nil
	}
	for _, v := range volumes {
		if err := v.connect(volumes, sid); err != nil {
			return 0, 0, err
		}
	}
	var inputs []M
	visited := 0
	for _, leaf := range volumes {
		if leaf.hasChild {
			scan.skip(leaf.path, "volume")
			continue
		}
		start := leaf
		unchanged := true
		visited++
		for start.parent != nil {
			start = start.parent
			visited++
			unchanged = unchanged && start.synced
		}
		if unchanged && leaf.synced {
			continue
		}
		// 没有引用关系的独立线程不能互相覆盖，即使会话号相同。
		id := sid
		if start.thread != sid {
			id += "/thread/" + start.thread
		}
		c, err := s.codexHistory(leaf, id, !scan.needsRead(leaf.path) && unchanged && leaf.cached == leaf.current)
		if err != nil {
			return 0, 0, err
		}
		if len(c.messages) == 0 {
			return 0, 0, errLogGap
		}
		input := c.record(leaf.info, leaf.mtime)
		_, tracked := scan.old[leaf.path][StableID("codex", id)]
		input["checkSourceDeletion"] = !scan.rescan && (!tracked || leaf.synced)
		input["preserveSourceTitle"] = scan.rescan
		scan.record(leaf.path, []M{input})
		if scan.rescan || skipped > 0 {
			same, err := s.sameSourceHistory(input)
			if err != nil {
				return 0, 0, err
			}
			if same {
				continue
			}
		}
		inputs = append(inputs, input)
	}
	if visited != len(paths) {
		return 0, 0, errLogGap
	}
	for _, v := range volumes {
		if info, stamp, err := collectStat("codex", v.path); err != nil || stamp != v.mtime || info.Size() != v.info.Size() {
			return 0, 0, errLogGap
		}
	}
	updated := 0
	err := s.Transaction(func(tx *Store) error {
		for _, input := range inputs {
			saved, err := tx.Upsert(input)
			if err != nil {
				return err
			}
			if saved["unchanged"] != true {
				updated++
			}
		}
		for _, v := range volumes {
			if !v.synced {
				if err := tx.SetSourceScanMtime(v.path, v.mtime, v.current); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return updated, skipped, nil
}
