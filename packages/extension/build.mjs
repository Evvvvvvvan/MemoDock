import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import * as esbuild from 'esbuild';
import { generateAllIcons } from './scripts/generate-icons.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const EXT_ROOT = __dirname;
const SRC_DIR = path.join(EXT_ROOT, 'src');
const ASSETS_ICONS_DIR = path.join(EXT_ROOT, 'assets', 'icons');
const DIST_DIR = path.join(EXT_ROOT, 'dist');
const DIST_ICONS_DIR = path.join(DIST_DIR, 'icons');
const LIB_DIR = path.join(EXT_ROOT, 'lib');

const CONTENT_MATCH_PATTERNS = [
  'https://chatgpt.com/*',
  'https://chat.openai.com/*',
  'https://claude.ai/*',
  'https://gemini.google.com/*',
  'https://chat.deepseek.com/*',
  'https://www.kimi.com/*',
  'https://kimi.com/*',
  'https://kimi.moonshot.cn/*',
  'https://kimi.ai/*',
  'https://www.kimi.ai/*',
  'https://www.doubao.com/*',
  'https://doubao.com/*',
  'https://chat.qwen.ai/*',
  'https://tongyi.aliyun.com/*',
  'https://qianwen.aliyun.com/*',
  'https://yuanbao.tencent.com/*',
  'https://grok.com/*',
  'https://www.grok.com/*',
  'https://x.com/*',
  'https://www.x.com/*',
  'https://www.perplexity.ai/*',
  'https://perplexity.ai/*',
  'https://aistudio.google.com/*',
  'https://poe.com/*',
  'https://www.poe.com/*',
  'https://www.coze.cn/*',
  'https://coze.cn/*',
  'https://www.coze.com/*',
  'https://coze.com/*',
  'https://chatglm.cn/*',
  'https://www.chatglm.cn/*',
  'https://www.google.com/search*',
  'https://google.com/search*',
  'https://www.google.com/aimode*',
  'https://google.com/aimode*',
];

// Least-privilege host_permissions: local MemoDock API + 15 supported AI sites + known image CDNs.
// NEVER use <all_urls> or *://*/*.
const IMAGE_CDN_HOST_PERMISSIONS = [
  'https://*.oaiusercontent.com/*',
  'https://*.oaistatic.com/*',
  'https://oaidalleapiprodscus.blob.core.windows.net/*',
  'https://*.anthropic.com/*',
  'https://*.googleusercontent.com/*',
  'https://*.gstatic.com/*',
  'https://*.deepseek.com/*',
  'https://*.moonshot.cn/*',
  'https://*.byteimg.com/*',
  'https://*.doubao.com/*',
  'https://*.alicdn.com/*',
  'https://*.myqcloud.com/*',
  'https://*.x.ai/*',
  'https://*.twimg.com/*',
  'https://*.perplexity.ai/*',
  'https://*.poecdn.net/*',
  'https://*.coze.cn/*',
  'https://*.coze.com/*',
  'https://*.chatglm.cn/*',
  'https://*.zhipuai.cn/*',
];

const HOST_PERMISSIONS = Array.from(
  new Set([
    'http://127.0.0.1/*',
    'http://localhost/*',
    ...CONTENT_MATCH_PATTERNS,
    ...IMAGE_CDN_HOST_PERMISSIONS,
  ])
);

function createManifest() {
  return {
    manifest_version: 3,
    default_locale: 'zh_CN',
    name: '__MSG_extensionName__',
    short_name: 'MemoDock',
    version: '1.2.6',
    description: '__MSG_extensionDescription__',
    minimum_chrome_version: '116',
    icons: {
      '16': 'icons/icon16.png',
      '32': 'icons/icon32.png',
      '48': 'icons/icon48.png',
      '128': 'icons/icon128.png',
    },
    action: {
      default_title: '__MSG_extensionTitle__',
      default_popup: 'popup.html',
      default_icon: {
        '16': 'icons/icon16.png',
        '32': 'icons/icon32.png',
        '48': 'icons/icon48.png',
        '128': 'icons/icon128.png',
      },
    },
    side_panel: {
      default_path: 'panel.html',
    },
    background: {
      service_worker: 'background.js',
      type: 'module',
    },
    permissions: ['storage', 'alarms', 'sidePanel', 'contextMenus', 'tabs'],
    host_permissions: HOST_PERMISSIONS,
    content_scripts: [
      {
        matches: CONTENT_MATCH_PATTERNS,
        js: ['content.js'],
        run_at: 'document_idle',
      },
    ],
  };
}

function verifyDistIntegrity(manifest) {
  const requiredFiles = [
    'manifest.json',
    'LICENSE',
    'NOTICE',
    manifest.background.service_worker,
    manifest.action.default_popup,
    manifest.side_panel.default_path,
    'panel.js',
    'panel.css',
    '_locales/zh_CN/messages.json',
    '_locales/en/messages.json',
    ...Object.values(manifest.icons),
    ...Object.values(manifest.action.default_icon),
    ...manifest.content_scripts.flatMap((cs) => cs.js),
  ];

  const uniqueFiles = Array.from(new Set(requiredFiles));
  const missing = [];
  for (const rel of uniqueFiles) {
    const abs = path.join(DIST_DIR, rel);
    if (!fs.existsSync(abs) || fs.statSync(abs).size === 0) {
      missing.push(rel);
    }
  }
  if (missing.length > 0) {
    throw new Error(`Extension dist verification failed, missing/empty files: ${missing.join(', ')}`);
  }

  // Validate manifest JSON parses cleanly & obeys least-privilege permissions
  const parsed = JSON.parse(fs.readFileSync(path.join(DIST_DIR, 'manifest.json'), 'utf-8'));
  if (parsed.manifest_version !== 3) {
    throw new Error('manifest_version must be 3');
  }
  const forbiddenWildcards = new Set(['<all_urls>', '*://*/*', 'https://*/*', 'http://*/*']);
  for (const hp of parsed.host_permissions || []) {
    if (forbiddenWildcards.has(hp)) {
      throw new Error(`Forbidden overly broad host_permission detected: ${hp}`);
    }
  }
}

async function build() {
  // 1. Clean & prepare output dirs
  fs.rmSync(DIST_DIR, { recursive: true, force: true });
  fs.mkdirSync(DIST_ICONS_DIR, { recursive: true });
  fs.mkdirSync(LIB_DIR, { recursive: true });

  // 2. Ensure original PNG icons exist in assets/icons/ and copy to dist/icons/
  generateAllIcons();
  for (const size of [16, 32, 48, 128]) {
    const filename = `icon${size}.png`;
    fs.copyFileSync(path.join(ASSETS_ICONS_DIR, filename), path.join(DIST_ICONS_DIR, filename));
  }

  // 3. Bundle extension scripts via esbuild
  const sharedBuildOpts = {
    bundle: true,
    target: ['chrome116', 'edge116'],
    minify: false,
    sourcemap: false,
    logLevel: 'warning',
    charset: 'utf8',
  };

  await Promise.all([
    // MV3 Service Worker (ESM)
    esbuild.build({
      ...sharedBuildOpts,
      entryPoints: [path.join(SRC_DIR, 'background', 'index.ts')],
      outfile: path.join(DIST_DIR, 'background.js'),
      format: 'esm',
    }),
    // Content Script (IIFE classic script for MV3 injection)
    esbuild.build({
      ...sharedBuildOpts,
      entryPoints: [path.join(SRC_DIR, 'content', 'index.ts')],
      outfile: path.join(DIST_DIR, 'content.js'),
      format: 'iife',
    }),
    // Side Panel + Popup UI (ESM)
    esbuild.build({
      ...sharedBuildOpts,
      entryPoints: [path.join(SRC_DIR, 'panel', 'index.ts')],
      outfile: path.join(DIST_DIR, 'panel.js'),
      loader: { '.svg': 'file', '.png': 'file', '.ico': 'file' },
      assetNames: 'platforms/[name]',
      format: 'esm',
    }),
    // Node-importable ESM bundles outside dist/ for automated unit testing
    esbuild.build({
      ...sharedBuildOpts,
      target: ['node20'],
      entryPoints: [path.join(SRC_DIR, 'shared', 'dom-to-md.ts')],
      outfile: path.join(LIB_DIR, 'dom-to-md.mjs'),
      format: 'esm',
    }),
    esbuild.build({
      ...sharedBuildOpts,
      target: ['node20'],
      entryPoints: [path.join(SRC_DIR, 'content', 'adapters', 'index.ts')],
      outfile: path.join(LIB_DIR, 'adapters.mjs'),
      format: 'esm',
    }),
  ]);

  // 4. Copy static UI assets (panel.html, popup.html, panel.css)
  for (const file of ['panel.html', 'popup.html', 'panel.css']) {
    fs.copyFileSync(path.join(SRC_DIR, 'panel', file), path.join(DIST_DIR, file));
  }

  fs.cpSync(path.join(SRC_DIR, '_locales'), path.join(DIST_DIR, '_locales'), { recursive: true });

  for (const file of ['LICENSE', 'NOTICE']) {
    fs.copyFileSync(path.resolve(EXT_ROOT, '../..', file), path.join(DIST_DIR, file));
  }

  // 5. Write Manifest V3
  const manifest = createManifest();
  fs.writeFileSync(
    path.join(DIST_DIR, 'manifest.json'),
    `${JSON.stringify(manifest, null, 2)}\n`,
    'utf-8'
  );

  // 6. Verify integrity
  verifyDistIntegrity(manifest);
  console.log('[MemoDock Extension] Built cleanly -> packages/extension/dist/');
}

build().catch((err) => {
  console.error('[MemoDock Extension] Build failed:', err);
  process.exit(1);
});
