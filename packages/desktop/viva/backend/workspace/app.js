'use strict';

const byId = id => document.getElementById(id);
const page = byId('page');
const dialog = byId('dialog');
const notice = byId('notice');
let token = '';
let connection = 0;
let info;
let active = '';
let screen = 0;
let hideNotice;
let english = (localStorage.getItem('memo-language') || navigator.language).startsWith('en');
const t = (zh, en) => english ? en : zh;
const heading = (zh, en) => el('h2', t(zh, en));
const hint = text => el('p', text, 'hint');
const stack = (...children) => box('div', 'stack', ...children);
const row = (...children) => box('div', 'row', ...children);
const card = (...children) => box('article', '', ...children);
const badge = (s, ok = false) => el('span', s, ok ? 'badge ok' : 'badge');
const date = s => s ? new Date(s).toLocaleString(english ? 'en' : 'zh-CN') : '—';
const bytes = n => n < 1024 ? n + ' B' : n < 1048576 ? (n / 1024).toFixed(1) + ' KiB' : (n / 1048576).toFixed(1) + ' MiB';
const owner = () => info.role === 'owner';

function el(tag, text, cls) {
  const element = document.createElement(tag);
  if (text !== undefined) element.textContent = text;
  if (cls) element.className = cls;
  return element;
}

function box(tag, cls, ...children) {
  const element = el(tag, undefined, cls);
  element.append(...children.filter(child => child != null));
  return element;
}

function toast(message, error = false) {
  clearTimeout(hideNotice);
  notice.hidden = false;
  notice.className = error ? 'error' : '';
  notice.textContent = message;
  hideNotice = setTimeout(() => { notice.hidden = true; }, error ? 8000 : 4000);
}

function button(label, fn, cls = '') {
  const b = el('button', label, cls);
  b.type = 'button';
  b.onclick = async () => {
    if (b.disabled) return;
    b.disabled = true;
    b.setAttribute('aria-busy', 'true');
    try { await fn(); }
    catch (error) { if (error.name !== 'AbortError') toast(error.message, true); }
    finally { b.disabled = false; b.removeAttribute('aria-busy'); }
  };
  return b;
}

function field(label, input) { return box('label', 'grow', label, input); }
function entry(placeholder = '', type = 'text', value = '') {
  const n = el(type === 'area' ? 'textarea' : 'input');
  if (type !== 'area') n.type = type;
  n.placeholder = placeholder;
  n.setAttribute('aria-label', placeholder || type);
  n.value = value;
  n.autocomplete = 'off';
  return n;
}
function choice(options, value) {
  const s = el('select');
  options.forEach(([key, text]) => s.add(new Option(text, key)));
  if (value !== undefined) s.value = value;
  return s;
}
function check(label, initial = false) {
  const input = entry(label, 'checkbox');
  input.checked = initial;
  return { input, node: box('label', 'check', input, label) };
}
function details(label, ...nodes) { return box('details', '', el('summary', label), ...nodes); }

function show(title, ...content) {
  dialog.replaceChildren(el('h2', title), stack(...content), box('footer', '', button(t('关闭','Close'), () => dialog.close())));
  if (!dialog.open) dialog.showModal();
  dialog.scrollTop = 0;
}
dialog.addEventListener('close', () => dialog.replaceChildren());

async function api(action, data = {}) {
  const current = connection;
  const file = data instanceof File;
  const headers = { Authorization: 'Bearer ' + token };
  if (file) headers['X-File-Name'] = encodeURIComponent(data.name);
  else headers['Content-Type'] = 'application/json';
  const res = await fetch('/work/' + action, {
    method: 'POST', redirect: 'error', credentials: 'omit', cache: 'no-store', headers,
    body: file ? data : JSON.stringify(data)
  });
  const result = await res.json();
  // 断开后到达的旧响应不能弹出原文，也不能让下一次登录失效。
  if (current !== connection) throw new DOMException('', 'AbortError');
  if (res.status === 401) logout();
  if (!res.ok) throw new Error(result.error || t('操作未完成', 'The action failed'));
  return result;
}

function providerOptions(allowRules = false) {
  return [[allowRules ? 'rules' : 'offline', allowRules ? t('本机规则','Local rules') : t('离线摘录','Offline excerpts')],
    ['local', t('本机模型 · 43652','Local model · 43652')], ['claude', 'Claude Code']];
}
function modelConsent(mode, timed = false) {
  if (mode !== 'local' && mode !== 'claude') return true;
  const extra = timed ? t('启用后将按设定周期处理本项目的新消息。','This enables recurring processing for this project.') : '';
  const message = mode === 'claude'
    ? t('将相关片段交给Claude Code，可能发给模型服务商并使用你的额度。继续吗？','Send selected excerpts to Claude Code? Your provider may receive the text and bill usage.')
    : t('将相关片段发给本机43652端口的模型服务，请确认你信任这个服务。','Send excerpts to your local model on port 43652? Use a trusted service.');
  return confirm(extra + '\n' + message);
}
function sourceLabel(key) {
  return ({memory:t('已确认','Confirmed'),conversation:t('对话原文','Conversation'),knowledge:t('知识库','Knowledge'),
    question:t('当前问题','Question'),proposal:t('待审核','Pending'),artifact:t('交付物','File'),team:t('团队资料','Team')})[key] || key;
}
function stateLabel(key) {
  return ({empty:t('无匹配','No match'),weak:t('弱匹配','Weak match'),hit:t('已匹配','Match'),
    open:t('待补充','Open'),resolved:t('已命中','Resolved'),taught:t('已补记','Taught'),dismissed:t('已忽略','Dismissed'),
    plan:t('计划','Plan'),decision:t('决定','Decision'),result:t('结果','Outcome'),error:t('失败','Error'),
    reader:t('只读成员','Reader'),editor:t('编辑成员','Editor'),agent:t('项目Agent','Project agent'),owner:t('所有者','Owner')})[key] || key;
}

async function original(item) {
  if (item.source === 'team') {
    show(item.name, hint(t('团队文档 · 第','Team document · #')+item.part), el('p',item.text,'quote'));
    return;
  }
  const file = item.source === 'knowledge';
  const v = file ? await api('chunk', { id: item.documentId, part: item.part }) : await api('source',{ id:item.conversationId,seq:item.seq });
  show(file ? v.name : v.title, hint(file ? '#' + v.part + ' · ' + v.heading : v.platform + ' · ' + date(v.createdAt)), el('p',v.text || v.content,'quote'));
}

function evidence(item) {
  const label = item.name || item.platform || '';
  const id = ['knowledge','team'].includes(item.source) ? item.part : item.seq + 1;
  const controls = row(badge('[' + item.number + '] ' + sourceLabel(item.source)), hint(label + ' · #' + id),
    button(t('查看原文','View source'), () => original(item),'ghost'));
  if (owner() && item.source === 'memory') {
    controls.append(button(t('分享为知识副本','Share a copy'),async () => {
      if (!confirm(t('所有当前和未来成员都可查看这份摘要。原记忆变化不会更新副本，需要在知识库中单独撤回。','Share this independent summary with all current and future members? Revoke it separately in Knowledge.'))) return;
      await api('promote',{id:item.conversationId,seq:item.seq,text:item.text});
      toast(t('已保存至知识库','Saved in Knowledge'));
    },'ghost'));
  }
  const c = card(controls,el('p',item.text,'quote result'));
  c.id = 'ref-' + item.number;
  return c;
}

function showAnswer(out, result) {
  out.replaceChildren();
  if (result.teamUnavailable) out.append(el('p',t('团队服务未连接，仅显示本地资料。请检查服务地址和成员凭据。','Shared service unavailable. Showing local results. Check the URL and credential.'),'warn'));
  if (result.unavailable) out.append(hint(t('生成服务不可用，保留检索出处。','Answer service unavailable. Review the evidence below.')));
  if (result.fallback) out.append(hint(t('本机模型未完成处理，已保留可用的排序结果。','A local model was unavailable. Showing available matches.')));
  if (result.claims?.length) {
    const answer = card(heading(...(result.mode === 'excerpt' ? ['相关原文摘录','Relevant excerpts'] : ['回答','Answer'])));
    answer.classList.add('answer');
    for (const claim of result.claims) {
      const p = el('p',claim.text,'quote');
      for (const n of claim.refs) p.append(button('[' + n + ']',()=>byId('ref-' + n)?.scrollIntoView({block:'center'}),'ghost'));
      answer.append(p);
    }
    out.append(answer);
  } else if (result.claims || !result.items?.length) {
    out.append(el('p',t('现有证据不足以回答。可调整关键词，或在记忆缺口中补充。','Insufficient evidence. Try different terms or review gaps.'),'empty'));
  }
  if (result.items?.length) out.append(row(heading('出处','Sources'),badge(stateLabel(result.quality),result.quality === 'hit')), ...result.items.map(evidence));
}

function ask(main) {
  const q = entry(t('例如，离线地图当时为什么选了蓝色路线？','Why did we pick the blue route?'),'area');
  q.maxLength = 512;
  const mode = choice(providerOptions());
  const source = choice([['',t('全部来源','All sources')],...['memory','knowledge','conversation'].map(k=>[k,sourceLabel(k)])]);
  const platform = entry(t('平台标识，可选','Platform ID, optional'));
  const kind = choice([['',t('所有类型','All types')],['decision',t('已决定','Decision')],['fact',t('事实','Fact')],['rule',t('规则','Rule')],['verified',t('已验证','Verified')]]);
  const rerank = check(t('使用本机重排服务 · 43653','Local reranking · 43653'));
  const team = check(t('同时搜索团队共享文档','Include a team knowledge base'));
  const address = entry('https://server.example/work/');
  const access = entry(t('只读或编辑成员凭据','Reader or editor credential'),'password');
  const results = stack();
  const submit = button(t('查找答案','Find answer'),async()=>{
    if (!q.value.trim()) {q.focus(); return;}
    if (owner() && !modelConsent(mode.value)) return;
    const body = {query:q.value};
    if (owner() && team.input.checked) {
      if (!address.value.trim() || !access.value.trim()) throw Error(t('请填写团队地址和凭据','Enter the team URL and credential'));
      if (!confirm(t('将把这次的检索词和成员凭据发往以下地址。请核对域名。','Send this query and member credential to the following address? Check the domain.')+'\n'+address.value)) return;
      body.team={url:address.value.trim(),credential:access.value.trim()};
    }
    if (owner()) Object.assign(body,{source:source.value,provider:mode.value,consent:mode.value==='claude',kind:kind.value,platform:platform.value.trim(),rerank:rerank.input.checked});
    results.replaceChildren(hint(t('正在读取项目证据…','Searching sources…')));
    try { showAnswer(results,await api('ask',body)); } catch (error) { results.replaceChildren(); throw error; }
  },'primary');
  q.onkeydown = event => { if ((event.metaKey||event.ctrlKey) && event.key==='Enter') submit.click(); };
  main.append(card(q,row(owner() ? source : badge(t('团队知识库','Shared documents')),owner()?mode:null,el('span','','grow'),submit),
    owner()?details(t('检索选项','Filters'),row(field(t('对话和记忆','Chats and memories'),platform),field(t('记忆类型','Memory type'),kind)),rerank.node):null,
    owner()?details(t('连接团队知识库','Connect team knowledge'),stack(team.node,address,access,hint(t('仅用于本页检索，不保存凭据。只会向该服务发送检索词。','Only for searches on this page. Credentials are not saved. Only the query is shared.')))):null),
    hint(t('Ctrl / ⌘ + Enter · 检索命中仅表示找到相关内容，请核对出处。','Ctrl / ⌘ + Enter · A match shows relevant material. Check the source.')),results);
  q.focus();
}

function pager(offset, count, advance) {
  const prev=button(t('上一页','Previous'),()=>advance(offset-50));
  const next=button(t('下一页','Next'),()=>advance(offset+50));
  prev.disabled=offset===0;
  next.disabled=count<50;
  return offset || count===50 ? row(prev,hint(String(offset/50+1)),next) : null;
}

async function gaps(main) {
  const state = choice(['open','taught','resolved','dismissed'].map(k=>[k,stateLabel(k)]));
  const list=stack();
  async function load(offset=0) {
    const rows=await api('gaps',{state:state.value,offset});
    list.replaceChildren();
    if (!rows.length) list.append(el('p',t('这里暂时没有问题。','No questions here yet.'),'empty'));
    for (const g of rows) {
      async function change(action, answer='') {
        await api('gap',{id:g.id,revision:g.revision,action,answer});
        await load(offset);
      }
      const text = entry(t('写下你核实过的答案','Enter the verified answer'),'area');
      const checkAgain = button(t('重新检索','Recheck'),async()=>{
        const r=await api('check',{id:g.id});
        const found=r.results?.items || r.results?.memories || [];
        show(t('复查结果','Recheck'),hint(t('匹配条数 ','Matches ') + r.count),
          ...found.map(x=>el('p',x.text||x.summary||x.excerpt,'quote')));
        await load(offset);
      });
      const c=card(row(badge(stateLabel(g.quality)),hint(g.tool+' · '+g.misses+t('次 · ',' misses · ')+(g.agents||'—'))),
        el('h3',g.question),hint(date(g.updated)),row(checkAgain,button(g.state==='dismissed'?t('恢复','Restore'):t('忽略','Dismiss'),()=>change(g.state==='dismissed'?'restore':'dismiss'))));
      if (g.taught && g.state==='open') c.append(el('p',t('已经补记过，最近仍未命中。','Previously taught but missed again.'),'warn'));
      if (g.state==='open') c.append(details(t('补充项目事实','Teach an answer'),stack(text,button(t('确认保存问答和记忆','Confirm and save as memory'),()=>change('teach',text.value),'primary'))));
      list.append(c);
    }
    const controls=pager(offset,rows.length,load);
    if (controls) list.append(controls);
  }
  state.onchange=()=>load().catch(e=>toast(e.message,true));
  main.append(row(state,button(t('刷新','Refresh'),()=>load())),list);
  await load();
}

async function library(main, files=false) {
  const input = entry(t('选择文件','Choose files'),'file');
  input.multiple = true;
  if (!files) input.accept='.pdf,.txt,.md,.markdown,.csv,.html,.htm,.xml,.json';
  const list=stack();
  const progress=hint('');
  const send=button(t('上传所选文件','Upload selected'),async()=>{
    if (!input.files.length) {input.click();return;}
    if (!owner() && !confirm(t('所选文件将分享给团队成员。继续吗？','The selected files will be shared with the team. Continue?'))) return;
    const batch=[...input.files];
    send.disabled=true;
    for (let i=0;i<batch.length;i++) {
      const f=batch[i];
      progress.textContent=(i+1)+' / '+batch.length+' · '+f.name;
      if (f.size > (files?5:50)*1048576 || !f.size) throw Error(t('文件为空或超过大小限制','Empty or oversized file'));
      const saved=await api(files?'deliver':'upload',f);
      if (!files && owner() && info.embedding && auto.input.checked) await api('embed',{id:saved.id});
    }
    progress.textContent=t('处理完成 · ','Processed · ')+batch.length;
    input.value='';
    await load();
  },'primary');
  const auto=check(t('同时用已授权的本机模型建立文档向量','Also embed the document with the authorized local model'),true);
  if (info.role!=='reader') main.append(card(input,row(send,hint(files?'5 MiB':'50 MiB · PDF, TXT, MD, HTML, JSON, XML, CSV')),
    owner() && !files && info.embedding ? auto.node : null,progress));
  if (!files && owner()) {
    const attachments=stack();
    async function loadAttachments(offset=0) {
      const items=await api('attachments',{offset});
      attachments.replaceChildren();
      if (!items.length) attachments.append(hint(t('没有符合格式和大小限制的已归档原件。','No archived attachments match the format and size limits.')));
      for (const a of items) {
        const save = button(t('索引正文','Index text'),async()=>{
          const result=await api('index',{id:a.id});
          if (info.embedding && auto.input.checked) await api('embed',{id:result.id});
          await loadAttachments(offset);
          await load();
        });
        attachments.append(row(el('span',a.filename,'grow'),hint(bytes(a.size)),button(t('原对话','Source'),()=>original(a),'ghost'),
          a.indexedFile?badge(t('已索引','Indexed'),true):save));
      }
      const controls=pager(offset,items.length,loadAttachments);
      if (controls) attachments.append(controls);
    }
    main.append(card(row(button(t('从已归档附件选择','Choose archived attachments'),()=>loadAttachments()),button(info.embedding?t('关闭项目语义检索','Disable embeddings'):t('连接本机向量模型','Connect embedding model'),async()=>{
      const enabled=!info.embedding;
      if (enabled && !confirm(t('请确认本机43651端口运行可信的local-embed服务。该项目的检索词和选用片段会传给它。','Trust local-embed on port 43651 with queries and selected project text?'))) return;
      await api('enable-embedding',{enabled});
      info.embedding=enabled;
      await navigate('knowledge');
    })),attachments));
  }
  main.append(list);
  async function load(offset=0) {
    const items=await api(files?'artifacts':'documents',{offset});
    list.replaceChildren();
    if (!items.length) list.append(el('p',t('这里还没有文件。','No files yet.'),'empty'));
    for (const d of items) {
      const actions=row();
      if (files) {
        actions.append(button(t('取回文件','Download'),async()=>{
          const file=await api('download',{id:d.id});
          const bytes=Uint8Array.from(atob(file.contentBase64),ch=>ch.charCodeAt(0));
          const url=URL.createObjectURL(new Blob([bytes],{type:'application/octet-stream'}));
          const link=el('a');
          link.download=file.name; link.href=url; link.click();
          setTimeout(()=>URL.revokeObjectURL(url),15000);
        }));
      } else {
        async function section(n) {
          const part=await api('chunk',{id:d.id,part:n});
          show(d.name,row(n>1?button('←',()=>section(n-1)):null,hint(n+' / '+d.chunks),n<d.chunks?button('→',()=>section(n+1)):null),el('p',part.text,'quote'));
        }
        actions.append(button(t('阅读正文','Read text'),()=>section(1)));
        if (owner() && info.embedding && d.vectors<d.chunks) actions.append(button(t('补齐向量','Embed missing sections'),async()=>{
          await api('embed',{id:d.id}); await load(offset);
        }));
      }
      if (owner() && !d.attachment) actions.append(button(d.shared?t('撤回共享','Unshare'):t('共享给团队','Share with team'),async()=>{
        if (!d.shared && !confirm(t('允许当前和未来团队成员读取该文件？已下载的副本无法收回。','Share with all current and future members? Downloads cannot be recalled.'))) return;
        await api('share',{type:files?'artifact':'document',id:d.id,enabled:!d.shared});
        await load(offset);
      }));
      if (!files && owner()) actions.append(button(t('移除','Remove'),async()=>{
        if (!confirm(t('从知识库移除该文档和索引？已归档的对话附件不受影响。','Remove this document and its index? Archived chat attachments are kept.'))) return;
        await api('remove',{id:d.id});
        await load(offset); attachmentsReset();
      },'danger'));
      const line=[bytes(d.size),date(d.created),d.author];
      if (!files) line.push(d.chunks+t('段',' sections'),d.vectors+t('段有向量',' embedded'));
      list.append(card(row(el('h3',d.name,'grow'),d.shared?badge(t('团队','Shared'),true):badge(t('项目私有','Private'))),
        hint(line.filter(Boolean).join(' · ')), files?hint('SHA-256 · '+d.digest):null,actions));
    }
    const controls=pager(offset,items.length,load);
    if (controls) list.append(controls);
  }
  function attachmentsReset(){if (owner() && !files) navigate('knowledge');}
  await load();
}

async function extract(main) {
  const data=await api('extraction');
  const cfg=data.settings;
  const mode=choice(providerOptions(true),cfg.provider||'rules');
  const profile=choice([['general',t('通用','General')],['coding',t('编程','Coding')]],cfg.profile);
  const minutes=entry(t('每隔几分钟','Minutes'),'number',cfg.minutes);
  minutes.min=1;minutes.max=1440;
  const instructions=entry(t('本项目特别需要保留什么？','What should be retained?'),'area',cfg.instructions);
  instructions.maxLength=800;
  const prior=check(t('包含尚未处理的历史消息','Include unprocessed history'),data.enabled && !cfg.since);
  const status=data.enabled?t('运行中','On'):t('未启用','Off');
  const actions=row(button(t('保存并启用','Save and enable'),async()=>{
    if (!modelConsent(mode.value,true)) return;
    await api('extract-config',{enabled:true,provider:mode.value,profile:profile.value,minutes:Number(minutes.value),
      instructions:instructions.value,history:prior.input.checked,consent:true});
    await navigate('extract');
  },'primary'));
  if (data.enabled) {
    actions.append(button(t('按已保存设置运行一批','Run a batch now'),async()=>{
      const r=await api('extract');
      toast(t('本批处理/提交候选 ','Processed / proposed ')+r.processed+' / '+r.proposed);
      await navigate('extract');
    }),button(t('关闭','Disable'),async()=>{
      await api('extract-config',{enabled:false}); await navigate('extract');
    }));
  }
  main.append(card(row(heading('提炼设置','Extraction settings'),badge(status,data.enabled)),
    row(field(t('处理方式','Mode'),mode),field(t('场景','Profile'),profile),field(t('间隔（分钟）','Interval (min)'),minutes)),
    instructions,prior.node,actions,
    data.last?hint(date(data.last.updated)+' · '+data.last.processed+t('条 · ',' processed · ')+data.last.proposed+t('条候选 ',' proposed ')+data.last.reason):null));
  main.append(heading('待审核','Pending review'));
  if (!data.review.length) main.append(el('p',t('还没有待审核的候选。','No proposals to review.'),'empty'));
  for (const v of data.review) {
    const decide=async approve=>{
      await api('review',{id:v.id,approve});
      await navigate('extract');
    };
    main.append(card(row(badge(v.kind),hint(date(v.createdAt))),el('p',v.summary,'quote'),row(
      v.current?button(t('核对来源','Source'),()=>original(v)):hint(t('来源已变化','Source changed')),
      v.current?button(t('确认','Confirm'),()=>decide(true),'primary'):null,button(t('忽略','Dismiss'),()=>decide(false)))));
  }
}

async function traces(main) {
  const agent=entry(t('Agent名称','Agent name'));
  const session=entry(t('会话编号','Session'));
  const turn=entry(t('轮次','Turn'));
  const days=choice([['7',t('最近7天','7 days')],['30',t('最近30天','30 days')],['90',t('最近90天','90 days')]]);
  const out=stack();
  async function load(offset=0){
    const v=await api('trace',{agent:agent.value,session:session.value,turn:turn.value,days:Number(days.value),offset});
    const z=v.metrics;
    const fields=[[t('调用 / 失败','Calls / Errors'),z.calls+' / '+z.errors],[t('命中 / 检索','Hits / Searches'),z.hits+' / '+z.searches],
      [t('未匹配 / 弱匹配','Miss / Weak'),z.empty+' / '+z.weak],[t('平均耗时','Mean latency'),z.avgMs+' ms'],
      [t('返回Token估算','Est. returned tokens'),z.tokens],[t('候选裁剪估算','Est. tokens omitted'),z.avoided]];
    out.replaceChildren(box('div','grid',...fields.map(([k,n])=>box('article','stat',hint(k),el('strong',String(n))))),
      hint(t('按候选原文与返回片段估算裁剪量，不能据此计算实际账单。','Estimated from candidate text and excerpts returned. This is not billing data.')));
    if (v.agents.length) out.append(details(t('按调用者统计','Activity by caller'),stack(...v.agents.map(a=>row(
      button(a.agent,()=>{agent.value=a.agent;return load();},'ghost'),
      hint(a.calls+t('次调用',' calls')+' · '+a.hits+t('次命中',' hits')+' · ≈ '+a.tokens+' tokens')
    )))));

    if (!v.calls.length) out.append(el('p',t('当前范围没有记录。','No calls in this range.'),'empty'));
    for (const c of v.calls){
      const line=row(badge(stateLabel(c.quality||c.status)),el('strong',c.tool),hint([c.agent,c.session,c.turn].filter(Boolean).join(' / ')));
      const refs=row();
      for (const r of c.refs){
        const label=sourceLabel(r.source)+' · '+r.item.slice(0,8);
        if (r.source==='artifact'||r.source==='team') refs.append(hint(label));
        else refs.append(button(label,()=>original({source:r.source,documentId:r.item,conversationId:r.item,part:r.part,seq:r.part}),'ghost'));
      }
      out.append(card(line,c.detail?el('p',c.detail):null,hint([date(c.created),c.elapsed+' ms',c.hits+t('条',' results'),c.tokens+' tokens'].join(' · ')),c.refs.length?refs:null));
    }
    const controls=pager(offset,v.calls.length,load);
    if (controls) out.append(controls);
  }
  main.append(card(row(field(t('调用者','Caller'),agent),field(t('会话','Session'),session),field(t('轮次','Turn'),turn)),row(days,button(t('查询','Filter'),()=>load(),'primary'))),out);
  await load();
}

async function learn(main){
  const folder=entry(t('留空读取整个仓库，或指定相对目录','Repository or relative subdirectory'));
  const history=choice([['local',t('本机Git历史','Local Git history')],['off',t('只看源码','Code only')],['github',t('GitHub合并PR与评审 · 需要gh','Merged GitHub PRs & reviews · gh required')]]);
  const months=entry('1–120','number','24');
  const mode=choice([['offline',t('仅生成本地项目资料','Local outlines only')],...providerOptions().slice(1)]);
  const result=stack();
  async function preview(offset=0){
    const query={folder:folder.value,history:history.value,months:Number(months.value),provider:mode.value,offset};
    const p=await api('learn',query);
    const go=button(t('确认学习这一批','Learn this batch'),async()=>{
      if (query.history==='github' && (!p.repository || !confirm(t('将使用gh读取此仓库的PR和评审。','Read PRs and reviews with gh?')+'\n'+p.repository))) return;
      if (!modelConsent(query.provider)) return;
      const data=await api('learn',{...query,head:p.head,repository:p.repository,confirm:true,consent:true});
      result.replaceChildren(card(heading('资料已入库','Knowledge indexed'),el('p',data.document.name+' · '+(data.historyCount||0)+t('条历史',' history entries')),
        data.review?hint(t('待审核 ','Pending ')+data.review.pending):null,p.next<p.total?button(t('预览下一批','Preview next batch'),()=>preview(p.next)):null));
    },'primary');
    result.replaceChildren(card(row(badge(p.head.slice(0,12)),hint(p.repository||info.project)),hint(p.files.length+' / '+p.total+t('个文件',' files')),
      el('pre',p.files.map(f=>f.name+' · '+bytes(f.size)).join('\n')),go));
  }
  main.append(card(hint(info.path),field(t('目标目录','Folder'),folder),row(field(t('资料来源','History'),history),field(t('回溯月数','Months'),months)),
    field(t('提炼方式','Processing'),mode),button(t('预览文件和提交','Preview files and revision'),()=>preview(),'primary')),result);
}

function mapView(main) {
  const q=entry(t('留空展示确认过的记忆，输入问题查看相关出处','Leave blank for memory map, or search a topic'));
  const semantic=check(t('使用已授权的本机模型计算相似度','Use the authorized local model'),info.embedding);
  const out=stack();
  async function render() {
    const {nodes,edges,semantic:used}=await api('map',{query:q.value,semantic:info.embedding && semantic.input.checked});
    if (!nodes.length) {out.replaceChildren(el('p',t('还没有已确认记忆，试着搜索项目。','No confirmed memories. Try a search.'),'empty'));return;}
    const svgNS='http://www.w3.org/2000/svg';
    function shape(tag,attrs) {
      const v=document.createElementNS(svgNS,tag);
      for (const [k,value] of Object.entries(attrs)) v.setAttribute(k,String(value));
      return v;
    }
    const narrow=matchMedia('(max-width:620px)').matches;
    const width=narrow?420:850, height=nodes.length===1?126:440;
    const svg=shape('svg',{viewBox:'0 0 '+width+' '+height,role:'group','aria-label':t('记忆关联图','Memory map')});
    const focus=stack();
    const small=nodes.length<=9;
    const centered=nodes[0].source==='question'?1:0;
    const positions=nodes.map((n,i)=>{
      if (i<centered || nodes.length===1) return {x:width/2,y:height/2};
      // 节点较少时环绕问题排布，避免强关联把所有文档拉到中心。
      const count=nodes.length-centered;
      const angle=small?2*Math.PI*(i-centered)/count-(count===2?0:Math.PI/2):i*2.39996;
      const radius=small?1:Math.sqrt((i+1)/nodes.length);
      return {
        x:width/2+Math.cos(angle)*(width/2-(narrow?70:108))*radius,
        y:height/2+Math.sin(angle)*(height/2-58)*radius
      };
    });
    for(let step=0;!small && step<100;step++){
      for (let i=0;i<nodes.length;i++){
        const p=positions[i];
        for (let j=i+1;j<nodes.length;j++){
          const v=positions[j],dx=p.x-v.x,dy=p.y-v.y;
          const push=Math.min(.4,220/(1+dx*dx+dy*dy));
          p.x+=push*dx;p.y+=push*dy;v.x-=push*dx;v.y-=push*dy;
        }
      }
      for (const e of edges){
        const a=positions[e.a],b=positions[e.b];
        const dx=(b.x-a.x)*e.score*.12,dy=(b.y-a.y)*e.score*.12;
        a.x+=dx;a.y+=dy;b.x-=dx;b.y-=dy;
      }
      positions.forEach((p,i)=>{
        p.x=Math.min(width-30,Math.max(30,p.x*.977+width/2*.023));
        p.y=Math.min(height-30,Math.max(30,p.y*.977+height/2*.023));
        if (i<centered) {p.x=width/2;p.y=height/2;}
      });
    }
    if (!small) {
      for (const [axis,extent,gap] of [['x',width,40],['y',height,45]]) {
        const values=positions.map(p=>p[axis]);
        const low=Math.min(...values),span=Math.max(...values)-low;
        if (span>0) for (const point of positions) point[axis]=gap+(point[axis]-low)*(extent-2*gap)/span;
      }
    }
    const lines=[];
    for (const e of edges) {
      const a=positions[e.a],b=positions[e.b];
      const line=shape('line',{x1:a.x,y1:a.y,x2:b.x,y2:b.y,'stroke-width':1+e.score*2});
      lines.push(line);
      svg.append(line);
    }
    function inspect(i){
      svg.querySelectorAll('circle').forEach((node,n)=>node.classList.toggle('chosen',n===i));
      lines.forEach((line,n)=>line.classList.toggle('neighbor',edges[n].a===i||edges[n].b===i));
      const v=nodes[i];
      const links=edges.filter(e=>e.a===i||e.b===i).sort((a,b)=>b.score-a.score).slice(0,6);
      focus.replaceChildren(row(badge(sourceLabel(v.source)),v.name?hint(v.name):null,v.source==='question'?null:button(t('定位来源','Source'),()=>original(v),'ghost')),
        el('p',v.text,'quote result'),...links.map(link=>{
          const j=link.a===i?link.b:link.a;
          return button(link.score.toFixed(2)+' · '+nodes[j].text.slice(0,70),()=>inspect(j),'ghost');
        }));
    }
    const captions=[];
    nodes.forEach((n,i)=>{
      const p=positions[i],size=n.source==='question'?17:(narrow&&small?14:10);
      const c=shape('circle',{cx:p.x,cy:p.y,r:size,'data-type':n.source,tabindex:0,role:'button','aria-label':n.text.slice(0,140)});
      const title=shape('title',{});title.textContent=n.text.slice(0,180);c.append(title);
      c.onclick=()=>inspect(i);c.onkeydown=e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();inspect(i);}};
      svg.append(c);
      if (captions.length<9) {
        const name=Array.from((n.heading||n.text).replace(/^#+\s*/,'').split('\n')[0].trim());
        const limit=narrow?7:11;
        const caption=name.length<=limit?name.join(''):name.slice(0,limit-1).join('')+'…';
        const half=Math.min(name.length,limit)*8+3;
        const x=Math.max(half,Math.min(width-half,p.x));
        for (const y of [p.y-size-10,p.y+size+22]) {
          if (y<18||y>height-6||captions.some(l=>Math.abs(l.x-x)<l.half+half&&Math.abs(l.y-y)<22)) continue;
          if (positions.some((point,j)=>i!==j&&Math.abs(point.x-x)<half+13&&Math.abs(point.y-y+5)<23)) continue;
          captions.push({x,y,half});
          const label=shape('text',{x,y,'text-anchor':'middle'});
          label.textContent=caption;
          svg.append(label);
          break;
        }
      }
    });
    out.replaceChildren(card(row(badge(used?t('语义相似度','Semantic'):t('关键词与同义词','Lexical')),hint(nodes.length+t('个节点 · ',' nodes · ')+edges.length+t('条关系',' links'))),svg,focus));
    inspect(0);
  }
  const showMap=button(t('查看关系','Explore'),render,'primary');
  q.className='grow';
  main.append(card(row(q,showMap),info.embedding?semantic.node:null),out);
  return render();
}

async function members(main) {
  const name=entry(t('成员或客户端名称','Name'));
  const role=choice(['reader','editor','agent'].map(k=>[k,stateLabel(k)]));
  const days=entry('1–365','number','30');
  const issue=button(t('签发凭据','Create access'),async()=>{
    if (!confirm(stateLabel(role.value)+' · '+name.value+'\n'+(role.value==='agent'?t('该Agent可查询本项目记忆和脱敏原文、提交候选和读写交付物。','This agent can query project history, propose changes and exchange artifacts.'):t('此成员能访问你分享的项目资料。','This person can access shared items.')))) return;
    const issued=await api('invite',{role:role.value,name:name.value,days:Number(days.value)});
    const key=entry('Credential','password',issued.token);
    key.readOnly=true;
    show(t('仅显示一次','Shown once'),hint(t('私下交给接收者。不要写入仓库或放入网址。','Deliver privately. Keep out of URLs and source control.')),
      key,button(t('显示或隐藏','Show / hide'),()=>{ key.type=key.type==='text'?'password':'text'; key.select(); }),
      hint(t('MCP地址，使用Bearer请求头','MCP address · Bearer authentication')),el('pre',location.origin+'/work/mcp'),
      issued.role==='agent'?null:el('pre',location.origin+'/work/'));
    await navigate('members');
  },'primary');
  main.append(card(row(field(t('名称','Name'),name),field(t('身份','Role'),role),field(t('有效天数','Days'),days)),issue,
    hint(t('只读成员可搜索共享资料和下载共享文件。编辑成员还可添加团队文件。项目Agent只用MCP，能访问本项目私有资料。','Readers can search and download shared items. Editors may add shared files. Project agents use MCP only and can access private project data.')),
    hint(t('桌面地址只供本机使用。跨网络共享请通过独立服务的HTTPS地址连接。','Desktop access is local. Use the standalone HTTPS service for other devices.'))));
  for (const member of await api('members')) {
    main.append(card(row(el('strong',member.name,'grow'),badge(stateLabel(member.role)),hint(member.active?date(member.expires):t('已失效','Expired')),
      button(t('撤销','Revoke'),async()=>{
        if (!confirm(t('撤销此凭据？','Revoke this credential?'))) return;
        await api('revoke',{id:member.id}); await navigate('members');
      },'danger'))));
  }
}

function taskLabel(stage){
  return ({design:t('方案设计','Design'),code:t('开发','Code'),review:t('评审','Review'),approved:t('已批准','Approved'),
    pr:t('等待合并','Pull request'),merged:t('已合并','Merged'),closed:t('已结束','Closed')})[stage] || stage;
}

async function tasks(main){
  const title=entry(t('例如，改善离线地图的路线对比度','Improve contrast on offline maps'));
  title.maxLength=180;
  const agent=choice([['manual',t('手动工作树','Manual')],['codex','Codex CLI'],['claude','Claude Code'],['opencode','OpenCode'],['kiro-cli','Kiro CLI']]);
  const pane=stack();
  const submit=button(t('创建任务','Create task'),async()=>{
    if(!title.value.trim()){title.focus();return;}
    if(!confirm(t('在这个可信仓库创建本地任务分支和独立工作树？','Create a local branch and worktree in this trusted repository?')+'\n'+info.path))return;
    const task=await api('task-create',{title:title.value,agent:agent.value,confirm:true});
    title.value='';
    await display(task.id);
  },'primary');
  const form=card(field(t('任务目标','Task'),title),row(field(t('执行工具','Agent'),agent),submit),hint(info.path));
  main.append(form,pane);
  async function list(offset=0){
    form.hidden=false;
    const rows=await api('tasks',{offset});
    pane.replaceChildren();
    if(!rows.length)pane.append(el('p',t('每个任务都使用独立工作树。可以在多个标签页分别运行。','Tasks have separate worktrees. Run them in parallel tabs.'),'empty'));
    for(const item of rows){
      pane.append(card(row(badge(taskLabel(item.stage)),el('strong',item.title,'grow'),
        hint(item.agent+' · '+date(item.updated)),button(t('打开任务','Open task'),()=>display(item.id)))));
    }
    const controls=pager(offset,rows.length,list);
    if(controls)pane.append(controls);
  }
  async function display(id){
    const task=await api('task',{id});
    form.hidden=true;
    const branch='memodock/'+id;
    const draft=entry(t('填写设计、反馈、评审意见或收尾总结','Design, instructions, review notes or summary'),'area');
    const actions=row();
    const diff=stack();
    const stage=task.stage;
    const ref=task.repository?task.repository+' · '+task.target:task.target;
    const text=t('仅在可信目录运行已配置的客户端。Agent会读取相关项目资料，可能访问网络和消耗模型额度。工作树不隔离操作系统权限。','Use trusted repositories and clients. Relevant project material goes to the selected agent and may incur provider charges. A worktree is not a sandbox.');
    const context=card(row(badge(taskLabel(stage)),el('h2',task.title,'grow'),badge(task.agent)),el('pre',ref+'\n'+branch+'\n'+task.directory),
      task.design?details(t('已通过的方案','Approved design'),el('p',task.design,'quote')):null,
      task.reviewed?hint(t('评审提交 ','Review commit ')+task.reviewed):null,
      task.pr?hint('PR #'+task.pr):null);
    pane.replaceChildren(row(button(t('返回任务列表','All tasks'),()=>list(),'ghost'),button(t('刷新状态','Refresh'),()=>display(id))),context);
    function action(label,name,warning,options={}){
      actions.append(button(label,async()=>{
        const body=draft.value.trim();
        if (options.required && !body) {draft.focus();throw Error(t('请先填写内容','Enter the required text first'));}
        if (warning && !confirm(warning))return;
        await api('task-action',{id,action:name,body,revision:task.revision,head:task.reviewed,pr:task.pr,confirm:true,
          publish:name==='create-pr'||name==='merge',consent:name==='run'});
        await display(id);
      },options.cls||''));
    }
    if(task.running){
      pane.append(card(hint(t('Agent正在运行，可以离开页面。服务停止时任务会中断。','Running in the background. Keep the service running.')),
        button(t('停止本轮','Stop run'),()=>api('task-stop',{id}),'danger')));
    }else if(stage!=='closed'){
      if (['design','code','review'].includes(stage) && task.agent!=='manual'){
        action(t('运行一轮','Run agent'),'run',text);
      }
      if(stage==='design'){
        action(t('批准所填方案','Approve design'),'approve-design',t('确认采用文本框中的方案？','Use the design in the text box?'),{required:true,cls:'primary'});
      }
      if(stage==='code'){
        pane.append(hint(t('可在此预览并提交普通源码变更，或在独立目录自行提交。工作树干净后才能送审。','Preview and commit source changes here or commit them in the worktree. Review requires a clean worktree.')));
        actions.append(button(t('预览本地提交','Preview local commit'),async()=>{
          const preview=await api('task-preview',{id});
          const message=entry(t('提交说明','Commit message'),'text',task.title);
          message.maxLength=500;
          const save=button(t('确认本地提交','Commit locally'),async()=>{
            if(!message.value.trim()){message.focus();return;}
            if(!confirm(t('将所示文件暂存并提交到本地任务分支。Git会执行已配置的提交钩子。继续吗？','Stage these files and commit on the local task branch? Configured Git commit hooks will run.')+'\n'+branch+'\n'+message.value))return;
            await api('task-action',{id,action:'commit',head:preview.head,snapshot:preview.snapshot,body:message.value.trim(),
              confirm:true,localCommit:true,revision:task.revision});
            dialog.close();
            await display(id);
          },'primary');
          show(t('核对本地提交','Review local commit'),hint(branch+' · '+preview.head),el('pre',preview.paths.join('\n')),
            el('pre',preview.diff),field(t('提交说明','Commit message'),message),save);
        }));
        action(t('送审当前提交','Submit for review'),'submit',t('送审当前工作树的提交？','Submit this worktree’s current commit?'),{cls:'primary'});
      }
      if(stage==='review'||stage==='code')action(t('记录本地意见','Save comment'),'comment','',{required:true});
      if(stage==='review')action(t('批准此提交','Approve commit'),'approve-review',t('已核对以下提交及差异？','Approve after checking the diff?')+'\n'+task.reviewed,{cls:'primary'});
      if(stage==='review'||stage==='approved')action(t('退回修改','Request changes'),'revise','',{required:true});
      if(stage==='approved' && task.repository)action(t('推送并创建PR','Push and open PR'),'create-pr',
        t('将批准的提交推到GitHub，并使用文本框中的说明新建PR。继续？','Push the approved commit and publish the entered PR description?')+'\n'+ref+'\n'+task.reviewed,{required:true,cls:'primary'});
      if(stage==='pr')action(t('确认合并PR','Merge PR'),'merge',
        t('向GitHub提交合并请求。请再次核对仓库、目标分支和提交。','Confirm squash merge on GitHub. Check repository, branch and commit.')+'\n'+ref+' #'+task.pr+'\n'+task.reviewed,{cls:'danger'});
      action(t('结束并保留工作树','Close, keep worktree'),'finish',t('将文本框内的非空总结存为项目知识。不会删除分支或工作树。','Save any summary in this text box to Knowledge and close? Branch and worktree will remain.'));
      pane.append(card(draft,actions));
    }
    const inspect=button(t('核对变更','Inspect changes'),async()=>{
      const v=await api('task-diff',{id});
      const box=el('pre',v.diff||t('没有已跟踪文件的差异','No tracked changes'));
      diff.replaceChildren(hint(v.head),el('pre',v.status||t('工作树干净','Clean worktree')),box);
      if (stage==='code'||stage==='review') {
        const note=button(t('引用选中差异','Quote selected lines'),()=>{
          const selection=window.getSelection();
          if (!selection?.toString() || !box.contains(selection.anchorNode))return;
          draft.value+='['+v.head.slice(0,10)+'] '+selection.toString().slice(0,1800)+'\n';
          draft.focus();
        });
        diff.append(note);
      }
    });
    pane.append(card(inspect,diff));
    pane.append(heading('任务记录','Timeline'));
    for(const step of task.steps){
      const body=el('p',step.body,'quote result');
      pane.append(card(row(badge(taskLabel(step.stage)),hint(step.action+' · '+date(step.created)),
        step.tokens?hint('≈ '+step.tokens+' tokens'):null),body,
        !task.running && stage!=='closed'?button(t('带入文本框','Use text'),()=>{draft.value=step.body;draft.focus();},'ghost'):null));
    }
  }
  await list();
}

async function models(main) {
  const list=stack();
  main.append(card(heading('运行条件','Runtime'),
    hint(t('记忆坞使用本机llama-server。可把它加入PATH，或通过MEMODOCK_LLAMA_SERVER指定可信程序的完整路径。也可以自行运行兼容服务。','MemoDock uses a local llama-server on PATH or the trusted path in MEMODOCK_LLAMA_SERVER. You can run compatible services yourself.')),
    hint(t('仅在确认后从Hugging Face下载模型到资料目录。模型校验通过后在回环地址运行，退出服务会停止进程。各项目单独授权资料使用。','Downloads require confirmation. Verified weights stay in the data folder. Processes listen on loopback and exit with the service. Enable data access separately for each project.'))),list);
  const phases={idle:t('未启动','Idle'),verifying:t('检查中','Checking'),downloading:t('下载中','Downloading'),starting:t('加载中','Loading'),ready:t('就绪','Ready'),stopping:t('正在停止','Stopping')};
  const names={embed:t('语义检索','Embeddings'),chat:t('问答与提炼','Answers & extraction'),rerank:t('文档重排','Document reranking')};
  const seq=screen;
  async function refresh(){
    const data=await api('models');
    if(seq!==screen)return;
    list.replaceChildren();
    let busy=false;
    for(const m of data){
      const start=m.phase==='idle';
      if(!start && m.phase!=='ready')busy=true;
      const op=button(start?(m.cached?t('启动','Start'):t('下载并启动','Download & start')):t('停止','Stop'),async()=>{
        const question=start?t('确认使用此模型？未缓存时会联网下载，可在此页停止。','Start this model? If needed, the weights will be downloaded from Hugging Face.'):t('停止记忆坞启动的模型服务？其他项目也会受影响。','Stop this model for all local projects?');
        if(!confirm(question+'\n'+m.file+' · '+bytes(m.size)))return;
        await api('model',{name:m.name,start,confirm:true});
        await refresh();
      },start?'primary':'');
      op.disabled=(start&&!m.runtime)||m.phase==='stopping';
      list.append(card(row(el('h3',names[m.name],'grow'),badge(phases[m.phase],m.phase==='ready'),op),
        hint(m.file+' · '+bytes(m.size)+' · 127.0.0.1:'+m.port),
        m.downloaded?hint(bytes(m.downloaded)+' / '+bytes(m.size)):null,
        !m.runtime?hint(t('未发现llama-server。','llama-server not detected.')):null,
        m.error?el('p',m.error,'warn'):null));
    }
    if(busy)setTimeout(()=>{if(seq===screen)refresh().catch(e=>toast(e.message,true));},2000);
  }
  await refresh();
}

function routes(){
  return [
    ['ask',t('问记忆坞','Ask MemoDock'),t('检索当前项目的已确认记忆、对话和文档，按出处核对答案。','Search this project and check the sources behind each answer.'),ask],
    ['gaps',t('记忆缺口','Memory gaps'),t('复查没有找到资料或匹配较弱的问题。筛选查询和全库浏览不计入。','Review missing and weak results. Filtered and archive-wide searches are excluded.'),gaps],
    ['knowledge',t('知识库','Knowledge'),t('添加文档，按标题、段落和正文查找。扫描版PDF需要先识别文字。','Add searchable documents. Scanned PDFs need text recognition first.'),library],
    ['files',t('交付物','Artifacts'),t('在同一项目内存取文件，按内容去重。','Exchange and retrieve content-deduplicated project files.'),m=>library(m,true)],
    ['map',t('记忆关系图','Memory map'),t('选择节点查看来源。连线表示内容相近，不代表因果关系。','Choose a node to see its sources. Edges show similarity, not causality.'),mapView],
    ['extract',t('提炼与审核','Extract & review'),t('从用户消息中提炼候选。确认后才进入项目记忆。','Extract from user messages. Proposals require approval.'),extract],
    ['trace',t('调用轨迹','Activity'),t('按会话和轮次查看最近90天的项目工具调用。返回资料不代表Agent采用。','Inspect project calls from the past 90 days. Delivery does not establish use.'),traces],
    ['models',t('本机模型','Local models'),t('按需运行向量、问答或重排模型。基础功能仍可离线使用。','Run embedding, chat or reranking models on demand.'),models],
    ['learn',t('学习仓库','Learn repository'),t('从Git提交提取代码结构和历史讨论，未提交的改动不会进入资料。只选择可信仓库。','Read outlines and history from committed Git files in a trusted repository.'),learn],
    ['tasks',t('并行任务','Agent tasks'),t('分开设计、开发、评审和合并。每次发布和合并都需要单独确认。','Design, implement and review in separate worktrees. Pushing and merging require separate approval.'),tasks],
    ['members',t('成员与接入','Access & MCP'),t('按成员管理共享和项目Agent的访问权限。','Manage individual credentials for members and agents.'),members]
  ].filter(([id])=>owner() || ['ask','knowledge','files'].includes(id));
}
function revealTab() {
  const nav=byId('nav');
  const tab=nav.querySelector('[aria-current="page"]');
  if (tab && nav.scrollWidth>nav.clientWidth) {
    nav.scrollLeft=tab.offsetLeft-(nav.clientWidth-tab.offsetWidth)/2;
  }
}
window.addEventListener('resize',revealTab);

async function navigate(id) {
  const seq=++screen;
  const list=routes();
  const [key,title,desc,render]=list.find(a=>a[0]===id)||list[0];
  active=key;
  const nav=byId('nav');
  nav.replaceChildren();
  for(const [name,label] of list){
    if(name==='ask') nav.append(el('p',t('项目资料','Project')));
    if(name==='extract') nav.append(el('p',t('记忆管理','Manage')));
    if(name==='learn') nav.append(el('p',t('开发与协作','Collaborate')));
    const b=button(label,()=>navigate(name),name===key?'active':'');
    if(name===key)b.setAttribute('aria-current','page');
    b.dataset.view=name;
    nav.append(b);
  }
  revealTab();
  const section=stack();
  page.replaceChildren(box('div','',el('h1',title),el('p',desc,'lead')),section);
  window.scrollTo(0,0);
  try{await render(section);}
  catch(e){ if(seq===screen)toast(e.message,true); }
}

function login(){
  byId('project').textContent='';
  byId('nav').replaceChildren();
  byId('exit').hidden=true;
  const secret=entry(t('访问凭据','Access credential'),'password');
  const enter=button(t('连接项目','Connect'),async()=>{
    connection++;
    token=secret.value.trim();
    secret.value='';
    await connect();
  },'primary');
  secret.onkeydown=e=>{if(e.key==='Enter')enter.click();};
  page.replaceChildren(card(heading('打开项目工作台','Open workspace'),
    hint(t('从桌面「项目接力」打开，或输入此服务签发的访问凭据。','Open from Project handoff on the desktop or enter a credential issued by this server.')),secret,enter));
}
function logout(){
  screen++;
  connection++;
  notice.hidden=true;
  notice.textContent='';
  if(dialog.open)dialog.close();
  token='';
  info=null;
  active='';
  login();
}
async function connect(){
  if (!token) {login();return;}
  info=await api('info');
  language();
  byId('exit').hidden=false;
  await navigate(active||'ask');
}
function language(){
  document.documentElement.lang=english?'en':'zh-CN';
  if (info) byId('project').textContent=info.project+' / '+stateLabel(info.role);
  byId('locale').textContent=english?'中文':'English';
  byId('exit').textContent=t('断开','Disconnect');
}
byId('exit').onclick=logout;
byId('locale').onclick=()=>{
  if(dialog.open) dialog.close();
  english=!english;
  localStorage.setItem('memo-language',english?'en':'zh');
  language();
  if (info) navigate(active);else login();
};
async function start(){
  language();
  const bootstrap=location.hash.slice(1);
  history.replaceState({},'',location.pathname);
  if (bootstrap.startsWith('mdwo.')){
    token=bootstrap;
    token=(await api('login')).token;
  }
  await connect();
}
start().catch(e=>{logout();toast(e.message,true);});
