import crypto from 'node:crypto';
import { MemoDockStore } from './db.js';
import { tokenizeForFts } from './tokenizer.js';
import { splitSearch } from './memory-search.js';
import {
  ConversationDetail,
  MessageRole,
  PLATFORM_META,
  PlatformId,
  RecallActivityEvidence,
  RecallRegion,
  RecallRequest,
  RecallResponse,
} from './types.js';

const CONVOLUTION_KERNEL = [0.08, 0.22, 0.4, 0.22, 0.08] as const;
const BM25_K1 = 0.5;
const BM25_B = 0.75;
const ROLE_WEIGHT: Record<MessageRole, number> = {
  user: 2.5,
  assistant: 1.0,
  system: 0.5,
};
const THINKING_WEIGHT = 0.6;
const ALT_QUERY_WEIGHT = 0.72;
const MAX_CANDIDATE_CONVERSATIONS = 60;
const MAX_ALTERNATIVES = 8;

const CJK_CHAR_RE = /[\u3400-\u9fff\uf900-\ufaff\u3000-\u303f\uff00-\uffef]/g;

export function estimateTokens(text: string): number {
  if (!text) return 0;
  const cjkMatches = text.match(CJK_CHAR_RE);
  const cjkCount = cjkMatches ? cjkMatches.length : 0;
  const otherCount = Math.max(0, text.length - cjkCount);
  return Math.max(1, cjkCount + Math.ceil(otherCount / 4));
}

export function fnv1aFingerprint(input: string): string {
  // Dual 32-bit FNV-1a (forward + salted) for 64-bit collision resistance without BigInt overhead
  let h1 = 0x811c9dc5;
  let h2 = 0x050c5d1f;
  for (let i = 0; i < input.length; i++) {
    const code = input.charCodeAt(i);
    h1 ^= code & 0xff;
    h1 = Math.imul(h1, 0x01000193);
    h2 ^= (code >>> 8) ^ (code & 0xff);
    h2 = Math.imul(h2, 0x01000193);
  }
  return `${(h1 >>> 0).toString(16).padStart(8, '0')}${(h2 >>> 0).toString(16).padStart(8, '0')}`;
}

interface SemanticUnit {
  unitId: string;
  conversationId: string;
  unitIndex: number;
  role: MessageRole;
  seqStart: number;
  seqEnd: number;
  content: string;
  thinking: string;
  contentTokens: Map<string, number>;
  contentLength: number;
  thinkingTokens: Map<string, number>;
  thinkingLength: number;
  estimatedTokens: number;
}

interface CandidateRegion {
  conv: ConversationDetail;
  units: SemanticUnit[];
  startIdx: number;
  endIdx: number;
  seqStart: number;
  seqEnd: number;
  score: number;
  unitIds: string[];
}

function buildTermFreq(text: string, literals: string[]): { tf: Map<string, number>; len: number } {
  const tf = new Map<string, number>();
  const tokenized = tokenizeForFts(text);
  const parts = tokenized ? tokenized.split(' ') : [];
  if (literals.length) {
    const lower = text.toLowerCase();
    for (const term of literals) {
      if (lower.includes(term)) parts.push(term);
    }
  }
  let len = 0;
  for (const tok of parts) {
    if (!tok) continue;
    tf.set(tok, (tf.get(tok) || 0) + 1);
    len += 1;
  }
  return { tf, len };
}

function tokenizeQueryTerms(query: string): string[] {
  const { words, literals } = splitSearch(query.toLowerCase());
  return Array.from(new Set([...tokenizeForFts(words).split(' ').filter(Boolean), ...literals]));
}

function extractRawKeywords(queries: string[]): string[] {
  const keywords: string[] = [];
  const seen = new Set<string>();
  for (const q of queries) {
    for (const part of q.trim().toLowerCase().split(/\s+/)) {
      if (!part || seen.has(part)) continue;
      seen.add(part);
      keywords.push(part);
      for (const m of part.matchAll(/[\u3400-\u9fff\uf900-\ufaff]+|[a-z0-9_]{2,}/gi)) {
        const sub = m[0];
        if (sub && !seen.has(sub)) {
          seen.add(sub);
          keywords.push(sub);
        }
      }
    }
  }
  return keywords.sort((a, b) => b.length - a.length).slice(0, 24);
}

function buildSemanticUnits(
  conv: ConversationDetail,
  includeThinking: boolean,
  filenameTerms: string[],
  literals: string[]
): SemanticUnit[] {
  const units: SemanticUnit[] = [];
  for (const msg of conv.messages) {
    let content = (msg.content || '').trim();
    // 仅附上命中查询的文件名，避免把路径、下载地址和无关附件带入证据。
    const filenames = msg.attachments
      .map((a) => a.filename.split(/[\\/]/).pop()?.trim())
      .filter((name) => name && filenameTerms.some((term) => name.toLowerCase().includes(term)));
    if (filenames.length) {
      content = [content, `【附件名】${filenames.join('、')}`].filter(Boolean).join('\n');
    }
    const thinking = includeThinking ? (msg.thinking || '').trim() : '';
    if (!content && !thinking) continue;

    const prev = units[units.length - 1];
    // Merge consecutive messages with the same role into one contiguous semantic unit
    if (prev && prev.role === msg.role) {
      prev.seqEnd = msg.seq;
      if (content) {
        prev.content = prev.content ? `${prev.content}\n\n${content}` : content;
      }
      if (thinking) {
        prev.thinking = prev.thinking ? `${prev.thinking}\n\n${thinking}` : thinking;
      }
    } else {
      units.push({
        unitId: '',
        conversationId: conv.id,
        unitIndex: units.length,
        role: msg.role,
        seqStart: msg.seq,
        seqEnd: msg.seq,
        content,
        thinking,
        contentTokens: new Map(),
        contentLength: 0,
        thinkingTokens: new Map(),
        thinkingLength: 0,
        estimatedTokens: 0,
      });
    }
  }

  for (const u of units) {
    const fp = fnv1aFingerprint(`${conv.id}|${u.role}|${u.seqStart}-${u.seqEnd}|${u.content.slice(0, 256)}`);
    u.unitId = `${conv.id}:${u.seqStart}-${u.seqEnd}:${fp}`;
    const cFreq = buildTermFreq(u.content, literals);
    u.contentTokens = cFreq.tf;
    u.contentLength = cFreq.len;
    if (includeThinking && u.thinking) {
      const tFreq = buildTermFreq(u.thinking, literals);
      u.thinkingTokens = tFreq.tf;
      u.thinkingLength = tFreq.len;
    }
    u.estimatedTokens = estimateTokens(u.content) + (u.thinking ? Math.min(estimateTokens(u.thinking), 240) : 0);
  }

  return units;
}

function bm25Score(
  queryTerms: string[],
  tf: Map<string, number>,
  docLen: number,
  avgdl: number,
  df: Map<string, number>,
  totalDocs: number
): number {
  if (queryTerms.length === 0 || docLen === 0 || totalDocs === 0) return 0;
  let score = 0;
  const normAvg = Math.max(avgdl, 1);
  for (const term of queryTerms) {
    const freq = tf.get(term) || 0;
    if (freq === 0) continue;
    const docFreq = df.get(term) || 0;
    const idf = Math.log(1 + (totalDocs - docFreq + 0.5) / (docFreq + 0.5));
    const denom = freq + BM25_K1 * (1 - BM25_B + BM25_B * (docLen / normAvg));
    score += idf * ((freq * (BM25_K1 + 1)) / denom);
  }
  return score;
}

function smoothScores(raw: number[]): number[] {
  const n = raw.length;
  const out = new Array<number>(n).fill(0);
  for (let i = 0; i < n; i++) {
    let acc = 0;
    for (let k = -2; k <= 2; k++) {
      const idx = i + k;
      if (idx >= 0 && idx < n) {
        acc += raw[idx] * CONVOLUTION_KERNEL[k + 2];
      }
    }
    out[i] = acc;
  }
  return out;
}

// 按命中位置附近的实际中英文比例计算窗口，全文的平均字符密度不能代表局部。
function fitTokenWindow(text: string, hit: number, budget: number): string {
  if (text.length <= budget) return text;
  let low = 0;
  let high = Math.min(text.length, Math.floor(budget * 4));
  const startAt = (length: number) => Math.min(text.length - length, Math.max(0, hit - Math.floor(length * 0.35)));
  while (low < high) {
    const length = Math.ceil((low + high) / 2);
    const start = startAt(length);
    if (estimateTokens(text.slice(start, start + length)) <= budget) low = length;
    else high = length - 1;
  }
  const start = startAt(low);
  const body = text.slice(start, start + low).replace(/^[\uDC00-\uDFFF]|[\uD800-\uDBFF]$/g, '').trim();
  return (start > 0 ? '…' : '') + body + (start + low < text.length ? '…' : '');
}

function truncateAroundKeywords(
  text: string,
  keywords: string[],
  maxTokens: number
): { text: string; truncated: boolean; originalTokens: number } {
  const originalTokens = estimateTokens(text);
  if (originalTokens <= maxTokens) {
    return { text, truncated: false, originalTokens };
  }

  const lower = text.toLowerCase();
  let hitPos = -1;
  for (const kw of keywords) {
    const idx = lower.indexOf(kw);
    if (idx !== -1) {
      hitPos = idx;
      break;
    }
  }

  const note = `\n[已按Token预算截断，原文约${originalTokens} tokens，可用get_conversation按seq读取完整内容]`;
  const body = fitTokenWindow(text, hitPos, maxTokens - estimateTokens(note) - 1);
  return {
    text: body + note,
    truncated: true,
    originalTokens,
  };
}

function formatRegionExcerpt(
  units: SemanticUnit[],
  startIdx: number,
  endIdx: number,
  keywords: string[],
  maxTokens: number,
  includeThinking: boolean
): { excerpt: string; tokens: number; truncated: boolean } {
  const blocks: string[] = [];
  for (let i = startIdx; i <= endIdx; i++) {
    const u = units[i];
    const roleTag = u.role === 'user' ? '【用户】' : u.role === 'assistant' ? '【助手】' : '【系统】';
    const seqTag = u.seqStart === u.seqEnd ? `#${u.seqStart}` : `#${u.seqStart}-${u.seqEnd}`;
    let body = u.content;
    if (includeThinking && u.thinking) {
      const thinkPreview =
        estimateTokens(u.thinking) > 160
          ? truncateAroundKeywords(u.thinking, keywords, 140).text
          : u.thinking;
      body = `<thinking>\n${thinkPreview}\n</thinking>\n${body}`;
    }
    blocks.push(`${roleTag}(${seqTag})\n${body}`);
  }

  const joined = blocks.join('\n\n');
  const fit = truncateAroundKeywords(joined, keywords, maxTokens);
  return {
    excerpt: fit.text,
    tokens: estimateTokens(fit.text),
    truncated: fit.truncated,
  };
}

export function runRecall(store: MemoDockStore, request: RecallRequest): RecallResponse {
  const { result, delivery } = prepareRecall(store, request);
  store.recordRecallDelivery(delivery);
  return result;
}

// HTTP 在响应写出完成后才记录交付，独立调用和 Stdio 仍同步记录。
export function prepareRecall(store: MemoDockStore, request: RecallRequest) {
  const start = performance.now();
  const mainQuery = (request.query || '').trim();
  const alternatives = Array.from(
    new Set(
      (request.alternatives || [])
        .map((s) => (typeof s === 'string' ? s.trim() : ''))
        .filter((s) => s.length > 0 && s.toLowerCase() !== mainQuery.toLowerCase())
    )
  ).slice(0, MAX_ALTERNATIVES);

  const processId =
    (request.processId || '').trim() || `rec_${crypto.randomUUID().replace(/-/g, '').slice(0, 12)}`;
  const callerId = (request.callerId || 'api').trim().slice(0, 64) || 'api';
  const includeThinking = request.includeThinking !== false;
  const globalBudget = Math.min(Math.max(Number(request.globalBudget ?? 9600) || 9600, 400), 64000);
  const displayId = estimateTokens(processId) <= globalBudget / 3 ? processId : '沿用请求中的原值';
  const regionSoftBudget = Math.min(Math.max(Number(request.regionSoftBudget ?? 800) || 800, 200), 4000);
  const regionHardBudget = Math.min(
    Math.max(Number(request.regionHardBudget ?? 1200) || 1200, regionSoftBudget),
    6000
  );

  const allQueries = [mainQuery, ...alternatives].filter(Boolean);
  const deliveredUnits = store.getDeliveredUnitsForProcess(processId, callerId);
  // 同一轮召回可能切换查询条件。完成整批后才记录覆盖的会话，预算不足时仍按原片段去重。
  const scope = fnv1aFingerprint(JSON.stringify([
    allQueries, request.platforms, request.from, request.to, includeThinking, regionSoftBudget, regionHardBudget,
  ]));
  const coveragePrefix = `covered:${scope}:`;
  const covered = new Set<string>();
  for (const unit of deliveredUnits) {
    if (unit.startsWith(coveragePrefix)) covered.add(unit.slice(coveragePrefix.length));
  }

  const pendingIds = store.getCandidateConversationIdsForRecall({
    queries: allQueries,
    platforms: request.platforms,
    from: request.from,
    to: request.to,
    maxCandidates: covered.size + MAX_CANDIDATE_CONVERSATIONS + 1,
  }).filter((id) => !covered.has(id));
  const candidateIds = pendingIds.slice(0, MAX_CANDIDATE_CONVERSATIONS);
  const hasNextBatch = pendingIds.length > candidateIds.length;
  const selected = performance.now();

  const parts = allQueries.map((q) => splitSearch(q.toLowerCase()));
  const literals = parts.flatMap((q) => q.literals);
  const filenameTerms = parts.flatMap((q) => [...q.words.split(/\s+/).filter(Boolean), ...q.literals]);
  const candidates: Array<{ conv: ConversationDetail; units: SemanticUnit[] }> = [];
  for (const id of candidateIds) {
    const conv = store.getConversation(id);
    if (!conv || conv.messages.length === 0) continue;
    const units = buildSemanticUnits(conv, includeThinking, filenameTerms, literals);
    if (units.length === 0) continue;
    candidates.push({ conv, units });
  }

  const loaded = performance.now();
  function finish(result: RecallResponse, deliveredUnitIds: string[], evidence: RecallActivityEvidence[]) {
    return {
      result,
      delivery: {
        processId,
        callerId,
        query: mainQuery,
        alternatives,
        deliveredUnitIds,
        evidence,
        deliveredTokens: result.deliveredTokens,
        hitCount: result.returnedRegions,
        status: result.returnedRegions ? 'ok' : result.totalCandidates || result.hasMore ? 'exhausted' : 'empty',
      },
      metrics: {
        candidates: candidateIds.length,
        selectMs: selected - start,
        loadMs: loaded - selected,
        rankMs: performance.now() - loaded,
      },
    };
  }

  if (candidates.length === 0 && !hasNextBatch) {
    return finish({
      processId,
      totalCandidates: 0,
      returnedRegions: 0,
      hasMore: false,
      deliveredTokens: 0,
      formattedText: `未在MemoDock记忆库中召回与“${fitTokenWindow(mainQuery || '指定筛选条件', 0, globalBudget / 2)}”相关的对话片段（processId: ${displayId}）。可尝试调整时间范围或补充同义/跨语言alternatives扩展词。`,
      regions: [],
    }, [], []);
  }

  // Build candidate-corpus DF & avgdl for BM25 variant scoring
  const df = new Map<string, number>();
  let totalUnitDocs = 0;
  let totalDocLen = 0;
  for (const { units } of candidates) {
    for (const u of units) {
      totalUnitDocs += 1;
      totalDocLen += u.contentLength + (includeThinking ? u.thinkingLength : 0);
      const seenInUnit = new Set<string>();
      for (const tok of u.contentTokens.keys()) seenInUnit.add(tok);
      if (includeThinking) {
        for (const tok of u.thinkingTokens.keys()) seenInUnit.add(tok);
      }
      for (const tok of seenInUnit) {
        df.set(tok, (df.get(tok) || 0) + 1);
      }
    }
  }
  const avgdl = totalUnitDocs > 0 ? totalDocLen / totalUnitDocs : 1;

  const mainTerms = tokenizeQueryTerms(mainQuery);
  const altTermSets = alternatives.map(tokenizeQueryTerms).filter((s) => s.length > 0);
  const rawKeywords = extractRawKeywords(allQueries);

  // Score units per conversation, apply 5-point convolution smoothing, detect peaks & merge regions
  const candidateRegions: CandidateRegion[] = [];

  for (let cIdx = 0; cIdx < candidates.length; cIdx++) {
    const { conv, units } = candidates[cIdx];
    const titleFreq = buildTermFreq(`${conv.title} ${conv.tags.join(' ')}`, literals);
    const titleScore =
      bm25Score(mainTerms, titleFreq.tf, titleFreq.len, Math.max(titleFreq.len, 6), df, totalUnitDocs) * 0.35 +
      (altTermSets.length > 0
        ? Math.max(
            ...altTermSets.map((terms) =>
              bm25Score(terms, titleFreq.tf, titleFreq.len, Math.max(titleFreq.len, 6), df, totalUnitDocs)
            )
          ) *
          ALT_QUERY_WEIGHT *
          0.35
        : 0);

    const rawScores = units.map((u) => {
      if (mainTerms.length === 0 && altTermSets.length === 0) {
        // Pure time/platform browsing fallback ONLY when caller provided no query text
        return allQueries.length === 0 ? Math.max(0.1, 1 / (cIdx + 1)) : 0;
      }
      const roleW = ROLE_WEIGHT[u.role] ?? 1.0;
      const mainContent = bm25Score(mainTerms, u.contentTokens, u.contentLength, avgdl, df, totalUnitDocs) * roleW;
      const mainThink =
        includeThinking && u.thinkingLength > 0
          ? bm25Score(mainTerms, u.thinkingTokens, u.thinkingLength, avgdl, df, totalUnitDocs) * THINKING_WEIGHT
          : 0;
      const mainTotal = mainContent + mainThink;

      let altBest = 0;
      let altRest = 0;
      for (const altTerms of altTermSets) {
        const aContent = bm25Score(altTerms, u.contentTokens, u.contentLength, avgdl, df, totalUnitDocs) * roleW;
        const aThink =
          includeThinking && u.thinkingLength > 0
            ? bm25Score(altTerms, u.thinkingTokens, u.thinkingLength, avgdl, df, totalUnitDocs) * THINKING_WEIGHT
            : 0;
        const aTotal = aContent + aThink;
        if (aTotal > altBest) {
          altRest += altBest;
          altBest = aTotal;
        } else {
          altRest += aTotal;
        }
      }
      const altTotal = altBest * ALT_QUERY_WEIGHT + Math.min(altRest * 0.12, altBest * 0.35);
      return mainTotal + altTotal;
    });

    const smoothed = smoothScores(rawScores);
    const maxRaw = Math.max(...rawScores, 0);
    const maxSmooth = Math.max(...smoothed, 0);

    if (maxRaw <= 0 && titleScore <= 0) {
      continue;
    }

    // Peak detection
    const peaks: number[] = [];
    const peakFloor = Math.max(maxSmooth * 0.25, 0.05);
    for (let i = 0; i < units.length; i++) {
      const left = i > 0 ? smoothed[i - 1] : -1;
      const right = i < units.length - 1 ? smoothed[i + 1] : -1;
      if (smoothed[i] >= peakFloor && smoothed[i] >= left && smoothed[i] >= right) {
        peaks.push(i);
      }
    }
    if (peaks.length === 0) {
      // Pure title match or single-unit fallback
      let bestIdx = 0;
      for (let i = 1; i < units.length; i++) {
        if (rawScores[i] > rawScores[bestIdx]) bestIdx = i;
      }
      peaks.push(bestIdx);
    }

    // Expand each peak into a coherent Q&A neighborhood window within regionSoftBudget
    const spans: Array<{ start: number; end: number }> = [];
    for (const peak of peaks) {
      let start = peak;
      let end = peak;

      // Always pair a hit assistant reply with its preceding user prompt, and a hit user prompt with its following assistant reply
      if (units[peak].role === 'assistant' && start > 0 && units[start - 1].role === 'user') {
        start -= 1;
      } else if (units[peak].role === 'user' && end + 1 < units.length && units[end + 1].role === 'assistant') {
        end += 1;
      }

      let tokensUsed = 0;
      for (let i = start; i <= end; i++) tokensUsed += units[i].estimatedTokens;

      const expandThreshold = Math.max(smoothed[peak] * 0.25, 0.04);
      while (start > 0 && smoothed[start - 1] >= expandThreshold) {
        if (tokensUsed + units[start - 1].estimatedTokens > regionSoftBudget) break;
        start -= 1;
        tokensUsed += units[start].estimatedTokens;
      }
      while (end + 1 < units.length && smoothed[end + 1] >= expandThreshold) {
        if (tokensUsed + units[end + 1].estimatedTokens > regionSoftBudget) break;
        end += 1;
        tokensUsed += units[end].estimatedTokens;
      }

      spans.push({ start, end });
    }

    // Merge overlapping or adjacent spans within the same conversation
    spans.sort((a, b) => a.start - b.start || a.end - b.end);
    const mergedSpans: Array<{ start: number; end: number }> = [];
    for (const sp of spans) {
      const prev = mergedSpans[mergedSpans.length - 1];
      if (!prev || sp.start > prev.end + 1) {
        mergedSpans.push({ ...sp });
      } else {
        const candidateEnd = Math.max(prev.end, sp.end);
        let mergedTok = 0;
        for (let i = prev.start; i <= candidateEnd; i++) mergedTok += units[i].estimatedTokens;
        if (mergedTok <= regionHardBudget * 1.5 || sp.start <= prev.end) {
          prev.end = candidateEnd;
        } else {
          mergedSpans.push({ ...sp });
        }
      }
    }

    for (const sp of mergedSpans) {
      // Skip regions where all units have already been delivered in this processId
      const regionUnits = units.slice(sp.start, sp.end + 1);
      const undeliveredIndices: number[] = [];
      for (let i = sp.start; i <= sp.end; i++) {
        if (!deliveredUnits.has(units[i].unitId)) {
          undeliveredIndices.push(i);
        }
      }
      if (undeliveredIndices.length === 0) continue;

      // Trim leading/trailing already-delivered units to avoid repeating context
      const trimStart = undeliveredIndices[0];
      const trimEnd = undeliveredIndices[undeliveredIndices.length - 1];
      const trimmedUnits = units.slice(trimStart, trimEnd + 1);

      let maxRegSmooth = 0;
      let maxRegRaw = 0;
      for (let i = trimStart; i <= trimEnd; i++) {
        if (smoothed[i] > maxRegSmooth) maxRegSmooth = smoothed[i];
        if (rawScores[i] > maxRegRaw) maxRegRaw = rawScores[i];
      }
      const regionScore = Number((maxRegSmooth + 0.35 * maxRegRaw + titleScore).toFixed(4));
      if (regionScore <= 0 && regionUnits.length === 0) continue;

      candidateRegions.push({
        conv,
        units,
        startIdx: trimStart,
        endIdx: trimEnd,
        seqStart: trimmedUnits[0].seqStart,
        seqEnd: trimmedUnits[trimmedUnits.length - 1].seqEnd,
        score: regionScore,
        unitIds: trimmedUnits.map((u) => u.unitId),
      });
    }
  }

  // Cross-session ranking by score DESC, updatedAt DESC
  candidateRegions.sort(
    (a, b) => b.score - a.score || b.conv.updatedAt.localeCompare(a.conv.updatedAt)
  );

  // Pack regions under globalBudget & regionHardBudget
  const regions: RecallRegion[] = [];
  const newlyDeliveredUnitIds: string[] = [];
  const evidenceList: RecallActivityEvidence[] = [];
  // Build formatted Markdown evidence pack for LLMs & UI
  const queryText = [mainQuery || '(按时间/平台浏览)', ...alternatives].join('、');
  const fullHeading = [
    '# MemoDock跨会话原文召回结果',
    `- **processId**: \`${displayId}\``,
    `- **查询**: ${fitTokenWindow(queryText, 0, Math.min(400, globalBudget / 8))}`,
    `- **命中统计**: 本批候选会话 ${candidates.length} 个`,
  ].join('\n');
  const heading = estimateTokens(fullHeading) <= globalBudget / 2
    ? fullHeading
    : `# MemoDock · processId: \`${displayId}\``;
  const nextPage = '仍有未展示片段，可复用此processId继续调用recall拉取下一页。';
  const endPage = '当前检索范围内没有更多相关片段。';
  const sections: string[] = [];
  let remaining = globalBudget - estimateTokens(heading + '\n' + nextPage);
  let hasMore = false;

  for (let i = 0; i < candidateRegions.length; i++) {
    const cand = candidateRegions[i];
    const platformName = PLATFORM_META[cand.conv.platform]?.name || cand.conv.platform;
    const sourceRef = `${cand.conv.id}#${cand.seqStart}-${cand.seqEnd}`;
    const title = fitTokenWindow(cand.conv.title, 0, Math.min(120, globalBudget / 10));
    const details = `- **平台**: ${platformName} | **时间**: ${cand.conv.updatedAt} | **出处**: \`${sourceRef}\` | **相关度**: ${cand.score}`;
    let prefix = `\n\n## [${i + 1}] ${title}\n${details}\n\n`;
    // 小预算下首条证据优先保留出处，后续片段留到下一批。
    if (!regions.length && remaining - estimateTokens(prefix) < 100) {
      prefix = `\n\n## ${platformName} · \`${sourceRef}\`\n\n`;
    }
    const perRegionCap = Math.min(regionHardBudget, remaining - estimateTokens(prefix));
    if (perRegionCap < 100) {
      hasMore = true;
      break;
    }
    const formatted = formatRegionExcerpt(
      cand.units,
      cand.startIdx,
      cand.endIdx,
      rawKeywords,
      perRegionCap,
      includeThinking
    );

    const section = prefix + formatted.excerpt;
    sections.push(section);
    remaining -= estimateTokens(section);

    regions.push({
      conversationId: cand.conv.id,
      platform: cand.conv.platform,
      platformName,
      title: cand.conv.title,
      updatedAt: cand.conv.updatedAt,
      seqStart: cand.seqStart,
      seqEnd: cand.seqEnd,
      score: cand.score,
      tokens: formatted.tokens,
      excerpt: formatted.excerpt,
      sourceRef,
      truncated: formatted.truncated,
    });

    evidenceList.push({
      conversationId: cand.conv.id,
      platform: cand.conv.platform,
      title: cand.conv.title,
      seqStart: cand.seqStart,
      seqEnd: cand.seqEnd,
      sourceRef,
      score: cand.score,
      tokens: formatted.tokens,
    });

    for (const uid of cand.unitIds) {
      newlyDeliveredUnitIds.push(uid);
    }
  }

  if (!hasMore && hasNextBatch) {
    newlyDeliveredUnitIds.push(...candidateIds.map((id) => coveragePrefix + id));
    hasMore = true;
  }
  const formattedText = [heading, '\n', hasMore ? nextPage : endPage, ...sections].join('');
  const deliveredTokens = regions.length ? estimateTokens(formattedText) : 0;

  // Record audit trail & delivered units
  return finish({
    processId,
    totalCandidates: candidates.length,
    returnedRegions: regions.length,
    hasMore,
    deliveredTokens,
    formattedText,
    regions,
  }, newlyDeliveredUnitIds, evidenceList);
}
