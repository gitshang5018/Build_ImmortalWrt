---
name: "AeroWrt 暗夜毛玻璃设计系统"
description: "面向 AeroWrt 透明代理控制台的深邃午夜黑曜石（#06080D）暗夜磨砂玻璃（Glassmorphism）设计系统。"
---

## Overview

**AeroWrt Glassmorphism** 是为 AeroWrt 高级桌面控制台打造的**暗夜磨砂玻璃（Dark Frosted Glassmorphism）**视觉主题。以深邃午夜黑曜石 `#06080D` 为基底，在主玻璃容器背后辅以柔和漫射的环境光球（左上角赛博青 `#00E5FF` 与右下角电光靛 `#6366F1`），通过 `backdrop-filter: blur(24px)`、半透明深色玻璃填充（`rgba(15,20,30,0.55)`）与 `1px` 镜面高光边框（`rgba(255,255,255,0.12)`）营造精密、通透且具空间层次的现代网关控制台体验。

- **全界面文案**：简体中文；线性图标使用 Material Symbols Outlined，严禁 Emoji。
- **核心字体**：Inter 用于界面标签与标题；JetBrains Mono（`tabular-nums`）用于延迟、端口、IP 地址、规则日志与速率。
- **延迟色标**：`<100ms` 翠绿、`100–300ms` 琥珀、`超时` 柔和红。

## Colors

```yaml
colors:
  primary: "#00E5FF"
  on-primary: "#06080D"
  obsidian: "#06080D"
  on-obsidian: "#F8FAFC"
  glass: "#0F141E"
  on-glass: "#F8FAFC"
  surface: "#161E2E"
  on-surface: "#F8FAFC"
  ink: "#F8FAFC"
  secondary: "#94A3B8"
  tertiary: "#64748B"
  cyan: "#00E5FF"
  on-cyan: "#06080D"
  indigo: "#6366F1"
  on-indigo: "#070707"
  emerald: "#10B981"
  on-emerald: "#06080D"
  amber: "#F59E0B"
  on-amber: "#06080D"
  red: "#F87171"
  on-red: "#06080D"
```

## Typography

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

悬浮式左侧玻璃导航栏（`232px`）+ 顶部悬浮控制条 + Bento 网格主内容区，外层内边距 `24px`，卡片间距 `16px`。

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

使用多层半透明磨砂玻璃（`backdrop-filter: blur(24px)`、`rgba(15,20,30,0.55)`）与 `1px` 高光边框（`rgba(255,255,255,0.12)`）区分层级；节点子卡片使用 `rgba(255,255,255,0.04)` 轻量磨砂填充，选中态呈现赛博青玻璃晕染与柔和边框光晕。

## Shapes

```yaml
rounded:
  control: 10px
  inner: 12px
  card: 16px
  dialog: 20px
  full: 9999px
```

## Motion & Micro-interaction

```yaml
motion:
  state-change:
    duration: 150ms
    delay: 0ms
    timingFunction: ease-out
  status-pulse:
    duration: 1600ms
    delay: 0ms
    timingFunction: ease-in-out
```

## Voice & Content Strategy

简洁、精确的简体中文网络控制台术语，所有速率、延迟、端口、IP 与规则日志使用 JetBrains Mono 等宽数字对齐。
