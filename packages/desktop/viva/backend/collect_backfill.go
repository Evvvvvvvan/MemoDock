package backend

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// 旧版只有文本，同一份未变更的日志只补查一次。保留空日志与解析缺口的原有语义。
const (
	mediaSynced = "synced-media-v1"
	mediaEmpty  = "empty-media-v1"
)

func collectsMedia(agent string) bool {
	switch agent {
	case "antigravity", "deepseek_harness", "codex", "claude_code", "workbuddy", "qwen_work":
		return true
	}
	return false
}

func hasAgentMedia(path string, data []byte) (bool, error) {
	has := func(raw []byte) bool {
		return bytes.Contains(raw, []byte(`"USER_EXPLICIT"`)) && bytes.Contains(raw, []byte(`"media"`))
	}
	full := filepath.Join(filepath.Dir(path), "transcript_full.jsonl")
	if found := has(data); found || path == full || !collectRegular(full) {
		return found, nil
	}
	raw, err := os.ReadFile(full)
	return has(raw), err
}

// 仅匹配当前归档的活动来源。保留原文、时间和用户命名，纯附件消息按原日志中的前后锚点插回。
func (s *Store) backfillMedia(input M) (int, error) {
	incoming := maps(input["messages"])
	if !slices.ContainsFunc(incoming, func(m M) bool { return len(maps(m["attachments"])) > 0 }) {
		return 0, nil
	}
	id := StableID(str(input["platform"]), str(input["externalId"]))
	changed := 0
	err := s.Transaction(func(tx *Store) error {
		record, err := tx.Conversation(id)
		if err != nil || record == nil || record["sourcePath"] != input["sourcePath"] {
			return err
		}
		old := maps(record["messages"])
		// 反重力在重试时可能重复使用步骤号，须按日志中的先后次序逐条核对。
		positions := make(map[string][]int, len(old))
		for i, prev := range old {
			key := str(prev["externalId"])
			positions[key] = append(positions[key], i)
		}
		merged := make([]M, 0, len(incoming))
		cursor := 0
		for _, msg := range incoming {
			key := str(msg["externalId"])
			hasFile := len(maps(msg["attachments"])) > 0
			indices := positions[key]
			if len(indices) == 0 {
				if hasFile && msg["role"] == "user" {
					merged = append(merged, msg)
				}
				continue
			}
			i := indices[0]
			positions[key] = indices[1:]
			prev := old[i]
			if i < cursor || prev["role"] != msg["role"] || (hasFile && prev["createdAt"] != msg["createdAt"] && prev["content"] != msg["content"]) {
				return errors.New("附件与原消息无法对应，已保留原归档")
			}
			for _, gap := range old[cursor:i] {
				merged = append(merged, savedStoreMessage(gap))
			}
			item := savedStoreMessage(prev)
			if hasFile {
				item["attachments"] = msg["attachments"]
			}
			merged = append(merged, item)
			cursor = i + 1
		}
		if cursor == 0 {
			return errors.New("附件缺少原消息锚点，已保留原归档")
		}
		for _, gap := range old[cursor:] {
			merged = append(merged, savedStoreMessage(gap))
		}
		record["messages"] = merged
		record["sourceKind"] = "agent_collector"
		record["sourceMtimeMs"] = input["sourceMtimeMs"]
		if _, err = tx.Upsert(record); err != nil {
			return err
		}
		changed = 1
		return nil
	})
	return changed, err
}
