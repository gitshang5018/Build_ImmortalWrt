# Stitch 增强提示词 —— AeroWrt 控制中心现代化 UI（桌面 Web）

> 依据：`src/web/dist/` 现有 UI 功能清单（节点/订阅/分组/设置/日志/内核升级/登录鉴权）与 `internal/server/server.go` 的全部 API。
> 格式：one-line 描述 + `DESIGN SYSTEM (REQUIRED)` + 编号 `Page Structure`（沿用 CdrQrDocker  proven 格式）。
> 使用方法：先跑第 0 条建立项目设计系统，再按顺序生成 8 屏（登录、仪表盘、节点、订阅、分组、设置、日志、内核升级弹窗）。
> 语言：所有界面文案一律简体中文，提示词内给出的中文标签原样使用，不得翻译或改写。
> Stitch 项目：`projects/3722255990053623656`（"AeroWrt 控制中心 · 现代化 UI"，Canvas DESIGN_V2）。

---

## 0. 总设计系统提示词（先跑这条）

Create a complete design system for "AeroWrt", a modern desktop web control center for an OpenWrt transparent proxy gateway (sing-box core). Dark-first dual theme, calm and precise, instrument-like: dense data, clear hierarchy, one restrained sky-blue accent, generous whitespace, hairline borders, soft shadows only where hierarchy demands. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first, responsive down to 768px single column
- Theme: Dark-first dual theme, both required for every screen. Dark: Canvas `#0B1220` (never pure black), Card `#111C2E`, Surface `#16263C`, Surface High `#1E3250`, Ink `#F1F5F9`, Secondary `#94A3B8`, Tertiary `#64748B`, Hairline `#1E293B`, Accent `#38BDF8`, Accent Soft `#0C2D44`. Light: Canvas `#F1F5F9`, Card `#FFFFFF`, Surface `#E8EEF4`, Ink `#0F172A`, Secondary `#475569`, Tertiary `#64748B`, Hairline `#E2E8F0`, Accent `#0284C7`, Accent Soft `#E0F2FE`
- Status colors: Success Light `#15803D` on `#DCFCE7`, Dark `#4ADE80` on `#052E16`; Warning Light `#B45309` on `#FEF3C7`, Dark `#FBBF24` on `#2A1D05`; Error Light `#B91C1C` on `#FEE2E2`, Dark `#F87171` on `#2A0E0B`; Neutral Light `#475569` on `#F1F5F9`, Dark `#94A3B8` on `#1B2536`
- Typography: Inter for all UI text; JetBrains Mono for numbers, IP addresses, ports, latency, versions, timestamps. Headline 24px / 20px / 18px SemiBold; Body 15px / 14px / 13px; Label 14px / 12px / 11px Medium; Mono 13px / 12px. Hierarchy by weight and color, not by ever-larger type
- Shape: cards 16px corners, inner cards 12px, buttons and inputs 10px, dialogs 20px, chips and status pills fully rounded; page padding 24px; card gap 16px, dense lists 12px; spacing scale 4 / 8 / 12 / 16 / 24 / 32px
- Shadow: only to express hierarchy. Cards use a 1px hairline border and zero shadow; dialogs and the login card use a soft diffused shadow. No gradients, no neon, no glow
- Layout: fixed left sidebar 232px with navigation and a kernel info box at the bottom; top bar with brand, status badges and action buttons; content area scrolls independently; tables are dense with 12px row gaps; one primary action per region; destructive actions are red, last, with a confirmation dialog
- Motion: 200ms fade on theme switch; list stagger; live status dot 1.6s breathing pulse; skeleton shimmer for loading tables
- Banned (applies to every screen): emoji as UI icons (use simple line icons), pure black `#000000`, neon / glow, oversaturated accent, gradient headline text, overlapping elements, three-equal horizontal cards, generic fake names, fabricated metrics and fake round numbers, "LABEL // YEAR"排版, AI cliche copy (Elevate / Seamless / Unleash), filler copy ("Scroll to explore"), broken image links, hero images, decorative gradients
- Demo data rule: any numbers in the generated drafts are placeholders only — show real values or "—" / "未知" when data is missing; never present a placeholder as a real service metric
- Rules: status is always a dot plus a text label, never color alone; body contrast at least 4.5:1, large text at least 3:1

**Page Structure:**
1. **Design tokens:** full light + dark color tables, typography scale, spacing, radius, elevation (hierarchy-only)
2. **Components:** primary/secondary/destructive buttons, cards, status pills, filter chips, search field, text fields, metric tiles, list rows, data tables, dialogs, empty state, loading skeleton, sidebar navigation, top bar, toggle switches, tabs
3. **Rules:** status is always a dot plus a text label, never color alone; one primary action per region; destructive actions full-width, last, with a confirmation dialog

---

## 1. 登录页（Login）

A clean, trustworthy login page for the AeroWrt control center, centered brand mark above a single login card, calm and uncluttered, with a complete dark variant. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first
- Theme: Dark-first dual theme. Dark: Canvas `#0B1220`, Card `#111C2E`, Accent `#38BDF8`, Ink `#F1F5F9`, Secondary `#94A3B8`, Hairline `#1E293B`. Light: Canvas `#F1F5F9`, Card `#FFFFFF`, Accent `#0284C7`, Ink `#0F172A`, Secondary `#475569`, Hairline `#E2E8F0`
- Typography: Inter for UI text; JetBrains Mono for the version string. Title 24px SemiBold, subtitle 13px
- Buttons: 10px corners, solid accent fill, white Medium 14px text, full-width, min 48px tall
- Cards: 16px corners, 1px Hairline border, 24px internal padding, diffused shadow only on this login card
- Inputs: filled style, 10px corners, password masked with a show/hide eye toggle
- Status: Error Light `#B91C1C` on `#FEE2E2`, Dark `#F87171` on `#2A0E0B`
- Banned: emoji, pure black, neon/glow, oversaturated accent, gradient headline text, overlapping elements, fake names, fabricated metrics, AI cliche copy, filler copy

**Page Structure:**
1. **Brand area (centered):** 64px rounded brand tile in Accent Soft with "AW" in accent color, app title "AeroWrt" 24px SemiBold, subtitle "OpenWrt 现代透明网关控制中心" 13px secondary
2. **Login card:** 32px gap below the brand area; label "登录密码" 14px Medium, password field with placeholder "请输入控制中心密码" and eye toggle, inline error text in error color under the field when login fails, full-width solid accent "登录" button with a loading spinner state "登录中..."
3. **Footer:** small centered note "仅限授权管理员访问" 13px secondary; no server address shown anywhere on this page
4. **States:** empty password shows an inline hint under the field; failed login shows an inline error and the button recovers; network error shows an inline red banner with a retry action

---

## 2. 总览仪表盘（Dashboard）

A dense, calm router proxy dashboard for AeroWrt: live gateway status, four metric cards, a quick node grid, and a mini log console. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first
- Theme: Dark-first dual theme, same tokens as the design system. Accent Dark `#38BDF8`, Light `#0284C7`
- Typography: Inter for UI text; JetBrains Mono for latency, ports, versions. Section titles 18px SemiBold, card values 20px SemiBold, labels 12px Medium
- Cards: 16px corners, 1px Hairline border, zero shadow; status pills fully rounded with a dot plus text label
- Banned: emoji as UI icons, pure black, neon/glow, gradients, three-equal horizontal cards, fake metrics, AI cliche copy

**Page Structure:**
1. **Top bar:** brand "AeroWrt" with subtitle "OpenWrt 现代透明网关控制中心"; status badge "透明网关：运行中 (Sing-box)" with green breathing dot; badge "DNS: MosDNS (5335)"; action buttons "批量真延迟测速", "重启核心", theme switcher "自动 / 暗黑 / 浅色"
2. **Left sidebar (232px):** navigation items "概览仪表盘", "节点管理", "订阅管理", "分流与网络设置", "出站分组", "实时日志" (first item active); bottom kernel info box "内核信息" with rows "引擎：Sing-box v1.14.8", "内存保护：GOMEMLIMIT 20MB", "驱动模式：TUN (Auto-Route)", an "升级" button and a "退出登录" button
3. **Metric cards (4, in a row):** "当前活跃出站" with node name "香港 01", latency pill "28ms" and protocol tag "VLESS Reality"; "分流与策略模式" with "绕过中国大陆" and pill "手动主节点", subtext "国内直连 / 海外走代理"; "可用节点总数" with big number "24" and subtext "已保存订阅数 3"; "MosDNS 本地联动" with "127.0.0.1:5335" and pill "防污染已生效"
4. **Quick nodes grid:** section title "常用出站节点" with a "+ 导入订阅 / 节点" primary button on the right; grid of node cards, each showing node name, protocol pill, server:port in mono, latency badge, a chain badge when the node has a detour, and a "当前选中" pill on the active node; clicking a card switches the active node
5. **Mini log console:** section title "核心运行日志" with a "查看完整日志" link; dark mono log lines in a 120px tall console, auto-scrolled to the bottom

---

## 3. 节点管理（Nodes）

A dense data-table page for managing proxy nodes in AeroWrt: toolbar actions, a full node table with latency badges, per-row actions, and batch selection. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first
- Theme: Dark-first dual theme, same tokens as the design system. Accent Dark `#38BDF8`, Light `#0284C7`
- Typography: Inter for UI text; JetBrains Mono for server addresses, ports, latency. Table header 12px Medium secondary, rows 14px
- Tables: dense rows with 12px gaps, hairline row dividers, hover highlight on rows, checkboxes in the first column; latency badge green under 120ms, yellow under 280ms, red otherwise, red pill "超时 / 失败" for -1, grey "未测速" for 0
- Banned: emoji as UI icons, pure black, neon/glow, gradients, fake metrics, AI cliche copy

**Page Structure:**
1. **Top bar and sidebar:** same as the dashboard (brand, status badges, action buttons; sidebar with "节点管理" active)
2. **Toolbar:** title "节点管理"; buttons "+ 手动添加节点" (primary), "导入订阅 / 文本", "批量测速", and a red "删除选中" button
3. **Node table (9 columns):** checkbox (with select-all in header), "节点名称" (a small icon marks nodes from subscriptions), "协议", "服务器地址" (mono), "端口" (mono), "延迟" (colored badge), "前置跳板" ("直连出站" or "经由：节点名"), "状态" ("活跃中" green dot pill or "备用"), "操作" (five small buttons per row: "设为主", "测速", "链式", "编辑", "删除"; "设为主" disabled on the active row)
4. **Empty state:** centered illustration-free empty state "暂无节点，请点击上方「+ 手动添加节点」或「导入订阅 / 文本」" with a primary action button
5. **Selection state:** when rows are checked, the red "删除选中" button shows the count and asks for confirmation before deleting

---

## 4. 订阅管理（Subscriptions）

A clean subscription-source management page for AeroWrt: a compact table of saved subscription feeds with sync and delete actions. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first
- Theme: Dark-first dual theme, same tokens as the design system. Accent Dark `#38BDF8`, Light `#0284C7`
- Typography: Inter for UI text; JetBrains Mono for subscription URLs. Table header 12px Medium secondary, rows 14px
- Tables: dense rows, hairline dividers, hover highlight; node-count shown as a pill
- Banned: emoji as UI icons, pure black, neon/glow, gradients, fake metrics, AI cliche copy

**Page Structure:**
1. **Top bar and sidebar:** same as the dashboard (sidebar with "订阅管理" active)
2. **Toolbar:** title "订阅管理"; primary button "+ 添加订阅"
3. **Subscription table (5 columns):** "订阅名称", "订阅链接" (mono, wraps), "节点数量" (pill), "最后同步时间" (mono timestamp "2026-12-10 23:30:00"), "操作" (two buttons per row: "同步更新" and red "删除")
4. **Delete flow note:** deleting a subscription asks twice — first confirm deleting the source, then ask whether to also delete all nodes imported from it (keeping them converts them to manual nodes)
5. **Empty state:** centered empty state "暂无已保存的订阅源" with a "+ 添加订阅" primary action button

---

## 5. 出站分组（Groups）

A compact outbound-group management page for AeroWrt: strategy groups with type badges, member nodes, and test intervals. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first
- Theme: Dark-first dual theme, same tokens as the design system. Accent Dark `#38BDF8`, Light `#0284C7`
- Typography: Inter for UI text; JetBrains Mono for group tags and intervals. Table header 12px Medium secondary, rows 14px
- Tables: dense rows, hairline dividers, hover highlight; type badges fully rounded with a dot plus text label
- Banned: emoji as UI icons, pure black, neon/glow, gradients, fake metrics, AI cliche copy

**Page Structure:**
1. **Top bar and sidebar:** same as the dashboard (sidebar with "出站分组" active)
2. **Toolbar:** title "出站分组"; primary button "+ 新建分组"
3. **Group table (6 columns):** "分组名称" shown as "group-hk-pool" in mono, "类型" (badge: "URLTest 自动测速" green, "Selector 手选" yellow, "LoadBalance 负载均衡" blue, "Failover 故障转移" yellow), "包含节点" (count pill plus node names joined with "、"), "测速周期" ("300s"), "容差" ("50ms"), "操作" ("编辑" and red "删除" per row)
4. **Empty state:** centered empty state "暂无分组，点击右上角「+ 新建分组」创建" with a primary action button

---

## 6. 设置页（Settings，含登录密码）

A settings page for AeroWrt with three stacked cards: core routing and DNS settings, console login password, and advanced custom routing rules. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first
- Theme: Dark-first dual theme, same tokens as the design system. Accent Dark `#38BDF8`, Light `#0284C7`
- Typography: Inter for UI text; JetBrains Mono for DNS servers, domains, IPs. Section titles 18px SemiBold, labels 14px Medium, helper text 12px secondary
- Forms: two-column grid collapsing to one column under 768px; inputs 10px corners, filled style; selects with the same styling; textareas for multi-line lists
- Banned: emoji as UI icons, pure black, neon/glow, gradients, fake metrics, AI cliche copy

**Page Structure:**
1. **Top bar and sidebar:** same as the dashboard (sidebar with "分流与网络设置" active)
2. **Card 1 "核心出站与 DNS 联动设置" (two-column form):** "路由分流模式" select ("绕过中国大陆 (推荐)", "全局代理", "全局直连"), "出站策略模式" select ("手动指定主节点", "自动优选最低延迟"), "DNS 解析模式" select ("本地 MosDNS 联动 (推荐)", "Sing-box 智能分流", "自定义上游 DNS"), "本地 MosDNS 联动端口" number input "5335", "自定义上游 DNS 服务器 (每行一条)" textarea with placeholder lines "8.8.8.8", "tls://1.1.1.1", "https://dns.google/dns-query", "节点测速目标 URL" text input "https://www.gstatic.com/generate_204", "自动优选测速周期 (分钟)" select (5 / 10 / 30 / 60), "订阅自动同步周期" select ("禁用自动更新", "每 2 小时", "每 6 小时", "每 12 小时", "每天")
3. **Card 2 "控制中心登录密码" with a lock icon:** status line "已设置登录密码，访问需先登录"; three password fields "当前密码 (已设密码时必填)", "新密码 (至少 4 位)", "确认新密码"; a "保存登录密码" primary button; helper text "密码只存加盐哈希，不存明文。设置后访问控制中心需先登录，改密码后所有已登录会话失效，需重新登录。"
4. **Card 3 "自定义路由分流规则 (高级)" (two-column form):** four textareas "强制直连域名后缀 (Direct Domains)", "强制代理域名后缀 (Proxy Domains)", "强制直连 IP / CIDR 网段", "强制代理 IP / CIDR 网段", each with one-per-line placeholder examples; bottom row with a "保存并应用所有设置" primary button and an inline status message area

---

## 7. 实时日志（Logs）

A dark terminal-style live log console page for AeroWrt with refresh and clear actions. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first
- Theme: Dark-first dual theme, same tokens as the design system. The log console itself is always dark (near-black blue `#0B1220` background, light mono text) in both themes
- Typography: Inter for UI text; JetBrains Mono 13px for all log lines, with level colors: INFO secondary, SUCCESS green, WARN yellow, ERROR red, CORE accent
- Banned: emoji as UI icons, pure black page background, neon/glow, gradients, fake metrics, AI cliche copy

**Page Structure:**
1. **Top bar and sidebar:** same as the dashboard (sidebar with "实时日志" active)
2. **Header row:** title "Sing-box 核心运行控制台", subtitle "实时监控代理流量与连接建立状态"; buttons "刷新日志" and "清屏" on the right
3. **Log console:** large dark console 480px tall, mono log lines with timestamps like "[23:31:33] [INFO] ...", auto-scrolled to the bottom, subtle scrollbar; "清屏" only clears the frontend display, not the backend logs
4. **Live indicator:** a small green breathing dot with the text "实时更新中 · 每 3 秒刷新" near the header

---

## 8. 内核升级弹窗（Core Upgrade Modal）

A centered modal dialog for checking and upgrading the sing-box core in AeroWrt, shown over a dimmed dashboard backdrop. All UI text in Simplified Chinese.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, desktop-first
- Theme: Dark-first dual theme, same tokens as the design system. Accent Dark `#38BDF8`, Light `#0284C7`
- Typography: Inter for UI text; JetBrains Mono for version numbers and the download URL
- Dialogs: 20px corners, 1px Hairline border, diffused shadow, dimmed backdrop; version rows with label on the left and mono value on the right
- Banned: emoji as UI icons, pure black, neon/glow, gradients, fake metrics, AI cliche copy

**Page Structure:**
1. **Dialog header:** title "在线升级内核 (Sing-box / Xray)" with a close button on the right
2. **Version rows:** "当前运行版本" with mono value "Sing-box v1.14.8"; "GitHub 官方最新版本" with mono value "v1.14.8 (已是最新)" or "v1.15.0 (发现更新)"
3. **Proxy selector:** label "GitHub 加速代理镜像源"; select with options "https://ghproxy.net/ (推荐)", "https://ghfast.top/ (高速镜像)", "https://gh.ddlc.top/ (备用镜像)", "直连官方 GitHub (海外/已翻墙路由)", "自定义代理前缀..."; choosing custom reveals a "自定义代理前缀 URL" text input
4. **Status message area:** inline text area showing the download URL in mono when detection succeeds, or an error message in red when it fails
5. **Footer actions:** "重新检测" secondary button on the left, "一键升级" primary button on the right; while upgrading the primary button is disabled and shows "升级中..."
