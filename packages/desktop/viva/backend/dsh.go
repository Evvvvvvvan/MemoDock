package backend

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"memodock/desktop/backend/internal/zstd"
)

var dshSession = regexp.MustCompile(`(?i)^session(?:\.v(\d+))?\.jsonl(?:\.zstd)?$`)

// 对照 DSH v4 会话事件目录，反馈、任务结算等事件只参与序号校验。
var dshLogKinds = map[string]bool{
	"action-cards/decision":                  true,
	"agent-preset/selected":                  true,
	"agent/inbox/spliced":                    true,
	"approval/asked":                         true,
	"approval/decided":                       true,
	"approval/policy":                        true,
	"assistant/attempt":                      true,
	"command/done":                           true,
	"command/run":                            true,
	"compaction/end":                         true,
	"compaction/prune":                       true,
	"compaction/start":                       true,
	"compaction/summary":                     true,
	"deliverables/presented":                 true,
	"feedback/message-delete":                true,
	"feedback/message-put":                   true,
	"feedback/record":                        true,
	"goal/change":                            true,
	"hook/invoked":                           true,
	"hook/result":                            true,
	"image/offload":                          true,
	"job/registered":                         true,
	"job/settled":                            true,
	"llm/retry":                              true,
	"llm/retry-started":                      true,
	"model/selection":                        true,
	"permission/preset":                      true,
	"plan/mode":                              true,
	"request/context":                        true,
	"request/header":                         true,
	"sandbox/mode":                           true,
	"schedule/change":                        true,
	"session-log-deepseek/delivery-accepted": true,
	"session/end-seed":                       true,
	"session/title":                          true,
	"session/title-llm-request":              true,
	"step/end":                               true,
	"step/start":                             true,
	"subagent/catalog":                       true,
	"subagent/descriptor":                    true,
	"subagent/model-selection-policy":        true,
	"team/member":                            true,
	"team/message/delivered":                 true,
	"team/message/queued":                    true,
	"team/mode":                              true,
	"team/task":                              true,
	"todo/write":                             true,
	"tool-workflow/agent-end":                true,
	"tool-workflow/agent-start":              true,
	"tool-workflow/run-end":                  true,
	"tool-workflow/run-start":                true,
	"tool/call":                              true,
	"tool/ptc-dispatch":                      true,
	"tool/ptc-dispatch-start":                true,
	"turn/end":                               true,
	"turn/start":                             true,
	"web/deepseek-search-llm-request":        true,
	"working-directory/change":               true,
	"workspace-root/change":                  true,
	"workspace/changes":                      true,
}

// 只有帧头、所有块和校验和完整时才解压，防止将仍在写入的尾帧当作归档原文。
func dshFrameSize(data []byte) int {
	if len(data) < 5 {
		return 0
	}
	magic := binary.LittleEndian.Uint32(data)
	if magic>>4 == 0x184d2a5 {
		if len(data) < 8 {
			return 0
		}
		return 8 + int(binary.LittleEndian.Uint32(data[4:]))
	}
	if magic != 0xfd2fb528 {
		return 0
	}
	flags := data[4]
	n := 6 + []int{0, 1, 2, 4}[flags&3] + []int{0, 2, 4, 8}[flags>>6]
	if flags&0x20 != 0 && flags>>6 != 0 {
		n--
	}
	for n+3 <= len(data) {
		head := int(binary.LittleEndian.Uint16(data[n:])) | int(data[n+2])<<16
		switch head >> 1 & 3 {
		case 3:
			return 0
		case 1:
			n += 4
		default:
			n += 3 + head>>3
		}
		if head&1 != 0 {
			return n + int(flags&4)
		}
	}
	return 0
}
func dshDecode(data []byte) ([]byte, bool) {
	var out bytes.Buffer
	reader := zstd.NewReader(nil)
	input := bytes.NewReader(nil)
	for len(data) > 0 {
		n := dshFrameSize(data)
		if n <= 0 || n > len(data) {
			return out.Bytes(), true
		}
		before := out.Len()
		input.Reset(data[:n])
		reader.Reset(input)
		if _, err := io.Copy(&out, reader); err != nil {
			out.Truncate(before)
			return out.Bytes(), true
		}
		data = data[n:]
	}
	return out.Bytes(), false
}
func dshInt(v any) bool {
	n, ok := v.(float64)
	return ok && math.Trunc(n) == n && math.Abs(n) <= 9007199254740991
}
func dshGap(message string) error { return fmt.Errorf("%w，%s", errLogGap, message) }

// surface 只表示模型上下文。压缩或工具裁剪产生的替换项不能覆盖原聊天，也不能重复收录。
func dshReplace(row M, version int, surface []int, lines int) ([]int, error) {
	op := obj(row["surfaceOp"])
	if op["op"] != "replace" || len(op) != 3 {
		return nil, dshGap("无法识别 DSH 消息操作")
	}
	first, last := "startSeq", "endSeq"
	if version < 3 {
		first, last = "start", "end"
	}
	if !dshInt(op[first]) || !dshInt(op[last]) || !dshInt(row["seq"]) {
		return nil, dshGap("DSH 替换范围无效")
	}
	a, b := slices.Index(surface, integer(op[first])), slices.Index(surface, integer(op[last]))
	if a < 0 || b < a {
		return nil, dshGap("DSH 替换范围或来源缺失")
	}
	seq := integer(row["seq"])
	refs := map[int]bool{}
	for _, raw := range array(row["sourceEventSeqs"]) {
		x, y := raw, raw
		if pair, ok := raw.([]any); ok {
			if len(pair) != 2 {
				return nil, dshGap("DSH 替换来源序号异常")
			}
			x, y = pair[0], pair[1]
		}
		if !dshInt(x) || !dshInt(y) || integer(x) < 0 || integer(y) < integer(x) || integer(y) >= seq || integer(y) >= lines {
			return nil, dshGap("DSH 替换来源序号异常")
		}
		for n := integer(x); n <= integer(y); n++ {
			if refs[n] {
				return nil, dshGap("DSH 替换来源重复")
			}
			refs[n] = true
		}
	}
	for _, n := range surface[a : b+1] {
		if !refs[n] {
			return nil, dshGap("DSH 替换来源不完整")
		}
	}
	return slices.Replace(surface, a, b+1, seq), nil
}
func (c *collectChat) dsh(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	match := dshSession.FindStringSubmatch(filepath.Base(c.path))
	version := 0
	if match != nil {
		version = integer(match[1])
	}
	if version > 4 || version < 0 {
		return dshGap("暂不支持此 DSH 文件版本")
	}
	if strings.HasSuffix(strings.ToLower(c.path), ".zstd") {
		data, c.bad = dshDecode(data)
		if c.bad && len(bytes.TrimSpace(data)) == 0 {
			return dshGap("压缩帧不完整或已损坏")
		}
	}
	c.id = filepath.Base(filepath.Dir(c.path))
	c.model = "deepseek"
	var surface []int
	var pending []string
	var session string
	var header, v4, provider, hasExpected bool
	expected, mediaOnly := 0, 0
	lineCount := bytes.Count(data, []byte("\n")) + 1
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row M
		if json.Unmarshal(line, &row) != nil || row == nil {
			c.bad = true
			continue
		}
		typ := str(row["type"])
		ts := collectTime(pickValue(row["time"], row["createdAt"], row["timestamp"]))
		c.stamp(ts)
		if typ == "session" {
			if header {
				return dshGap("DSH 会话头重复")
			}
			header = true
			if v, present := row["version"]; present {
				if !dshInt(v) || integer(v) < 0 || integer(v) > 4 {
					return dshGap("不支持此 DSH 会话版本")
				}
				if match != nil && integer(v) != version {
					return dshGap("DSH 文件名与会话版本不符")
				}
				version = integer(v)
				v4 = version == 4
				hasExpected = v4
			}
			if row["origin"] == "subagent" || num(row["delegationDepth"]) > 0 || truth(row["parentSessionId"]) || row["isSubagent"] == true {
				c.messages = nil
				return nil
			}
			session = str(row["id"])
			c.id = pickText(session, c.id)
			c.cwd = str(row["cwd"])
			continue
		}
		if !header && version > 0 {
			return dshGap("DSH 会话头缺失")
		}
		// 先核对所有事件的序号，包含稍后不入库的工具消息和内部提示。
		seq := integer(row["seq"])
		if dshInt(row["seq"]) {
			if hasExpected && seq != expected {
				c.bad = true
			}
			expected = seq + 1
			hasExpected = true
		} else if v4 {
			c.bad = true
		}
		operation, hasOperation := row["surfaceOp"]
		switch typ {
		case "system/message", "developer/message", "user/message", "assistant/message", "tool/result":
			if hasOperation && operation != "append" {
				var err error
				surface, err = dshReplace(row, version, surface, lineCount)
				if err != nil {
					return err
				}
				continue
			}
			if dshInt(row["seq"]) {
				surface = append(surface, seq)
			}
		default:
			if hasOperation || v4 && !dshLogKinds[typ] {
				if row["ignorable"] == true {
					continue
				}
				return dshGap("未识别的 DSH 必需事件")
			}
		}
		payload := obj(row["data"])
		if payload == nil {
			payload = row
		}
		source := obj(payload["source"])
		switch typ {
		case "session/title":
			title := strings.TrimSpace(str(payload["title"]))
			if title != "" && (!provider || source["kind"] == "provider") {
				c.title = title
				provider = source["kind"] == "provider"
			}
		case "request/header":
			c.model = pickText(obj(obj(payload["header"])["config"])["model"], c.model)
		case "user/message", "assistant/message", "message", "":
			role := str(row["role"])
			if strings.HasSuffix(typ, "/message") {
				role = strings.TrimSuffix(typ, "/message")
			}
			if role == "user" {
				kind, hasSource := source["kind"].(string)
				if operation == "append" && !hasSource {
					return dshGap("DSH 用户消息缺少来源")
				}
				if hasSource && kind != "user" {
					continue
				}
				parts, _ := collectBlocks(pickValue(payload["content"], payload["text"]))
				var media collectMedia
				if v4 && typ == "user/message" && kind == "user" && operation == "append" {
					for _, block := range maps(payload["content"]) {
						switch typ := str(block["type"]); typ {
						case "image", "file", "document":
							media.dshUpload(c.path, session, typ, obj(block["attachment"]))
						}
					}
				}
				if len(parts) > 0 || len(media.files) > 0 {
					pending = nil
					id := collectID(payload["id"], "dsh-u-"+collectID(row["seq"], len(c.messages)-mediaOnly))
					text := strings.Join(parts, "\n")
					if len(parts) == 0 {
						text = media.placeholder()
						mediaOnly++
						if row["seq"] == nil && payload["id"] == nil {
							id = "dsh-u-media-" + collectID(mediaOnly)
						}
					}
					msg := collectMessage(id, role, text, "", ts)
					if len(media.files) > 0 {
						msg["attachments"] = media.files
					}
					c.messages = append(c.messages, msg)
				}
			} else if role == "assistant" {
				msg := obj(payload["message"])
				if msg == nil {
					msg = payload
				}
				c.model = pickText(obj(msg["source"])["model"], c.model)
				parts, thoughts := collectBlocks(pickValue(msg["content"], msg["text"]))
				pending = append(pending, thoughts...)
				for _, key := range []string{"reasoning_content", "reasoning", "thinking"} {
					if extra := strings.TrimSpace(pickText(msg[key], payload[key])); extra != "" {
						pending = append(pending, extra)
					}
				}
				if len(parts) == 0 {
					continue
				}
				c.messages = append(c.messages, collectMessage(collectID(msg["id"], "dsh-a-"+collectID(row["seq"], len(c.messages)-mediaOnly)), role, strings.Join(parts, "\n\n"), strings.Join(pending, "\n\n"), ts))
				pending = nil
			}
		}
	}
	if c.firstUser() == "" {
		c.messages = nil
		if c.bad {
			return dshGap("日志不完整，暂未读到用户消息")
		}
	}
	return nil
}
