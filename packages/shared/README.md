# MemoDock平台标识来源

核对日期为2026-12-18。桌面和扩展面板从[同一份平台映射](platform-icons.ts)导入静态资源，Vite和esbuild在构建时打包。加载对话时无需联网取图。Alma 图标依据 `custom` 对话的导入来源 `importOrigin: alma` 显示，不靠 `alma:` 前缀判断，其他自定义导入沿用通用文件标识。

## 本机macOS应用包

下表文件位于应用包的 `Contents/Resources` 内。除另有说明外，ICNS用系统iconutil取出128px原始图层，Codex使用ChatGPT随附的独立产品图标。

| 资源 | 应用与版本 | 来源 |
| --- | --- | --- |
| [alma](platforms/alma.png) | Alma 0.4.3017 | AppIcon.icns，系统 sips 缩至128px |
| [antigravity](platforms/antigravity.png) | Antigravity 2.35.2 | icon.icns |
| [codex](platforms/codex.png) | ChatGPT 26.1212.42035 | icon-codex-light.png，等比缩至128px |
| [chatgpt](platforms/chatgpt.png) | ChatGPT 26.1212.42035 | electron.icns |
| [claude](platforms/claude.png) | Claude 19.39161.1 | electron.icns |
| [hermes](platforms/hermes.png) | Hermes Agent 0.22.5（Nous Research） | Desktop内的icon.icns |
| [grok_bot](platforms/grok_bot.png) | Grok Bot 1.3.0 | icon.icns |
| [deepseek_harness](platforms/deepseek_harness.png) | DeepSeek Harness 0.3.0-rc.2 | icon.icns |

## 厂商公开资源

| 资源 | 产品页 | 原始文件 | 取用说明 |
| --- | --- | --- | --- |
| [aistudio](platforms/aistudio.png) | [Google AI Studio](https://aistudio.google.com/) | [原文件](https://www.gstatic.com/images/branding/productlogos/ai_studio/v1/web-96dp/logo_ai_studio_color_1x_web_96dp.png) | 原文件 |
| [chatglm](platforms/chatglm.ico) | [智谱清言](https://chatglm.cn/) | [原文件](https://chatglm.cn/favicon.ico) | 原文件 |
| [claude_code](platforms/claude_code.png) | [Claude Code](https://code.claude.com/docs/en/overview) | [原文件](https://code.claude.com/docs/mintlify-assets/_mintlify/favicons/claude-code/pLsy-mRpNksna2sx/_generated/favicon/android-chrome-192x192.png) | Claude Code文档站点图标 |
| [coze](platforms/coze.png) | [扣子Coze](https://www.coze.cn/) | [原文件](https://lf-lite-trae.toscdn.com/obj/coze-web-cn/coze-space/static/favicon3.ico) | 站点提供20px PNG，保留原始分辨率 |
| [cursor](platforms/cursor.svg) | [Cursor](https://cursor.com/) | [原文件](https://cursor.com/marketing-static/favicon-light.svg) | 官网浅色版 |
| [deepseek](platforms/deepseek.svg) | [DeepSeek](https://chat.deepseek.com/) | [原文件](https://fe-static.deepseek.com/chat/favicon.svg) | 原文件 |
| [doubao](platforms/doubao.png) | [豆包](https://www.doubao.com/) | [原文件](https://lf-flow-web-cdn.doubao.com/obj/flow-doubao/doubao/doubao_avatar_red_favicon_v2.png) | 原文件 |
| [gemini](platforms/gemini.png) | [Gemini](https://gemini.google.com/) | [原文件](https://www.gstatic.com/lamda/images/gemini_sparkle_4g_512_lt_f94943af3be039176192d.png) | 等比缩至128px |
| [gemini_cli](platforms/gemini_cli.png) | [Gemini CLI](https://geminicli.com/) | [原文件](https://geminicli.com/icon.png) | 等比缩至128px |
| [google_ai_mode](platforms/google_ai_mode.png) | [Google AI Mode](https://search.google/ways-to-search/ai-mode/) | [原文件](https://search.google/static/images/favicon.svg) | Google搜索产品页的G标识，取SVG内嵌PNG，等比缩至128px |
| [grok](platforms/grok.png) | [Grok](https://grok.com/) | [原文件](https://grok.com/images/android-chrome-192x192.png) | 原文件 |
| [kimi](platforms/kimi.png) | [Kimi](https://www.kimi.com/) | [原文件](https://www.kimi.com/pwa-192.png) | 原文件 |
| [opencode](platforms/opencode.svg) | [OpenCode](https://opencode.ai/) | [原文件](https://opencode.ai/favicon.svg) | 原文件 |
| [perplexity](platforms/perplexity.ico) | [Perplexity](https://www.perplexity.ai/) | [原文件](https://www.perplexity.ai/favicon.ico) | 原文件 |
| [poe](platforms/poe.svg) | [Poe](https://creator.poe.com/) | [原文件](https://creator.poe.com/img/favicon.svg) | Poe官方创作者站点图标 |
| [qwen](platforms/qwen.png) | [通义千问](https://qwen.ai/) | [原文件](https://qwen.ai/favicon.ico) | 提取ICO内的80px原始PNG |
| [qwen_work](platforms/qwen_work.png) | [千问办公](https://www.qwenwork.cn/) | [原文件](https://img.alicdn.com/imgextra/i3/O1CN01sMKDxc1tfzpFpRuzW_!!6000000005930-2-tps-48-48.png) | 原文件 |
| [workbuddy](platforms/workbuddy.svg) | [WorkBuddy](https://www.workbuddy.cn/) | [原文件](https://assets.workbuddy.cn/web/workbuddy/1ef47e109a5c2259c35d9a5de476f872b254f603/assets/logo.svg) | 原文件 |
| [yuanbao](platforms/yuanbao.png) | [腾讯元宝](https://yuanbao.tencent.com/) | [原文件](https://static.yuanbao.tencent.com/m/yuanbao-web/favicon_new@32.png) | 原文件 |
| [pi](platforms/pi.svg) | [Pi CLI](https://pi.dev/) | [原文件](https://pi.dev/favicon.svg) |
| [omp](platforms/omp.svg) | [oh-my-pi](https://github.com/can1357/oh-my-pi) | [原文件](https://github.com/can1357/oh-my-pi/blob/v19.8.9/site/public/favicon.svg) |
| [trae_cn](platforms/trae_cn.png) | [Trae CN](https://www.trae.cn/) | [原文件](https://lf-cdn.trae.com.cn/obj/trae-com-cn/trae_website_prod_cn/favicon.png) |
| [zcode](platforms/zcode.png) | [ZCode](https://zcode.z.ai/) | [原文件](https://zcode.z.ai/favicon-192x192.png?v=20260707-transparent) | 原文件 |

各产品图形用于识别来源。厂商可能更新图标或变更地址。维护时对照相应产品页面或本机应用版本核实，并复查浅色、深色和小尺寸显示。公开分发前需另行核对各厂商的图标使用要求。
