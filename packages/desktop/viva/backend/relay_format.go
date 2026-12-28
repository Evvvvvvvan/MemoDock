package backend

import (
	"errors"
	"fmt"
	stdmaps "maps"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

var memoryLabels = map[string]string{
	"decision": "已决定", "verified": "已验证", "pending": "待验证", "next": "下一步",
	"fact": "项目事实", "rule": "经验规则", "skill": "操作步骤", "note": "原文",
}

const memoCredentialPattern = `\b(?:mdwo\.|mdp1\.[a-f0-9]{24}\.|mdw1\.[a-f0-9]{24}\.[a-f0-9]{24}\.)[a-f0-9]{64}\b`
const deviceInvitePattern = `MD(?:1/[0-9.:]+/[a-zA-Z0-9_-]{64}|[234]/[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]{43}/[A-Z2-7]{26})`

func maskSecrets(text string) (string, int) {
	n := 0
	hide := func(string) string { n++; return "〔已遮盖〕" }
	for _, pattern := range []string{
		`(?s)-----BEGIN [^\r\n-]*PRIVATE KEY-----.*?(?:-----END [^\r\n-]*PRIVATE KEY-----|$)`,
		`(?i)(?:\b(?:bearer\s+|(?:[a-z0-9_-]*[_-])?(?:api[_-]?key|access[_-]?token|token|authorization|password|secret)["']?\s*[:=]\s*["']?(?:bearer\s+|basic\s+)?)|(?:密钥|令牌|密码|口令)\s*[:：=]\s*)[^\s"'，,;；}]+`,
		`\b(?:sk-|ghp_|github_pat_|xox[baprs]-|AKIA)[\w-]{12,}`,
		memoCredentialPattern,
		deviceInvitePattern,
	} {
		text = memoryRE(pattern).ReplaceAllStringFunc(text, hide)
	}
	if !strings.Contains(text, "://") || !strings.Contains(text, "@") {
		return text, n
	}
	text = memoryRE(`(?i)[a-z][\w+.-]*://[^/\s@]+:[^/\s@]+@`).ReplaceAllStringFunc(text, func(v string) string { return v[:strings.Index(v, "://")+3] + hide("") + "@" })
	return text, n
}

func scrubMemory(text string, opt M, project string, files []string) (string, map[string]int) {
	v, n := maskSecrets(text)
	counts := map[string]int{"paths": 0, "links": 0, "files": 0, "secrets": n}
	if !truth(opt["thinking"]) && strings.Contains(v, "<") {
		for _, tag := range []string{"think", "thinking", "analysis"} {
			v = memoryRE(`(?is)<`+tag+`\b[^>]*>.*?(?:</`+tag+`>|$)`).ReplaceAllString(v, "〔思考过程〕")
		}
	}
	for _, f := range memoryUnique(files) {
		counts["files"] += strings.Count(v, f)
		if !truth(opt["files"]) {
			v = strings.ReplaceAll(v, f, "〔附件〕")
		}
	}
	if !truth(opt["paths"]) && project != "" && strings.Contains(v, project) {
		counts["paths"] += strings.Count(v, project)
		v = memoryRE(`〔项目目录〕(?:/[^\s"'\x60<>()，。；、\]]+)?`).ReplaceAllString(strings.ReplaceAll(v, project, "〔项目目录〕"), "〔项目目录〕")
	}
	if !strings.ContainsAny(v, "/\\wW") {
		return v, counts
	}
	v = memoryRE(`(?i)(?:[a-z][a-z0-9+.-]+://|www\.)[^\s<>"'）)，。；、\]]+|\b[a-z]:[\\/][^\s"'\x60<>()，。；、\]]+|(?:~/|/(?:Users|home|var|private|tmp|opt|Volumes|etc|root|mnt|usr|srv|Applications|Library|data|workspace)/)[^\s"'\x60<>()，。；、\]]+`).ReplaceAllStringFunc(v, func(match string) string {
		key, label := "paths", "〔目录〕"
		if memoryMatch(`(?i)^(?:[a-z][a-z0-9+.-]+://|www\.)`, match) && !strings.HasPrefix(strings.ToLower(match), "file:") {
			key, label = "links", "〔链接〕"
		}
		counts[key]++
		if truth(opt[key]) {
			return match
		}
		return label
	})
	return v, counts
}

func memoryClip(text string, limit int) string {
	return clipMemoryWithMarker(text, limit, "\n…（中间已截断）…\n")
}

func clipMemoryWithMarker(text string, limit int, marker string) string {
	if memoryLen(text) <= limit {
		return text
	}
	left := limit - memoryLen(marker)
	if left <= 0 {
		return "…"
	}
	i := len(text)
	for n := left / 2; n > 0; {
		r, size := utf8.DecodeLastRuneInString(text[:i])
		n -= utf16.RuneLen(r)
		if n >= 0 {
			i -= size
		}
	}
	return storeClip(text, (left+1)/2) + marker + text[i:]
}

func memoryTime(value, layout string) string {
	d, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "时间未知"
	}
	return d.Local().Format(layout)
}

func memoryBody(e M) string {
	if s := str(e["summary"]); s != "" {
		return s
	}
	return str(e["content"])
}

func composeMemory(project string, items []M, req M) M {
	opt := obj(req["privacy"])
	if typed, ok := req["privacy"].(map[string]bool); ok {
		opt = M{}
		for k, v := range typed {
			opt[k] = v
		}
	}
	files := []string{}
	for _, e := range items {
		files = append(files, texts(e["files"])...)
	}
	counts := map[string]int{"paths": 0, "files": len(files), "thinking": 0, "links": 0, "secrets": 0, "truncated": 0}
	clean := func(s string) string {
		v, c := scrubMemory(s, opt, project, files)
		for k, n := range c {
			counts[k] += n
		}
		return v
	}
	// 只翻译交接稿的固定说明、分组和出处，不对原文、摘要和手写稿做字符串替换。
	english := truth(req["english"])
	labels := memoryLabels
	title, note, goalLabel := "项目接力 · ", "以下摘录供参考。请以这次的要求为准，待验证的内容还需核实。", "目标　"
	thinking, filesLabel, separator := "思考过程　", "附件　", "、"
	heading, citation, cut := "【%s】", "[%s · %s · %s · %s · 第%d条]", "\n…（中间已截断）…\n"
	if english {
		title, note, goalLabel = "Project handoff · ", "Use these excerpts as background. Follow the current request and check any unverified details.", "Goal · "
		thinking, filesLabel, separator = "Reasoning · ", "Files · ", ", "
		heading, citation, cut = "[%s]", "[%s · %s · %s · %s · #%d]", "\n… [excerpt] …\n"
		labels = map[string]string{
			"decision": "Decision", "verified": "Verified", "pending": "To verify", "next": "Next step",
			"fact": "Fact", "rule": "Rule", "skill": "Steps", "note": "Unverified excerpt",
		}
	}
	origins := map[int]string{}
	lines := []string{title + clean(filepath.Base(project)), note}
	if goal := strings.TrimSpace(str(req["goal"])); goal != "" {
		lines = append(lines, goalLabel+clean(goal))
	}
	if truth(opt["paths"]) {
		lines = append(lines, clean(project))
	} else {
		counts["paths"]++
	}
	budget := min(2400, 14000/max(1, len(items)))
	for _, k := range []string{"decision", "verified", "pending", "next", "fact", "rule", "skill", "note"} {
		group := []M{}
		for _, e := range items {
			if e["kind"] == k {
				group = append(group, e)
			}
		}
		if len(group) == 0 {
			continue
		}
		sort.SliceStable(group, func(i, j int) bool { return str(group[i]["createdAt"]) < str(group[j]["createdAt"]) })
		label := labels[k]
		if !english && k == "note" {
			label = "历史发言 · 未核实"
		}
		lines = append(lines, "", fmt.Sprintf(heading, label))
		for _, e := range group {
			source := obj(e["source"])
			parts := []string{memoryBody(e)}
			if v := str(e["thinking"]); v != "" {
				counts["thinking"]++
				if truth(opt["thinking"]) {
					parts = append(parts, thinking+v)
				}
			}
			if f := texts(e["files"]); truth(opt["files"]) && len(f) > 0 {
				parts = append(parts, filesLabel+strings.Join(f, separator))
			}
			if u := str(source["url"]); u != "" {
				if truth(opt["links"]) {
					parts = append(parts, u)
				} else {
					counts["links"]++
				}
			}
			body := clean(strings.Join(parts, "\n"))
			if memoryLen(body) > budget {
				counts["truncated"]++
			}
			if opt == nil || truth(opt["sources"]) {
				origins[len(lines)] = str(e["stamp"])
				id := str(e["conversationId"])
				role, date := roleName(str(e["role"])), memoryTime(str(e["createdAt"]), "2006/1/2")
				if english {
					role = map[string]string{"用户": "User", "助手": "Assistant", "系统": "System"}[role]
					if date == "时间未知" {
						date = "Unknown date"
					}
				}
				lines = append(lines, fmt.Sprintf(citation, platformName(str(source["platform"])), role, date, id[max(0, len(id)-7):], integer(e["seq"])+1))
			}
			lines = append(lines, "> "+strings.ReplaceAll(clipMemoryWithMarker(body, budget, cut), "\n", "\n> "))
		}
	}
	v := strings.Join(lines, "\n")
	if draft, ok := req["draft"].(string); ok {
		// 恢复手写稿后原文可能已失效，仍按编辑时和当前选区的附件名共同遮盖。
		files = append(files, texts(req["draftFiles"])...)
		v = clean(draft)
		lines = []string{}
	}
	result := M{"value": v, "counts": counts, "lines": lines, "origins": origins}
	if req["type"] == "compose" && !truth(opt["files"]) && len(files) > 0 {
		result["draftFiles"] = memoryUnique(files)
	}
	return result
}

func recentMemory(entries []M) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, e := range entries {
		key := str(obj(e["source"])["platform"]) + str(e["role"])
		body := strings.TrimSpace(str(e["content"]))
		if truth(e["retiredBy"]) || body == "" || seen[key] || seen[body] || e["role"] == "system" {
			continue
		}
		seen[key], seen[body] = true, true
		out = append(out, str(e["stamp"]))
		if len(out) == 6 {
			break
		}
	}
	return out
}

// 只向接力页传递展示字段，附件名与思考过程按本次隐私选项在本地组合。
func decorateMemory(entries []M, board M) {
	items := make([]M, 0, len(entries))
	suggestions := suggestRecent(entries, nil)
	for _, e := range entries {
		row := stdmaps.Clone(e)
		delete(row, "files")
		delete(row, "thinking")
		row["suggestion"] = suggestions[str(e["stamp"])]
		row["masked"] = ""
		if truth(e["summary"]) {
			row["masked"], _ = scrubMemory(str(e["summary"]), nil, str(board["project"]), texts(e["files"]))
		}
		items = append(items, row)
	}
	board["entries"], board["recent"] = items, recentMemory(entries)
}

func (r *Memory) Native(req M) (any, error) {
	op, project := str(req["type"]), str(req["project"])
	r.mu.Lock()
	if op == "leave" {
		r.search++
		r.project = ""
		r.current = nil
		r.mu.Unlock()
		return true, nil
	}
	current, active := r.current, r.project
	r.mu.Unlock()
	if current == nil || active != project || project == "" || array(req["stamps"]) == nil {
		return nil, errors.New("项目已切换，请刷新后重试")
	}
	entries := []M{}
	for _, stamp := range texts(req["stamps"]) {
		e := current[stamp]
		if obj(e["source"])["project"] != project || truth(e["retiredBy"]) && op != "digest" && op != "recent" {
			return nil, errors.New("原文已变化，请刷新后重新选择")
		}
		entries = append(entries, e)
	}
	switch op {
	case "recent":
		return recentMemory(entries), nil
	case "digest":
		return M{"value": formatDigest(project, entries, str(req["title"]))}, nil
	case "compose":
		result := composeMemory(project, entries, req)
		checks := M{}
		for _, e := range entries {
			checks[str(e["stamp"])] = composeMemory(project, []M{e}, M{"privacy": req["privacy"]})["counts"]
		}
		result["checks"] = checks
		return result, nil
	case "prepare", "skill":
		if len(entries) == 0 {
			return nil, errors.New("请重新选择原文")
		}
		e := entries[0]
		if op == "prepare" {
			v, _ := scrubMemory(str(e["content"]), nil, project, texts(e["files"]))
			return M{"value": storeClip(v, 2000)}, nil
		}
		if e["kind"] != "skill" || !truth(e["summary"]) || !truth(e["changedAt"]) || e["changedAt"] != req["changedAt"] {
			return nil, errors.New("请重新核对已确认的操作步骤")
		}
		v, counts := scrubMemory(str(e["summary"]), nil, project, texts(e["files"]))
		description := jsonText("当用户明确要求复用以下项目步骤时使用。" + storeClip(strings.SplitN(v, "\n", 2)[0], 100))
		text := "---\nname: memodock-steps-" + storeClip(str(e["stamp"]), 10) + "\ndescription: " + description + "\n---\n\n# 项目操作步骤\n\n先核对当前项目和操作权限，再根据本次任务使用以下步骤。\n\n" + v + "\n"
		return M{"value": text, "counts": counts}, nil
	}
	return nil, errors.New("未知的项目接力请求")
}
