#!/usr/bin/env node
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  buildMcpConfig,
  installMcpConfig,
  uninstallMcpConfig,
  VALID_MCP_CLIENTS,
} from '../packages/core/dist/mcp-config.js';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const REPO_ROOT = path.resolve(__dirname, '..');

function printHelp() {
  console.log(`MemoDock MCP一键配置与卸载工具

用法:
  node scripts/install-mcp.mjs --print [--json] [--transport <stdio|http>] [--port <43127>]
  node scripts/install-mcp.mjs --target <client> [--transport <stdio|http>] [--port <43127>] [--no-skill] [--config-path <path>] [--dry-run]
  node scripts/install-mcp.mjs --uninstall --target <client> [--no-skill] [--config-path <path>] [--dry-run]

支持客户端 (${VALID_MCP_CLIENTS.join(' | ')}):
  antigravity | codex | claude_code | claude | cursor | deepseek_harness | workbuddy | zcode

参数:
  --print                 打印全部客户端的MCP配置片段（默认行为）
  --json                  搭配--print输出结构化JSON
  --target <client>       安全合并写入目标客户端配置文件（自动创建.bak备份）并安装memodock-recall Skill
  --uninstall             从目标客户端安全卸载MemoDock MCP配置（仅移除memodock条目并保留.bak备份）
  --transport <mode>      协议模式: stdio | http（CLI默认stdio，deepseek_harness默认http）
  --port <num>            Streamable HTTP端口（默认43127）
  --no-skill              写入/卸载时不操作memodock-recall Skill目录
  --config-path <path>    自定义目标配置文件路径（覆盖默认路径）
  --entry <path>          自定义@memodock/mcp入口文件路径
  --data-dir <path>       自定义MEMODOCK_DATA_DIR数据目录
  --node <path>           自定义Node(>=22.14.0)或MemoDock.app可执行文件路径
  --dry-run               仅预览合并/卸载结果，不写入磁盘
  -h, --help              显示帮助信息
`);
}

function parseArgs(argv) {
  const opts = {
    print: false,
    json: false,
    dryRun: false,
    uninstall: false,
    noSkill: false,
    help: false,
    target: '',
    transport: '',
    port: 43127,
    configPath: '',
    entry: '',
    dataDir: '',
    nodeExec: '',
  };

  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === '--print') opts.print = true;
    else if (arg === '--json') opts.json = true;
    else if (arg === '--dry-run') opts.dryRun = true;
    else if (arg === '--uninstall') opts.uninstall = true;
    else if (arg === '--no-skill') opts.noSkill = true;
    else if (arg === '--help' || arg === '-h') opts.help = true;
    else if (arg === '--target') opts.target = (argv[++i] || '').trim().toLowerCase();
    else if (arg.startsWith('--target=')) opts.target = arg.slice('--target='.length).trim().toLowerCase();
    else if (arg === '--transport') opts.transport = (argv[++i] || '').trim().toLowerCase();
    else if (arg.startsWith('--transport=')) opts.transport = arg.slice('--transport='.length).trim().toLowerCase();
    else if (arg === '--port') opts.port = Number(argv[++i] || 43127);
    else if (arg.startsWith('--port=')) opts.port = Number(arg.slice('--port='.length) || 43127);
    else if (arg === '--config-path') opts.configPath = (argv[++i] || '').trim();
    else if (arg.startsWith('--config-path=')) opts.configPath = arg.slice('--config-path='.length).trim();
    else if (arg === '--entry') opts.entry = (argv[++i] || '').trim();
    else if (arg.startsWith('--entry=')) opts.entry = arg.slice('--entry='.length).trim();
    else if (arg === '--data-dir') opts.dataDir = (argv[++i] || '').trim();
    else if (arg.startsWith('--data-dir=')) opts.dataDir = arg.slice('--data-dir='.length).trim();
    else if (arg === '--node') opts.nodeExec = (argv[++i] || '').trim();
    else if (arg.startsWith('--node=')) opts.nodeExec = arg.slice('--node='.length).trim();
    else {
      throw new Error(`未知参数: ${arg}（使用 --help 查看用法）`);
    }
  }

  if (opts.transport && opts.transport !== 'http' && opts.transport !== 'stdio') {
    throw new Error(`不支持的 --transport "${opts.transport}"，请使用 http 或 stdio`);
  }

  if (!opts.target && !opts.help) {
    opts.print = true;
  }
  return opts;
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  if (opts.help) {
    printHelp();
    return;
  }

  const entryPath = path.resolve(opts.entry || path.join(REPO_ROOT, 'packages', 'mcp', 'dist', 'index.js'));
  const dataDir = path.resolve(opts.dataDir || process.env.MEMODOCK_DATA_DIR || path.join(os.homedir(), '.memodock'));

  const cliTransport =
    opts.transport || (opts.target === 'deepseek_harness' ? 'http' : 'stdio');

  const mcpConfig = buildMcpConfig({
    mcpEntryPath: entryPath,
    dataDir,
    port: opts.port,
    transport: cliTransport,
    explicitCommand: opts.nodeExec || undefined,
    repoRoot: REPO_ROOT,
  });

  if (opts.print) {
    if (opts.json) {
      console.log(
        JSON.stringify(
          {
            mcpEntryPath: mcpConfig.mcpEntryPath,
            entryExists: mcpConfig.exists,
            exists: mcpConfig.exists,
            dataDir: mcpConfig.dataDir,
            transport: mcpConfig.transport,
            httpBaseUrl: mcpConfig.httpBaseUrl,
            nodeExec: mcpConfig.command,
            command: mcpConfig.command,
            args: mcpConfig.args,
            env: mcpConfig.env,
            nodeVersion: mcpConfig.nodeVersion,
            runtimeKind: mcpConfig.runtimeKind,
            standardJson: mcpConfig.standardJson,
            codexToml: mcpConfig.codexToml,
            httpStandardJson: mcpConfig.httpStandardJson,
            httpCodexToml: mcpConfig.httpCodexToml,
            dshYaml: mcpConfig.dshYaml,
            clients: mcpConfig.clients,
          },
          null,
          2
        )
      );
      return;
    }

    const existsHint = mcpConfig.exists ? '已构建就绪' : '未检测到产物，请先运行 npm run build:mcp';
    const runtimeDesc =
      mcpConfig.runtimeKind === 'electron'
        ? `${mcpConfig.command} (Electron内置Node v${mcpConfig.nodeVersion}，已配ELECTRON_RUN_AS_NODE=1)`
        : `${mcpConfig.command} (Node v${mcpConfig.nodeVersion})`;

    console.log('=== MemoDock MCP配置信息 ===');
    console.log(`Streamable HTTP: ${mcpConfig.httpBaseUrl}`);
    console.log(`Stdio入口文件: ${mcpConfig.mcpEntryPath} (${existsHint})`);
    console.log(`数据目录: ${mcpConfig.dataDir}`);
    console.log(`运行环境: ${runtimeDesc}\n`);

    for (const id of VALID_MCP_CLIENTS) {
      const c = mcpConfig.clients[id];
      console.log(`--- ${c.name} (${c.configPath}) ---`);
      console.log(typeof c.config === 'string' ? c.config : JSON.stringify(c.config, null, 2));
      console.log('');
    }
    return;
  }

  if (opts.uninstall) {
    const res = uninstallMcpConfig({
      target: opts.target,
      mcpConfig,
      removeSkill: !opts.noSkill && !opts.configPath,
      configPathOverride: opts.configPath || undefined,
      dryRun: opts.dryRun,
    });
    if (res.dryRun) {
      console.log(`[dry-run] 卸载目标文件: ${res.targetPath} (removed=${res.removed})`);
      console.log(res.content);
      return;
    }
    console.log(
      res.removed
        ? `✅ 已安全移除MemoDock MCP配置: ${res.targetPath}`
        : `ℹ️ 目标文件未包含MemoDock配置: ${res.targetPath}`
    );
    if (res.backupPath) console.log(`📦 原配置已备份至: ${res.backupPath}`);
    if (res.skillRemoved && res.skillPath) console.log(`🧹 已清理配套Skill: ${res.skillPath}`);
    return;
  }

  const result = installMcpConfig({
    target: opts.target,
    mcpConfig,
    transport: cliTransport,
    installSkill: !opts.noSkill && !opts.configPath,
    configPathOverride: opts.configPath || undefined,
    dryRun: opts.dryRun,
  });

  if (result.dryRun) {
    console.log(`[dry-run] 目标文件: ${result.targetPath} (transport=${result.transport})`);
    console.log(result.content);
    return;
  }

  console.log(`✅ 已成功合并写入MemoDock MCP配置(${result.transport})至: ${result.targetPath}`);
  if (result.backupPath) {
    console.log(`📦 原配置已自动备份至: ${result.backupPath}`);
  } else {
    console.log('📄 目标配置此前不存在，已新建配置文件。');
  }
  if (result.skillInstalled && result.skillPath) {
    console.log(`✨ 已安装配套Skill: ${result.skillPath}`);
  }
  if (result.transport === 'stdio' && !fs.existsSync(mcpConfig.mcpEntryPath)) {
    console.warn(`⚠️ 提示：尚未检测到 ${mcpConfig.mcpEntryPath}，请运行 npm run build:core && npm run build:mcp 完成构建。`);
  }
}

try {
  main();
} catch (err) {
  console.error(`[install-mcp] 错误: ${err instanceof Error ? err.message : String(err)}`);
  process.exit(1);
}
