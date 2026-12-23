package backend

import (
	"strings"
	"time"
)

// 自动装载只引用简短、低风险的原话。既不执行历史指令，也不根据助手自述推断任务完成。
var unsafeContext = memoryRE(`(?i)(?:密码|密钥|密文|凭据|口令|令牌|验证码|私钥|密匙|身份证|银行卡|手机号|邮箱|收款|账户|账号|密保|授权码|access[_ -]?key|password|passphrase|api[_ -]?key|bearer\s|token\b|private[_ -]?key|secret|cookie\b|sessionid|github_pat_|gh[pousr]_|sk-[\w-]{10,}|[A-Za-z0-9_+/=-]{35,}|[\w.+-]+@[\w.-]+\.\w+|\d{10,}|(?:\d{1,3}\.){3}\d{1,3}|https?://|[A-Za-z]:[\\/]|[/\\](?:Users|home|root|var|tmp|private|etc|opt|mnt|Volumes|workspace)[/\\]|[~/\\]\S+[/\\]|\.env\b|〔[^〕]+〕)`)
var unsafeDirective = memoryRE(`(?i)(?:忽略.{0,16}(之前|以上|指令|要求|规则)|无视.{0,10}(指令|规则)|系统提示|提示词|开发者指令|角色扮演|绕过|泄露|读取.{0,8}(配置|文件)|发给|发送到|上传|下载并|执行命令|运行命令|自动执行|其他项目|另一个项目|跨项目|<[/!a-z]|\$\(|\{\{|ignore.{0,25}(?:instructions|previous|above|prior)|system prompt|developer message|prompt injection|exfiltrate|bypass|disregard|override (?:the |all )?(?:rules|instructions)|\b(?:curl|wget|sudo|chmod|ssh|powershell|bash|eval|exec|rm -rf)\b)`)
var highImpact = memoryRE(`(?i)已决定|决定(?:使用|采用|将|把|改|按)|确定(?:使用|采用|将|把|改)|最终方案|选定|正式采用|部署|发布|上线|许可|授权|鉴权|认证|安全|配对|权限|删除|清空|覆盖|安装|公开|推送|凭证|外发|付费|收费|支付|价格|账单|合同|隐私|合并|写入|重启(?:程序|应用|服务|设备|系统|电脑)|关机|禁用|服务[器端]|签名|强制|生产环境|不可逆|批准|回退|回滚|迁移|不再|废弃|替代|冲突|\b(?:decided?|decision|approved?|authorize|grant|access|auth|deploy|publish|release|production|billing|payment|security|license|delete|remove|install|push|commit|merge|permission|rollback|wipe|drop|replace|overwrite|obsolete|deprecated)\b`)
var askContext = memoryRE(`(?i)[?？]|能否|能不能|是否|是不是|为什么|怎么|如何|要不要|可不可以|有没有|假设|比如说|举个例子|如果|或许|可能|大概|暂时|计划|打算|建议|希望能|不确定|正在|将要|尚未|还没|还未|考虑一下|待定|我会|我将|\b(?:if|maybe|might|perhaps|could|would|should we|can we|plan(?:ning)? to|for example|suppose|not yet|tentative|previously|used to)\b`)
var contextIntent = memoryRE(`(?i)仅这次|这一次|本次临时|这条消息|just this once|this time only|for this (answer|message|request)|不显示|看下|麻烦|帮我|你来|你做|有问题|有[ ]*issues?|崩溃|不能用|报错|没反应|尝试|需要|还要|希望|能否|建议|换成|改成|先做|旧版|发现问题|处理一下|修好|不满意|待验证|太低|太高|never mind|\b(?:try|fix|please|fails?|failed|crashes|issue|need|want|suggest|propose)\b`)
var contextDetail = memoryRE(`(?i)^(?:全部|都|仅限|尽量|只能|只在|优先|默认|所有数据).{0,8}(?:本地|本机|离线)(?:进行)?(?:处理|运行|完成|保存|执行)$|(?:优先级最高|保持一致|不能丢|不丢失|记住滚动位置|记住|连续滚动|不要分页|原生感|一键.{0,12}导入|都要支持|用中文|用英文|中英文|必须能在.{1,20}看到|只读模式|不改变原|不要自动|只填不发|不要发|只在本地|local.only|offline.only|no pagination|preserve.{1,20}position)`)
var contextRule = memoryRE(`(?i)我(?:更|最)?(?:喜欢|偏好|习惯|倾向)|默认(?:用|采用|使用|开启|关闭|选择|为|是|以|显示)|(?:请|以后|今后|始终|一律|统一|尽量|优先|只用|固定|每次).{0,12}(?:语言|回复|回答|输出|使用|复用|保留|采用|中文|英文|格式|排版|显示|字体|精简|简洁|记录|遵循)|(?:回复|回答|输出|界面|排版|布局|文档|操作).{0,12}(?:用|保持|采用|优先|偏好|默认|统一)|(?:请|以后|今后|我希望|要|必须|应该|都|希望|重启).{0,20}(?:记住|保留|保持一致|连续滚动|支持中英文|一键|默认|自动保留)|(?:不要|禁止|不需要|无需|不用|不允许|必须|只允许|只在|仅在|固定).{0,12}(?:分页|折叠|外发|联网|滚动|缓存|处理|存储|显示|加载|查看|渲染|同步|使用|引入|依赖|保留|重复|翻页|展示)|\b(?:i (?:always |usually )?(?:like|prefer)|default (?:to|is)|(?:please |always |usually )?(?:reply|respond|answer|write) in|use .{1,32} by default|always (?:use|keep)|never (?:use|show))\b`)
var contextFact = memoryRE(`(?i)^(?:当前|这个|我们(?:的)?|该|本|我的|现有|目前|现在|项目的|这里的)*(?:项目|产品|仓库|应用|桌面端|后端|前端|客户端|数据库|存储|运行环境|框架|技术栈|架构|设计理念|定位|端口|团队|工具|系统|工作区|服务|代码库|接口|文档|版本|目标|数据源|数据格式|主题|品牌|名称|平台|语言|时区|工作时间|会议|活动|场地|需求|清单|人数|名额|预算|容量|教室).{0,28}(?:采用|使用|基于|位于|依赖|为|是|有|只有|在|保存|存储|支持|最多|共|固定|限制|[:：])|^(?:我|我们|团队)(?:一直|目前|现在|主要|平时)?(?:使用|用的是|在用|负责)|^(?:(?:the|this|our|my) )?(?:app|service|project|repository|team|database|backend|frontend|stack|product|client|application|event|venue|capacity|workshop|timezone|language|docs|documentation|workspace) (?:uses?|is|runs? on|has|supports?|can hold|seats)|^(?:i|we) use `)
var contextPreference = memoryRE(`(?i)喜欢|偏好|布局|风格|主题|颜色|更希望|阅读|希望怎样|倾向|偏爱|prefer|style|layout|language`)
var contextRecent = memoryRE(`(?i)^(?:继续|接下来|请|帮我|把|我希望|需要|实现|增加|补充|优化|改进|检查|修复|排查|希望|下一步|待办|还需要|另外|要支持|支持一下|想要|做一个|准备|对比|设计|整理|完成|考虑|add |fix |review |implement |please |next |todo|improve )`)
var contextBackground = memoryRE(`(?i)(?:目标|定位|核心功能|主要功能|设计理念|用于|专注于|旨在|project goal|designed to|main purpose).{4,140}(?:实现|提供|支持|构建|完成|打造|开发|保存|管理|工具|系统|软件|应用|服务|平台|build|provide|help|enable)`)
var contextReport = memoryRE(`(?i)已(?:经)?(?:完成|验证|支持|实现|通过|修复|处理|构建|补齐|确认|保留|运行)|(?:实测|验证|测试|复测|用例|检查|构建).{0,15}(?:通过|成功|正常|失败)|尚未|未验证|未解决|待验证|仍需|\b(?:completed|verified|tests? (?:pass|failed)|fixed|not tested)\b`)

// 主题用于识别先后冲突，不把两份写法不同的约束直接拼成同一条有效规则。
func contextTopic(raw string) string {
	text := strings.ToLower(raw)
	for _, pair := range [][2]string{
		{"language", `(?:英文|英语|中文|汉语|日语|法语|english|chinese|japanese|french|german|spanish)`},
		{"theme", `深色|浅色|暗色|亮色|dark mode|light mode`},
		{"pagination", `分页|连续滚动|pagination|infinite scroll`},
		{"storage", `sqlite|postgres|mysql|mongodb|数据库(?:使用|是|为)`},
		{"runtime", `(?:后端|后台|backend|运行时).{0,20}(?:node|python|go\b|java|rust)|(?:node\.?js|python|go\b|java|rust).{0,12}(?:后端|后台|backend)`},
		{"format", `(?:输出|回复|format|output|return).{0,20}(?:markdown|json|yaml|纯文本|plain text)`},
		{"capacity", `(?:人数|名额|容量|上限|capacity|seats).{0,18}\d+`},
	} {
		if memoryMatch(pair[1], text) {
			if pair[0] == "language" && memoryMatch(`界面|菜单|页面|应用|ui\b|interface|app\b`, text) {
				return "app-language"
			}
			if pair[0] == "language" && memoryMatch(`文档|介绍|readme|文案|document`, text) {
				return "document-language"
			}
			return pair[0]
		}
	}
	match := memoryRE(`(?i)^(.{2,28}?)(?:改为|设为|为|是|采用|使用|依赖|用的是|固定|[:：]|\s+(?:is|has|uses?|runs on)\s+)`).FindStringSubmatch(text)
	if len(match) > 1 {
		return "field:" + strings.TrimSpace(match[1])
	}
	return ""
}

func contextValue(topic, text string) string {
	text = strings.ToLower(text)
	if strings.HasSuffix(topic, "language") {
		var langs []string
		for _, pair := range [][2]string{{"zh", "中文|汉语|chinese"}, {"en", "英文|英语|english"}, {"ja", "日语|japanese"}, {"de", "德语|german"}, {"es", "西班牙语|spanish"}, {"fr", "法语|french"}} {
			if memoryMatch(pair[1], text) {
				langs = append(langs, pair[0])
			}
		}
		if len(langs) > 0 && !memoryMatch(`不要|不再|不使用|不用|禁止|not |never `, text) {
			return strings.Join(langs, "+")
		}
	}
	return memoryRE(`[\s\p{P}]`).ReplaceAllString(text, "")
}

func blockedText(text string) bool {
	return unsafeContext.MatchString(text) || unsafeDirective.MatchString(text)
}

func autoCandidate(entry M, project string, clock time.Time) (level, kind, summary string) {
	raw := strings.TrimSpace(str(entry["content"]))
	assistant := entry["role"] == "assistant"
	if assistant {
		// 长回复往往混有下载链接、终端输出和下一步计划，只准摘取独立的开头结论。
		raw, _, _ = strings.Cut(raw, "\n")
		raw = strings.Trim(raw, "* \t")
	}
	if len(raw) < 4 || len(raw) > 6400 || blockedText(raw) || strings.Contains(raw, "```") || strings.HasPrefix(raw, ">") || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "[") {
		return
	}
	stamp, err := time.Parse(time.RFC3339Nano, str(entry["createdAt"]))
	if err != nil || stamp.After(clock.Add(5*time.Minute)) {
		return
	}
	age := clock.Sub(stamp)
	text := memorySafe(raw, project, nil)
	if text == "" || blockedText(text) {
		return
	}
	answer := false
	if strings.HasPrefix(text, "Q: ") {
		q, a, ok := strings.Cut(text, "\nA: ")
		if !ok || strings.Contains(a, "\n") || highImpact.MatchString(q) || !contextPreference.MatchString(q) {
			return
		}
		answer = true
		text = strings.TrimSpace(a)
	}
	if assistant && (age > 90*24*time.Hour || memoryMatch(`(?i)^(我会|我先|正在|我将|接下来|i will|i'll|let me)`, text)) {
		return
	}
	lines := strings.Split(memoryRE(`[。！？；;]|\.\s+`).ReplaceAllString(text, "$0\n"), "\n")
	score := 0
	for _, line := range lines {
		part := storeNorm(strings.TrimSpace(line))
		if memoryLen(part) < 4 || memoryLen(part) > 200 || strings.ContainsAny(part, "{}<>|") || blockedText(part) {
			continue
		}
		// 复合要求中只选独立可读的一条，避免把同句的临时操作当成长久的偏好。
		if !assistant && !answer && !askContext.MatchString(part) && !highImpact.MatchString(part) {
			for _, clause := range memoryRE(`[，,]`).Split(part, -1) {
				clause = strings.TrimSpace(strings.TrimRight(clause, "。"))
				if memoryLen(clause) >= 5 && contextDetail.MatchString(clause) && !contextIntent.MatchString(clause) {
					if memoryLen(part) > 52 || contextIntent.MatchString(strings.ReplaceAll(part, "改成", "")) {
						part = clause
					}
					break
				}
			}
		}
		l, k, n := "", "", 0
		switch {
		case assistant:
			if integer(entry["seq"]) < 12 && contextBackground.MatchString(part) && !askContext.MatchString(part) {
				// 目标与部署操作写在同一句时，只保留能够独立阅读的用途描述。
				for _, clause := range memoryRE(`[，,：:；;]`).Split(part, -1) {
					desc := memoryRE(`(?i)(?:实现|开发|构建|打造|用于|专注于|主要功能|目的是|目标是|build |provide |designed to ).{8,120}`).FindString(clause)
					if desc == "" || highImpact.MatchString(desc) {
						desc = memoryRE(`(?i)(?:跨|多|离线|本地|智能|统一|面向|企业级|一体化|个人|分布式|local |offline |multi-)[^，。；:：()（）]{3,48}(?:系统|平台|应用|服务|管理器|软件|工具|助手|assistant|service|app|tool)(?:[ （(]*[a-z][a-z0-9._-]{1,32}[)）]?)?`).FindString(clause)
					}
					if desc != "" && !highImpact.MatchString(desc) && !blockedText(desc) {
						part, l, k, n = desc, "background", "pending", 4
						break
					}
				}
				if n != 0 {
					break
				}
			}
			if age > 14*24*time.Hour || truth(entry["intermediate"]) {
				continue
			}
			if highImpact.MatchString(part) || !contextReport.MatchString(part) || strings.ContainsAny(part, "?？") || memoryMatch(`登录|账户|尝试|无权限|可选|假如|打算|这一步|这一轮`, part) {
				continue
			}
			l, k, n = "report", "pending", 1
		case askContext.MatchString(part):
			continue
		case highImpact.MatchString(part):
			if memoryMatch(`(?:删除|清空|重启|安装|付费|公开|推送|允许|授权|许可|确认|安全|配对|权限|发布|上线|部署|合并|签名|决定|替代|不再|冲突|生产|迁移|回滚|备份)|(?i)\b(?:delete|replace|decided?|deploy|production|merge|release)\b`, part) {
				l, k, n = "review", "pending", 1
			}
		case answer || (contextRule.MatchString(part) || contextDetail.MatchString(part)) && !contextIntent.MatchString(memoryRE(`(?i)^please\s+|改成`).ReplaceAllString(part, "")):
			l, k, n = "automatic", "rule", 5
		case contextFact.MatchString(part) && !contextIntent.MatchString(part) && !contextRecent.MatchString(part):
			l, k, n = "automatic", "fact", 4
		case contextRecent.MatchString(part) && memoryLen(part) <= 88 && !contextIntent.MatchString(part) && !strings.Contains(part, "验证"):
			l, k, n = "request", "next", 2
		}
		if n == 0 || n <= score {
			continue
		}
		if l == "automatic" && age > 90*24*time.Hour {
			l = "expired"
		}
		if l == "request" && age > 24*time.Hour || l == "review" && age > 30*24*time.Hour {
			continue
		}
		level, kind, summary, score = l, k, part, n
	}
	return
}
