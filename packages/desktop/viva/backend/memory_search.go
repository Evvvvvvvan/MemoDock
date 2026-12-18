package backend

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

type memoryDoc struct {
	row                                        M
	text, category, source, conversation, role string
	seq                                        int
	confirmed                                  bool
}
type memoryQuery struct {
	text, target string
	terms        []string
	groups       [][]string
}

var memoryPatterns sync.Map

func memoryRE(pattern string) *regexp.Regexp {
	if re, ok := memoryPatterns.Load(pattern); ok {
		return re.(*regexp.Regexp)
	}
	compiled := regexp.MustCompile(pattern)
	memoryPatterns.Store(pattern, compiled)
	return compiled
}
func memoryMatch(pattern, text string) bool { return memoryRE(pattern).MatchString(text) }
func memoryContains(body, term string) bool {
	if !memoryMatch("^[a-z0-9_]+$", term) {
		return strings.Contains(body, term)
	}
	for pos := 0; pos < len(body); {
		i := strings.Index(body[pos:], term)
		if i < 0 {
			return false
		}
		start := pos + i
		pos = start + len(term)
		if (start == 0 || !indexLatin(body[start-1])) && (pos >= len(body) || !indexLatin(body[pos])) {
			return true
		}
	}
	return false
}
func memoryAny(group []string, f func(string) bool) bool { return slices.ContainsFunc(group, f) }
func memoryMentions(s string, group []string) bool {
	return memoryAny(group, func(term string) bool { return memoryContains(s, term) })
}
func memoryTerms(query string) memoryQuery {
	text := storeClip(memoryNorm(query), 512)
	result := memoryQuery{text: text, target: strings.TrimSpace(memoryRE(`(?:的)?(?:最新|最近)?(?:进度|进展|状态|消息|记录|对话|会话)?[?。]*$`).ReplaceAllString(text, ""))}
	for _, t := range memoryUnique(strings.Fields(TokenizeForFts(text))) {
		if memoryLen(t) > 1 {
			result.terms = append(result.terms, t)
		}
		if len(result.terms) == 32 {
			break
		}
	}
	for _, g := range vocabulary {
		if memoryMentions(text, g) {
			result.groups = append(result.groups, g)
		}
	}
	if memoryContains(text, "协议") || memoryContains(text, "protocol") {
		result.groups = append(result.groups, []string{"stdio", "http", "websocket", "grpc"})
	}
	return result
}
func (q memoryQuery) source(source string) int {
	if source == "" {
		return 0
	}
	name := memoryNorm(source)
	names := []string{name}
	if name == "deepseek harness" {
		names = append(names, "dsh")
	} else {
		for _, g := range vocabulary {
			if slices.Contains(g, name) {
				names = g
				break
			}
		}
	}
	if slices.Contains(names, q.target) {
		return 2
	}
	if memoryMentions(q.text, names) {
		return 1
	}
	return 0
}
func memoryFocus(text string) string {
	parts := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(",。!?", r) })
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return text
}

type memoryMeasurement struct {
	re, subject          *regexp.Regexp
	following, preceding *regexp.Regexp
	amount               bool
}

func memoryMeasure(text, focus string) memoryMeasurement {
	var m memoryMeasurement
	for _, test := range memorySubjects {
		if test[0].MatchString(text) {
			m.subject = test[1]
			break
		}
	}
	if unit := memoryRE(`(?:^|[^哪])(?:多少|几)\s*(毫秒|秒|分钟|小时|天|像素|字节|[kmgt]i?b|兆|ms|px|个?字符?|帧|根|条|个|轮|次|项|家|份|页|行)[^，,。]{0,12}[?。]?$`).FindStringSubmatch(text); unit != nil {
		term := unit[1]
		switch term {
		case "毫秒", "ms":
			term = "毫秒|ms"
		case "秒":
			term = `秒|s\b`
		case "像素", "px":
			term = "像素|px"
		case "字", "个字", "字符", "个字符":
			term = "个?字符?"
		case "兆", "mb", "mib":
			term = `兆|mi?b\b`
		case "根":
			term = "根|指"
		case "家":
			term = "家|个(?:厂商|品牌|公司|商家|产品)"
		case "份":
			term = "份|个"
		case "字节":
			term = "字节|bytes?"
		case "天":
			term = "天|days?"
		case "分钟":
			term = `分钟|min\b`
		case "小时":
			term = "小时|hours?"
		case "个":
			if hit := memoryRE(`(?:多少|几)\s*个(?:[^,。!?]{1,10}的)?([\x{3400}-\x{9fff}]{2})(?:[?。]|作为|分别|$)`).FindStringSubmatch(text); hit != nil {
				m.following = regexp.MustCompile(`^[a-z0-9\s-]{0,12}[\x{3400}-\x{9fff}]{0,2}` + hit[1])
				m.preceding = regexp.MustCompile(hit[1] + `(?:总数|数量|数)?[为是:共约有\s]{0,4}$`)
			}
		}
		m.amount = true
		m.re = memoryRE(`[0-9一二三四五六七八九十百千万两]{1,16}[\s*]*(?:` + term + ")")
		return m
	}
	if memoryMatch("多少|多大|多久|几倍", focus) {
		switch {
		case memoryMatch("耗时|时长|多久", focus):
			m.re = memoryRE(`\d[\s*]*(?:[μm]?s\b|毫秒|秒|分钟|小时|天|周|日|个月|年)`)
		case memoryMatch("价格|售价|费用|成本|单价|多少钱", text):
			m.re = memoryRE(`[¥$€]\s*\d|\d[\s*]*(?:元|美元|欧元|块钱)|免费`)
		case memoryMatch("分辨率|像素|宽高|尺寸", focus):
			m.re = memoryRE(`\d\s*(?:[x×*]\s*\d|px\b|像素|[kp]\b)`)
		case memoryMatch("直径|半径|厚度", focus):
			m.re = memoryRE(`\d\s*(?:[kcmμ]?m\b|英寸|寸|米|厘米|毫米|公里)`)
		case memoryMatch("大小|存储|容量|空间|体积|内存|(?:包|文件|附件).{0,5}多大", text):
			m.re = memoryRE(`\d[\s*]*(?:[kmgt]i?b\b|字节|兆|吉)`)
		case strings.Contains(focus, "几倍"):
			m.re = memoryRE(`\d[\s*]*(?:倍|x\b|×)`)
		}
	}
	if m.re == nil {
		if memoryMatch("率(?:是|为)?多少|百分之几|百分比(?:是|为)?多少", text) {
			m.re = memoryRE(`\d\s*%|百分之`)
		} else if memoryMatch("(?:在|到|从|于|每[天日])几点|几点(?:钟|[?。]|$)|几时[?。]?$", text) {
			m.re = memoryRE(`(?:\b(?:[01]?\d|2[0-3]):[0-5]\d\b|[0-9一二三四五六七八九十]点)`)
		}
	}
	return m
}
func (m memoryMeasurement) nearby(body string, hits []string) int {
	if m.re == nil {
		return 0
	}
	best := 0
	for _, pos := range m.re.FindAllStringIndex(body, -1) {
		before, after, value := body[:pos[0]], body[pos[1]:], body[pos[0]:pos[1]]
		start := len(before)
		for n := 0; start > 0 && n < 32; n++ {
			_, size := utf8.DecodeLastRuneInString(before[:start])
			start -= size
		}
		before, after = before[start:], storeClip(after, 32)
		if m.amount && strings.HasPrefix(value, "一") && memoryMatch("[上下另每这那]$", before) {
			continue
		}
		if m.following != nil && !m.following.MatchString(after) && !m.preceding.MatchString(before) {
			continue
		}
		if m.subject != nil {
			pre := memoryRE("[,。!?;]").Split(before, -1)
			if !m.subject.MatchString(pre[len(pre)-1] + memoryRE("[,。!?;]").Split(after, 2)[0]) {
				continue
			}
		}
		context := before + value + after
		count := 0
		for _, t := range hits {
			if !strings.Contains(value, t) && memoryContains(context, t) {
				count++
			}
		}
		best = max(best, count)
		if best >= 5 {
			return 5
		}
	}
	return best
}

func memoryFocused(body, focus string, groups [][]string, hits []string) bool {
	for _, sentence := range memoryRE("[。!?]").Split(body, -1) {
		var active []string
		for _, g := range groups {
			if memoryMentions(sentence, g) {
				if active != nil {
					return true
				}
				active = g
			}
		}
		if active == nil {
			continue
		}
		for _, hit := range hits {
			if strings.Contains(focus, hit) && !memoryAny(active, func(term string) bool { return strings.Contains(term, hit) }) && memoryContains(sentence, hit) {
				return true
			}
		}
	}
	return false
}

func memoryWeight(ok bool, n float64) float64 {
	if ok {
		return n
	}
	return 0
}

// 来源、原文和摘要分别匹配，量值必须在问题相关上下文出现。只调整有证据的片段，不用弱命中凑数。
func rankMemory(docs []memoryDoc, query string, scores []float64) []memoryDoc {
	if strings.TrimSpace(query) == "" || len(docs) == 0 {
		return docs
	}
	parsed := memoryTerms(query)
	text, terms, groups := parsed.text, parsed.terms, parsed.groups
	brief := len(terms) < 12
	focus := memoryFocus(text)
	measure := memoryMeasure(text, focus)
	question := memoryMatch(`\?|多少|几[个条]|哪[个种套]|什么|怎么|如何`, text)
	required, conditions := []*regexp.Regexp{}, []*regexp.Regexp{}
	if question {
		for _, field := range memoryFields {
			if field[0].MatchString(focus) {
				required = append(required, field[1])
			}
		}
		if !memoryMatch("或|不谈|不考虑|忽略", text) {
			for _, re := range memoryQualifiers {
				if re.MatchString(text) {
					conditions = append(conditions, re)
				}
			}
		}
	}
	excluded := ""
	if memoryMatch("编码|字符集", focus) {
		if match := memoryRE(`非\s*([a-z][a-z0-9_-]+)`).FindStringSubmatch(focus); match != nil {
			excluded = match[1]
			required = append(required, memoryRE(`\b(?:utf-?\d+|gbk|gb\d+|big5|iso-?8859|shift[-_]jis|ascii|windows-\d+)\b`))
		}
	}
	options := memoryRE(`([\x{3400}-\x{9fff}]{2})还是([\x{3400}-\x{9fff}]{2,8})$`).FindStringSubmatch(focus)
	var focusGroups [][]string
	for _, g := range intents {
		if memoryMentions(focus, g) {
			focusGroups = append(focusGroups, g)
		}
	}
	quoted := []string{}
	for _, m := range memoryRE("[“\"`]([^”\"`\\n]{1,64})[”\"`]").FindAllStringSubmatch(text, -1) {
		quoted = append(quoted, m[1])
	}
	phrases := memoryRE(`\b[a-z][\w-]{4,}(?: [a-z][\w-]*)+\b`).FindAllString(text, -1)
	var symbols []string
	for _, id := range memoryRE(`\b(?:[a-z]+\d+|[a-z]+[-_][a-z_]+)\b`).FindAllString(text, -1) {
		if !slices.ContainsFunc(groups, func(g []string) bool { return slices.Contains(g, id) }) {
			symbols = append(symbols, id)
		}
	}
	version := brief && memoryMatch(`版本|\bversion\b`, text)
	aliasQuery := slices.ContainsFunc(groups, func(g []string) bool { return slices.Contains(g, text) })
	low := !brief && len(scores) == len(docs) && !slices.ContainsFunc(scores, func(v float64) bool { return v >= .4 })
	identifiers := false
	keywords := []string{}
	for _, t := range terms {
		if memoryMatch("^[a-z]", t) {
			identifiers = true
		}
		if !memoryMatch("^(哪里|在哪|什么|哪些|怎么|如何|多少|几个|是否|哪个|为何|可以|应该|需要|一下|以前|后来|那个|当时|最后|一个|最多|每个|怎样|找到|之后|时候|保持|才能|然后)$", t) {
			keywords = append(keywords, t)
		}
	}
	sort.SliceStable(keywords, func(i, j int) bool { return strings.Index(text, keywords[i]) < strings.Index(text, keywords[j]) })
	progress := brief && strings.Contains(text, "验收") || memoryMatch("进度|进展|交接|接手|未完成|没.{0,3}完|待办|剩余|下一步|接下来|之后.{0,4}(?:先|还|要|做)|progress|status|handoff", text)
	factual := memoryMatch("能否|能.{1,10}吗|会不会", focus)
	preference := brief || memoryMatch("偏好|选择|要求|允许|批准|确认|同意", text)
	research := memoryMatch("对比|比较|对标|竞品|调研|分析|评估|研究|报告|compare|research|analysis|competitor", text)
	latest := map[string]int{}
	freq, gfreq := map[string]int{}, make([]int, len(groups))
	type row struct {
		body, category string
		hits           []string
		aliases        []int
		score          float64
		doc            memoryDoc
	}
	rows := make([]row, len(docs))
	for i, d := range docs {
		r := &rows[i]
		r.doc = d
		r.body = memoryNorm(d.text)
		r.category = memoryNorm(d.category)
		if d.role == "assistant" && d.conversation != "" {
			latest[d.conversation] = max(latest[d.conversation], d.seq)
		}
		for _, kw := range keywords {
			if memoryContains(r.body, kw) {
				r.hits = append(r.hits, kw)
				freq[kw]++
			}
		}
		for j, g := range groups {
			if memoryMentions(r.body, g) || memoryMentions(r.category, g) {
				r.aliases = append(r.aliases, j)
				gfreq[j]++
			}
		}
	}
	ranked := make([]row, 0, len(rows))
	for i, r := range rows {
		body, category, d := r.body, r.category, r.doc
		sim := 0.
		if i < len(scores) {
			sim = scores[i]
		}
		own := parsed.source(d.source)
		last := d.conversation != "" && d.role == "assistant" && d.seq == latest[d.conversation]
		if own == 2 {
			r.score = 2 + sim
			if last {
				r.score = 5
			}
			ranked = append(ranked, r)
			continue
		}
		exact := strings.Contains(body, text)
		literal := memoryAny(quoted, func(s string) bool { return strings.Contains(body, s) })
		nearby := measure.nearby(body, r.hits)
		if !exact {
			if len(symbols) > 0 && !memoryAny(symbols, func(s string) bool { return strings.Contains(body, s) || strings.Contains(category, s) }) {
				continue
			}
			if question && options != nil && !strings.Contains(body, options[1]) && !strings.Contains(body, options[2]) {
				continue
			}
			if slices.ContainsFunc(conditions, func(re *regexp.Regexp) bool { return !re.MatchString(body) }) {
				continue
			}
			content := body
			if excluded != "" {
				content = strings.ReplaceAll(content, excluded, "")
			}
			if slices.ContainsFunc(required, func(re *regexp.Regexp) bool {
				if brief {
					return !re.MatchString(content)
				}
				return (memoryMeasurement{re: re}).nearby(content, r.hits) < 3
			}) {
				continue
			}
			if measure.re != nil && (nearby < 1 || !brief && sim < .6 && nearby < 2) {
				continue
			}
		}
		answer := ""
		if strings.HasPrefix(d.text, "Q: ") {
			if j := strings.LastIndex(d.text, "\nA: "); j > 0 {
				answer = memoryNorm(d.text[j+4:])
			}
		}
		decision := answer != "" && memoryMentions(answer, r.hits)
		source := strings.Contains(category, text) || brief && memoryMentions(category, keywords)
		report := research && brief && memoryMatch(`(?m)^##+\s`, d.text) && memoryMatch(`\b\d+\.\d+|\.md\b|报告|结论`, body)
		unfinished := progress && memoryMatch("正在(?:进行|完成|展开|执行|处理|开发|验证)|待完成|未完成|进行中|in progress", body) && memoryMatch("已|通过|落地|done|pass", body)
		expanded, evidence, offset := 0, 0, 0
		matched, related := 0., 0.
		unique := false
		for _, k := range r.aliases {
			g := groups[k]
			if gfreq[k] == 1 && len(r.hits) <= 1 {
				unique = true
			}
			if answer != "" && memoryMentions(answer, g) {
				decision = true
			}
			if !memoryAny(g, func(term string) bool {
				return memoryAny(r.hits, func(hit string) bool { return strings.Contains(term, hit) })
			}) {
				expanded++
				related += math.Log1p(float64(len(docs)) / float64(gfreq[k]))
			}
		}
		evidence = expanded
		for _, hit := range r.hits {
			matched += math.Log1p(float64(len(docs)) / float64(freq[hit]))
			if pos := strings.Index(text[offset:], hit); pos >= 0 {
				offset += pos + len(hit)
				evidence++
			}
		}
		weak := !exact && !source && len(terms) >= 4 && (evidence < 2 || low && evidence < 3)
		direct := len(r.aliases) > 0 && (aliasQuery || !identifiers && (answer != "" || unique))
		if !exact && !literal && !brief && evidence == 0 && sim < .65 {
			continue
		}
		if weak && !literal && (sim < .48 || !brief && sim < .54) && !direct && !unfinished && !report {
			continue
		}
		lexical := matched + related*(.8+memoryWeight(len(r.hits) == 0 && expanded >= 3, .5)) + memoryWeight(source, 1)
		if exact || literal {
			lexical += 4
		} else if memoryAny(phrases, func(phrase string) bool { return strings.Contains(body, phrase) }) {
			lexical += 2
		}
		semantic := memoryWeight(sim >= .5 || lexical > 0 && sim >= .4, (sim-.35)*4)
		focused := !brief && measure.re == nil && len(focusGroups) > 0 && memoryFocused(body, focus, focusGroups, r.hits)
		score := lexical/(lexical+3+memoryWeight(!brief, 9)) + semantic + float64(nearby)*.12 + memoryWeight(focused, .6)
		choice := measure.re == nil && (preference || evidence >= 2) && !factual
		if own == 1 && len(r.hits) > 0 {
			score *= 1.4 + memoryWeight(last, .2)
		}
		if choice && decision || d.confirmed {
			score *= 1.8
		} else if unfinished {
			score *= 2
		} else if report || choice && answer != "" {
			score *= 1.45
		}
		if literal || version && memoryMatch(`\b\d+\.\d+\.\d+\b`, body) {
			score *= 1.5
		}
		if score > 0 {
			r.score = score
			ranked = append(ranked, r)
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	out := make([]memoryDoc, len(ranked))
	for i, r := range ranked {
		out[i] = r.doc
	}
	return out
}
