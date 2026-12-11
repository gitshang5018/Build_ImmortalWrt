---
name: "ImmortalWrt Athena"
description: "Opulent dark glassmorphism design system for a luxury router administration interface, pairing deep navy surfaces with royal blue-to-cyan gradients and muted gold accents."
---

## Overview

ImmortalWrt Athena is a dark, cinematic, and opulent router administration interface designed for desktop-first web control. It combines **Glassmorphism** (frosted translucent surfaces with 24px backdrop blur and luminous 1px gradient borders) with **Precision Technical** clarity. Deep navy atmospherics (`#0B1120`) and radial blue glows frame a centered authentication card accented by a royal blue-to-cyan primary action gradient and a muted gold (`#C9A227`) insignia ring.

## Colors

The palette preserves the exact brand colors requested for the router login experience: deep navy background, frosted slate-navy card surface, royal blue-to-cyan primary gradient, muted gold insignia ring, crisp white title text, and cool slate secondary text.

- **Background & Surface:** `deep-navy` (`#0B1120`) anchors the full-bleed canvas; `surface-card` (`#141D33`) is rendered at 85% opacity with `backdrop-blur-[24px]` for the main card; `surface-input` (`#0F172A`) grounds form fields.
- **Brand Accents:** `royal-blue` (`#1E88E5`) and `cyan-accent` (`#00BCD4`) form the primary gradient for the Athena mark and submit button; `muted-gold` (`#C9A227`) forms the fine ring around the emblem and the warm end of the card's 1px gradient border.
- **Text & Borders:** `text-primary` (`#FFFFFF`) for headings and active input values; `text-secondary` (`#94A3B8`) for subtitles and footer attribution; `border-subtle` (`#334155`) for resting input outlines.

```yaml
colors:
  deep-navy: "#0B1120"
  surface-card: "#141D33"
  surface-input: "#0F172A"
  royal-blue: "#1E88E5"
  cyan-accent: "#00BCD4"
  muted-gold: "#C9A227"
  text-primary: "#FFFFFF"
  text-secondary: "#94A3B8"
  border-subtle: "#334155"
  primary-10: "#001C38"
  primary-20: "#00315B"
  primary-30: "#004881"
  primary-40: "#0060A8"
  primary-70: "#6AAEFF"
  primary-80: "#A2C9FF"
  secondary-20: "#00363E"
  secondary-80: "#44D8F1"
  tertiary-20: "#3D2E00"
  tertiary-70: "#CEA72C"
  tertiary-80: "#ECC246"
  neutral-10: "#151B2B"
  neutral-20: "#2A3040"
  neutral-30: "#414658"
  neutral-80: "#C1C6DB"
  neutral-90: "#DDE2F8"
  error: "#FF5449"
  on-error: "#000000"
  dark:
    surface: "#0B1120"
    on-surface: "#FFFFFF"
    surface-container: "#141D33"
    on-surface-variant: "#94A3B8"
    primary: "#6AAEFF"
    on-primary: "#001C38"
    outline: "#334155"
```

## Typography

A clean sans-serif hierarchy tailored for bilingual Latin and Simplified Chinese router UI. **Inter** provides crisp geometric clarity for hostnames, usernames, and technical labels, paired with **Noto Sans SC** for balanced Chinese glyph rendering (`智能路由系统`, `登 录`).

```yaml
typography:
  headline-md:
    fontFamily: "Inter"
    fontSize: 22px
    fontWeight: 700
    lineHeight: 28px
    letterSpacing: -0.2px
  body-md:
    fontFamily: "Noto Sans SC"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 20px
    letterSpacing: 0px
  body-sm:
    fontFamily: "Noto Sans SC"
    fontSize: 13px
    fontWeight: 400
    lineHeight: 18px
    letterSpacing: 0.2px
  label-md:
    fontFamily: "Inter"
    fontSize: 12.5px
    fontWeight: 600
    lineHeight: 18px
    letterSpacing: 0.2px
  label-lg:
    fontFamily: "Noto Sans SC"
    fontSize: 15px
    fontWeight: 700
    lineHeight: 22px
    letterSpacing: 2px
  label-sm:
    fontFamily: "Inter"
    fontSize: 11px
    fontWeight: 500
    lineHeight: 16px
    letterSpacing: 0.4px
```

## Layout & Spacing

Desktop-first centered viewport layout. The authentication card is constrained to `max-w-[420px]` and centered both vertically and horizontally within a `min-h-screen` canvas with `24px` outer safe padding. Internal rhythm follows a `4px` base grid.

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

Depth is achieved through layered atmospheric lighting and frosted glassmorphism rather than flat opaque cards.

- **Atmospheric Backdrop:** Deep navy `#0B1120` base layered with soft radial blue glows (`#1E88E5` and `#00BCD4` at low opacity) in the top-left and bottom-right corners, plus a subtle diagonal geometric line pattern.
- **Frosted Glass Card:** `rgba(20, 29, 51, 0.85)` with `24px` backdrop blur, a `1px` gradient border transitioning from royal blue (`#1E88E5`) to muted gold (`#C9A227`), and a deep soft ambient shadow (`0 25px 50px -12px rgba(0, 0, 0, 0.65)`).
- **Interactive Glows:** Focused inputs emit a soft royal-blue focus ring; the primary submit button carries a subtle cyan-blue outer glow shadow.

## Shapes

Generous, refined curvature balances technical precision with luxury. The main login card uses `24px` (`xl`) rounded corners; the Athena brand mark container uses `16px` (`lg`) with an outer muted-gold ring; inputs and primary action buttons use `12px` (`md`) corners.

```yaml
rounded:
  sm: 6px
  DEFAULT: 10px
  md: 12px
  lg: 16px
  xl: 24px
  full: 9999px
```

## Motion & Micro-interaction

Interactions are crisp, responsive, and understated. Input focus rings and button hover states transition smoothly within `150ms–200ms` without layout shifts.

```yaml
motion:
  state-change:
    duration: 150ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
  surface-enter:
    duration: 300ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
```

## Voice & Content Strategy

Concise, authoritative, bilingual technical copy:
- **Brand & Subtitle:** Hostname title (`ImmortalWrt`) in bold title case, paired with Simplified Chinese system subtitle (`智能路由系统`).
- **Form Labels & Actions:** Clear, minimal field labels (`Username` / `Password` or bilingual clarity) and a high-contrast primary submit label (`登 录`).
- **Attribution:** Quiet, low-contrast footer credit (`Powered by LuCI`).

## Components

Component implementations live as individual HTML sticker sheet files in
`components/`. Each file contains the canonical, styled HTML components with
`<!-- COMPONENT: name -->` comment markers. Read each file before use.

- **Button** → `@components/button.html` — `button-primary`, `button-icon`, `button-with-icon`
- **Card** → `@components/card.html` — `card-elevated`, `card-action`, `card-interactive`, `card-interactive-2`
- **Input Field** → `@components/input-field.html` — `input-field-text`, `input-field-icon`
- **Typography** → `@components/typography.html` — `typography-display`, `typography-body`, `typography-label`
