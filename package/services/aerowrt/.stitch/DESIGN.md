---
name: "AeroWrt 设计系统"
description: "面向 OpenWrt 透明代理网关（sing-box 内核）的深色优先双主题桌面端控制台设计系统。"
---

## Overview

**AeroWrt** 是面向 OpenWrt 透明代理网关（基于 `sing-box` 内核）的现代桌面端 Web 控制中心。整体气质**冷静、克制、精密且具仪表盘质感**：以高密度数据呈现为核心，通过清晰的层级、唯一克制的天空蓝强调色、充足的留白与 1px 极细发丝边框（Hairline）建立秩序，仅在必要层级使用柔和阴影。

- **平台与布局**：桌面端优先（Desktop-first），支持响应式收缩至 `768px` 单列布局；固定左侧边栏 `232px`（含导航菜单与底部内核信息框），顶部栏承载品牌标识、状态徽章与区域主操作按钮，主内容区独立滚动。
- **语言与字符**：全界面文案使用**简体中文**；禁止使用 Emoji 作为 UI 图标（统一使用简洁线性图标）。
- **核心约束**：
  - 严禁纯黑 `#000000`、霓虹发光（Neon / Glow）、过饱和强调色、渐变标题文字、装饰性渐变、重叠元素及三等分水平卡片。
  - 状态展示必须由**状态圆点 + 文本标签**共同构成，绝不单独依赖颜色传递状态。
  - 每个功能区域仅保留一个主操作（Primary Action）；破坏性操作统一使用红色、置于操作列表末尾并配有确认弹窗。
  - 示例数据仅作占位参考，真实运行数据缺失时显示 `—` 或 `未知`，严禁将占位数值冒充为真实服务指标。

## Colors

采用**深色优先（Dark-first）双主题**设计，所有页面与组件均需同时适配深色与浅色模式，模式切换提供 `200ms` 淡入淡出过渡。

- **深色模式（默认）**：以深海石板蓝 `#0B1220` 作为画布底色（绝不使用 `#000000`），通过 `#111C2E`（卡片）、`#16263C`（次级表面）与 `#1E3250`（高亮表面）构建冷静的色调层级，搭配 `#38BDF8` 天空蓝强调色与 `#1E293B` 极细边框。
- **浅色模式**：以 `#F1F5F9` 为画布底色，纯白 `#FFFFFF` 作为卡片容器，搭配 `#E8EEF4` 次级表面、`#0284C7` 强调色与 `#E2E8F0` 边框。
- **语义状态色**：成功、警告、错误与中性状态均成对定义浅底深字（浅色模式）与深底亮字（深色模式），确保正文对比度不低于 `4.5:1`，大字号与图形不低于 `3:1`。

```yaml
colors:
  dark:
    canvas: "#0B1220"
    on-canvas: "#F1F5F9"
    card: "#111C2E"
    on-card: "#F1F5F9"
    surface: "#16263C"
    on-surface: "#F1F5F9"
    surface-high: "#1E3250"
    on-surface-high: "#F1F5F9"
    ink: "#F1F5F9"
    secondary: "#94A3B8"
    tertiary: "#64748B"
    hairline: "#1E293B"
    accent: "#38BDF8"
    on-accent: "#0B1220"
    accent-soft: "#0C2D44"
    on-accent-soft: "#38BDF8"
    success: "#052E16"
    on-success: "#4ADE80"
    warning: "#2A1D05"
    on-warning: "#FBBF24"
    error: "#2A0E0B"
    on-error: "#F87171"
    error-solid: "#B91C1C"
    on-error-solid: "#FFFFFF"
    neutral: "#1B2536"
    on-neutral: "#94A3B8"
  light:
    canvas: "#F1F5F9"
    on-canvas: "#0F172A"
    card: "#FFFFFF"
    on-card: "#0F172A"
    surface: "#E8EEF4"
    on-surface: "#0F172A"
    surface-high: "#DCE5EE"
    on-surface-high: "#0F172A"
    ink: "#0F172A"
    secondary: "#475569"
    tertiary: "#64748B"
    hairline: "#E2E8F0"
    accent: "#0284C7"
    on-accent: "#131313"
    accent-soft: "#E0F2FE"
    on-accent-soft: "#0273AE"
    success: "#DCFCE7"
    on-success: "#15803D"
    warning: "#FEF3C7"
    on-warning: "#B45309"
    error: "#FEE2E2"
    on-error: "#B91C1C"
    error-solid: "#B91C1C"
    on-error-solid: "#FFFFFF"
    neutral: "#F1F5F9"
    on-neutral: "#475569"
```

## Typography

所有界面文本采用 **Inter**（配合系统无衬线中文回退字体），所有数字、IP 地址、端口、延迟、版本号与时间戳统一使用 **JetBrains Mono**（启用等宽数字 `tabular-nums`）。层级通过**字重与色彩对比**建立，而非不断放大字号。

Icons: Material Symbols Outlined

```yaml
typography:
  headline-lg:
    fontFamily: "Inter"
    fontSize: 24px
    fontWeight: 600
    lineHeight: 32px
    letterSpacing: -0.02em
  headline-md:
    fontFamily: "Inter"
    fontSize: 20px
    fontWeight: 600
    lineHeight: 28px
    letterSpacing: -0.015em
  headline-sm:
    fontFamily: "Inter"
    fontSize: 18px
    fontWeight: 600
    lineHeight: 26px
    letterSpacing: -0.01em
  body-lg:
    fontFamily: "Inter"
    fontSize: 15px
    fontWeight: 400
    lineHeight: 22px
  body-md:
    fontFamily: "Inter"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 20px
  body-sm:
    fontFamily: "Inter"
    fontSize: 13px
    fontWeight: 400
    lineHeight: 18px
  label-lg:
    fontFamily: "Inter"
    fontSize: 14px
    fontWeight: 500
    lineHeight: 20px
  label-md:
    fontFamily: "Inter"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 16px
  label-sm:
    fontFamily: "Inter"
    fontSize: 11px
    fontWeight: 500
    lineHeight: 14px
  mono-md:
    fontFamily: "JetBrains Mono"
    fontSize: 13px
    fontWeight: 400
    lineHeight: 18px
  mono-sm:
    fontFamily: "JetBrains Mono"
    fontSize: 12px
    fontWeight: 400
    lineHeight: 16px
```

## Layout & Spacing

采用固定左侧边栏（`232px`）+ 顶部操作栏 + 独立滚动内容区的桌面端控制台架构，在 `768px` 及以下断点自动折叠为单列布局。页面内边距固定 `24px`，卡片间距 `16px`，高密度列表与数据表格行间距 `12px`，所有尺寸严格对齐 `4 / 8 / 12 / 16 / 24 / 32px` 间距阶梯。

```yaml
spacing:
  xs: 4px
  sm: 8px
  md: 12px
  lg: 16px
  xl: 24px
  2xl: 32px
  sidebar: 232px
  page: 24px
```

## Elevation & Depth

阴影**仅用于表达层级关系**，禁止用于普通卡片装饰：

- **常规卡片与表格容器**：使用 `1px` 极细边框（`hairline`）与色调层级（`canvas` -> `card` -> `surface` -> `surface-high`）区分层次，**零阴影**。
- **模态弹窗（Dialogs）与登录卡片**：使用柔和漫反射阴影（如浅色模式 `0 20px 40px -12px rgba(15, 23, 42, 0.14)`，深色模式 `0 24px 48px -12px rgba(2, 6, 23, 0.55)`）配合 `1px` 边框以浮出底层内容。
- **禁止**：霓虹发光、外发光、渐变边框或重阴影。

## Shapes

以精确统一的圆角建立秩序感：

- 外层卡片：`16px`
- 内嵌卡片与信息框：`12px`
- 按钮、输入框、搜索框与选择器：`10px`
- 模态弹窗：`20px`
- 状态徽章（Status Pills）与筛选标签（Filter Chips）：全圆角 `9999px`

```yaml
rounded:
  control: 10px
  inner: 12px
  card: 16px
  dialog: 20px
  full: 9999px
```

## Motion & Micro-interaction

动效克制且服务于状态反馈，遵循 `prefers-reduced-motion`：

- **主题切换**：`200ms` 平滑淡入淡出过渡。
- **列表交错加载**：列表项以微弱延迟依次进入。
- **实时状态圆点**：运行中/在线状态圆点采用 `1.6s` 柔和呼吸脉冲（仅限实时状态指示，禁止装饰性循环动画）。
- **表格骨架屏**：数据加载中采用线性微光扫过动画（Skeleton Shimmer）。

```yaml
motion:
  theme-switch:
    duration: 200ms
    delay: 0ms
    timingFunction: ease-out
  list-stagger:
    duration: 180ms
    delay: 30ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
  status-pulse:
    duration: 1600ms
    delay: 0ms
    timingFunction: ease-in-out
  skeleton-shimmer:
    duration: 1500ms
    delay: 0ms
    timingFunction: linear
  state-change:
    duration: 120ms
    delay: 0ms
    timingFunction: ease-out
```

## Voice & Content Strategy

- **语气与风格**：冷静、准确、工程化。不以营销修辞打扰用户（严禁 "Elevate"、"Seamless"、"Unleash" 等空洞表达）。
- **术语一致性**：统一使用「透明代理」「内核」「节点」「路由规则」「延迟」「连接数」等网络控制术语，同一概念不混用同义词。
- **操作文案**：按钮使用明确的动词+宾语（如「重启内核」「应用配置」「刷新延迟」「确认清空」），避免孤立的「确定」「提交」。
- **空状态与错误提示**：空列表说明当前无数据并给出可执行引导（如「暂无路由规则，点击右上角新建规则」）；错误提示明确指出原因及下一步建议操作。
- **数据占位规范**：所有示例数值仅作布局演示，真实数据未就绪时显示 `—` 或 `未知`。

## Components

Component implementations live as individual HTML sticker sheet files in
`components/`. Each file contains the canonical, styled HTML components with
`<!-- COMPONENT: name -->` comment markers. Read each file before use.

- **Badge** → `@components/badge.html` — `badge-numeric`, `badge-dot`
- **Button** → `@components/button.html` — `button-primary`, `button-icon`, `button-with-icon`
- **Card** → `@components/card.html` — `card-elevated`, `card-action`, `card-interactive`, `card-interactive-2`
- **Input Field** → `@components/input-field.html` — `input-field-text`, `input-field-icon`
- **Modal** → `@components/modal.html` — `modal-standard`, `modal-alert`, `modal-drawer`
- **Navigation** → `@components/navigation.html` — `navigation-default`
- **Table** → `@components/table.html` — `table-standard`, `table-interactive`, `table-selectable`
- **Tabs** → `@components/tabs.html` — `tabs-horizontal`, `tabs-with-icon`
- **Toggle** → `@components/toggle.html` — `toggle-standard`, `toggle-label`, `toggle-description`
