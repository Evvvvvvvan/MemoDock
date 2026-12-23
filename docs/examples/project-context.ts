import { execFile } from 'node:child_process';
import { isAbsolute } from 'node:path';
import { promisify } from 'node:util';

const run = promisify(execFile);

type Agent = {
  on(event: 'before_agent_start', handler: (
    event: { systemPrompt: string }, context: { cwd: string }
  ) => Promise<{ systemPrompt: string } | undefined>): void;
};

// 每轮从实际工作目录重读。目录不明确或命令失败时不沿用上次结果。
export default function projectContext(agent: Agent) {
  agent.on('before_agent_start', async (event, context) => {
    const binary = process.env.MEMODOCK_BIN;
    if (!binary || !isAbsolute(binary) || !context.cwd || !isAbsolute(context.cwd)) return;
    try {
      const { stdout } = await run(binary, ['--project', '.', 'prompt'], {
        cwd: context.cwd, timeout: 15000, maxBuffer: 65536, windowsHide: true,
      });
      if (stdout) return { systemPrompt: event.systemPrompt + '\n\n' + stdout };
    } catch {
      console.error('MemoDock: project context unavailable.');
    }
  });
}
