---
name: "AetherOS Router Admin"
description: "Dark frosted-glassmorphism design system for a desktop-first router administration interface with a responsive mobile layout variant."
---

## Overview

**AetherOS Router Admin** is a dark frosted-glassmorphism design system built for high-clarity network administration, live telemetry, and device management. The visual language pairs a deep midnight canvas with luminous cyan and indigo-violet ambient lighting, suspended behind translucent frosted-glass panels with crisp hairline borders.

The interface targets network administrators and power users who need immediate scannability across dense telemetry, IP/MAC tables, and throughput graphs without visual fatigue. Designed desktop-first with a floating detached sidebar, every pattern adapts cleanly to a compact mobile layout variant.

## Colors

The palette anchors on **Deep Midnight** (`#06080D`) as the primary canvas, illuminated by two large blurred ambient glow orbs in **Electric Cyan** (`#00E5FF`) and **Indigo Violet** (`#6366F1`). Frosted glass cards sit over this atmospheric backdrop using `rgba(255, 255, 255, 0.03)` with `backdrop-filter: blur(24px)` and a 1px gradient border (`rgba(255, 255, 255, 0.14)`).

- **Electric Cyan (`#00E5FF`):** Primary accent for active navigation states, download throughput lines, interactive focus glows, and primary gradient starts.
- **Indigo Violet (`#6366F1`):** Secondary accent for upload throughput lines, secondary highlights, and gradient pairing with Electric Cyan.
- **Text Hierarchy:** Near White (`#F4F7FB`) for primary headings, values, and labels; Muted Slate (`#94A3B8`) for secondary descriptions, table headers, and metadata.
- **Semantic Status:** Emerald (`#34D399`) for online/healthy links, Amber (`#FBBF24`) for degraded or warning states, and Coral Red (`#F87171`) for offline nodes or critical alerts.

```yaml
colors:
  deep-midnight: "#06080D"
  electric-cyan: "#00E5FF"
  indigo-violet: "#6366F1"
  near-white: "#F4F7FB"
  muted-slate: "#94A3B8"
  background: "#06080D"
  on-background: "#F4F7FB"
  surface: "#0C101A"
  surface-elevated: "#131826"
  on-surface: "#F4F7FB"
  on-surface-variant: "#94A3B8"
  primary: "#00E5FF"
  on-primary: "#001F24"
  primary-container: "#00363D"
  on-primary-container: "#9CF0FF"
  secondary: "#6366F1"
  on-secondary: "#03002E"
  secondary-container: "#2F2EBE"
  on-secondary-container: "#E1E0FF"
  outline: "#45474D"
  outline-variant: "#2E3036"
  success: "#34D399"
  on-success: "#002114"
  warning: "#FBBF24"
  on-warning: "#261A00"
  error: "#F87171"
  on-error: "#410006"
```

## Typography

A dual-font pairing balances clean UI legibility with technical precision. **Inter** serves all navigation, headings, body copy, and controls, while **JetBrains Mono** renders all numerals, IPv4/IPv6 addresses, MAC addresses, latency figures, and live traffic counters with tabular alignment.

```yaml
typography:
  display-lg:
    fontFamily: "Inter"
    fontSize: 36px
    fontWeight: 700
    lineHeight: 44px
    letterSpacing: -0.75px
  display-lg-mobile:
    fontFamily: "Inter"
    fontSize: 28px
    fontWeight: 700
    lineHeight: 34px
    letterSpacing: -0.5px
  headline-lg:
    fontFamily: "Inter"
    fontSize: 28px
    fontWeight: 600
    lineHeight: 36px
    letterSpacing: -0.5px
  headline-md:
    fontFamily: "Inter"
    fontSize: 22px
    fontWeight: 600
    lineHeight: 28px
    letterSpacing: -0.25px
  title-lg:
    fontFamily: "Inter"
    fontSize: 18px
    fontWeight: 600
    lineHeight: 24px
    letterSpacing: -0.15px
  title-md:
    fontFamily: "Inter"
    fontSize: 16px
    fontWeight: 500
    lineHeight: 22px
    letterSpacing: 0px
  body-lg:
    fontFamily: "Inter"
    fontSize: 15px
    fontWeight: 400
    lineHeight: 22px
    letterSpacing: 0px
  body-md:
    fontFamily: "Inter"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 20px
    letterSpacing: 0px
  body-sm:
    fontFamily: "Inter"
    fontSize: 12px
    fontWeight: 400
    lineHeight: 16px
    letterSpacing: 0.1px
  label-lg:
    fontFamily: "Inter"
    fontSize: 14px
    fontWeight: 500
    lineHeight: 20px
    letterSpacing: 0.1px
  label-md:
    fontFamily: "Inter"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 16px
    letterSpacing: 0.25px
  label-sm:
    fontFamily: "Inter"
    fontSize: 11px
    fontWeight: 600
    lineHeight: 14px
    letterSpacing: 0.4px
  mono-lg:
    fontFamily: "JetBrains Mono"
    fontSize: 28px
    fontWeight: 600
    lineHeight: 34px
    letterSpacing: -0.5px
  mono-md:
    fontFamily: "JetBrains Mono"
    fontSize: 14px
    fontWeight: 500
    lineHeight: 20px
    letterSpacing: 0px
  mono-sm:
    fontFamily: "JetBrains Mono"
    fontSize: 12px
    fontWeight: 400
    lineHeight: 16px
    letterSpacing: 0px
```

## Layout & Spacing

The desktop layout uses a **12-column fluid grid** anchored by a **floating detached frosted-glass sidebar** (240px width, 16px inset from viewport edges) paired with a main telemetry workspace. Content cards align to a strict **4px/8px spacing scale** with 24px card padding and 20px grid gutters.

- **Desktop (>= 1024px):** Floating detached left sidebar (`240px`), top utility bar, and 12-column responsive dashboard grid.
- **Mobile (< 768px):** Sidebar collapses into a frosted-glass bottom navigation bar or slide-over drawer; multi-column metric grids stack into single-column cards with 16px page margins and 12px card gutters.
- **Tables:** Translucent glass containers with hairline row dividers (`rgba(255, 255, 255, 0.08)`), generous horizontal cell padding, and compact status pills.

```yaml
spacing:
  gutter-xs: 4px
  gutter-sm: 8px
  gutter-md: 16px
  gutter-lg: 24px
  gutter-xl: 32px
  section: 40px
  page-margin: 24px
```

## Elevation & Depth

Depth is achieved through **dark frosted glassmorphism** rather than opaque tonal steps:

- **Ambient Backdrop:** Deep Midnight (`#06080D`) base with two large, heavily blurred radial glow orbs—Electric Cyan (`#00E5FF` at ~12% opacity) in the upper-left and Indigo Violet (`#6366F1` at ~14% opacity) in the lower-right.
- **Glass Surfaces:** Translucent fill `rgba(255, 255, 255, 0.03)` with `backdrop-filter: blur(24px)`, a 1px gradient/hairline border (`rgba(255, 255, 255, 0.14)`), and a soft deep drop shadow (`0 16px 40px -8px rgba(0, 0, 0, 0.65)`).
- **Interactive Glows:** Active sidebar items use a cyan-to-indigo gradient pill (`linear-gradient(135deg, #00E5FF, #6366F1)`) with a subtle cyan outer glow. Primary buttons share this cyan-to-indigo gradient with a soft luminous shadow; ghost buttons use translucent glass (`rgba(255, 255, 255, 0.05)`) with a 1px hairline border.

## Shapes

Cards, floating navigation panels, and modal surfaces use **16px rounded corners** (`rounded-lg`) to reinforce the soft, precision-milled glass aesthetic. Buttons and active navigation pills use **12px** (`rounded-md`) or **full pill** (`rounded-full`) radii, while status badges and small tags use **full pill** (`9999px`) shapes.

```yaml
rounded:
  sm: 6px
  DEFAULT: 12px
  md: 12px
  lg: 16px
  xl: 24px
  full: 9999px
```

## Motion & Micro-interaction

Transitions are crisp, responsive, and understated. Hover and focus states respond within `120ms` using `ease-out`, while glass panels and drawers enter with a smooth `220ms` deceleration curve. Respect `prefers-reduced-motion` by disabling non-essential ambient or transform animations.

```yaml
motion:
  state-change:
    duration: 120ms
    delay: 0ms
    timingFunction: ease-out
  surface-enter:
    duration: 220ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
  surface-exit:
    duration: 150ms
    delay: 0ms
    timingFunction: cubic-bezier(0.3, 0, 1, 1)
```

## Voice & Content Strategy

- **Tone:** Precise, calm, and technical—concise labels without marketing fluff.
- **Capitalisation:** Sentence case for headings, buttons, and table headers; uppercase monospace or micro-labels only for protocol/status tags (`WAN`, `DHCP`, `5 GHz`).
- **Generic Hardware & Hostname Placeholders:** Never hardcode a specific vendor model name or real hostname in any screen. Always use generic placeholders such as `Router Gateway`, `Primary Node`, `Mesh Unit 01`, or `router.local`.
- **Numbers & Telemetry:** Always render IP addresses, MAC addresses, speeds (`Mbps` / `Gbps`), latency (`ms`), and uptime in `JetBrains Mono` with consistent units.

## Components

Component implementations live as individual HTML sticker sheet files in
`components/`. Each file contains the canonical, styled HTML components with
`<!-- COMPONENT: name -->` comment markers. Read each file before use.

- **Badge** → `@components/badge.html` — `badge-numeric`, `badge-dot`
- **Button** → `@components/button.html` — `button-primary`, `button-icon`, `button-with-icon`
- **Card** → `@components/card.html` — `card-elevated`, `card-action`, `card-interactive`, `card-interactive-2`
- **Table** → `@components/table.html` — `table-standard`, `table-interactive`, `table-selectable`
- **Typography** → `@components/typography.html` — `typography-display`, `typography-body`, `typography-label`
