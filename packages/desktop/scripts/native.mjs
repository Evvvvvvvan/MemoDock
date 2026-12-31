import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const action = process.argv[2] ?? 'build';
const windows = process.platform === 'win32';
const windowsPackage = action === 'windows';
if (!windows && process.platform !== 'darwin' && !windowsPackage) throw new Error('Native desktop builds require Windows or macOS');
const command = action === 'start' ? path.join(root, `dist/MemoDock${windows ? '.exe' : ''}`)
  : windows ? 'python' : process.platform === 'darwin' ? '/usr/bin/python3' : 'python3';
const args = action === 'start' ? []
  : ['-B', path.join(root, windows || windowsPackage ? 'build-windows.py' : 'build-mac.py'), windowsPackage ? 'package' : action];
const result = spawnSync(command, args, { cwd: root, stdio: 'inherit' });
if (result.error) throw result.error;
process.exit(result.status ?? 1);
