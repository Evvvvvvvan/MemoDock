import type messages from '../_locales/zh_CN/messages.json';

type Label = keyof typeof messages;

export function ui(key: Label, ...values: (string | number)[]): string {
  return chrome.i18n.getMessage(key, values.map(String));
}

// 平台原名参与归档和导出，只在显示时使用本地化名称。
const platformLabels: Record<string, Label> = {
  '豆包': 'platformDoubao',
  '通义千问': 'platformQwen',
  '千问': 'platformQwenShort',
  '腾讯元宝': 'platformYuanbao',
  '元宝': 'platformYuanbaoShort',
  '扣子Coze': 'platformCoze',
  '扣子': 'platformCozeShort',
  '智谱清言': 'platformChatGLM',
  '清言': 'platformChatGLMShort',
  '千问办公': 'platformQwenWork',
  '其他导入': 'platformCustom',
  '其他': 'platformCustomShort',
};

export function platformLabel(name: string): string {
  const key = platformLabels[name];
  return key ? ui(key) : name;
}
