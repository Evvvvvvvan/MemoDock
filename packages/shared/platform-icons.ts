/// <reference types="vite/client" />
import type { PlatformId } from '../core/src/types';
import alma from './platforms/alma.png';
import chatgpt from './platforms/chatgpt.png';
import claude from './platforms/claude.png';
import gemini from './platforms/gemini.png';
import deepseek from './platforms/deepseek.svg';
import kimi from './platforms/kimi.png';
import doubao from './platforms/doubao.png';
import qwen from './platforms/qwen.png';
import yuanbao from './platforms/yuanbao.png';
import grok from './platforms/grok.png';
import perplexity from './platforms/perplexity.ico';
import aistudio from './platforms/aistudio.png';
import poe from './platforms/poe.svg';
import coze from './platforms/coze.png';
import chatglm from './platforms/chatglm.ico';
import google_ai_mode from './platforms/google_ai_mode.png';
import antigravity from './platforms/antigravity.png';
import codex from './platforms/codex.png';
import claude_code from './platforms/claude_code.png';
import gemini_cli from './platforms/gemini_cli.png';
import cursor from './platforms/cursor.svg';
import opencode from './platforms/opencode.svg';
import deepseek_harness from './platforms/deepseek_harness.png';
import workbuddy from './platforms/workbuddy.svg';
import zcode from './platforms/zcode.png';
import qwen_work from './platforms/qwen_work.png';
import hermes from './platforms/hermes.png';
import pi from './platforms/pi.svg';
import omp from './platforms/omp.svg';
import trae_cn from './platforms/trae_cn.png';
import grok_bot from './platforms/grok_bot.png';

export const platformIcons: Record<PlatformId | 'alma', string> = {
  alma,
  chatgpt,
  claude,
  gemini,
  deepseek,
  kimi,
  doubao,
  qwen,
  yuanbao,
  grok,
  perplexity,
  aistudio,
  poe,
  coze,
  chatglm,
  google_ai_mode,
  antigravity,
  codex,
  claude_code,
  gemini_cli,
  cursor,
  opencode,
  deepseek_harness,
  workbuddy,
  zcode,
  qwen_work,
  hermes,
  pi,
  omp,
  trae_cn,
  grok_bot,
  custom: '',
};
