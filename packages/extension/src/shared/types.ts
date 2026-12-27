export type PlatformId =
  | 'chatgpt'
  | 'claude'
  | 'gemini'
  | 'deepseek'
  | 'kimi'
  | 'doubao'
  | 'qwen'
  | 'yuanbao'
  | 'grok'
  | 'perplexity'
  | 'aistudio'
  | 'poe'
  | 'coze'
  | 'chatglm'
  | 'google_ai_mode'
  | 'antigravity'
  | 'codex'
  | 'claude_code'
  | 'gemini_cli'
  | 'cursor'
  | 'opencode'
  | 'deepseek_harness'
  | 'workbuddy'
  | 'zcode'
  | 'qwen_work'
  | 'hermes'
  | 'pi'
  | 'omp'
  | 'trae_cn'
  | 'grok_bot'
  | 'custom';

export interface PlatformMeta {
  id: PlatformId;
  name: string;
  shortName: string;
  category: 'web' | 'agent' | 'other';
  color: string;
  homeUrl?: string;
}

export const PLATFORM_META: Record<PlatformId, PlatformMeta> = {
  chatgpt: { id: 'chatgpt', name: 'ChatGPT', shortName: 'ChatGPT', category: 'web', color: '#10a37f', homeUrl: 'https://chatgpt.com' },
  claude: { id: 'claude', name: 'Claude', shortName: 'Claude', category: 'web', color: '#d97757', homeUrl: 'https://claude.ai' },
  gemini: { id: 'gemini', name: 'Gemini', shortName: 'Gemini', category: 'web', color: '#4285f4', homeUrl: 'https://gemini.google.com' },
  deepseek: { id: 'deepseek', name: 'DeepSeek', shortName: 'DeepSeek', category: 'web', color: '#4d6bfe', homeUrl: 'https://chat.deepseek.com' },
  kimi: { id: 'kimi', name: 'Kimi', shortName: 'Kimi', category: 'web', color: '#334155', homeUrl: 'https://www.kimi.com' },
  doubao: { id: 'doubao', name: '豆包', shortName: '豆包', category: 'web', color: '#3b82f6', homeUrl: 'https://www.doubao.com' },
  qwen: { id: 'qwen', name: '通义千问', shortName: '千问', category: 'web', color: '#615ced', homeUrl: 'https://chat.qwen.ai' },
  yuanbao: { id: 'yuanbao', name: '腾讯元宝', shortName: '元宝', category: 'web', color: '#07c160', homeUrl: 'https://yuanbao.tencent.com' },
  grok: { id: 'grok', name: 'Grok', shortName: 'Grok', category: 'web', color: '#1f2937', homeUrl: 'https://grok.com' },
  perplexity: { id: 'perplexity', name: 'Perplexity', shortName: 'Perplexity', category: 'web', color: '#20808d', homeUrl: 'https://www.perplexity.ai' },
  aistudio: { id: 'aistudio', name: 'Google AI Studio', shortName: 'AI Studio', category: 'web', color: '#1a73e8', homeUrl: 'https://aistudio.google.com' },
  poe: { id: 'poe', name: 'Poe', shortName: 'Poe', category: 'web', color: '#5b21b6', homeUrl: 'https://poe.com' },
  coze: { id: 'coze', name: '扣子Coze', shortName: '扣子', category: 'web', color: '#4f46e5', homeUrl: 'https://www.coze.cn' },
  chatglm: { id: 'chatglm', name: '智谱清言', shortName: '清言', category: 'web', color: '#2563eb', homeUrl: 'https://chatglm.cn' },
  google_ai_mode: { id: 'google_ai_mode', name: 'Google AI Mode', shortName: 'AI Mode', category: 'web', color: '#4285f4', homeUrl: 'https://www.google.com/search?udm=50' },
  antigravity: { id: 'antigravity', name: 'Antigravity', shortName: 'Antigravity', category: 'agent', color: '#6366f1' },
  codex: { id: 'codex', name: 'Codex', shortName: 'Codex', category: 'agent', color: '#0ea5e9' },
  claude_code: { id: 'claude_code', name: 'Claude Code', shortName: 'ClaudeCode', category: 'agent', color: '#ea580c' },
  gemini_cli: { id: 'gemini_cli', name: 'Gemini CLI', shortName: 'GeminiCLI', category: 'agent', color: '#2563eb' },
  cursor: { id: 'cursor', name: 'Cursor', shortName: 'Cursor', category: 'agent', color: '#475569' },
  opencode: { id: 'opencode', name: 'OpenCode', shortName: 'OpenCode', category: 'agent', color: '#0f766e' },
  deepseek_harness: { id: 'deepseek_harness', name: 'DeepSeek Harness', shortName: 'DSH', category: 'agent', color: '#3b82f6' },
  workbuddy: { id: 'workbuddy', name: 'WorkBuddy', shortName: 'WorkBuddy', category: 'agent', color: '#8b5cf6' },
  zcode: { id: 'zcode', name: 'ZCode', shortName: 'ZCode', category: 'agent', color: '#14b8a6' },
  qwen_work: { id: 'qwen_work', name: '千问办公', shortName: '千问办公', category: 'agent', color: '#615ced' },
  hermes: { id: 'hermes', name: 'Hermes', shortName: 'Hermes', category: 'agent', color: '#45464b' },
  pi: { id: 'pi', name: 'Pi CLI', shortName: 'Pi CLI', category: 'agent', color: '#202124' },
  omp: { id: 'omp', name: 'oh-my-pi', shortName: 'omp', category: 'agent', color: '#9362f4' },
  trae_cn: { id: 'trae_cn', name: 'Trae CN', shortName: 'Trae CN', category: 'agent', color: '#119657' },
  grok_bot: { id: 'grok_bot', name: 'Grok Bot', shortName: 'Grok Bot', category: 'agent', color: '#48738d' },
  custom: { id: 'custom', name: '其他导入', shortName: '其他', category: 'other', color: '#64748b' },
};

export const PLATFORM_ORDER: PlatformId[] = [
  'chatgpt',
  'claude',
  'gemini',
  'deepseek',
  'kimi',
  'doubao',
  'qwen',
  'yuanbao',
  'grok',
  'perplexity',
  'aistudio',
  'poe',
  'coze',
  'chatglm',
  'google_ai_mode',
  'antigravity',
  'codex',
  'claude_code',
  'gemini_cli',
  'cursor',
  'opencode',
  'deepseek_harness',
  'workbuddy',
  'zcode',
  'qwen_work',
  'hermes',
  'pi',
  'omp',
  'trae_cn',
  'grok_bot',
  'custom',
];

export type MessageRole = 'user' | 'assistant' | 'system';

export interface AttachmentInput {
  filename?: string;
  mimeType?: string;
  dataUrl?: string;
  sourceUrl?: string;
}

export interface AttachmentViewItem {
  id?: string;
  filename?: string;
  mimeType?: string;
  sizeBytes?: number;
  sourceUrl?: string;
  dataUrl?: string;
}

export interface MessageInput {
  externalId?: string;
  role: MessageRole;
  content: string;
  thinking?: string;
  createdAt?: string;
  attachments?: AttachmentInput[];
}

export interface ConversationDetailMessage {
  id?: string;
  seq?: number;
  externalId?: string;
  role: MessageRole;
  content: string;
  thinking?: string;
  createdAt?: string;
  attachments?: AttachmentViewItem[];
}

export interface UpsertConversationInput {
  externalId: string;
  previousExternalId?: string;
  previousWebTitle?: string;
  sourceKind?: 'web_dom' | 'agent_collector' | 'import' | 'api';
  platform: PlatformId;
  title: string;
  url?: string;
  model?: string;
  workspaceCwd?: string;
  tags?: string[];
  starred?: boolean;
  createdAt?: string;
  updatedAt?: string;
  messages: MessageInput[];
}

export interface ConversationSummary {
  id: string;
  externalId: string;
  platform: PlatformId;
  title: string;
  url: string;
  model: string;
  workspaceCwd: string;
  tags: string[];
  starred: boolean;
  messageCount: number;
  attachmentCount: number;
  preview: string;
  createdAt: string;
  updatedAt: string;
  syncedAt: string;
  sourcePath?: string;
  isLocalOnly?: boolean;
}

export interface ConversationDetail extends ConversationSummary {
  messages: ConversationDetailMessage[];
}

export interface SearchResultItem extends ConversationSummary {
  snippet: string;
  matchedField: 'title' | 'content' | 'attachment' | 'none';
}

export interface LocalSnapshotRecord {
  id: string; // `${platform}:${externalId}`
  remoteId?: string;
  previousWebTitle?: string;
  platform: PlatformId;
  externalId: string;
  title: string;
  url: string;
  model: string;
  starred?: boolean;
  tags?: string[];
  messages: MessageInput[];
  messageCount: number;
  attachmentCount: number;
  preview: string;
  createdAt: string;
  updatedAt: string;
  syncedAt: string;
  pendingSync: boolean;
}

export interface PendingSyncItem {
  key: string; // `${platform}:${externalId}`
  payload: UpsertConversationInput;
  queuedAt: string;
  retryCount: number;
  lastError?: string;
}

export type SyncVisualState = 'idle' | 'syncing' | 'synced' | 'cached' | 'paused' | 'error';

export interface ExtensionSettings {
  port: number;
  autoSync: boolean;
  showFloatingPill: boolean;
  theme: 'system' | 'light' | 'dark';
  pausedPlatforms: Record<string, boolean>;
  authToken?: string;
}

export const DEFAULT_EXTENSION_SETTINGS: ExtensionSettings = {
  port: 43127,
  autoSync: true,
  showFloatingPill: true,
  theme: 'system',
  pausedPlatforms: {},
  authToken: '',
};

export interface PillPosition {
  right: number;
  bottom: number;
}

export interface SyncResponse {
  ok: boolean;
  cacheWarning?: string;
  status: 'synced' | 'cached' | 'error';
  remoteId?: string;
  pendingCount: number;
  desktopOnline: boolean;
  authRequired?: boolean;
  port?: number;
  syncedAt?: string;
  error?: string;
}

export interface HealthResponse {
  online: boolean;
  port: number;
  version?: string;
  pendingCount: number;
  localCount: number;
  totalConversations?: number;
  discovered?: boolean;
  pairingRequired?: boolean;
  authenticated?: boolean;
  error?: string;
}

export interface SearchResponse {
  online: boolean;
  total: number;
  items: SearchResultItem[];
  pendingCount: number;
  authRequired?: boolean;
  port?: number;
  byPlatform?: Record<string, number>;
}

export interface ConversationDetailResponse {
  ok: boolean;
  online: boolean;
  authRequired?: boolean;
  apiBase?: string;
  conversation?: ConversationDetail;
  error?: string;
}

export interface ToggleStarResponse {
  ok: boolean;
  online: boolean;
  authRequired?: boolean;
  starred?: boolean;
  error?: string;
}

export interface PairResponse {
  ok: boolean;
  port?: number;
  error?: string;
}

export interface InsertTextResponse {
  ok: boolean;
  inserted?: boolean;
  selector?: string;
  error?: string;
}

export interface FetchImageDataUrlResponse {
  ok: boolean;
  dataUrl?: string;
  mimeType?: string;
  error?: string;
}

export interface CurrentTabStatus {
  supported: boolean;
  platform?: PlatformId;
  platformName?: string;
  title?: string;
  messageCount: number;
  syncState: SyncVisualState;
  paused?: boolean;
  lastSyncedAt?: string;
  pillVisible?: boolean;
}

export type BackgroundRequest =
  | { type: 'SYNC_CONVERSATION'; payload: UpsertConversationInput }
  | { type: 'FETCH_IMAGE_DATA_URL'; url: string }
  | { type: 'FETCH_ATTACHMENT_DATA_URL'; id: string }
  | { type: 'HEALTH_CHECK'; portOverride?: number }
  | { type: 'PAIR_WITH_CODE'; code: string }
  | { type: 'CLEAR_AUTH_TOKEN' }
  | {
      type: 'SEARCH_CONVERSATIONS';
      query: { q?: string; platform?: PlatformId | 'all'; starred?: boolean; limit?: number; offset?: number };
    }
  | { type: 'GET_CONVERSATION_DETAIL'; id: string; isLocalOnly?: boolean }
  | { type: 'TOGGLE_CONVERSATION_STAR'; id: string; isLocalOnly?: boolean }
  | { type: 'GET_CONTINUATION_PROMPT'; id: string; isLocalOnly?: boolean }
  | { type: 'GET_LATEST_CONTINUATION_PROMPT'; excludeExternalId?: string }
  | { type: 'GET_CONVERSATION_MARKDOWN'; id: string; isLocalOnly?: boolean }
  | { type: 'INSERT_TEXT_TO_ACTIVE_TAB'; text: string }
  | { type: 'GET_SETTINGS' }
  | { type: 'UPDATE_SETTINGS'; patch: Partial<ExtensionSettings> }
  | { type: 'TOGGLE_PLATFORM_PAUSE'; platform: PlatformId; paused?: boolean }
  | { type: 'FLUSH_QUEUE' }
  | { type: 'OPEN_SIDE_PANEL' }
  | { type: 'GET_ACTIVE_TAB_STATUS' }
  | {
      type: 'TRIGGER_ACTIVE_TAB_ACTION';
      action: 'SYNC_NOW' | 'COPY_CONTINUE_PROMPT' | 'INSERT_CONTINUE_PROMPT' | 'EXPORT_MARKDOWN' | 'SHOW_PILL';
    };

export type ContentRequest =
  | { type: 'GET_TAB_STATUS' }
  | { type: 'SYNC_NOW' }
  | { type: 'COPY_CONTINUE_PROMPT' }
  | { type: 'INSERT_CONTINUE_PROMPT' }
  | { type: 'INSERT_TEXT_TO_INPUT'; text: string }
  | { type: 'WEB_HANDOFF'; target: PlatformId; origin: string; text?: string }
  | { type: 'EXPORT_MARKDOWN' }
  | { type: 'SET_PILL_VISIBLE'; visible: boolean }
  | { type: 'URL_CHANGED'; url: string };
