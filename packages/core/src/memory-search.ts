import { tokenizeForFts } from './tokenizer.js';

// 符号、单独的 C++ 等名称以及超过索引长度的标识符，都需要按原文匹配。
export function useLiteralSearch(q: string): boolean {
  if (!q) return false;
  const lower = q.toLowerCase();
  if (!/\s/.test(q)) {
    if (/[+#]/.test(q) || /[a-z0-9_]{65}/.test(lower)) return true;
    // 文件名中的点和连字符需一起匹配，不能把分散在正文中的词拼成附件命中。
    if (/\S\.[a-z][a-z0-9]{0,9}$/.test(lower)) return true;
    if (/(?![\x00-\x7f\u3400-\u9fff\uf900-\ufaff])[\p{L}\p{M}\p{So}]/u.test(q)) return true;
  }
  return !/[\u3400-\u9fff\uf900-\ufaffa-z0-9]/.test(lower);
}

// 组合搜索保留每个原文条件，普通词继续用全文索引。纯符号短语按完整输入匹配。
export function splitSearch(q: string) {
  if (useLiteralSearch(q)) return { words: '', literals: [q] };
  const words: string[] = [];
  const literals = new Set<string>();
  for (const term of q.split(/\s+/).filter(Boolean)) {
    if (useLiteralSearch(term)) literals.add(term);
    else words.push(term);
  }
  return { words: words.join(' '), literals: [...literals] };
}

// 只在问题末句判断具体操作和指标，不把“更多”“今天”等泛词扩展成全库筛选条件。
const intents = [
  '顶部 顶端 开头 最上面 页首', '底部 末尾 最下面 页尾', '更多 二级菜单 子菜单',
  '收进 移进 合到 合并', '按天 每日 每天 今天 当日', '指标 统计',
].map((line) => line.split(' '));

// 只在同一组内做一次扩展，避免把“验证登录”这类组合词层层扩展成无关概念。
const vocabulary = [
  '鉴权 认证 配对 authentication auth pairing', '权限 授权 authorization permission',
  '令牌 token', '凭据 credential credentials', '隐私 privacy', '脱敏 遮盖 redact',
  '只读 read-only readonly', '本机 本地 local', '离线 offline', '回环 localhost 127.0.0.1',
  '标准输入输出 标准输入 标准输出 stdio stdin stdout', '命令行 cli', '终端 terminal',
  '客户端 client', '服务端 服务器 server', '插件 扩展 extension plugin', '浏览器 browser',
  '安装 装软件 install installation', '卸载 uninstall', '下载 download', '模拟 仿真 mock simulation',
  '测试 测试用例 验证 核对 检查 tests test testing verify validation', '回归 regression', '验收 联调 acceptance', '构建 打包 build packaging',
  '部署 deploy deployment', '发布 release', '修复 修正 fix', '错误 报错 error', '崩溃 闪退 crash',
  '界面 布局 分栏 ui layout interface', '主题 theme', '浅色 亮色 light', '深色 暗色 dark',
  '列表 list', '阅读区 阅读面板 阅读器 reader', 'mac macos', '桌面 desktop',
  '竞品 对标 竞争产品 competitor', '调研 分析 评估 analysis research', '报告 report',
  '版本 版本号 version', '配置 设置 config settings', '日志 log logs', '存储 storage',
  '数据库 database db', '备份 backup', '恢复 restore', '同步 sync', '导入 import', '导出 export',
  '检索 搜索 查询 search retrieval', '召回 recall', '记忆 memory memories', '向量 embedding embeddings',
  '接力 交接 接手 handoff', '规则 约束 rule constraint', '决定 决策 decision', '待办 下一步 todo',
  '偏好 喜欢 preference preferences', '样式 风格 style appearance', '设计 视觉 design',
  '进度 进展 状态 progress status', '兼容 适配 保留 compatibility compatible',
  '发布包 安装包 installer package', '外观 视觉 界面 主题 截图 分栏 appearance screenshot',
  '评估 对比 比较 compare comparison', '调查 调研 研究 research',
  '组件 component', '渲染 renderer render', '会话 conversation',
  '语句 sql statement', '搭建 建立 初始化',
  '协议 protocol', '进程 process', '连接 connection', '打包文件 bundle', '标识符 id ids',
  '反重力 antigravity', 'dsh harness', '千问 qwen', '深度求索 deepseek',
].map((line) => line.split(' '));

function normalize(value: string) {
  return value.normalize('NFKC').toLowerCase().replace(/\s+/g, ' ').trim();
}

function contains(value: string, term: string) {
  if (/^[a-z0-9_]+$/.test(term)) return new RegExp(`\\b${term}\\b`).test(value);
  return value.includes(term);
}

export function memoryTerms(query: string) {
  const text = normalize(query).slice(0, 512);
  const terms = [...new Set(tokenizeForFts(text).split(' ').filter((t) => t.length > 1))].slice(0, 32);
  const groups = vocabulary.filter((group) => group.some((term) => contains(text, term)));
  // 协议名称可以回答上位概念，反过来不能把不同协议互当作别名。
  if (contains(text, '协议') || contains(text, 'protocol')) groups.push(['stdio', 'http', 'websocket', 'grpc']);
  const target = text.replace(/(?:的)?(?:最新|最近)?(?:进度|进展|状态|消息|记录|对话|会话)?[?。]*$/, '').trim();
  return { text, terms, groups, target };
}

type Candidate = {
  text: string; category?: string; confirmed?: boolean;
  source?: string; conversation?: string; seq?: number; role?: string;
};

// 明确询问量值时，避免仅因同一主题就把不含该量值的段落当作出处。
function measurement(text: string) {
  const unit = text.match(/(?<!哪)(?:多少|几)\s*(毫秒|秒|分钟|小时|天|像素|字节|[kmgt]i?b|兆|ms|px|个?字符?|帧|根|条|个|轮|次|项|家|份|页|行)[^，,。]{0,12}[?。]?$/)?.[1];
  if (unit) {
    const units: Record<string, string> = {
      '毫秒': '毫秒|ms', ms: '毫秒|ms', '秒': '秒|s\\b', '像素': '像素|px', px: '像素|px',
      '字': '个?字符?', '个字': '个?字符?', '字符': '个?字符?', '个字符': '个?字符?',
      '兆': '兆|mi?b\\b', mb: '兆|mi?b\\b', mib: '兆|mi?b\\b', '根': '根|指',
      '家': '家|个(?:厂商|品牌|公司|商家|产品)', '份': '份|个', '字节': '字节|bytes?', '天': '天|days?', '分钟': '分钟|min\\b', '小时': '小时|hours?',
    };
    // 泛量词要连同对象核对，防止把同段中其他对象的数量当作答案。
    const counted = unit === '个' && text.match(/(?:多少|几)\s*个(?:[^,。!?]{1,10}的)?([\u3400-\u9fff]{2})(?:[?。]|作为|分别|$)/)?.[1];
    const amount = `(?!(?<=[上下另每这那])一)[0-9一二三四五六七八九十百千万两]{1,16}[\\s*]*(?:${units[unit] || unit})`;
    if (!counted) return new RegExp(amount, 'g');
    const following = `(?=[a-z0-9\\s-]{0,12}[\u3400-\u9fff]{0,2}${counted})`;
    const preceding = `(?<=${counted}(?:总数|数量|数)?[为是:共约有\\s]{0,4})`;
    return new RegExp(`${amount}${following}|${preceding}${amount}`, 'g');
  }
  const question = text.split(/[,。!?]/).filter(Boolean).at(-1) || text;
  if (/多少|多大|多久|几倍/.test(question)) {
    if (/耗时|时长|多久/.test(question)) return /\d[\s*]*(?:[μm]?s\b|毫秒|秒|分钟|小时|天|周|日|个月|年)/g;
    if (/价格|售价|费用|成本|单价|多少钱/.test(text)) return /[¥$€]\s*\d|\d[\s*]*(?:元|美元|欧元|块钱)|免费/g;
    if (/分辨率|像素|宽高|尺寸/.test(question)) return /\d\s*(?:[x×*]\s*\d|px\b|像素|[kp]\b)/g;
    if (/直径|半径|厚度/.test(question)) return /\d\s*(?:[kcmμ]?m\b|英寸|寸|米|厘米|毫米|公里)/g;
    if (/大小|存储|容量|空间|体积|内存|(?:包|文件|附件).{0,5}多大/.test(text)) return /\d[\s*]*(?:[kmgt]i?b\b|字节|兆|吉)/g;
    if (/几倍/.test(question)) return /\d[\s*]*(?:倍|x\b|×)/g;
  }
  if (/率(?:是|为)?多少|百分之几|百分比(?:是|为)?多少/.test(text)) return /\d\s*%|百分之/g;
  if (/(?:在|到|从|于|每[天日])几点|几点(?:钟|[?。]|$)|几时[?。]?$/.test(text)) return /(?:\b(?:[01]?\d|2[0-3]):[0-5]\d\b|[0-9一二三四五六七八九十]点)/g;
}

// 问具体属性时要求正文支持该属性。平台、主题和来源本身不能证明某个设置或操作存在。
const fields: [RegExp, RegExp][] = [
  [/文件(?:全?名|具体|叫|的名).{0,8}(?:什么|哪)|(?:哪|什么).{0,4}文件名/, /[\w\p{Script=Han}-]{1,128}\.[a-z][a-z0-9]{0,10}\b|命名为|文件名[为是:]/u],
  [/哪(?:一)?家.{1,10}(?:站|商店|服务|厂商|平台)/, /(?:站点|镜像|商店|服务商|厂商|平台)(?:名|为|是|:)|(?:https?:\/\/|[\w-]+\.(?:com|cn|io|dev))|\w+ (?:store|mirror)|[\u3400-\u9fff]{2,6}(?:镜像站|应用商店)/],
  [/(?:哪个|什么|哪种).{0,5}管理器/, /管理器|manager|npm|yarn|bun\b|pip\b|brew\b|cargo\b/],
  [/(?:哪种|什么).{0,5}格式/, /格式|扩展名|\b(?:jsonl?|markdown|md|txt|csv|xml|yaml|html|zip|pdf)\b/],
  [/(?:什么|怎样的)提示/, /提示|提醒|警告|弹出|显示["“]|toast|warning/],
  [/绝对路径/, /(?:^|[\s`'"(:=\[])(?:\/[^/ ]|[a-z]:[\\/])/],
  [/(?:版本号|系统版本).{0,10}(?:什么|哪|多少)/, /\bv?\d+\.\d+\b(?!\s*(?:秒|分钟|毫秒|ms|[kmgt]i?b))|(?:版本|macos|windows|node)\s*v?\d+/],
  [/\bid\s*(?:是|为|叫|等于)?\s*(?:什么|多少|哪个)/, /\bid\b\s*[:=为是]\s*[\w-]+|\b[a-p]{32}\b|\b[\da-f]{8}-[\da-f-]{27}\b/],
  [/默认.{0,10}(?:选|按钮|选项)|(?:选|按钮|选项).{0,6}默认/, /(?:默认|预选|自动选|default).{0,18}(?:选|按钮|确认|确定|取消|保留|覆盖|跳过|焦点)|(?:选项|按钮).{0,12}默认/],
  [/十六进制|色值/, /(?:#|0x)[a-f\d]{3,8}\b|色值|rgba?\(/],
  [/(?:哪种|哪个|什么).{0,4}字体/, /字体|font|黑体|宋体|serif|sans|苹方/],
  [/字号/, /字号|font-size|\d\s*(?:px|pt|磅)/],
  [/预设|配色/, /预设|配色|色板|色彩|preset|palette|color scheme/],
  [/(?:哈希|摘要|散列|校验)算法/, /sha-?\d|md5|crc\d|blake|xxhash|fnv|murmur/],
];

// 仅限制问题明确指定的条件，保留中英文同义表达。
const qualifiers = [
  /无痕|隐身|隐私窗口|incognito|inprivate/, /断点|续传|checkpoint|resume/,
  /多屏|双屏|显示器|屏幕|monitor/, /拼音|pinyin/, /日文|日语|japanese/,
  /有效期|过期|失效|ttl\b/, /弹窗|对话框|提示框|dialog/, /订阅|包月|月费|月付|subscription/,
  /域名|domain/, /备用|备选|候选名|替代名|alternative/,
];

function measureSubject(text: string) {
  if (/分辨率[^,。!?]*(?:多少|多大)/.test(text)) return /分辨率|像素|图像|图片|缩放|resize|resolution/;
  if (/有效期|过期|失效/.test(text)) return /有效|过期|失效|ttl\b|到期/;
  if (/(?:每|单)页/.test(text)) return /页|page/;
  if (/最坏|最慢|最长耗时|峰值延迟/.test(text)) return /最坏|最慢|最长|峰值|最大|上界|worst|max\b/;
  if (/比.{1,10}(?:少|多|降|升|节省|缩短|加快)/.test(text)) return /比|少|多|降|升|节省|缩短|加快|[→↓↑]|从.+到/;
  if (/(?:每|单)个?[^,。]{0,4}(?:进程|线程|实例)/.test(text)) return /进程|线程|实例|process|worker/;
}

function measureContext(body: string, hits: string[], measure: RegExp, subject?: RegExp) {
  let nearby = 0;
  for (const match of body.matchAll(measure)) {
    const before = body.slice(Math.max(0, match.index - 32), match.index);
    const after = body.slice(match.index + match[0].length, match.index + match[0].length + 32);
    if (subject && !subject.test(before.split(/[,。!?;]/).at(-1)! + after.split(/[,。!?;]/)[0])) continue;
    const context = before + match[0] + after;
    const count = hits.filter((term) => !match[0].includes(term) && contains(context, term)).length;
    nearby = Math.max(nearby, count);
    if (nearby >= 5) return 5;
  }
  return nearby;
}

export function sourceMatch(text: string, target: string, source?: string) {
  if (!source) return;
  const name = normalize(source);
  const names = name === 'deepseek harness' ? [name, 'dsh'] : vocabulary.find((group) => group.includes(name)) || [name];
  if (names.includes(target)) return 'direct';
  if (names.some((term) => contains(text, term))) return 'mentioned';
}

// 摘要和来源独立匹配。精确短语优先，分词按在项目内的稀有程度加权，别名只补充一次。
export function rankMemory<T extends Candidate>(docs: T[], query: string, similarities?: number[]): T[] {
  if (!query.trim() || !docs.length) return docs;
  const { text, terms, groups, target } = memoryTerms(query);
  const brief = terms.length < 12;
  const measure = measurement(text);
  const question = /\?|多少|几[个条]|哪[个种套]|什么|怎么|如何/.test(text);
  const focus = text.split(/[,。!?]/).filter(Boolean).at(-1) || text;
  const required = question ? fields.filter(([ask]) => ask.test(focus)).map(([, rule]) =>
    brief ? rule : new RegExp(rule.source, rule.flags + 'g')) : [];
  const excluded = /编码|字符集/.test(focus) ? focus.match(/非\s*([a-z][a-z0-9_-]+)/)?.[1] : undefined;
  const conditions = question && !/或|不谈|不考虑|忽略/.test(text)
    ? qualifiers.filter((rule) => rule.test(text)) : [];
  if (excluded) {
    required.push(/\b(?:utf-?\d+|gbk|gb\d+|big5|iso-?8859|shift[-_]jis|ascii|windows-\d+)\b/g);
  }
  const options = question ? focus.match(/([\u3400-\u9fff]{2})还是([\u3400-\u9fff]{2,8})$/) : null;
  const subject = measure && measureSubject(text);
  const focusGroups = intents.filter((group) => group.some((term) => contains(focus, term)));
  const quoted = [...text.matchAll(/[“"`]([^”"`\n]{1,64})[”"`]/g)].map((match) => match[1]);
  // 连续的英文技术短语比文档中分散出现的翻译词更能定位原文。
  const phrases = text.match(/\b[a-z][\w-]{4,}(?: [a-z][\w-]*)+\b/g) || [];
  const symbols = (text.match(/\b(?:[a-z]+\d+|[a-z]+[-_][a-z_]+)\b/g) || [])
    .filter((id) => !groups.some((group) => group.includes(id)));
  const version = brief && /版本|\bversion\b/.test(text);
  const aliasQuery = groups.some((group) => group.includes(text));
  const lowSimilarity = !brief && similarities?.length === docs.length && similarities.every((s) => s < 0.4);
  const identifiers = terms.some((term) => /^[a-z]/.test(term));
  const keywords = terms.filter((term) => !/^(哪里|在哪|什么|哪些|怎么|如何|多少|几个|是否|哪个|为何|可以|应该|需要|一下|以前|后来|那个|当时|最后|一个|最多|每个|怎样|找到|之后|时候|保持|才能|然后)$/.test(term))
    .sort((a, b) => text.indexOf(a) - text.indexOf(b));
  const progress = (brief && /验收/.test(text)) || /进度|进展|交接|接手|未完成|没.{0,3}完|待办|剩余|下一步|接下来|之后.{0,4}(?:先|还|要|做)|progress|status|handoff/.test(text);
  const factual = /能否|能.{1,10}吗|会不会/.test(focus);
  const preference = brief || /偏好|选择|要求|允许|批准|确认|同意/.test(text);
  const research = /对比|比较|对标|竞品|调研|分析|评估|研究|报告|compare|research|analysis|competitor/.test(text);
  const latest = new Map<string, number>();
  for (const doc of docs) {
    if (doc.conversation && doc.seq !== undefined && doc.role === 'assistant') {
      latest.set(doc.conversation, Math.max(latest.get(doc.conversation) ?? -1, doc.seq));
    }
  }
  const frequency = new Map<string, number>();
  const groupFrequency = new Map<string[], number>();
  const rows = docs.map((doc, i) => {
    const body = normalize(doc.text);
    const category = normalize(doc.category || '');
    const hits = keywords.filter((term) => contains(body, term));
    for (const term of hits) frequency.set(term, (frequency.get(term) || 0) + 1);
    const aliases = groups.filter((group) => group.some((term) => contains(body, term) || contains(category, term)));
    for (const group of aliases) groupFrequency.set(group, (groupFrequency.get(group) || 0) + 1);
    const reply = /^Q: [\s\S]+\nA: (\S[\s\S]*)/.exec(doc.text)?.[1];
    const answer = reply ? normalize(reply) : '';
    const decision = answer && (hits.some((term) => contains(answer, term)) ||
      aliases.some((group) => group.some((term) => contains(answer, term))));
    const source = category.includes(text) || (brief && keywords.some((term) => contains(category, term)));
    const own = sourceMatch(text, target, doc.source);
    const lastReply = !!doc.conversation && doc.role === 'assistant' && doc.seq === latest.get(doc.conversation);
    const report = research && brief && /^##+\s/m.test(doc.text) && /\b\d+\.\d+|\.md\b|报告|结论/.test(body);
    const literal = quoted.some((phrase) => body.includes(phrase));
    const content = excluded ? body.replaceAll(excluded, '') : body;
    const specific = (!symbols.length || symbols.some((symbol) => body.includes(symbol) || category.includes(symbol))) &&
      (!options || body.includes(options[1]) || body.includes(options[2])) &&
      conditions.every((rule) => rule.test(body)) &&
      required.every((rule) => brief ? !!content.match(rule) : measureContext(content, hits, rule) >= 3);
    const nearby = measure ? measureContext(body, hits, measure, subject) : 0;
    // 长问题通常先交代背景，再问具体操作。优先考虑在同一句中同时出现动作和对象的出处。
    const focused = !brief && !measure && focusGroups.length > 0 && body.split(/[。!?]/).some((sentence) => {
      const matched = focusGroups.filter((group) => group.some((term) => contains(sentence, term)));
      if (matched.length !== 1) return matched.length > 1;
      return hits.some((hit) => focus.includes(hit) && !matched[0].some((term) => term.includes(hit)) && contains(sentence, hit));
    });
    const phrase = phrases.some((part) => body.includes(part));
    const numbered = version && /\b\d+\.\d+\.\d+\b/.test(body);
    const unfinished = progress && /正在(?:进行|完成|展开|执行|处理|开发|验证)|待完成|未完成|进行中|in progress/.test(body) &&
      /已|通过|落地|done|pass/.test(body);
    return {
      doc, hits, aliases, source, answer, decision, own, lastReply, report, numbered, unfinished, literal, specific, nearby, focused, phrase,
      exact: body.includes(text), similarity: similarities?.[i] || 0,
    };
  });
  const scored = rows.map((row) => {
    // 直接询问来源时优先该来源的最后答复，正文里转述工具名的其他消息仍可检索。
    if (row.own === 'direct') return { doc: row.doc, score: row.lastReply ? 5 : 2 + row.similarity };
    const minNearby = brief || row.similarity >= 0.6 ? 1 : 2;
    if (!row.exact && (!row.specific || (measure && row.nearby < minNearby))) {
      return { doc: row.doc, score: 0 };
    }
    // 带技术标识符的长查询只碰到一个常见词时，要求有独立证据。
    const expanded = row.aliases.filter((group) => !group.some((term) => row.hits.some((hit) => term.includes(hit))));
    // 连续双字词可能只命中同一个名词，如“数据库”中的“数据”和“据库”。
    let offset = 0;
    let evidence = expanded.length;
    for (const hit of row.hits) {
      const start = text.indexOf(hit, offset);
      if (start < 0) continue;
      offset = start + hit.length;
      evidence++;
    }
    const weak = !row.exact && !row.source && terms.length >= 4 && evidence < (lowSimilarity ? 3 : 2);
    const uniqueAlias = row.hits.length <= 1 && row.aliases.some((group) => groupFrequency.get(group) === 1);
    const direct = row.aliases.length && (aliasQuery || (!identifiers && (row.answer || uniqueAlias)));
    if (!row.exact && !row.literal && !brief && !evidence && row.similarity < 0.65) {
      return { doc: row.doc, score: 0 };
    }
    if (weak && !row.literal && row.similarity < (brief ? 0.48 : 0.54) && !direct && !row.unfinished && !row.report) {
      return { doc: row.doc, score: 0 };
    }
    const matched = row.hits.reduce((sum, term) => sum + Math.log1p(docs.length / frequency.get(term)!), 0);
    const related = expanded.reduce((sum, group) => sum + Math.log1p(docs.length / groupFrequency.get(group)!), 0);
    const translated = !row.hits.length && expanded.length >= 3;
    const lexical = (row.exact || row.literal ? 4 : row.phrase ? 2 : 0) + (row.source ? 1 : 0) + matched + related * (translated ? 1.3 : 0.8);
    // 答复比多次转述更接近选择的出处。没有相关证据时，不为凑齐条数返回弱匹配。
    const semantic = row.similarity >= (lexical > 0 ? 0.4 : 0.5) ? (row.similarity - 0.35) * 4 : 0;
    const score = lexical / (lexical + (brief ? 3 : 12)) + semantic + row.nearby * 0.12 + (row.focused ? 0.6 : 0);
    // 用户的原始选择用于核对偏好和决定。具体量值看相邻文字，避免偏好压过实测。
    const choice = !measure && (preference || evidence >= 2) && !factual;
    const primary = (choice && row.decision) || row.doc.confirmed;
    const provenance = row.own === 'mentioned' && row.hits.length ? (row.lastReply ? 1.6 : 1.4) : 1;
    const context = row.unfinished ? 2 : (row.report || (choice && row.answer)) ? 1.45 : 1;
    return { doc: row.doc, score: score * provenance * (primary ? 1.8 : context) * (row.numbered || row.literal ? 1.5 : 1) };
  });
  return scored.filter((row) => row.score > 0).sort((a, b) => b.score - a.score).map((row) => row.doc);
}
