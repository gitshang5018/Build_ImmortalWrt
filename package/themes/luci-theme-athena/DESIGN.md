# Design System: LuCI Athena Theme（雅典娜 · 深色磨砂玻璃拟态）
**Project ID:** 16136919616018333163（Stitch，Canvas / DESIGN_V2，PRIVATE；https://stitch.withgoogle.com/projects/16136919616018333163；旧项目 15476330609136141039 已 supersede，见 .stitch/metadata.json previousProject）
**主题目录：** `package/themes/luci-theme-athena/`
**设计稿：** `.stitch/designs/`（以 `.stitch/metadata.json` 的 screens 清单为准）
**落地形态：** LuCI 原生模板（ucode `.ut`）+ CSS + 原生 JS。无 React 运行时、
无外部字体 CDN、无图标字体——路由器离线可用是硬约束，见 §1、§6、§8。

## 1. 视觉主题与氛围

深色磨砂玻璃拟态（dark frosted glassmorphism），深色为默认首屏。氛围是
「午夜机房里的一块发光玻璃面板」：深午夜底色 `#06080D` 之上悬浮两团低饱和
环境光晕——青 `#00E5FF` 与紫 `#6366F1`——所有界面元素都是半透明磨砂玻璃，
靠 `backdrop-filter: blur(24px)` 把光晕柔化成层次，而不是靠实色块堆叠。
信息密度中等偏丰满（路由后台要一眼看全状态），但留白与圆角慷慨：
玻璃卡 16px 圆角、浮动侧栏 20px、激活态与状态信息一律胶囊（pill）形。

旧版「皇家蓝→青渐变 + 克制鎏金」语言已整体退役：不再使用金色点缀、
不再用实色白卡/深蓝卡；主渐变改为青→紫（`#00E5FF → #6366F1`），
只出现在主按钮、侧栏激活 pill、环形进度与流量图等少数发光点上，
其余界面保持克制的低对比玻璃，让发光元素成为唯一的视觉锚点。

浅色模式是同一套玻璃语言的浅色磨砂版（见 §2 浅色列）：珍珠灰底 +
同色光晕（降低不透明度）+ 白色半透明玻璃 + 深色文字，不是简单反色。

**主题选择规则：** 无已存偏好时自适应跟随系统（`prefers-color-scheme`）；用户切换后写入
`localStorage['athena-theme-preference']`（`dark` / `light` / `auto`），
已存偏好优先于默认与系统偏好。`header.ut` 在 `<head>` 最前面用内联脚本
读偏好并立即写 `document.documentElement.dataset.theme`，再加载 CSS，
防首屏闪烁（细节见 §5）。

**禁止：**

- 外部字体 CDN、Google Fonts、Material Symbols 等图标字体（离线路由器
  加载不了）；字体只用字体栈首选 + 系统回退（§3），图标一律内联 SVG（§6）。
- React / 任何前端框架运行时（§9 的组件拆分只是设计参考，落地为
  LuCI CSS 类名与原生 JS）。
- 写死主机名、设备型号、IP 地址等设备信息：hostname、kernel、uptime、
  WAN IPv4/IPv6 全部来自运行时数据（ubus / LuCI 模板变量），
  拿不到时隐藏对应 pill 或显示 `—`，绝不填示例值冒充真实数据。
- 大面积高饱和色块、霓虹描边堆叠：发光只给激活态与关键数据。

## 2. 色彩令牌

语义令牌以 CSS 自定义属性落地：浅色值写在 `cascade.css` 的 `:root`，
深色值写在 `dark.css` 的 `[data-theme="dark"]` 覆盖层。深色是默认首屏，
但令牌定义顺序仍以浅色为基线、深色覆盖，避免 `dark.css` 未加载时无样式。

| 令牌 | 深色（默认） | 浅色 | 角色 |
|---|---|---|---|
| `--bg-main` | Midnight `#06080D` | Pearl Frost `#EDF1F7` | 页面底 |
| `--ambient-cyan` | `#00E5FF` | `#00E5FF` | 青色环境光晕球 |
| `--ambient-violet` | `#6366F1` | `#6366F1` | 紫色环境光晕球 |
| `--ambient-cyan-alpha` | `0.18` | `0.22` | 青光晕不透明度 |
| `--ambient-violet-alpha` | `0.16` | `0.18` | 紫光晕不透明度 |
| `--glass-bg` | `rgba(255,255,255,0.03)` | `rgba(255,255,255,0.55)` | 玻璃面（卡片/侧栏/顶栏） |
| `--glass-bg-strong` | `rgba(255,255,255,0.06)` | `rgba(255,255,255,0.72)` | 玻璃面·强（悬停/弹层/激活底） |
| `--glass-edge` | `linear-gradient(135deg, rgba(255,255,255,0.14), rgba(255,255,255,0.05) 45%, rgba(255,255,255,0.02))` | `linear-gradient(135deg, rgba(255,255,255,0.85), rgba(255,255,255,0.35) 45%, rgba(15,23,42,0.08))` | 1px 左上受光渐变描边 |
| `--glass-blur` | `24px` | `24px` | `backdrop-filter` 模糊半径（配 `saturate(160%)`） |
| `--glass-fallback-bg` | `#0D1119` | `#F8FAFC` | 不支持 `backdrop-filter` 时的实色回退 |
| `--border-color` | `rgba(255,255,255,0.10)` | `rgba(15,23,42,0.12)` | 主边框（非玻璃描边场景） |
| `--border-color-subtle` | `rgba(255,255,255,0.06)` | `rgba(15,23,42,0.07)` | 细分隔线/表格行线/图表网格 |
| `--text-primary` | `#F1F5F9` | `#0F172A` | 标题/正文 |
| `--text-secondary` | `#94A3B8` | `#475569` | 描述/表头/次级标签 |
| `--text-muted` | `#64748B` | `#94A3B8` | 辅助/占位/禁用 |
| `--accent-cyan` | `#00E5FF` | `#0891B2` | 主强调（链接/焦点/下载线） |
| `--accent-violet` | `#6366F1` | `#4F46E5` | 次强调（上传线/渐变终点） |
| `--primary-gradient` | `linear-gradient(135deg, #00E5FF, #6366F1)` | `linear-gradient(135deg, #0891B2, #4F46E5)` | 主按钮/激活 pill/环形进度 |
| `--on-primary` | `#04202B` | `#FFFFFF` | 主渐变之上的文字（深色青底用深字保对比） |
| `--chart-down` | `#00E5FF` | `#0891B2` | 实时流量·下载线 |
| `--chart-up` | `#818CF8` | `#6366F1` | 实时流量·上传线（深色用提亮紫保可见） |
| `--success-green` | `#34D399` | `#059669` | 成功/在线/低延迟 |
| `--warning-orange` | `#FBBF24` | `#D97706` | 警告/中延迟/温度偏高 |
| `--error-red` | `#F87171` | `#DC2626` | 错误/离线/高延迟/温度过高 |
| `--input-bg` | `rgba(8,12,20,0.45)` | `rgba(255,255,255,0.65)` | 输入底 |
| `--input-border` | `rgba(255,255,255,0.10)` | `rgba(15,23,42,0.12)` | 输入边框 |
| `--input-focus-border` | `#00E5FF` | `#0891B2` | 输入焦点边框 |
| `--input-focus-ring` | `rgba(0,229,255,0.22)` | `rgba(8,145,178,0.20)` | 输入焦点光环（3px） |
| `--overlay-bg` | `rgba(3,5,10,0.60)` | `rgba(15,23,42,0.45)` | modal / 移动端抽屉遮罩（配 blur 4px） |

**兼容别名（回归红线，见 §8）：** 历史令牌名必须保留且指向新语义令牌，
不得删除、不得写死旧色值：

- `--primary-blue: var(--accent-cyan)`（深色即 `#00E5FF`，浅色即 `#0891B2`）；
- `--bg-card: var(--glass-bg)`（深色即 `rgba(255,255,255,0.03)`，
  浅色即 `rgba(255,255,255,0.55)`）。

别名与被别名令牌同处一层定义（`cascade.css` 的 `:root` 定义浅色别名，
`dark.css` 覆盖深色值），保证任何只引用 `--primary-blue` / `--bg-card`
的旧样式自动跟随新玻璃语言。旧 `--gold` / `--gold-subtle` /
`--secondary-cyan` / `--bg-sidebar` / `--bg-header` 不再使用；
如需保留兼容，只能别名到上表令牌（如 `--bg-sidebar: var(--glass-bg)`），
禁止恢复金色或旧皇家蓝 `#1E88E5`。

**玻璃材质配方（所有玻璃面共用）：**

```css
background:
  linear-gradient(var(--glass-bg), var(--glass-bg)) padding-box,
  var(--glass-edge) border-box;
border: 1px solid transparent;
border-radius: 16px;
backdrop-filter: blur(24px) saturate(160%);
-webkit-backdrop-filter: blur(24px) saturate(160%);
box-shadow: 0 8px 32px rgba(0,0,0,0.35), inset 0 1px 0 rgba(255,255,255,0.06);
```

浅色阴影换为 `0 8px 32px rgba(15,23,42,0.08), inset 0 1px 0 rgba(255,255,255,0.60)`。
不支持 `backdrop-filter` 时（`@supports not (backdrop-filter: blur(1px))`）
玻璃面回退为实色 `--glass-fallback-bg`，描边与圆角保留，禁止出现
「透明底 + 无模糊」导致文字压在光晕上不可读。

**环境光晕球：** 固定定位伪元素（`body::before` / `body::after`，
`position: fixed; pointer-events: none; z-index: -1`，不新增 DOM 节点）：
青球直径 480px，左上（`top: -160px; left: -160px`），
`radial-gradient(circle, rgba(0,229,255,var(--ambient-cyan-alpha)), transparent 70%)`
+ `filter: blur(120px)`；紫球直径 560px，右下偏上
（`top: -200px; right: -200px` 或右下），同理紫色。
光晕不做漂移动画；`prefers-reduced-motion: reduce` 时一切过渡关闭。

**状态色阈值（全站统一）：** 代理延迟 `< 80ms` 绿、`80–200ms` 黄、
`> 200ms` 或超时红；温度 `< 60°C` 绿、`60–75°C` 黄、`> 75°C` 红；
CPU/内存占用 `< 70%` 青紫渐变、`70–90%` 黄、`> 90%` 红。

## 3. 字体规则

- 正文字体栈（Inter 仅作首选，装了才用，不下载）：
  `"Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto,
  "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", sans-serif`。
- 等宽字体栈（IP / MAC / 延迟 / 流量计数 / kernel 版本等一切数字数据）：
  `"JetBrains Mono", ui-monospace, "SF Mono", Consolas, "Liberation Mono", monospace`，
  并开 `font-variant-numeric: tabular-nums`，实时跳动的数字不抖动宽度。
- 基础字号 14px / 行高 1.5；页面标题 20px/600；卡片标题 15px/600；
  表单标签 12.5px/600；表头 12.5px/600 次级文字色；pill 文字 11.5px/600；
  统计大数字 28–32px/700 等宽；环形进度中心数字 20px/700 等宽。
- 字距：标题 `-0.01em`，全大写 eyebrow 标签 `0.08em` + 11px/600 +
  `--text-muted`；正文不额外加字距。
- 标题装饰：不再用旧版金线；卡片标题前可加 3px 宽、14px 高的
  青→紫渐变小竖条（圆角 2px），或纯文字 + 次级色副标题，二选一、全站一致。

## 4. 组件规范

### 4.1 按钮（`.cbi-button` / `.btn`）

12px 圆角、600 字重、`7px 16px` 内边距、150ms 过渡。
默认按钮：玻璃面（`--glass-bg-strong` + `--border-color` 1px 边框 +
`--text-primary` 字），悬停边框提亮至 `rgba(255,255,255,0.20)`
（浅色 `rgba(15,23,42,0.20)`）。
Save & Apply 主按钮（`.cbi-button-apply` / `.btn-primary` /
`.cbi-button-action`）：亮青色渐变胶囊 `--apply-gradient`
（`#67E8F9 → #00E5FF → #00A8CC`）+ 深色字 `#03252E` + 9999px 圆角 +
`9px 22px` 内边距 + 青色辉光，悬停上浮 1px、提亮、辉光增强；
危险（`.cbi-button-reset` / `.btn-danger`）：`rgba(248,113,113,0.12)` 底 +
`--error-red` 字 + 红色半透明边框；保存（`.cbi-button-save`）用默认玻璃按钮；
禁用态 50% 透明 + `cursor: not-allowed`，且不发光。
顶栏的重启 / 保存按钮同此规范（重启为默认玻璃、保存为主按钮），
只接已有 LuCI 动作，不新造接口。

### 4.2 玻璃卡（`.cbi-map` / `.cbi-section` / `.panel` / `.cbi-section-node` / `.athena-glass-card`）

§2 玻璃材质配方，16px 圆角，20px 内边距，卡间距 16px。
卡片标题行：15px/600 标题 + 右侧可选次级色说明或小 pill。
悬停不整体上浮（后台界面求稳），仅边框受光略增强；
可点击卡片（tile）悬停时底色切 `--glass-bg-strong`。

### 4.3 输入与表单（`.cbi-value` 行内控件）

胶囊形（9999px 圆角，`textarea`/文件选择除外保持 16px）、深色半透明
玻璃底 `--input-bg` + blur 16px、1px `--input-border`、顶部内高光；
焦点：边框 `--input-focus-border` + 3px `--input-focus-ring` 光环 +
`0 0 18px rgba(0,229,255,0.18)` 柔和青色辉光，
底色提亮一档（深色 `rgba(255,255,255,0.06)`，浅色 `#FFFFFF`）。
错误态（`.cbi-value-error` / `.cbi-input-invalid`）：`--error-red` 边框 +
`rgba(248,113,113,0.20)` 光环。`select` 自定义下拉箭头（内联 SVG
data-URI 或 CSS 三角，不用图标字体）；`input[type=range]` 用
`accent-color: var(--accent-cyan)`；checkbox/radio 18px +
`accent-color: var(--accent-cyan)`。占位文字 `--text-muted`。
表单行：桌面 label 左列 200px、字段右列自适应；移动端上下堆叠（§5）。

### 4.4 Tabs（`.cbi-tabmenu` / `ul.tabs`）

胶囊组容器：玻璃面 + 999px 圆角 + 4px 内边距，横向可滚动不换行；
激活项 `--primary-gradient` 底 + `--on-primary` 字 + 青色辉光
`0 2px 16px rgba(0,229,255,0.30)`；未激活透明底 + `--text-secondary` 字，
悬停切 `--glass-bg-strong` + `--text-primary` 字。
LuCI JS 顶栏 tab（`ul.tabs`，menu-athena.js 注入）与 CBI tab 同一套样式；
tab 显隐逻辑归 LuCI 原生与 `theme.js` 的 `syncTabs`，CSS 不得用
强制伪类接管显隐（红线见 §8）。

### 4.5 表格（`.cbi-section-table` / `.table` / `.athena-lease-table`）

玻璃卡内嵌无边框表格：表头透明底 + 12.5px/600 `--text-secondary` +
底部分隔线 `--border-color`；行间 `--border-color-subtle` 细线；
行悬停 `--glass-bg-strong`；数字/IP/MAC 列等宽字体；
行内小按钮 11px 紧凑玻璃按钮。接口表与 DHCP 租约表同此规范，
状态列用 §4.6 pill（在线绿点 / 离线灰点）。窄屏表格横向滚动
（容器 `overflow-x: auto`），不压缩列宽到不可读。

### 4.6 Pills 与徽章（`.ifacebadge` / `.zonebadge` / `.temp-pill` / `.athena-pill`）

999px 胶囊、11.5px/600、`3px 10px` 内边距、玻璃底
`--glass-bg-strong` + 1px `--border-color`。
状态变体只换文字色与圆点色、底色加同色 12% 淡染：
cool/在线/低延迟 `--success-green`，warm/中延迟 `--warning-orange`，
hot/离线/高延迟 `--error-red`；圆点 8px 实心圆。
顶栏信息 pill（hostname / kernel / uptime / WAN IPv4 / WAN IPv6）：
标签部分 `--text-muted`、值部分等宽 `--text-primary`；
IPv6 过长时 `max-width` + 省略号截断 + `title` 属性给全值；
无数据（无 IPv6、未拨号）隐藏该 pill，不显示占位假值。
代理延迟 tile 内的延迟 pill 同此规范，颜色按 §2 阈值。

### 4.7 Alerts（`.alert` / `.alert-message` / `.alert-error` / `.alert-warning` / `.alert-info`）

16px 圆角玻璃面 + 左侧 3px 状态色条 + 同色 10% 淡染底；
错误红、警告黄、信息青、成功绿；文字 `--text-primary`，
图标内联 SVG 16px 同状态色。禁止整块高饱和实色底。

### 4.8 Modal（`.cbi-modal` / `.modal`）

遮罩 `--overlay-bg` + `backdrop-filter: blur(4px)`；
弹框玻璃面强档（`--glass-bg-strong` 配方）+ 20px 圆角 +
浮起阴影 `0 16px 48px rgba(0,0,0,0.45)`（浅色 `rgba(15,23,42,0.18)`）；
标题行 16px/600 + 内容 + 底部右对齐按钮组（间距 10px）；
进入动效 300ms `cubic-bezier(0.2, 0, 0, 1)` 淡入 + 上移 8px，
`prefers-reduced-motion` 时关闭。

### 4.9 Dropdown（`cbi-dropdown` / `.cbi-dropdown`）

触发器同输入规范；弹出菜单玻璃面强档 + 12px 圆角 + 浮起阴影 +
blur(24px)；菜单项悬停 `--glass-bg-strong` + `--text-primary`；
选中项文字 `--accent-cyan` + 600 + 左侧青色小圆点或勾（内联 SVG）。
不得用 `li:not([display])` 之类选择器干预 LuCI 原生下拉显隐（§8）。

### 4.10 Progress（`.cbi-progressbar`）

10px 高（数据条）/ 22px 高（带文字条）两种，999px 圆角；
轨 `rgba(255,255,255,0.08)`（浅色 `rgba(15,23,42,0.08)`）；
填充 `--primary-gradient`，超阈值按 §2 切黄/红实色；
带文字时文字居中 11.5px/600 等宽，深色下白字 + 轻阴影。
环形进度（`.athena-stat-ring`，系统硬件卡）：SVG 圆环，
直径 96px（主环）/ 56px（per-core 小环），描边 8px / 5px，
圆头端点（`stroke-linecap: round`），轨道同 progress 轨色，
进度弧青→紫渐变（SVG `linearGradient`），中心等宽数字 + 下方标签；
CPU per-core 用一排小环或小条，Memory 与温度各一主环，
温度数据来自 `theme.js` 的 `getTempInfo`，颜色按 §2 温度阈值。

### 4.11 实时流量图（`.athena-traffic-chart`）

玻璃卡内双线图：下载线 `--chart-down`、上传线 `--chart-up`，线宽 2px，
线下渐变面积填充（同色 18% → 0%）；网格线 `--border-color-subtle`；
图例为两枚 pill（青点 Download / 紫点 Upload）+ 右侧等宽实时计数
（如 `↓ 12.4 MB/s  ↑ 1.2 MB/s`，箭头可用内联 SVG 或文字字形，
不用图标字体）。数据刷新只重绘 canvas/SVG，不引起布局抖动；
无数据时显示平线 + `—`，不编造曲线。

### 4.12 代理延迟 Tiles（`.athena-latency-tile`）

Bento 小玻璃 tile：节点名（截断省略）+ 延迟 pill（§4.6，阈值着色）+
可选协议/地区次级文字；超时显示红色 `timeout` pill。
Tile 栅格 `repeat(auto-fit, minmax(160px, 1fr))`，间距 12px。

### 4.13 登录卡（`.athena-login-card`）

全屏深午夜底 + 青/紫光晕球（登录页不随浅色偏好变浅时亦可，
但须与已存偏好一致，不闪烁）；卡片宽 400px（窄屏 `calc(100vw - 32px)`），
20px 圆角，玻璃强档配方 + blur(24px) + 深阴影
`0 24px 64px rgba(0,0,0,0.50)`；logo 64px、18px 圆角、
青→紫渐变底 + 白色内联 SVG 标志；标题只用动态 hostname
（`sysauth.ut` 禁止硬编码设备名/型号，见 §6、§8），
副标题次级色；输入与提交按钮全宽，提交为主按钮规范；
错误提示用 §4.7 alert 样式，不用浏览器默认样式。

### 4.14 浮动玻璃侧栏与激活 Pill（`.main-left` / `.athena-sidebar`）

浮动岛式：`position: fixed; top: 16px; left: 16px; bottom: 16px;
width: 248px`，玻璃配方 + 20px 圆角，内部纵向滚动
（滚动条细、半透明）。顶部品牌区：logo 36px + 「Athena」+
动态 hostname 次级小字。导航分组顺序与文案：
Dashboard / Network / Proxy & Routing / Firewall /
Docker & Storage / System——分组是视觉归类，条目与链接一律来自
LuCI 菜单树（menu-athena.js 渲染），模块未安装则整组不出现，
禁止写死不存在的路由。导航项：40px 高、12px 圆角、内联 SVG 图标
20px + 14px/500 文字；悬停 `--glass-bg-strong`；
**激活项为发光 pill**：`--primary-gradient` 底 + `--on-primary` 字 +
辉光 `0 4px 24px rgba(0,229,255,0.28)` + 图标同色，
999px 圆角（或 12px 圆角与导航项同形，全站二选一、默认 999px pill）。
底部固定区：主题切换（深/浅/auto，内联 SVG）+ 退出登录。

### 4.15 顶栏（`.athena-topbar` / header 区）

粘性玻璃条：`position: sticky; top: 16px`，玻璃配方 + 16px 圆角，
与内容区同宽，内边距 `10px 16px`，blur(24px)。
左侧：页面标题 20px/600（或移动端汉堡按钮 + 标题）；
中部/右侧信息 pills 一排（§4.6）：hostname、kernel、uptime、
WAN IPv4、WAN IPv6，数据运行时填充、缺失隐藏；
最右：重启（默认玻璃按钮）+ 保存（主按钮）。
Pills 在宽度不足时优先隐藏 kernel、uptime，保 hostname 与 WAN；
按钮文字在窄屏可收为图标按钮（内联 SVG + `aria-label`）。

### 4.16 页脚与杂项

面包屑 / modemenu（`#modemenu` / `.breadcrumb`）：居中 12px 次级文字，
项间 `|` 分隔，激活项 `--accent-cyan`。
页面操作区（`.cbi-page-actions`）：顶部分隔线 `--border-color-subtle`、
右对齐、flex 间距 10px，按钮同 §4.1。
内存释放等系统小工具按钮（`theme.js` 的 `drop_caches`）用默认玻璃按钮，
执行中禁用 + 文字变进行时，不弹原生 `alert`。

## 5. 布局原则

- **桌面骨架：** 浮动侧栏 248px（距视口左/上/下各 16px）；
  内容区 `margin-left: 280px`（248 + 16 + 16 间距），
  `max-width: 1440px`，内边距 `16px 24px 24px`；顶栏粘性于内容区顶部
  （`top: 16px`），其下卡片流间距 16px。
- **Bento 栅格（状态概览页）：** 12 列栅格、间距 16px：
  系统硬件环形卡（CPU per-core / Memory / 温度）占 5 列，
  实时流量双线图占 7 列；代理延迟 tiles 占 4 列（内部再分小 tile），
  接口与 DHCP 租约玻璃表占 8 列；其余 LuCI 原生区块整行或按
  `repeat(auto-fit, minmax(280px, 1fr))` 自适应。
  Bento 只作用于主题增强区（概览页）；普通 CBI 表单/列表页保持
  LuCI 原生 DOM 顺序整行玻璃卡，不为凑栅格改动表单结构。
- **平板（≤1200px）：** Bento 改 6 列，硬件/流量各整行或各 3 列，
  延迟与租约表整行；顶栏 pills 按 §4.15 优先级收起。
- **移动端（≤992px）：** 侧栏变抽屉（`translateX(calc(-100% - 16px))`
  隐藏，`.active` / `.open` 滑入，保留 16px 浮动边距与 20px 圆角），
  遮罩 `.darkMask` / `.athena-mobile-backdrop` 用 `--overlay-bg` + blur(4px)；
  内容区 `margin-left: 0`，内边距 12px；顶栏只留汉堡 + 标题 + 图标按钮。
  **桌面端（>992px）遮罩必须强制隐藏**（红线见 §8）。
- **小屏（≤768px）：** `.cbi-value` 改上下结构（label 在上、字段全宽），
  表格横向滚动，Bento 单列，环形卡内主环改横排小环，
  统计大数字降至 24px。
- **防闪烁：** `header.ut` 的 `<head>` 最前面（任何 CSS 之前）放内联脚本：
  读 `localStorage['athena-theme-preference']`，有已存偏好（dark/light）
  直接用；`auto` 或无偏好时跟随系统明暗，系统切换时实时跟随，
  `auto` 才看 `prefers-color-scheme`；立即写
  `documentElement.dataset.theme` 后再加载 `cascade.css` / `dark.css` /
  `mobile.css`。登录页 `sysauth.ut` 同样处理。主题切换只改
  `data-theme` + 写 localStorage，不刷新页面。
- **性能：** `backdrop-filter` 只用于侧栏、顶栏、卡片、弹层、抽屉遮罩
  五类面；长列表行、表格单元格不单独加 blur。光晕球用伪元素 +
  `filter: blur(120px)` 静态渲染，不动画。动效统一 150ms 状态变化 /
  300ms surface 进入，`cubic-bezier(0.2, 0, 0, 1)`；
  `prefers-reduced-motion: reduce` 时全部关闭。

## 6. 图标与品牌

- 品牌 Athena，logo.svg 沿用（渐变方 + 白色标志），渐变更新为
  青→紫（`#00E5FF → #6366F1`），不换品牌名、不加设备型号字样。
- 图标一律内联 SVG（`menu-athena.js` 的 `getIcon()` 提供
  status/system/services/network/logout/vpn 等 + 默认 fallback，
  新分组图标在此扩展：dashboard/network/proxy/firewall/docker/system）；
  `theme.js` 的主题切换、退出、重启等按钮同样内联 SVG，不用 emoji、
  不用图标字体、不用外部图片图标。SVG 用 `currentColor` 描边/填充，
  尺寸 20px（导航）/ 16px（按钮与 alert）/ 14px（pill 内），
  线宽 1.8，圆头端点，与玻璃语言一致。
- 登录页与顶栏标题只用动态 hostname；任何模板、JS、CSS 中禁止出现
  写死的主机名、路由器型号、示例 IP。

## 7. 页面映射表（LuCI → 本主题）

| LuCI 页面 | 本主题对应 | 关键组件 |
|---|---|---|
| 登录 `sysauth` | `.athena-login-page` + `.athena-login-card`（§4.13） | 玻璃登录卡、动态 hostname |
| 状态概览 Dashboard | 浮动侧栏 + 顶栏 pills + Bento 栅格 | 硬件环形卡、流量双线图、延迟 tiles、接口/DHCP 玻璃表 |
| 网络 / 接口 / 无线 | `.cbi-map` 玻璃卡 + `.cbi-tabmenu` + `.cbi-value` 行 | tabs pill 组、表单、接口状态 pill |
| 代理与路由 Proxy & Routing | 侧栏分组 + 延迟 tiles + 表单卡 | `.athena-latency-tile`、节点表 |
| 防火墙 Firewall | 区域/规则玻璃表 + 表单卡 | `.zonebadge`、规则表、alerts |
| Docker & Storage | 容器/磁盘玻璃卡 + progress | `.cbi-progressbar`、状态 pill |
| 系统 System | 表单卡 + 系统信息 pills + 小工具按钮 | kernel/uptime pill、`drop_caches` 按钮、重启/保存 |
| 终端 / DHCP 租约列表 | 摘要 chips + `.athena-lease-table` + 分页 | 玻璃表、在线/离线 pill |
| 移动端（全站） | 抽屉侧栏 + 单列 Bento + 堆叠表单 | `.darkMask` 遮罩、汉堡顶栏 |

设计稿屏幕与上表对应关系以 `.stitch/metadata.json` 清单为准；
设计稿中的示例 hostname / 型号 / IP 仅为占位，落地禁止照抄（§6）。

## 8. 回归测试红线

本节为硬约束：改版不得破坏。8.1 是
`wrt_core/patches/tests/test_theme_athena.sh` 的自动检查项，
8.2 是历次真机回归沉淀的设计红线（测试未覆盖但同样不得违反）。

### 8.1 自动测试检查项（`test_theme_athena.sh`）

- 必须存在文件：`Makefile`、`root/etc/uci-defaults/30_luci-theme-athena`、
  `htdocs/luci-static/athena/css/cascade.css`、
  `htdocs/luci-static/athena/css/dark.css`、
  `htdocs/luci-static/athena/js/theme.js`、
  `ucode/template/themes/athena/header.ut`、
  `ucode/template/themes/athena/sysauth.ut`。
- `cascade.css` 必须含 `--primary-blue` 与 `--bg-card` 两个令牌名
  （新值按 §2 别名：`--primary-blue: var(--accent-cyan)`、
  `--bg-card: var(--glass-bg)`；别名必须定义在 `cascade.css` 本身，
  不能只放在 `dark.css`，否则测试与浅色模式同时失效）。
- `theme.js` 必须含 `getTempInfo`（温度获取，喂 §4.10 环形卡）、
  `drop_caches`（内存释放，§4.16）、`syncTabs`（tab 同步，§4.4）
  三个标识符，改名或删除即测试失败。
- `header.ut` 必须引用 `mobile.css`（移动端样式入口，§5 断点依赖它）。
- `cascade.css` 禁止出现 `li:not([display])`
  （会破坏 LuCI 原生下拉框显隐）与
  `.cbi-tabcontainer:not(.cbi-tab-active)`
  （会破坏 LuCI 原生 Tab 显隐）；tab/下拉显隐只归 LuCI 原生逻辑
  与 `syncTabs`，主题 CSS 只管外观。

### 8.2 设计回归红线（真机沉淀）

- **桌面遮罩强制隐藏：** 移动端抽屉遮罩 `.darkMask` /
  `.athena-mobile-backdrop`（`rgba(11,17,32,0.55)` + blur(4px) 一类样式）
  必须有桌面端隐藏规则，缺失曾导致桌面整页被模糊遮罩盖住、布局错乱：

  ```css
  @media (min-width: 993px) {
    .darkMask, .athena-mobile-backdrop { display: none !important; }
  }
  ```

  遮罩底色更新为 `--overlay-bg` 时此规则必须原样保留。
- **自适应默认 + 偏好优先：** 无已存偏好跟随系统；已存
  `localStorage['athena-theme-preference']` 优先；`header.ut` /
  `sysauth.ut` 防闪内联脚本必须在 CSS 之前执行（§5），
  不得出现先浅后深（或反之）的闪烁。
- **离线可用：** 禁止外部字体 CDN、图标字体、外部图片/脚本引用；
  Inter / JetBrains Mono 只作字体栈首选（§3），图标内联 SVG（§6）。
- **不写死设备信息：** 模板/JS/CSS 中禁止硬编码 hostname、设备型号、
  IP；顶栏与登录页数据全部运行时填充，缺失隐藏（§4.6、§4.13、§4.15）。
- **玻璃回退：** 不支持 `backdrop-filter` 的浏览器玻璃面必须回退
  `--glass-fallback-bg` 实色（§2），禁止透明无模糊导致文字不可读。
- **不引入框架：** 禁止 React 等运行时与构建产物进主题包；
  §9 组件清单仅为拆分参考，落地为 CSS 类名 + 原生 JS。
- **令牌单一来源：** 新色值只进 §2 令牌表对应的 CSS 变量，
  组件样式引用变量、不散落写死 hex（渐变与辉光中的
  `rgba(0,229,255,…)` 等衍生色除外，但须与令牌同源）；
  旧皇家蓝 `#1E88E5` 与鎏金 `#C9A227` 不得回潮。

## 9. 组件清单（组件化拆分参考 → LuCI 落地映射）

借鉴 Stitch→React 组件化拆分思路（单一职责、数据与展示分离、
每个可复用模式独立成件），但**不引入 React**：下表左列是设计/评审时
的组件名与职责（括号内为概念上的 props，即运行时数据来源），
右列是落地到 LuCI 的 CSS 类名与 JS/模板位置。评审设计稿与拆分
CSS/JS 工作时按此表对号入座；新增 UI 先判断归属哪个组件，
避免样式散落。

| 组件（参考名） | 职责（数据来源） | LuCI 落地 |
|---|---|---|
| `Sidebar` | 浮动玻璃侧栏、品牌区、分组导航、底部主题切换/退出（LuCI 菜单树 + hostname） | `.main-left` / `.athena-sidebar`；`menu-athena.js` 渲染 |
| `NavPill` | 导航项与发光激活 pill（当前路由匹配） | `.main-left .nav > li > a` / `.active` |
| `TopBar` | 粘性顶栏、标题、信息 pills、重启/保存（ubus 系统信息） | `.athena-topbar`；`header.ut` + `theme.js` 填充 |
| `InfoPill` | hostname/kernel/uptime/WAN IPv4/IPv6 pill（运行时数据，缺失隐藏） | `.athena-pill`（§4.6） |
| `GlassCard` | 玻璃材质容器（§2 配方），一切卡片基类 | `.cbi-map` / `.cbi-section` / `.panel` / `.athena-glass-card` |
| `StatRing` | 环形进度（CPU per-core / Memory / 温度；`getTempInfo`） | `.athena-stat-ring`；`theme.js` 生成 SVG |
| `TrafficChart` | 实时流量双线图 + 等宽计数（接口流量采样） | `.athena-traffic-chart`；`theme.js` canvas/SVG |
| `LatencyPill` | 代理延迟 pill，阈值着色（节点测速结果） | `.athena-latency-pill` / `.temp-pill` 同族 |
| `LatencyTile` | 代理节点 tile（名称 + LatencyPill） | `.athena-latency-tile` |
| `LeaseTable` | 接口与 DHCP 租约玻璃表（租约/接口列表） | `.cbi-section-table` / `.athena-lease-table` |
| `Tabs` | 胶囊 tab 组（CBI tab / JS 顶栏 tab） | `.cbi-tabmenu` / `ul.tabs`；`syncTabs` 同步 |
| `FormField` | label + 控件行（CBI 值行） | `.cbi-value` / `.cbi-value-title` / `.cbi-value-field` |
| `TextInput` / `Select` / `Dropdown` | 输入、下拉（§4.3 / §4.9） | `input` / `select` / `cbi-dropdown` |
| `Button` | 默认/主/危险/保存/禁用（§4.1） | `.cbi-button*` / `.btn*` |
| `AlertBanner` | 状态提示条（§4.7） | `.alert*` / `.alert-message` |
| `Modal` | 弹框 + 遮罩（§4.8） | `.cbi-modal` / `.modal` |
| `ProgressBar` | 线性进度（§4.10） | `.cbi-progressbar` |
| `LoginCard` | 登录玻璃卡（动态 hostname，§4.13） | `.athena-login-card`；`sysauth.ut` |
| `ThemeToggle` | 深/浅/auto 切换（localStorage 偏好） | `.athena-icon-btn`；`theme.js` + `header.ut` 防闪 |
| `MobileDrawer` | 移动端抽屉侧栏 + 遮罩（§5） | `.main-left.active` + `.darkMask` / `.athena-mobile-backdrop`；`mobile.css` |

数据流约定（对应 React 的 props/state 分离）：模板与 ubus 提供数据，
`theme.js` / `menu-athena.js` 负责把数据填进上述类名对应的 DOM，
CSS 只读 `data-theme` 与状态类名（`.active` / `.open` / 状态 pill 类）
决定外观；组件之间不互相改样式，状态变化只切类名或 `data-*` 属性。
