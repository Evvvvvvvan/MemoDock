package backend

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var memoryClues = map[string]*regexp.Regexp{
	"constraint": memoryRE(`必须|务必|禁止|不得|不允许|不要|请勿|不安装|不覆盖|不考虑|只读|只允许|只能|仅限|未经.{0,40}(?:确认|允许)|默认(?:使用|采用|关闭|开启)|优先(?:使用|复用)|(?:开启|启用|关闭|禁用).{1,20}(?:时|后)(?:也|要|应|需|保留|保护)|一律`),
	"uncertain":  memoryRE(`待(?:验证|核实|确认|复测|排查)|未(?:验证|核实|测试|实测|完成|解决|通过|运行)|尚未|仍(?:需|有|待)|还没有|没跑|无法确认|不确定|失败|报错|阻塞|卡在|未覆盖`),
	"report":     memoryRE(`(?i)已(?:经)?(?:完成|处理|实现|修复|接入|增加|添加|支持|验证|通过|解决|提交|发布|部署|同步|构建|决定)|(?:验证|测试|编译|检查|构建|回归|用例).{0,12}(?:成功|通过|正常)|全部通过|修复了|实现了|做完了|\b(?:tests? passed|verified|fixed)\b`),
	"todo":       memoryRE(`(?i)下一步|待办|接下来|后续(?:要|需|计划)|还需要|剩余任务|计划(?:补|做|实现|验证)|需要(?:补|修复|验证|排查)|\btodo\b`),
	"fact":       memoryRE(`(?:项目|仓库|桌面端|服务端|客户端|数据库|数据|本机|本地|配置|入口|端口|版本|框架|技术栈|架构|存储|协议|运行时).{0,18}(?:采用|使用|基于|依赖|运行|位于|存放|保存在|存储|支持|是|为|[:：])|(?:使用|采用|基于).{1,32}(?:数据库|存储|框架|实现|构建)`),
}

// 直接计数，避免编码日志触发长度为 1024 的重复正则匹配。
func encodedMemory(raw string) bool {
	if len(raw) < 1024 {
		return false
	}
	n := 0
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if indexLatin(c) || c >= 'A' && c <= 'Z' || c == '.' || c == '+' || c == '-' {
			n++
			if n >= 1024 {
				return true
			}
		} else {
			n = 0
		}
	}
	return false
}

func withoutMemoryBlocks(value string) string {
	if !strings.ContainsAny(value, "<~`") {
		return value
	}
	for _, pattern := range []string{`(?is)<details\b[^>]*>.*?(?:</details>|$)`, `(?s)\x60{3}.*?(?:\x60{3}|$)`, `(?s)~~~.*?(?:~~~|$)`} {
		value = memoryRE(pattern).ReplaceAllString(value, " ")
	}
	return value
}

// 检查整条原文再切句，避免截断时丢失凭据前缀。
func memorySafe(raw, project string, files []string) string {
	if raw == "" || (len(raw) > 120000 && memoryLen(raw) > 120000) || encodedMemory(raw) {
		return ""
	}
	value, c := scrubMemory(raw, nil, project, files)
	if c["secrets"] != 0 || strings.ContainsAny(value, ":：=") && memoryMatch(`(?i)(?:密钥|令牌|密码|口令|api[_-]?key|access[_-]?token|password)\s*[:：=]`, value) {
		return ""
	}
	value = withoutMemoryBlocks(value)
	value = memoryRE(`(^|[^\w.])(?:\.{0,2}/|\\\\|[a-z_.-][\w.-]+/)[^\s"'\x60<>，。；、）)]+`).ReplaceAllString(value, "$1〔目录〕")
	value = memoryRE(`(?m)^[ \t]*(?:>+|#{1,6}|[-*•])\s*`).ReplaceAllString(value, "")
	return strings.TrimSpace(strings.ReplaceAll(value, "**", ""))
}

func memoryCompact(text string, limit int) string {
	return strings.ReplaceAll(memoryClip(storeNorm(text), limit), "\n", " ")
}

func suggestMemory(e M, files []string) M {
	if e["role"] == "system" || truth(e["retiredBy"]) || e["kind"] != "note" || truth(e["summary"]) {
		return nil
	}
	text := memorySafe(str(e["content"]), str(obj(e["source"])["project"]), files)
	if text == "" || memoryMatch(`(?i)^(?:[\[{]|<|AGENTS\.md|项目接力 ·|环境上下文|系统提示|请问)`, text) {
		return nil
	}
	user := e["role"] == "user"
	candidate := text
	answer := false
	if user && strings.HasPrefix(text, "Q: ") {
		if match := memoryRE(`\nA: ([^\n]+)$`).FindStringSubmatch(text); match != nil {
			candidate, answer = match[1], true
		}
	}
	lines := []string{}
	n := 0
	for _, line := range strings.Split(memoryRE(`[。！？；]`).ReplaceAllString(candidate, "$0\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || memoryMatch(`(?i)[?？]$|^(?:好的?|收到|谢谢|继续|没问题|明白了|可以|ok|yes)[！!。.，, ]*$`, line) {
			continue
		}
		if memoryMatch(`^(?:\d{1,2}[.、)]|第[一二三四五六七八九十\d]+步)`, line) {
			n++
		}
		lines = append(lines, line)
	}
	body := strings.Join(lines, " ")
	rule := user && memoryClues["constraint"].MatchString(body)
	minimum := 5
	if rule || answer {
		minimum = 3
	}
	if memoryLen(memoryRE(`〔[^〕]*〕|[\s\p{P}]`).ReplaceAllString(body, "")) < minimum {
		return nil
	}
	uncertain := memoryClues["uncertain"].MatchString(body)
	if !user && memoryMatch(`^(?:我会|我将|我先|正在|接下来(?:将|会))`, body) && !uncertain {
		return nil
	}
	var kind string
	clue := memoryClues["todo"]
	switch {
	case rule:
		kind, clue = "rule", memoryClues["constraint"]
	case answer && memoryMatch("偏好|更喜欢|风格|布局", strings.SplitN(text, "\n", 2)[0]):
		kind, clue = "fact", memoryClues["fact"]
	case uncertain || memoryClues["report"].MatchString(body):
		kind, clue = "pending", memoryClues["uncertain"]
	case n >= 2 || memoryMatch(`(?:先|首先).{2,100}(?:再|然后|最后|接着).{2,}|操作步骤|操作流程`, body):
		kind = "skill"
	case clue.MatchString(body) || user && memoryMatch(`^(?:请(?:继续|帮我)?|继续|帮我|把|补齐|修复|优化|实现|完成|新增)`, body):
		kind = "next"
	case memoryClues["fact"].MatchString(body):
		kind, clue = "fact", memoryClues["fact"]
	default:
		return nil
	}
	// 助手自述只生成待核实候选，不能自动成为已验证事项。
	focus := []string{}
	for _, line := range lines {
		if clue.MatchString(line) || kind == "pending" && memoryClues["report"].MatchString(line) {
			focus = append(focus, line)
		}
	}
	if kind != "skill" && len(focus) > 0 {
		body = strings.Join(focus, " ")
	}
	return M{"kind": kind, "summary": memoryCompact(body, 320)}
}

func suggestRecent(entries []M, files []string) map[string]M {
	type ref struct {
		id  string
		seq int
	}
	assistant := map[ref]bool{}
	seen := map[string]bool{}
	for _, e := range entries {
		if e["role"] == "assistant" {
			assistant[ref{str(e["conversationId"]), integer(e["seq"])}] = true
		}
		if truth(e["summary"]) {
			seen[strings.TrimSpace(str(e["summary"]))] = true
		}
	}
	// 仅并行处理独立原文，仍按原页顺序去重，保持同一轮的最后答复优先。
	suggestions := make([]M, len(entries))
	workers := min(4, 1+len(entries)/64)
	var group sync.WaitGroup
	extract := func(start int) {
		for i := start; i < len(entries); i += workers {
			e := entries[i]
			if e["role"] == "assistant" && assistant[ref{str(e["conversationId"]), integer(e["seq"]) + 1}] {
				continue
			}
			names := files
			if names == nil {
				names = texts(e["files"])
			}
			suggestions[i] = suggestMemory(e, names)
		}
	}
	for n := 1; n < workers; n++ {
		group.Go(func() { extract(n) })
	}
	extract(0)
	group.Wait()
	out := map[string]M{}
	for i, suggestion := range suggestions {
		if suggestion == nil || seen[str(suggestion["summary"])] {
			continue
		}
		seen[str(suggestion["summary"])] = true
		out[str(entries[i]["stamp"])] = suggestion
	}
	return out
}

func digestSource(e M) string {
	const layout = "2006/01/02 15:04"
	when, changed := memoryTime(str(e["createdAt"]), layout), memoryTime(str(e["changedAt"]), layout)
	id := str(e["conversationId"])
	if memoryMatch(`^[a-f0-9]{24}$`, id) {
		when += " · " + id[:8]
	}
	v := fmt.Sprintf("%s · %s · %s · 第%d条", platformName(str(obj(e["source"])["platform"])), roleName(str(e["role"])), when, integer(e["seq"])+1)
	if changed != "时间未知" && changed != memoryTime(str(e["createdAt"]), layout) {
		v += " · 标记于 " + changed
	}
	return v
}

func formatDigest(project string, entries []M, title string) string {
	scoped := []M{}
	files := []string{}
	for _, e := range entries {
		if e["role"] != "system" && obj(e["source"])["project"] == project {
			scoped = append(scoped, e)
			files = append(files, texts(e["files"])...)
		}
	}
	files = memoryUnique(files)
	suggestions := suggestRecent(scoped, files)
	caption := memoryCompact(memorySafe(title, project, files), 80)
	if caption == "" {
		caption = "项目复盘"
	}
	if name := memoryCompact(memorySafe(filepath.Base(strings.ReplaceAll(project, `\`, "/")), project, files), 64); name != "" {
		caption += " · " + name
	}
	changed := func(e M) string {
		if t := str(e["changedAt"]); t != "" {
			return t
		}
		return str(e["createdAt"])
	}
	sort.SliceStable(scoped, func(i, j int) bool { return changed(scoped[i]) > changed(scoped[j]) })
	omitted := false
	groups := map[string][]string{}
	seen := map[string]bool{}
	for _, e := range scoped {
		s := suggestions[str(e["stamp"])]
		section := str(e["kind"])
		if truth(e["retiredBy"]) {
			section = "retired"
		} else if section == "note" {
			if s == nil && !truth(e["summary"]) {
				continue
			}
			section = "pending"
			if s["kind"] == "next" {
				section = "next"
			}
		}
		value := str(s["summary"])
		if value == "" {
			value = memorySafe(memoryBody(e), project, files)
		}
		if value == "" {
			omitted = true
			continue
		}
		summary := memoryCompact(value, 180)
		key := section + strings.Join(strings.Fields(summary), "")
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(groups[section]) >= 20 {
			omitted = true
			continue
		}
		groups[section] = append(groups[section], "- "+summary+"  ["+digestSource(e)+"]")
	}
	lines := []string{caption}
	remaining, sections := 20, len(groups)
	for _, k := range []string{"verified", "decision", "retired", "pending", "next", "rule", "fact", "skill"} {
		rows := groups[k]
		if len(rows) == 0 {
			continue
		}
		sections--
		n := min(len(rows), remaining-sections)
		if n < len(rows) {
			omitted = true
		}
		heading := memoryLabels[k]
		if k == "retired" {
			heading = "已撤销或被替代"
		} else if k == "pending" {
			heading = "待核实"
		}
		lines = append(lines, "", "【"+heading+"】")
		lines = append(lines, rows[:n]...)
		remaining -= n
	}
	if len(groups) == 0 {
		lines = append(lines, "当前范围内没有可复盘的条目。")
	}
	if omitted {
		lines = append(lines, "", "部分内容已省略，请在项目接力中查看原文。")
	}
	return strings.Join(lines, "\n")
}
