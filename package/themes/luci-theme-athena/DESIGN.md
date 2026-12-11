# Design System: LuCI Athena Theme（雅典娜）
**Project ID:** 15476330609136141039（Stitch，Canvas / DESIGN_V2，PRIVATE）
**Stitch:** https://stitch.withgoogle.com/projects/15476330609136141039
**主题目录：** `package/themes/luci-theme-athena/`
**设计稿：** `.stitch/designs/`（router-login / router-dashboard / router-wireless /
router-devices / router-mobile / router-dashboard-dark.html）+ `components/`（button / card /
input-field / typography）+ `.stitch/tailwind.config.js`（Stitch 令牌源）
**Stitch 提示词：** `.stitch/prompts.md`

## 1. Visual Theme & Atmosphere

华丽（opulent）但可读优先。雅典娜 = 智慧女神：深海军蓝 + 皇家蓝→青渐变为主，
克制鎏金（#C9A227）只做点缀（细线、光环、标题金线、logo 金环）。浅色如珍珠，
卡片带顶部 1px 渐变亮边与 layered 柔和阴影；深色如深夜海面，玻璃卡片 +
1px 渐变边框 + 青色微光。密度中等偏丰满，圆角慷慨（卡片 18px），动效克制
（150ms 状态变化 / 300ms  surface 进入，cubic-bezier(0.2, 0, 0, 1)）。

**禁止：** 外部字体 CDN（离线路由器用不了）、React 运行时、Material Symbols
图标字体（离线无字体；图标一律内联 SVG，见 §6）。

## 2. Color Palette & Roles

| 令牌 | 浅色 | 深色 | 角色 |
|---|---|---|---|
| `--bg-main` | Pearl Ivory `#F6F7FB`（顶部带柔和径向蓝光晕） | Deep Navy `#0B1120`（径向蓝光晕） | 页面底 |
| `--bg-card` | Pure White `#FFFFFF` | Glassy Deep `#141D33` | 卡片面 |
| `--bg-sidebar` | White Glass `rgba(255,255,255,0.92)` | `#101828` | 侧栏 |
| `--bg-header` | `rgba(255,255,255,0.85)` + blur 12px | `rgba(20,29,51,0.85)` + blur 12px | 顶栏 |
| `--border-color` | `#E2E8F0` | `#263449` | 主边框 |
| `--border-color-subtle` | `#EDF2F7` | `#1E2A3F` | 细分隔线 |
| `--text-primary` | Deep Navy `#16213A` | `#F8FAFC` | 标题/正文 |
| `--text-secondary` | Slate `#64748B` | `#94A3B8` | 描述 |
| `--text-muted` | `#94A3B8` | `#64748B` | 辅助 |
| `--primary-blue` | Royal Blue `#1E88E5` | 同左（焦点用 `#38BDF8`） | 主色 |
| `--secondary-cyan` | Cyan `#00BCD4` | 同左 | 渐变终点 |
| `--primary-gradient` | `linear-gradient(135deg, #1E88E5, #00BCD4)` | 同左 | 主按钮/激活导航/图表 |
| `--gold` | Muted Gold `#C9A227` | 同左 | 鎏金点缀 |
| `--gold-subtle` | `rgba(201,162,39,0.12)` | 同左 | 金底 |
| `--success-green` | `#34C759` | 同左 | 成功 |
| `--warning-orange` | `#FF9500` | 同左 | 警告 |
| `--error-red` | `#FF3B30` | 同左 | 错误 |
| `--input-bg` | `#F8FAFC` | `#0F172A` | 输入底 |
| `--input-border` | `#CBD5E1` | `#334155` | 输入边框 |
| `--input-focus-border` | `#1E88E5` | `#38BDF8` | 焦点边框 |
| `--input-focus-ring` | `rgba(30,136,229,0.25)` | `rgba(56,189,248,0.25)` | 焦点光环 |

阴影（浅色）：卡片 `0 4px 16px rgba(22,33,58,0.06), 0 1px 3px rgba(22,33,58,0.04)`；
浮起 `0 12px 32px rgba(22,33,58,0.12)`；主按钮辉光 `0 8px 24px rgba(30,136,229,0.35)`。
阴影（深色）：卡片 `0 4px 20px rgba(0,0,0,0.35)`；浮起 `0 12px 36px rgba(0,0,0,0.5)`。

## 3. Typography Rules

- 字体栈：`-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC",
  "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", sans-serif`；
  等宽（IP/MAC/数字）：`"JetBrains Mono", ui-monospace, "SF Mono", Consolas, monospace`。
- 基础 14px / 行高 1.5；页面标题 20px/600；卡片标题 16px/700；标签 12.5px/600；
  统计大数字 32px/700（等宽数字 `font-variant-numeric: tabular-nums`）。
- 标题下用 2px 金线装饰（`.cbi-map-title`、卡片标题）：金色渐变短线。

## 4. Component Stylings

- **Buttons（`.cbi-button` / `.btn`）：** 12px 圆角、600 字重、7px 16px 内边距；
  默认白底 + 边框；主按钮（`.cbi-button-apply` / `.btn-primary` /
  `.cbi-button-action`）蓝青渐变 + 白字 + 辉光阴影，悬停上浮 1px；
  危险（`.cbi-button-reset` / `.btn-danger`）红底淡 + 红字；保存
  （`.cbi-button-save`）白底；禁用态 50% 透明 + 不可点。
- **Cards/Containers（`.cbi-map` / `.cbi-section` / `.panel` / `.cbi-section-node`）：**
  白（深色玻璃）底、18px 圆角、1px 边框、卡片阴影、20px 内边距、下 18px；
  顶部 1px 渐变亮边（`::before` 蓝→青→金，2px，左右留 20px）。
- **Inputs/Forms：** 12px 圆角、浅灰底、1px 边框；焦点时边框变主色 +
  3px 光环 + 底变白（深色变 `#141D33`）；错误态红边框 + 红光环
  （`.cbi-value-error` / `.cbi-input-invalid`）；`select` 自定义箭头；
  `input[type=range]` 用主色 accent；checkbox/radio 18px + `accent-color` 主色。
- **Tabs（`.cbi-tabmenu`）：** 胶囊组，激活项蓝渐变 + 白字 + 辉光；未激活浅灰底。
  另有 LuCI JS 顶栏 tab（`ul.tabs`，menu-athena.js 注入）：同一套胶囊样式。
- **Tables：** 表头浅灰底（深色 `#182234`）+ 12.5px/600 次级文字；行间细分隔线；
  悬停行浅蓝底；数字列等宽字体；行内小按钮 11px 紧凑。
- **Badges/Pills（`.ifacebadge` / `.zonebadge` / `.temp-pill` / 状态 pill）：**
  6px 圆角胶囊、11.5px/600；cool 绿底淡、warm 橙底淡、hot 红底淡；
  在线绿点、离线灰点（8px 圆点 + 文字）。
- **Alerts（`.alert` / `.alert-message` / `.alert-error` / `.alert-warning` / `.alert-info`）：**
  12px 圆角、左侧 3px 彩色条、对应淡底 + 深色文字；错误红、警告橙、信息蓝、成功绿。
- **Modal（`.cbi-modal` / `.modal`）：** 遮罩 `rgba(11,17,32,0.55)` + blur 4px；
  弹框卡片 18px 圆角 + 浮起阴影；标题行 + 内容 + 底部右对齐按钮。
- **Dropdown（`cbi-dropdown` / `.cbi-dropdown`）：** 输入同款；弹出菜单白底
  12px 圆角 + 浮起阴影；悬停项浅蓝底 + 主色字；选中项浅蓝底 + 主色字 + 600。
- **Progress（`.cbi-progressbar`）：** 22px 高、6px 圆角、浅灰轨；填充蓝青渐变；
  文字居中 11.5px/600（深色下文字用白色 + 阴影）。
- **Page Actions（`.cbi-page-actions`）：** 顶部细分隔线、右对齐、flex 间距 10px。
- **面包屑 / modemenu（`#modemenu` / `.breadcrumb`）：** 居中、12px 次级文字、
  项间 `|` 分隔；激活项主色。
- **登录卡（`.athena-login-card`）：** 420px、24px 圆角、玻璃
  `rgba(20,29,51,0.85)` + blur 24px、1px 蓝→金渐变边框、深阴影；
  logo 64px 圆角 18px + 金环 + 蓝青渐变；提交按钮全宽渐变 + 辉光。

## 5. Layout Principles

- 侧栏 260px 固定、顶栏 60px 粘性（毛玻璃）；内容区 `max-width: 1360px` 居中，
  内边距 20px 24px；卡片间距 18–20px；栅格 `repeat(auto-fit, minmax(280px, 1fr))`，
  间距 16px。
- 移动端（≤992px）：侧栏变抽屉（`translateX(-100%)` → `.active`/`.open` 滑入，
  遮罩 `.darkMask` / `.athena-mobile-backdrop` 半透明 + blur 4px）；顶栏只留图标按钮；
  ≤768px：`.cbi-value` 改上下结构（label 在上、字段全宽）、表格横向滚动、
  统计卡单列。
- 首屏主题不闪烁：`header.ut` 的 `<head>` 最前面放内联脚本，先读
  `localStorage['athena-theme-preference']`（auto/light/dark）+ 系统偏好，
  立即写 `documentElement.dataset.theme`，再加载 CSS。

## 6. 图标与品牌

- 品牌 Athena，logo.svg 已有（蓝青渐变方 + 白三角 + 圆点），不换品牌名。
- 图标一律内联 SVG（`menu-athena.js` 的 `getIcon()` 已有 status/system/services/
  network/logout/vpn + 默认 fallback；`theme.js` 的主题切换与退出按钮也改内联 SVG，
  不用 emoji）。
- 登录页标题只用动态 hostname（`sysauth.ut` 不再硬编码设备名）。

## 7. 页面映射（LuCI → 本主题）

| LuCI 页面 | 本主题对应 | 设计稿 |
|---|---|---|
| 登录 `sysauth` | `.athena-login-page` + `.athena-login-card` | router-login |
| 状态概览 | 顶栏 + 侧栏 + `.athena-grid` 统计卡 + 流量图 + 端口矩阵 | router-dashboard（浅/深） |
| 无线/表单页 | `.cbi-map` + `.cbi-tabmenu` + `.cbi-value` 行 + `.cbi-page-actions` | router-wireless |
| 终端/列表页 | 摘要 chips + `.cbi-section-table` + 状态 pill + 分页 | router-devices |
| 移动端 | 抽屉侧栏 + 单列卡片 + 堆叠表单 | router-mobile |

## 8. 回归测试红线（`wrt_core/patches/tests/test_theme_athena.sh`）

- 必须存在：`Makefile`、`root/etc/uci-defaults/30_luci-theme-athena`、
  `css/cascade.css`、`css/dark.css`、`js/theme.js`、`ucode/template/themes/athena/header.ut`、
  `ucode/template/themes/athena/sysauth.ut`。
- `cascade.css` 必须含 `--primary-blue` 与 `--bg-card`。
- `theme.js` 必须含 `getTempInfo`、`drop_caches`、`syncTabs`。
- `header.ut` 必须引用 `mobile.css`。
- `cascade.css` 禁止出现 `li:not([display])` 与 `.cbi-tabcontainer:not(.cbi-tab-active)`。
