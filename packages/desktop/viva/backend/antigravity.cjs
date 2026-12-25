const { execFileSync } = require('node:child_process');
const { isAbsolute, resolve } = require('node:path');

function folder(value) {
  if (typeof value !== 'string' || /[\0\r\n]/.test(value) || !isAbsolute(value)) return '';
  return resolve(value);
}

function start(event) {
  if (event?.hookEventName !== 'SessionStart' || !Array.isArray(event.workspacePaths ?? [])) return {};
  const paths = [...new Set((event.workspacePaths ?? []).map(folder))];
  if (paths.includes('')) return {};
  const cwd = folder(event.cwd);
  if (event.cwd != null && event.cwd !== '' && (!cwd || (paths.length && !paths.includes(cwd)))) return {};

  // 不从进程目录猜项目。没有主目录时，所有挂载目录必须仍能读到同一份开场。
  const selected = cwd ? [cwd] : paths;
  if (!selected.length || !selected.every(p => binding.folders.includes(p))) return {};
  const deadline = Date.now() + 8000;
  let prompt;
  for (const path of selected) {
    const timeout = deadline - Date.now();
    if (timeout <= 0) return {};
    const raw = execFileSync(binding.exe, ['--project', path, 'hook'], {
      env: { ...process.env, MEMODOCK_DATA_DIR: binding.dir },
      input: JSON.stringify({ hook_event_name: 'SessionStart', cwd: path }),
      timeout, maxBuffer: 131072, encoding: 'utf8', windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'],
    });
    const text = JSON.parse(raw).hookSpecificOutput?.additionalContext;
    // 项目标识取自本次实际读取的结果，移出目录后旧脚本不能带入另一项目。
    if (!text?.startsWith(binding.header + '\n') || (prompt && prompt !== text)) return {};
    prompt = text;
  }
  return { injectSteps: [{ systemMessage: { systemMessage: prompt } }] };
}

async function run() {
  let length = 0;
  const chunks = [];
  for await (const chunk of process.stdin) {
    length += chunk.length;
    if (length > 1048576) return {};
    chunks.push(chunk);
  }
  return start(JSON.parse(Buffer.concat(chunks).toString('utf8')));
}

run().then(
  output => process.stdout.write(JSON.stringify(output)),
  () => {
    console.error('MemoDock: SessionStart unavailable');
    process.stdout.write('{}');
  },
);
