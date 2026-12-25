import type { trustedImportOrigin } from './import-origin.js';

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
  category: 'web' | 'agent' | 'other';
  color: string;
  homeUrl?: string;
}

export const PLATFORM_META: Record<PlatformId, PlatformMeta> = {
  chatgpt: { id: 'chatgpt', name: 'ChatGPT', category: 'web', color: '#10a37f', homeUrl: 'https://chatgpt.com' },
  claude: { id: 'claude', name: 'Claude', category: 'web', color: '#d97757', homeUrl: 'https://claude.ai' },
  gemini: { id: 'gemini', name: 'Gemini', category: 'web', color: '#4285f4', homeUrl: 'https://gemini.google.com' },
  deepseek: { id: 'deepseek', name: 'DeepSeek', category: 'web', color: '#4d6bfe', homeUrl: 'https://chat.deepseek.com' },
  kimi: { id: 'kimi', name: 'Kimi', category: 'web', color: '#1d1d1f', homeUrl: 'https://www.kimi.com' },
  doubao: { id: 'doubao', name: '豆包', category: 'web', color: '#3b82f6', homeUrl: 'https://www.doubao.com' },
  qwen: { id: 'qwen', name: '通义千问', category: 'web', color: '#615ced', homeUrl: 'https://chat.qwen.ai' },
  yuanbao: { id: 'yuanbao', name: '腾讯元宝', category: 'web', color: '#07c160', homeUrl: 'https://yuanbao.tencent.com' },
  grok: { id: 'grok', name: 'Grok', category: 'web', color: '#111827', homeUrl: 'https://grok.com' },
  perplexity: { id: 'perplexity', name: 'Perplexity', category: 'web', color: '#20808d', homeUrl: 'https://www.perplexity.ai' },
  aistudio: { id: 'aistudio', name: 'Google AI Studio', category: 'web', color: '#1a73e8', homeUrl: 'https://aistudio.google.com' },
  poe: { id: 'poe', name: 'Poe', category: 'web', color: '#5b21b6', homeUrl: 'https://poe.com' },
  coze: { id: 'coze', name: '扣子Coze', category: 'web', color: '#4f46e5', homeUrl: 'https://www.coze.cn' },
  chatglm: { id: 'chatglm', name: '智谱清言', category: 'web', color: '#2563eb', homeUrl: 'https://chatglm.cn' },
  google_ai_mode: {
    id: 'google_ai_mode',
    name: 'Google AI Mode',
    category: 'web',
    color: '#4285f4',
    homeUrl: 'https://www.google.com/search?udm=50',
  },
  antigravity: { id: 'antigravity', name: 'Antigravity', category: 'agent', color: '#6366f1' },
  codex: { id: 'codex', name: 'Codex', category: 'agent', color: '#0ea5e9' },
  claude_code: { id: 'claude_code', name: 'Claude Code', category: 'agent', color: '#ea580c' },
  gemini_cli: { id: 'gemini_cli', name: 'Gemini CLI', category: 'agent', color: '#2563eb' },
  cursor: { id: 'cursor', name: 'Cursor', category: 'agent', color: '#18181b' },
  opencode: { id: 'opencode', name: 'OpenCode', category: 'agent', color: '#0f766e' },
  deepseek_harness: { id: 'deepseek_harness', name: 'DeepSeek Harness', category: 'agent', color: '#3b82f6' },
  workbuddy: { id: 'workbuddy', name: 'WorkBuddy', category: 'agent', color: '#8b5cf6' },
  zcode: { id: 'zcode', name: 'ZCode', category: 'agent', color: '#14b8a6' },
  qwen_work: { id: 'qwen_work', name: '千问办公', category: 'agent', color: '#615ced' },
  hermes: { id: 'hermes', name: 'Hermes', category: 'agent', color: '#45464b' },
  pi: { id: 'pi', name: 'Pi CLI', category: 'agent', color: '#202124' },
  omp: { id: 'omp', name: 'oh-my-pi', category: 'agent', color: '#9362f4' },
  trae_cn: { id: 'trae_cn', name: 'Trae CN', category: 'agent', color: '#119657' },
  grok_bot: { id: 'grok_bot', name: 'Grok Bot', category: 'agent', color: '#48738d' },
  custom: { id: 'custom', name: '其他导入', category: 'other', color: '#64748b' },
};

export type MessageRole = 'user' | 'assistant' | 'system';

export interface AttachmentInput {
  filename?: string;
  mimeType?: string;
  dataUrl?: string; // data:image/png;base64,...
  sourceUrl?: string;
}

export interface AttachmentRecord {
  id: string;
  conversationId: string;
  messageId: string;
  sha256: string;
  filename: string;
  mimeType: string;
  sizeBytes: number;
  localPath: string;
  sourceUrl: string;
  createdAt: string;
}

export interface AttachmentSearchItem extends AttachmentRecord {
  conversationTitle: string;
  platform: PlatformId;
}

export type AttachmentKindFilter = 'all' | 'image' | 'doc';

export interface AttachmentQueryOptions {
  q?: string;
  kind?: AttachmentKindFilter;
  limit?: number;
  offset?: number;
}

export interface AttachmentQueryResult {
  total: number;
  items: AttachmentSearchItem[];
}

export interface MessageInput {
  externalId?: string;
  role: MessageRole;
  content: string;
  thinking?: string;
  createdAt?: string;
  attachments?: AttachmentInput[];
}

export interface MessageRecord {
  id: string;
  conversationId: string;
  seq: number;
  externalId: string;
  role: MessageRole;
  content: string;
  thinking: string;
  attachments: AttachmentRecord[];
  createdAt: string;
}

export type ConversationSourceKind = 'web_dom' | 'agent_collector' | 'import' | 'api';

export type ImportOrigin = '' | 'custom' | 'alma-pending' | 'alma';

export interface UpsertConversationInput {
  /** 'alma-link' is a parser-only request, never a persisted origin. */
  [trustedImportOrigin]?: Exclude<ImportOrigin, ''> | 'alma-link';
  externalId: string;
  previousExternalId?: string;
  /** Gemini上次成功同步的网页标题，用于核对归档中的旧标题。 */
  previousWebTitle?: string;
  platform: PlatformId;
  title: string;
  url?: string;
  model?: string;
  workspaceCwd?: string;
  tags?: string[];
  /** Add source tags without replacing tags assigned in MemoDock. */
  mergeTags?: boolean;
  starred?: boolean;
  createdAt?: string;
  updatedAt?: string;
  sourcePath?: string;
  sourceMtimeMs?: number;
  sourceKind?: ConversationSourceKind;
  forceReplace?: boolean;
  parseHadBadLines?: boolean;
  messages: MessageInput[];
}

export interface UpdateConversationPatch {
  title?: string;
  starred?: boolean;
  tags?: string[];
}

export type SourceArchive = 'archived' | 'active' | 'unknown';

export interface ConversationSummary {
  id: string;
  externalId: string;
  importOrigin?: ImportOrigin;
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
  sourcePath: string;
  sourceArchive?: SourceArchive;
}

export interface ConversationDetail extends ConversationSummary {
  messages: MessageRecord[];
}

export interface SearchQuery {
  q?: string;
  platform?: PlatformId | 'all';
  sourceArchive?: SourceArchive | 'all';
  starred?: boolean;
  tag?: string;
  from?: string;
  to?: string;
  limit?: number;
  offset?: number;
}

export interface SearchResultItem extends ConversationSummary {
  snippet: string;
  matchedField: 'title' | 'content' | 'attachment' | 'none';
}

export interface StatsSummary {
  totalConversations: number;
  totalMessages: number;
  totalAttachments: number;
  starredCount: number;
  byPlatform: Record<string, number>;
  dbSizeBytes: number;
  attachmentsSizeBytes: number;
  dataDir: string;
  dbIntegrity: string;
  lastBackupAt: string | null;
}

export type ImportFormatHint = 'auto' | 'chatgpt' | 'claude' | 'deepseek' | 'gemini' | 'alma' | 'alma-link' | 'memodock';

export interface ImportSummary {
  detectedFormat: string;
  imported: number;
  updated: number;
  skipped: number;
  errors: string[];
}

export type LocalAgentId =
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
  | 'grok_bot';

export interface TagCountItem {
  tag: string;
  count: number;
}

export type BatchAction = 'delete' | 'star' | 'unstar' | 'addTag';

export interface BatchOperationResult {
  action: BatchAction;
  affected: number;
  ids: string[];
}

export interface DiagnoseReport {
  ok: boolean;
  checkedAt: string;
  journalMode: string;
  quickCheck: string;
  integrityStatus: string;
  conversationCount: number;
  messageCount: number;
  attachmentRowCount: number;
  ftsDocumentCount: number;
  ftsConsistent: boolean;
  diskAttachmentCount: number;
  orphanAttachmentCount: number;
  orphanAttachmentBytes: number;
  dbSizeBytes: number;
  walSizeBytes: number;
  attachmentsSizeBytes: number;
  backupCount: number;
}

export interface OrphanCleanupResult {
  removedFiles: number;
  freedBytes: number;
  remainingFiles: number;
  errors: string[];
}

export interface BackupEntry {
  filename: string;
  path: string;
  sizeBytes: number;
  createdAt: string;
  kind: 'snapshot' | 'pre-restore' | 'corrupt';
}

export interface BackupRestoreResult {
  ok: boolean;
  restoredFrom: string;
  preRestoreBackup: string;
  stats: StatsSummary;
}

export type McpClientId =
  | 'antigravity'
  | 'codex'
  | 'claude_code'
  | 'claude'
  | 'cursor'
  | 'deepseek_harness'
  | 'workbuddy'
  | 'zcode';

export type McpTransportKind = 'http' | 'stdio';

export interface McpClientConfigEntry {
  id: McpClientId;
  name: string;
  configPath: string;
  skillPath: string;
  format: 'json' | 'toml' | 'yaml';
  exists: boolean;
  installed: boolean;
  skillInstalled: boolean;
  defaultTransport: McpTransportKind;
  httpUrl: string;
  config: unknown;
  httpConfig: unknown;
  stdioConfig: unknown;
}

export interface McpConfigResult {
  mcpEntryPath: string;
  dataDir: string;
  exists: boolean;
  transport: McpTransportKind;
  httpBaseUrl: string;
  command: string;
  args: string[];
  env: Record<string, string>;
  nodeVersion?: string;
  runtimeKind: 'electron' | 'node' | 'go';
  standardJson: string;
  codexToml: string;
  httpStandardJson: string;
  httpCodexToml: string;
  dshYaml: string;
  skillName: string;
  clients: Record<McpClientId, McpClientConfigEntry>;
}

export interface McpInstallResult {
  ok: boolean;
  target: McpClientId;
  transport: McpTransportKind;
  targetPath: string;
  backupPath: string | null;
  skillPath: string | null;
  skillInstalled: boolean;
  dryRun: boolean;
  content: string;
}

export interface McpUninstallResult {
  ok: boolean;
  target: McpClientId;
  targetPath: string;
  backupPath: string | null;
  removed: boolean;
  skillPath: string | null;
  skillRemoved: boolean;
  dryRun: boolean;
  content: string;
}

export interface RecallRequest {
  query: string;
  alternatives?: string[];
  processId?: string;
  callerId?: string;
  platforms?: PlatformId[];
  from?: string;
  to?: string;
  includeThinking?: boolean;
  globalBudget?: number;
  regionSoftBudget?: number;
  regionHardBudget?: number;
}

export interface RecallRegion {
  conversationId: string;
  platform: PlatformId;
  platformName: string;
  title: string;
  updatedAt: string;
  seqStart: number;
  seqEnd: number;
  score: number;
  tokens: number;
  excerpt: string;
  sourceRef: string;
  truncated?: boolean;
}

export interface RecallResponse {
  processId: string;
  totalCandidates: number;
  returnedRegions: number;
  hasMore: boolean;
  deliveredTokens: number;
  formattedText: string;
  regions: RecallRegion[];
}

export interface RecallActivityEvidence {
  conversationId: string;
  platform: PlatformId;
  title: string;
  seqStart: number;
  seqEnd: number;
  sourceRef: string;
  score: number;
  tokens: number;
}

export interface RecallActivityItem {
  id: string;
  processId: string;
  callerId: string;
  query: string;
  alternatives: string[];
  deliveredTokens: number;
  hitCount: number;
  status: string;
  createdAt: string;
  evidence: RecallActivityEvidence[];
}

export interface ConversationDiscoveryItem {
  id: string;
  platform: PlatformId;
  platformName: string;
  title: string;
  updatedAt: string;
  createdAt: string;
  messageCount: number;
  preview: string;
  url?: string;
  workspaceCwd?: string;
}

export interface ConversationDiscoveryResult {
  total: number;
  returned: number;
  truncatedByBytes: boolean;
  items: ConversationDiscoveryItem[];
}

export interface AuthStatusResponse {
  pairingRequired: boolean;
  authenticated: boolean;
  hasActivePairingCode: boolean;
  pairingCodeExpiresAt: string | null;
}

export interface PairingCodeResponse {
  code: string;
  expiresAt: string;
  ttlSec: number;
}

export interface AccountProfile {
  id: string;
  email?: string;
  displayName?: string;
  authenticatedAt?: string;
}

export interface EntitlementCapabilities {
  unlimitedHistory: boolean;
  crossSessionRecall: boolean;
  streamableHttpMcp: boolean;
  stdioMcp: boolean;
  allPlatformsSync: boolean;
  losslessBackupExport: boolean;
  thinkingIndexing: boolean;
  pairingSecurity: boolean;
}

export interface EntitlementSnapshot {
  account: AccountProfile | null;
  plan: 'free_all_access' | 'pro' | 'team';
  planLabel: string;
  billingEnabled: boolean;
  localOnly: boolean;
  capabilities: EntitlementCapabilities;
  upgradeHint: string;
}

export type ServerUpdateEventType =
  | 'conversation_upserted'
  | 'conversation_deleted'
  | 'sync_completed'
  | 'config_changed'
  | 'backup_restored'
  | 'recall_recorded';

export interface ServerUpdateEvent {
  type: ServerUpdateEventType;
  timestamp: string;
  conversationId?: string;
  platform?: PlatformId;
  ids?: string[];
  agent?: LocalAgentId;
  totalSynced?: number;
  restoredFrom?: string;
  callerId?: string;
}

export interface SourceReport {
  recognizedSessions?: number;
  matchedSessions?: number;
  scanCheckedAt?: string;
  uncollectedReasons?: Record<string, number>;
}

export interface LocalAgentStatus extends SourceReport {
  agent: LocalAgentId;
  name: string;
  enabled: boolean;
  rootPath: string;
  exists: boolean;
  detectedFiles: number;
  estimatedSessions: number;
  syncedConversations: number;
}

export interface RuntimeInfo {
  port: number;
  pid: number;
  startedAt: string;
  version: string;
  dataDir: string;
}

export interface McpSearchItem {
  id: string;
  platform: string;
  platformId: PlatformId;
  title: string;
  updatedAt: string;
  messageCount: number;
  matchedField: 'title' | 'content' | 'attachment' | 'none';
  snippet: string;
  url?: string;
  workspaceCwd?: string;
}

export interface McpSearchResponse {
  total: number;
  items: McpSearchItem[];
}

export interface AgentSyncItem extends SourceReport {
  agent: LocalAgentId;
  scannedFiles: number;
  synced: number;
  skippedUnchanged: number;
  errors: string[];
}

export interface AgentSyncSummary {
  startedAt: string;
  finishedAt: string;
  results: AgentSyncItem[];
  totalSynced: number;
}

export interface MemoDockConfig {
  port: number;
  autoSyncAgents: boolean;
  syncIntervalSec: number;
  requirePairingToken: boolean;
  enabledAgents: {
    antigravity: boolean;
    codex: boolean;
    claude_code: boolean;
    gemini_cli: boolean;
    cursor: boolean;
    opencode: boolean;
    deepseek_harness: boolean;
    workbuddy: boolean;
    zcode: boolean;
    qwen_work: boolean;
    hermes: boolean;
    pi: boolean;
    omp: boolean;
    trae_cn: boolean;
    grok_bot: boolean;
  };
  theme: 'system' | 'light' | 'dark';
}

export const DEFAULT_CONFIG: MemoDockConfig = {
  port: 43127,
  autoSyncAgents: true,
  syncIntervalSec: 60,
  requirePairingToken: false,
  enabledAgents: {
    antigravity: true,
    codex: true,
    claude_code: true,
    gemini_cli: true,
    cursor: true,
    opencode: true,
    deepseek_harness: true,
    workbuddy: true,
    zcode: true,
    qwen_work: true,
    hermes: true,
    pi: true,
    omp: true,
    trae_cn: true,
    grok_bot: true,
  },
  theme: 'system',
};
