# Design System: AeroWrt 控制中心 · 现代化 UI
**Stitch Project ID:** `3722255990053623656`
**Stitch Project:** https://stitch.withgoogle.com/projects/3722255990053623656
**Source of truth:** Stitch 项目内的 `DESIGN.md`（设计系统节点）与 `.stitch/designs/` 的 8 屏设计稿；本文件是其在仓库内的镜像 + 工程落地点说明。

## 1. Visual Theme & Atmosphere
冷静、克制、精密且具仪表盘质感的路由器代理控制中心。深色优先双主题，以高密度数据呈现为核心，通过清晰的层级、唯一克制的天空蓝强调色、充足的留白与 1px 极细发丝边框建立秩序，仅在必要层级使用柔和阴影。语言一律简体中文；不用 Emoji 做 UI 图标（用简洁线性图标）。

## 2. Color Palette & Roles
深色优先（Dark-first）双主题，所有页面与组件均需同时适配深色与浅色模式，切换 200ms 淡入淡出。

| 角色 | 深色（默认） | 浅色 |
|---|---|---|
| Canvas 画布 | Deep Sea Slate `#0B1220`（绝不用纯黑） | Mist `#F1F5F9` |
| Card 卡片 | `#111C2E` | Pure White `#FFFFFF` |
| Surface 次级表面 | `#16263C` | `#E8EEF4` |
| Surface High 高亮表面 | `#1E3250` | `#DCE5EE` |
| Ink 主文字 | `#F1F5F9` | `#0F172A` |
| Secondary 次要文字 | `#94A3B8` | `#475569` |
| Tertiary 第三级文字 | `#64748B` | `#64748B` |
| Hairline 极细边框 | `#1E293B` | `#E2E8F0` |
| Accent 强调（唯一） | Sky `#38BDF8` | Sky Deep `#0284C7` |
| Accent Soft 强调底 | `#0C2D44` | `#E0F2FE` |
| Success 成功 | `#4ADE80` on `#052E16` | `#15803D` on `#DCFCE7` |
| Warning 警告 | `#FBBF24` on `#2A1D05` | `#B45309` on `#FEF3C7` |
| Error 错误 | `#F87171` on `#2A0E0B` | `#B91C1C` on `#FEE2E2` |
| Neutral 中性 | `#94A3B8` on `#1B2536` | `#475569` on `#F1F5F9` |

正文对比度不低于 4.5:1，大字号不低于 3:1。状态展示永远是“状态圆点 + 文本标签”，绝不单独依赖颜色。

## 3. Typography Rules
- UI 文本：Inter（配合系统无衬线中文回退：`system-ui, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif`）。路由器局域网访问时不依赖外网字体 CDN，Inter 不可用时回退系统字体。
- 数字、IP、端口、延迟、版本号、时间戳：JetBrains Mono（等宽数字 `tabular-nums`），回退 `ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`。
- Headline 24px / 20px / 18px SemiBold；Body 15px / 14px / 13px；Label 14px / 12px / 11px Medium；Mono 13px / 12px。层级靠字重与色彩，不靠不断放大字号。

## 4. Component Stylings
- **Buttons:** 10px 圆角；主按钮 Accent 实心填充（深色模式用深色文字）；次按钮 Hairline 边框透明底；破坏性按钮红色、置于操作末尾、配确认弹窗；最小高度 40px。
- **Cards/Containers:** 外层卡片 16px 圆角、1px Hairline 边框、零阴影；内嵌卡片 12px；弹窗 20px 圆角 + 柔和漫反射阴影；状态徽章全圆角。
- **Inputs/Forms:** 填充式输入框，10px 圆角；密码框带显示/隐藏切换；下拉与输入框同款；多行文本域用于每行一条的列表。
- **Tables:** 高密度行，12px 行间距，Hairline 行分隔线，悬停高亮；延迟徽章绿 <120ms、黄 <280ms、红否则，-1 显示“超时 / 失败”，0 显示“未测速”。
- **Navigation:** 左侧边栏 232px + 顶部栏；内容区独立滚动；768px 以下折叠为单列。

## 5. Layout Principles
- 固定左侧边栏 232px（导航 + 底部内核信息框）+ 顶部操作栏 + 独立滚动内容区；页面内边距 24px，卡片间距 16px，高密度列表 12px；间距阶梯 4 / 8 / 12 / 16 / 24 / 32px。
- 响应式（2026-12-11）：内容区居中限宽 1200px；移动端（<md）侧栏变抽屉（汉堡打开，遮罩/切页面收起），顶栏按钮只留图标、状态徽章缩短、边距收紧；桌面端侧栏可收起为 68px 图标栏（当前项左侧 accent 指示条）；仪表盘统计卡/常用节点卡在 xs 下单列。
- 每个功能区域仅保留一个主操作；动效克制：主题切换 200ms、列表交错、实时状态圆点 1.6s 呼吸脉冲、骨架屏微光。
- 禁止：纯黑、霓虹/发光、过饱和强调色、渐变标题、装饰渐变、重叠元素、三等分水平卡片、Emoji 图标、假指标、AI 陈词滥调文案。例外（2026-12-11 美化）：Logo 与主按钮允许同色系微渐变（accent → sky-500），卡片微阴影、页面顶部淡淡 accent 微光——均为克制提亮，不作彩色装饰。
- 示例数值仅作占位，真实数据缺失时显示 `—` 或 `未知`。

## 6. Screens（8 屏，见 .stitch/designs/）
| 屏 | 设计稿 | 路由 |
|---|---|---|
| 登录页 | `designs/login.html` | `#/login` |
| 总览仪表盘 | `designs/dashboard.html` | `#/` |
| 节点管理 | `designs/nodes.html` | `#/nodes` |
| 订阅管理 | `designs/subscriptions.html` | `#/subscriptions` |
| 出站分组 | `designs/groups.html` | `#/groups` |
| 分流与网络设置（含登录密码 + 可选 DNS 功能 + ADG 上游端口） | `designs/settings.html` | `#/settings` |
| 实时日志 | `designs/logs.html` | `#/logs` |
| 内核升级弹窗（弹窗，非独立路由） | `designs/core-upgrade.html` | 仪表盘/边栏内触发 |

## 7. 工程落地（React）
- 源码：`src/web/ui/`（Vite + React + TypeScript + Tailwind CSS，`darkMode: 'class'`）。
- 构建产物：单文件 `src/web/dist/index.html`（`vite-plugin-singlefile` 内联 JS/CSS），保持 Go `//go:embed dist/*` 与 IPK 打包（复制 `src/web/dist/*`）无需改动；`dist/login.html` 保留为跳转页（AuthGate 仍重定向到它，它再跳回 `#/login`，避免改 Go 后端）。
- 主题：`localStorage` 键 `aerowrt-theme`（`system` / `dark` / `light`，与旧版兼容），跟随系统时监听 `prefers-color-scheme`。
- 鉴权：全部 API 请求经统一 `apiFetch`，401 时跳 `#/login`；改密码成功后会话失效，主动跳登录页（与旧版行为一致）。
- 全部 API 与中文文案与旧版 `src/web/dist/app.js` 保持一致，不得丢功能、不得改 API。
