package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// 仅生成独立会话文件。每段正文对应一个新节点，不写入客户端目录或还原工具调用。
func (s *service) claudeTransfer(opts M) (M, error) {
	source, err := s.transferSource(opts)
	if err != nil {
		return nil, err
	}
	cwd, err := transferDirectory(opts)
	if err != nil {
		return nil, err
	}
	return claudeFile(source, cwd, importUUID())
}

func claudeFile(source transferTranscript, cwd, session string) (M, error) {
	lines := source.lines
	stamp := now()
	var parent any
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, line := range lines {
		id := importUUID()
		stamp = pickText(line.stamp, stamp)
		message := M{"role": line.role, "content": line.text}
		if line.role == "assistant" {
			message["id"] = id
			message["type"] = "message"
			message["content"] = []M{{"type": "text", "text": line.text}}
		}
		if err := enc.Encode(M{
			"sessionId": session, "cwd": cwd, "timestamp": stamp,
			"uuid": id, "parentUuid": parent, "isSidechain": false,
			"type": line.role, "message": message,
		}); err != nil {
			return nil, err
		}
		parent = id
	}

	// 采集器会忽略命令和隐藏通知，回读有缺失时不交付不完整的历史。
	check := collectChat{agent: "claude_code"}
	check.claude(buf.Bytes())
	mismatch := errors.New("Claude Code 会话文件回读不完整，请改用复制续聊稿")
	if check.bad || check.id != session || check.cwd != cwd || len(check.messages) != len(lines) {
		return nil, mismatch
	}
	for i, msg := range check.messages {
		if msg["role"] != lines[i].role || msg["content"] != strings.TrimSpace(lines[i].text) {
			return nil, mismatch
		}
	}
	return M{"filename": session + ".jsonl", "data": buf.Bytes(), "count": len(lines), "masked": source.masked}, nil
}
