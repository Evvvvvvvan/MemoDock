/**
 * CJK-aware tokenizer for SQLite FTS5.
 * SQLite's built-in unicode61 tokenizer splits Latin words nicely but treats
 * continuous CJK sequences as single huge tokens. Emitting overlapping CJK
 * bigrams (plus single chars for 1-char runs) alongside Latin words gives
 * fast, accurate Chinese + English full-text search without external native addons.
 */

const CJK_RUN_RE = /[\u3400-\u9fff\uf900-\ufaff]+/g;
const LATIN_WORD_RE = /[a-z0-9_]+/gi;

export function tokenizeForFts(text: string): string {
  if (!text) return '';
  const lowered = text.toLowerCase();
  const tokens: string[] = [];

  // Latin words / identifiers / numbers
  for (const match of lowered.matchAll(LATIN_WORD_RE)) {
    const word = match[0];
    if (word.length <= 64) {
      tokens.push(word);
    }
  }

  // CJK overlapping bigrams + deduplicated unigrams so single-character queries match CJK runs of any length
  for (const match of lowered.matchAll(CJK_RUN_RE)) {
    const run = match[0];
    if (run.length === 1) {
      tokens.push(run);
      continue;
    }
    const seenUnigrams = new Set<string>();
    for (let i = 0; i < run.length; i++) {
      if (i + 1 < run.length) {
        tokens.push(run.slice(i, i + 2));
      }
      const ch = run[i];
      if (!seenUnigrams.has(ch)) {
        seenUnigrams.add(ch);
        tokens.push(ch);
      }
    }
  }

  return tokens.join(' ');
}

export function buildFtsMatchQuery(rawQuery: string): string {
  const cleaned = rawQuery.trim().toLowerCase();
  if (!cleaned) return '';

  const clauses: string[] = [];
  const rawParts = cleaned.split(/\s+/).filter(Boolean);

  for (const part of rawParts) {
    const subTokens: string[] = [];
    for (const m of part.matchAll(LATIN_WORD_RE)) {
      const w = m[0];
      if (w) subTokens.push(`"${w.replace(/"/g, '')}"*`);
    }
    for (const m of part.matchAll(CJK_RUN_RE)) {
      const run = m[0];
      if (run.length === 1) {
        subTokens.push(`"${run}"`);
      } else {
        for (let i = 0; i < run.length - 1; i++) {
          subTokens.push(`"${run.slice(i, i + 2)}"`);
        }
      }
    }
    if (subTokens.length > 0) {
      clauses.push(subTokens.join(' AND '));
    }
  }

  return clauses.join(' AND ');
}

export function extractHighlightSnippet(text: string, query: string, maxLen = 180): string {
  const normalized = (text || '').replace(/\s+/g, ' ').trim();
  if (!normalized) return '';
  if (!query.trim()) {
    return normalized.length > maxLen ? `${normalized.slice(0, maxLen)}…` : normalized;
  }

  const terms = query
    .trim()
    .toLowerCase()
    .split(/\s+/)
    .filter((t) => t.length > 0);
  const lower = normalized.toLowerCase();

  let hitIndex = -1;
  for (const term of terms) {
    const idx = lower.indexOf(term);
    if (idx !== -1 && (hitIndex === -1 || idx < hitIndex)) {
      hitIndex = idx;
    }
  }

  if (hitIndex === -1) {
    // Fallback: match CJK or Latin sub-tokens (e.g., query "慢SQL" against "慢 SQL")
    const subTerms: string[] = [];
    for (const term of terms) {
      for (const m of term.matchAll(CJK_RUN_RE)) subTerms.push(m[0]);
      for (const m of term.matchAll(LATIN_WORD_RE)) subTerms.push(m[0]);
    }
    for (const st of subTerms) {
      const idx = lower.indexOf(st);
      if (idx !== -1 && (hitIndex === -1 || idx < hitIndex)) {
        hitIndex = idx;
      }
    }
  }

  if (hitIndex === -1) {
    return normalized.length > maxLen ? `${normalized.slice(0, maxLen)}…` : normalized;
  }

  const start = Math.max(0, hitIndex - 48);
  const end = Math.min(normalized.length, start + maxLen);
  const prefix = start > 0 ? '…' : '';
  const suffix = end < normalized.length ? '…' : '';
  return `${prefix}${normalized.slice(start, end)}${suffix}`;
}
