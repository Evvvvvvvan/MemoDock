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

export type ThemeMode = 'system' | 'light' | 'dark';

export type ImportFormatHint = 'auto' | 'chatgpt' | 'claude' | 'deepseek' | 'gemini' | 'alma' | 'alma-link' | 'memodock';

export type McpClientId =
  | 'antigravity'
  | 'codex'
  | 'claude_code'
  | 'claude'
  | 'cursor'
  | 'deepseek_harness'
  | 'workbuddy'
  | 'zcode';

export type McpTransportMode = 'http' | 'stdio';

export interface PlatformMeta {
  id: PlatformId;
  name: string;
  category: 'web' | 'agent' | 'other';
  color: string;
  homeUrl?: string;
}

export const PLATFORM_LIST: PlatformMeta[] = [
  { id: 'antigravity', name: 'Antigravity', category: 'agent', color: '#6366f1' },
  { id: 'codex', name: 'Codex', category: 'agent', color: '#0ea5e9' },
  { id: 'claude_code', name: 'Claude Code', category: 'agent', color: '#ea580c' },
  { id: 'gemini_cli', name: 'Gemini CLI', category: 'agent', color: '#2563eb' },
  { id: 'cursor', name: 'Cursor', category: 'agent', color: '#52525b' },
  { id: 'opencode', name: 'OpenCode', category: 'agent', color: '#0f766e' },
  { id: 'deepseek_harness', name: 'DeepSeek Harness', category: 'agent', color: '#3b82f6' },
  { id: 'workbuddy', name: 'WorkBuddy', category: 'agent', color: '#8b5cf6' },
  { id: 'zcode', name: 'ZCode', category: 'agent', color: '#14b8a6' },
  { id: 'qwen_work', name: '千问办公', category: 'agent', color: '#615ced' },
  { id: 'hermes', name: 'Hermes', category: 'agent', color: '#45464b' },
  { id: 'pi', name: 'Pi CLI', category: 'agent', color: '#202124' },
  { id: 'omp', name: 'oh-my-pi', category: 'agent', color: '#9362f4' },
  { id: 'trae_cn', name: 'Trae CN', category: 'agent', color: '#119657' },
  { id: 'grok_bot', name: 'Grok Bot', category: 'agent', color: '#48738d' },
  { id: 'chatgpt', name: 'ChatGPT', category: 'web', color: '#10a37f', homeUrl: 'https://chatgpt.com' },
  { id: 'claude', name: 'Claude', category: 'web', color: '#d97757', homeUrl: 'https://claude.ai' },
  { id: 'gemini', name: 'Gemini', category: 'web', color: '#4285f4', homeUrl: 'https://gemini.google.com' },
  { id: 'deepseek', name: 'DeepSeek', category: 'web', color: '#4d6bfe', homeUrl: 'https://chat.deepseek.com' },
  { id: 'kimi', name: 'Kimi', category: 'web', color: '#334155', homeUrl: 'https://www.kimi.com' },
  { id: 'doubao', name: '豆包', category: 'web', color: '#3b82f6', homeUrl: 'https://www.doubao.com' },
  { id: 'qwen', name: '通义千问', category: 'web', color: '#615ced', homeUrl: 'https://chat.qwen.ai' },
  { id: 'yuanbao', name: '腾讯元宝', category: 'web', color: '#07c160', homeUrl: 'https://yuanbao.tencent.com' },
  { id: 'grok', name: 'Grok', category: 'web', color: '#374151', homeUrl: 'https://grok.com' },
  { id: 'perplexity', name: 'Perplexity', category: 'web', color: '#20808d', homeUrl: 'https://www.perplexity.ai' },
  { id: 'aistudio', name: 'Google AI Studio', category: 'web', color: '#1a73e8', homeUrl: 'https://aistudio.google.com' },
  { id: 'poe', name: 'Poe', category: 'web', color: '#5b21b6', homeUrl: 'https://poe.com' },
  { id: 'coze', name: '扣子Coze', category: 'web', color: '#4f46e5', homeUrl: 'https://www.coze.cn' },
  { id: 'chatglm', name: '智谱清言', category: 'web', color: '#2563eb', homeUrl: 'https://chatglm.cn' },
  {
    id: 'google_ai_mode',
    name: 'Google AI Mode',
    category: 'web',
    color: '#4285f4',
    homeUrl: 'https://www.google.com/search?udm=50',
  },
  { id: 'custom', name: '其他导入', category: 'other', color: '#64748b' },
];

export const PLATFORM_MAP: Record<PlatformId, PlatformMeta> = PLATFORM_LIST.reduce(
  (acc, item) => {
    acc[item.id] = item;
    return acc;
  },
  {} as Record<PlatformId, PlatformMeta>
);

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

export interface MessageRecord {
  id: string;
  conversationId: string;
  seq: number;
  externalId: string;
  role: 'user' | 'assistant' | 'system';
  content: string;
  thinking: string;
  attachments: AttachmentRecord[];
  createdAt: string;
}

export interface ConversationSummary {
  id: string;
  externalId: string;
  importOrigin?: 'alma' | 'alma-pending' | 'custom' | '';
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
}

export interface SearchResultItem extends ConversationSummary {
  snippet: string;
  matchedField: 'title' | 'content' | 'attachment' | 'none';
}

export interface ConversationDetail extends ConversationSummary {
  messages: MessageRecord[];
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

export interface TagCount {
  tag: string;
  count: number;
}

export interface ImportSummary {
  detectedFormat: string;
  imported: number;
  updated: number;
  skipped: number;
  errors: string[];
}

export interface AgentSyncItem {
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

export interface AgentStatusInfo {
  agent: LocalAgentId;
  path: string;
  exists: boolean;
  detectedFiles: number;
  estimatedConversations: number;
  syncedConversations?: number;
}

export interface DiagnoseReport {
  ok: boolean;
  journalMode: string;
  quickCheck: string;
  integrityStatus: string;
  conversationsCount: number;
  ftsCount: number;
  ftsConsistent: boolean;
  diskAttachmentCount: number;
  orphanAttachments: number;
  orphanBytes: number;
  walSizeBytes: number;
  backupCount: number;
}

export interface CleanupOrphansResult {
  removedFiles: number;
  freedBytes: number;
}

export interface MemoDockConfig {
  port: number;
  autoSyncAgents: boolean;
  syncIntervalSec: number;
  enabledAgents: Record<LocalAgentId, boolean>;
  theme: ThemeMode;
  requirePairingToken?: boolean;
}

export interface McpClientConfigInfo {
  configPath: string;
  format?: 'json' | 'toml' | 'yaml';
  exists?: boolean;
  installed?: boolean;
  httpUrl?: string;
  skillPath?: string;
  skillInstalled?: boolean;
  snippet?: string;
  content?: string;
  httpSnippet?: string;
  stdioSnippet?: string;
  config?: unknown;
  httpConfig?: unknown;
  stdioConfig?: unknown;
  label?: string;
}

export interface McpConfigResponse {
  mcpEntryPath: string;
  dataDir?: string;
  exists: boolean;
  httpBaseUrl?: string;
  command?: string;
  args?: string[];
  env?: Record<string, string>;
  nodeVersion?: string;
  runtimeKind?: 'electron' | 'node' | 'go';
  standardJson: string;
  codexToml: string;
  httpStandardJson?: string;
  httpCodexToml?: string;
  clients?: Partial<Record<McpClientId, McpClientConfigInfo>>;
}

export interface McpInstallResult {
  ok: boolean;
  target: McpClientId;
  targetPath: string;
  backupPath?: string | null;
  skillPath?: string | null;
  skillInstalled?: boolean;
  transport?: McpTransportMode;
  dryRun?: boolean;
  content?: string;
}

export interface McpUninstallResult {
  ok: boolean;
  target: McpClientId;
  targetPath: string;
  backupPath?: string | null;
  removed?: boolean;
  skillRemoved?: boolean;
  skillPath?: string | null;
}

export interface RecallRegionItem {
  conversationId: string;
  platform: PlatformId;
  title: string;
  updatedAt: string;
  seqStart: number;
  seqEnd: number;
  score: number;
  tokens: number;
  excerpt: string;
  sourceRef: string;
}

export interface RecallResult {
  processId: string;
  totalCandidates: number;
  returnedRegions: number;
  hasMore: boolean;
  deliveredTokens: number;
  formattedText: string;
  regions: RecallRegionItem[];
}

export interface RecallActivityEvidence {
  conversationId: string;
  platform?: PlatformId;
  title?: string;
  seqStart?: number;
  seqEnd?: number;
  sourceRef?: string;
  tokens?: number;
}

export interface RecallActivityItem {
  id: string;
  processId: string;
  callerId: string;
  query: string;
  alternatives: string[];
  evidence: RecallActivityEvidence[];
  deliveredTokens: number;
  hitCount: number;
  status: string;
  createdAt: string;
}

export interface AuthStatusInfo {
  requirePairingToken: boolean;
  pairingRequired?: boolean;
  authenticated?: boolean;
  tokenConfigured: boolean;
  hasActivePairingCode?: boolean;
  pairingCodeExpiresAt?: string | null;
}

export interface PairingCodeResult {
  code: string;
  expiresAt: string;
  ttlSec: number;
}

export interface EntitlementsInfo {
  account: { id?: string; email?: string; displayName?: string } | null;
  plan: string;
  planLabel?: string;
  billingEnabled: boolean;
  localOnly?: boolean;
  capabilities: Record<string, boolean>;
  upgradeHint?: string;
}

export interface BackupFileInfo {
  filename: string;
  path: string;
  sizeBytes: number;
  createdAt: string;
  kind: string;
}

export interface BackupRestoreResult {
  ok: boolean;
  restoredFrom: string;
  preRestoreBackup?: string;
  stats?: StatsSummary;
}

export interface ServerUpdateEvent {
  type:
    | 'conversation_upserted'
    | 'conversation_deleted'
    | 'sync_completed'
    | 'config_changed'
    | 'backup_restored'
    | 'recall_recorded';
  conversationId?: string;
  id?: string;
  ids?: string[];
  callerId?: string;
  summary?: AgentSyncSummary;
  config?: Partial<MemoDockConfig>;
  [key: string]: unknown;
}

export interface LoginItemStatus {
  openAtLogin: boolean;
  supported: boolean;
}

export type ActiveView =
  | 'conversations'
  | 'starred'
  | 'attachments'
  | 'relay'
  | 'agents'
  | 'import'
  | 'mcp'
  | 'settings';

export interface DesktopBridge {
  cancelRelaySearch: () => void;
  relay: (request: import('../../core/src/relay').RelayRequest,
    onPreview?: (result: import('../../core/src/relay').RelayBoard) => void) => Promise<import('../../core/src/relay').RelayBoard>;
  getSourceHealth: () => Promise<Array<{
    agent: LocalAgentId;
    checkedAt: string;
    lastSuccessAt: string | null;
    skippedUnchanged: number;
    suspectedGaps: number;
    failedFiles: number;
  }>>;
  getRuntime: () => Promise<{
    apiBaseUrl: string;
    port: number;
    dataDir: string;
    authToken?: string;
    version: string;
    platform: string;
    isPackaged: boolean;
  }>;
  openExternal: (url: string) => Promise<boolean>;
  openDataDir: () => Promise<boolean>;
  openPath: (targetPath: string) => Promise<boolean>;
  setThemeSource: (theme: ThemeMode) => Promise<boolean>;
  writeClipboard: (text: string) => Promise<boolean>;
  triggerSyncFromTray: () => Promise<unknown>;
  getLoginItem: () => Promise<LoginItemStatus>;
  setLoginItem: (openAtLogin: boolean) => Promise<LoginItemStatus>;
  syncTrayMenu: () => Promise<boolean>;
  reportView?: (view: ActiveView) => Promise<boolean>;
  onSyncCompleted: (listener: (summary: AgentSyncSummary) => void) => () => void;
  onConfigChanged: (listener: (config: Partial<MemoDockConfig>) => void) => () => void;
  onLoginItemChanged: (listener: (openAtLogin: boolean) => void) => () => void;
  onOpenCommandPalette: (listener: () => void) => () => void;
  onNavigate: (listener: (view: string, conversationId?: string, context?: {
    query?: string;
    platform?: PlatformId | '';
    starred?: boolean;
    messageId?: string;
  }) => void) => () => void;
}

declare global {
  interface Window {
    memodockDesktop?: DesktopBridge;
  }
}
