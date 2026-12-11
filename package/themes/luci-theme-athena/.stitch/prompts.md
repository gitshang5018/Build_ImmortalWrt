# Athena 主题 · Stitch 增强提示词（enhance-prompt 技能产出）

> 用途：驱动 Stitch 生成 LuCI Athena 主题的设计稿。Stitch 项目 ID：
> `15476330609136141039`（Canvas / DESIGN_V2，PRIVATE）
> 标题：LuCI Athena Theme · 华丽路由器管理界面
> https://stitch.withgoogle.com/projects/15476330609136141039
>
> 注意：本项目走 client.py（MCP v2）调用，`file_save` 不在允许的工具表里，
> 所以设计令牌直接写进每条生成提示词的 DESIGN SYSTEM 段，不依赖项目内 DESIGN.md。

## 设计方向（精美华丽）

- 品牌 Athena（雅典娜）：智慧女神，蓝 + 金。主色保留 logo 渐变
  蓝 #1E88E5 → 青 #00BCD4；点缀克制鎏金 #C9A227（细线、光环、标题装饰），
  华丽但不花哨，可读性优先。
- 浅色：珍珠白底 + 柔和径向蓝光晕；卡片纯白、18px 圆角、 layered 柔和阴影、
  顶部 1px 渐变亮边；主按钮蓝青渐变 + 柔光阴影。
- 深色：深海军蓝底 + 径向蓝光晕；卡片玻璃质感 #141D33、1px 渐变边框、青色微光。
- 字体：系统字体栈 + 中文回退（PingFang / Microsoft YaHei / Noto Sans SC），
  标题半粗体、统计数字粗体等宽数字。
- 侧栏 260px 玻璃白，激活项为蓝渐变胶囊 + 白字 + 柔光阴影。

## 共用 DESIGN SYSTEM 段（每条生成提示词都带上，按明暗替换背景/表面）

```
**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, Desktop-first
- Theme: Light, opulent, luxurious, richly layered, glossy but highly readable
- Background: Pearl ivory (#F6F7FB) with a soft radial blue glow at the top
- Surface: Pure white (#FFFFFF) cards, 18px rounded corners, layered soft shadow, 1px gradient top edge
- Primary Accent: Royal Blue (#1E88E5) to Cyan (#00BCD4) gradient for primary buttons and active navigation
- Gold Accent: Muted Gold (#C9A227) used sparingly for premium highlights, thin rules, logo ring
- Text Primary: Deep Navy (#16213A) for headings and body
- Text Secondary: Slate (#64748B) for descriptions
- Success: (#34C759), Warning: (#FF9500), Error: (#FF3B30)
- Typography: system sans stack with Chinese fallback; headings semibold; stat numbers bold with tabular figures
- Sidebar: white glass, 260px wide, active item is a blue gradient pill with white text and glow shadow
- Buttons: 12px radius, semibold, gradient primary with soft glow shadow
```

深色版把 Background / Surface 换成：

```
- Background: Deep navy (#0B1120) with radial blue glows
- Surface: Glassy deep card (#141D33) with 1px gradient border and faint cyan glow
- Text Primary: (#F8FAFC), Text Secondary: (#94A3B8)
```

---

## 屏 1 — 登录页（桌面，深色华丽）

A luxurious dark router login page, centered glass card over a deep navy gradient with radial blue glows and a faint gold ring.

**DESIGN SYSTEM (REQUIRED):** （深色版）
- Platform: Web, Desktop-first
- Theme: Dark, opulent, luxurious, cinematic
- Background: Deep navy (#0B1120) with radial blue glows and a subtle geometric pattern
- Surface: Frosted glass card (rgba(20, 29, 51, 0.85), blur 24px), 24px rounded corners, 1px gradient border (blue to gold), deep soft shadow
- Primary Accent: Royal Blue (#1E88E5) to Cyan (#00BCD4) gradient for the submit button
- Gold Accent: Muted Gold (#C9A227) thin ring around the logo
- Text Primary: (#FFFFFF) for the title, Text Secondary: (#94A3B8) for the subtitle
- Typography: system sans stack with Chinese fallback; title bold 22px; labels semibold 12.5px

**Page Structure:**
1. **Background:** Deep navy gradient, radial blue glows top-left and bottom-right, subtle diagonal pattern
2. **Login Card:** Centered, max-width 420px, glass card with gradient border
3. **Brand:** Athena logo mark in a rounded square with blue-to-cyan gradient and gold ring, hostname title below (use placeholder text "ImmortalWrt"), subtitle "智能路由系统" in muted gray
4. **Form:** Username field (prefilled "root"), password field, both dark glass inputs with light borders and focus glow
5. **Submit Button:** Full-width gradient button "登 录", bold, with glow shadow
6. **Footer:** Small muted text "Powered by LuCI" at the bottom of the card

---

## 屏 2 — 状态概览仪表盘（桌面，浅色）

A luxurious router admin dashboard: left glass sidebar navigation, top bar, and a grid of rich stat cards with a traffic waveform chart.

**DESIGN SYSTEM (REQUIRED):** （浅色版）

**Page Structure:**
1. **Sidebar (260px):** White glass, Athena logo + "ImmortalWrt" brand at top, navigation items with icons: 状态概览 (active, blue gradient pill), 终端设备, 无线网络, 防火墙, 系统设置, 退出登录 at the bottom
2. **Top Bar:** Sticky, translucent white with blur; left shows breadcrumb "状态概览" and a gold-accent status badge "系统在线"; right shows uptime text, a theme toggle icon button, and a logout icon button
3. **Traffic Card (full width):** Large card with title "实时流量监测", download/upload legend chips (blue/cyan), and a smooth dual-line area chart (blue download, cyan upload) with gradient fills
4. **Stat Cards (4 across):** CPU 负载 (12%, progress bar, 48.5°C pill), 内存 (38%, progress bar), 2.4GHz Wi-Fi (Radio1, 信道 1, 8 台在线), 5.8GHz Wi-Fi (Radio0, 信道 149, 6 台在线) — each with icon chip, big bold number, subtitle
5. **Port Matrix Card (full width):** WAN 2.5G + 4× LAN 1G port indicators as small rounded tiles, active ports green-tinted, empty ports muted
6. **Footer:** Centered muted small text "Powered by LuCI · Athena Theme"

---

## 屏 3 — 设置表单页（桌面，浅色）

A luxurious router settings form page with tab navigation and rich form controls.

**DESIGN SYSTEM (REQUIRED):** （浅色版）

**Page Structure:**
1. **Shell:** Same sidebar and top bar as the dashboard (active nav: 无线网络)
2. **Page Card:** White card, 18px radius; title "5.2GHz 电竞频段" with gold underline accent, description line below
3. **Tab Menu:** Pill tabs row: "基本设置" (active, blue gradient pill), "高级设置", "MAC 过滤"; inactive tabs on light gray pills
4. **Form Rows:** Label column (230px, semibold) + field column: text input for SSID (prefilled), dropdown select for 信道与频宽, toggle pills row for 802.11k/v/MU-MIMO (green success pills) and one warning pill for 802.11r 关闭
5. **Help Text:** Small muted description under each field
6. **Page Actions:** Right-aligned action row with a subtle "重置" button and a gradient "保存并应用" primary button, separated by a hairline top border

---

## 屏 4 — 终端设备列表（桌面，浅色）

A luxurious router client list page with a rich data table, status pills, and row actions.

**DESIGN SYSTEM (REQUIRED):** （浅色版）

**Page Structure:**
1. **Shell:** Same sidebar and top bar as the dashboard (active nav: 终端设备)
2. **Summary Strip:** Three small stat chips above the table: "在线 14 台" (green), "离线 3 台" (gray), "共 17 台" (blue)
3. **Table Card:** White card, 18px radius; table header row in light gray with semibold small caps text; zebra-free rows separated by hairlines
4. **Rows:** Status pill (green dot + "在线" / gray dot + "离线"), device name bold + note in muted text, IP address in mono, MAC in mono, connection type pill (5.2G blue / 2.4G cyan / LAN green), signal "-42 dBm · 2402 Mbps", vendor name, and a small outline action button "静态绑定"; offline rows at 65% opacity
5. **Table Footer:** Muted small text "显示 6 / 17 台设备" and a subtle pagination control

---

## 屏 5 — 移动端仪表盘（手机，浅色）

A luxurious mobile router admin dashboard with a drawer sidebar and single-column card layout.

**DESIGN SYSTEM (REQUIRED):** （浅色版）
- Platform: Web, Mobile-first, 390px wide viewport

**Page Structure:**
1. **Top Bar:** Compact sticky bar, hamburger icon button on the left, "ImmortalWrt" brand + gold status dot, theme toggle and logout icon buttons on the right
2. **Drawer Sidebar (open state):** Slide-in from the left over a dimmed blurred backdrop; white glass panel 280px, logo + brand at top, nav items with icons, active item blue gradient pill; close affordance visible
3. **Content (single column):** Traffic chart card on top, then stat cards stacked one per row (CPU, 内存, 2.4G, 5.8G), each full-width with icon chip, bold number, progress bar
4. **Form note:** A settings card below showing a stacked label-above-field form row (label on top, input full width) to prove mobile form layout
5. **Footer:** Centered muted small text

---

## 屏 6 — 深色仪表盘（桌面，深色）

Same layout as screen 2 (dashboard) rendered in the dark theme, to validate dark-mode tokens.

**DESIGN SYSTEM (REQUIRED):** （深色版）

**Page Structure:**
1. **Sidebar (260px):** Glassy deep navy panel with faint cyan glow edge, Athena logo + brand, nav items with icons; active item blue gradient pill with white text and glow
2. **Top Bar:** Translucent deep navy with blur; breadcrumb, gold status badge, uptime, theme toggle, logout
3. **Traffic Card (full width):** Dark glass card, dual-line area chart with blue/cyan gradient fills glowing softly against the dark surface
4. **Stat Cards (4 across):** Dark glass cards with icon chips, bold white numbers, progress bars with gradient fills, muted subtitles, temperature pills (green/amber)
5. **Port Matrix Card:** Dark tiles, active ports green-tinted glow, empty ports dimmed
6. **Footer:** Centered muted small text

---

## 2026-12-11 新一轮 — 深色磨砂玻璃拟态（supersede 以上全部旧轮）

> 本轮取代旧轮的蓝金华丽方向（旧记录保留不删）。新方向：深午夜底 + 青/紫光晕球 + 磨砂玻璃卡 + 浮动玻璃侧栏 + Bento 网格。禁止写死主机名/型号（不用示例 OpenWrt-x86，也不写死实际型号），一律通用占位。
> 规则：增强版存档含 DESIGN SYSTEM 段（可带 hex/字体）；实际发给 Stitch 的生成文本只写布局/结构/内容，不含 hex/字体名，视觉由项目设计系统层处理。设计系统本身通过 conversation_send_message 单独设定（可带 hex）。

### 设计系统消息（实际发送，含 hex/字体）

```
Create and save the project design system (DESIGN.md) for a dark frosted-glassmorphism router admin theme, then confirm it is saved. Do not generate any screen yet.

**DESIGN SYSTEM (REQUIRED):**
- Platform: Web, Desktop-first, with a mobile layout variant
- Theme: Dark glassmorphism, deep midnight, luminous, premium, highly readable
- Background: Deep Midnight (#06080D) with two large blurred ambient glow orbs: Electric Cyan (#00E5FF) and Indigo Violet (#6366F1)
- Surface: Frosted glass cards rgba(255,255,255,0.03) with backdrop blur 24px, 1px gradient border rgba(255,255,255,0.14), 16px rounded corners, soft deep shadow
- Primary Accent: Electric Cyan (#00E5FF) for active states, download line, focus glow
- Secondary Accent: Indigo Violet (#6366F1) for upload line, secondary highlights, gradient pairing with cyan
- Text Primary: Near White (#F4F7FB); Text Secondary: Muted Slate (#94A3B8)
- Success: (#34D399), Warning: (#FBBF24), Error: (#F87171)
- Typography: Inter for UI text; JetBrains Mono for numerals, addresses, latency and traffic counters
- Sidebar: Floating detached frosted-glass panel, active item is a glowing cyan-to-indigo gradient pill
- Buttons: Rounded, primary is cyan-to-indigo gradient with soft glow; ghost buttons are translucent glass
- Tables: Translucent glass, hairline row dividers, small status pills
- Never hardcode a specific hostname or hardware model name in any screen; use generic placeholders
```

### glass-dashboard（实际发送的生成文本，无 hex/字体）

```
A dark frosted-glass router admin dashboard with a bento grid layout, desktop-first web page.

**PLATFORM:** Web, Desktop-first

**PAGE STRUCTURE:**
1. **Shell:** Shared shell for every desktop screen: a floating frosted-glass sidebar detached from the screen edges with rounded corners, containing a logo mark and generic router name placeholder at the top, then icon navigation items in this order: Dashboard (active state shown as a glowing pill), Network, Proxy & Routing, Firewall, Docker & Storage, System; a logout item pinned at the bottom. Main area has a top bar showing a generic hostname placeholder, kernel version, uptime, two status pills for WAN IPv4 and WAN IPv6 addresses in monospace-style numerals, and a Reboot button on the right. Behind everything, a deep dark backdrop with two large soft glowing ambient orbs (one upper area, one lower area) visible through translucent frosted-glass cards. Use a generic placeholder wherever a hostname or device model would appear; never invent a specific hostname or hardware model name.
2. **System Hardware card (bento tile):** Ring/donut progress gauges for CPU usage with a per-core breakdown of small bars, Memory usage ring, and temperature readouts with small status pills.
3. **Real-time Traffic card (wide bento tile):** A smooth dual-line area chart, one line for download and one for upload with a legend, plus large monospace-style current download and upload counters.
4. **Proxy Nodes card (bento tile):** A grid of node tiles, each with a node name, protocol tag, and a latency pill; include latency check rows for Google, GitHub, and Streaming with millisecond values.
5. **Interfaces & DHCP Leases card (wide bento tile):** A translucent glass data table of network interfaces (name, protocol, address, status pill) and a DHCP lease list (hostname placeholder, address, MAC-style identifier, remaining lease time).
6. **Footer:** Small muted centered text line.
```

### glass-login（实际发送的生成文本，无 hex/字体）

```
A dark frosted-glass router login page, desktop-first web page, centered composition over a deep dark backdrop with two large soft glowing ambient orbs.

**PLATFORM:** Web, Desktop-first

**PAGE STRUCTURE:**
1. **Background:** Deep dark backdrop with glowing ambient orbs and subtle depth, no sidebar or top bar.
2. **Login Card:** One centered translucent frosted-glass card with rounded corners and a fine bright edge highlight.
3. **Brand:** Logo mark in a rounded square, a generic router name placeholder as the title (never a specific hostname or hardware model), and a short muted subtitle.
4. **Form:** Labeled username field prefilled with root, labeled password field, both inset translucent inputs with clear focus states.
5. **Submit:** Full-width primary button labeled Log in, with a soft glow.
6. **Footer:** Small muted text under the card.
```

### glass-network（实际发送的生成文本，无 hex/字体）

```
A dark frosted-glass router Network interfaces page, desktop-first web page.

**PLATFORM:** Web, Desktop-first

**PAGE STRUCTURE:**
1. **Shell:** Shared shell for every desktop screen: a floating frosted-glass sidebar detached from the screen edges with rounded corners, containing a logo mark and generic router name placeholder at the top, then icon navigation items in this order: Dashboard (active state shown as a glowing pill), Network, Proxy & Routing, Firewall, Docker & Storage, System; a logout item pinned at the bottom. Main area has a top bar showing a generic hostname placeholder, kernel version, uptime, two status pills for WAN IPv4 and WAN IPv6 addresses in monospace-style numerals, and a Reboot button on the right. Behind everything, a deep dark backdrop with two large soft glowing ambient orbs (one upper area, one lower area) visible through translucent frosted-glass cards. Use a generic placeholder wherever a hostname or device model would appear; never invent a specific hostname or hardware model name. Mark Network as the active navigation pill instead of Dashboard.
2. **Page Header:** Title Interfaces with a short description and an Add new interface button.
3. **Interfaces Table card:** Translucent glass table with columns Interface, Protocol, Address, Uptime, Traffic in/out, Status pill, and row actions (Edit, Restart, Delete). Rows for WAN, WAN6, LAN, and a guest network, each with a small status indicator.
4. **DHCP Leases card:** Glass table of active leases: hostname placeholder, address, MAC-style identifier, remaining lease time, and a Reserve action.
5. **Footer:** Small muted centered text line.
```

### glass-proxy（实际发送的生成文本，无 hex/字体）

```
A dark frosted-glass router Proxy & Routing page, desktop-first web page.

**PLATFORM:** Web, Desktop-first

**PAGE STRUCTURE:**
1. **Shell:** Shared shell for every desktop screen: a floating frosted-glass sidebar detached from the screen edges with rounded corners, containing a logo mark and generic router name placeholder at the top, then icon navigation items in this order: Dashboard (active state shown as a glowing pill), Network, Proxy & Routing, Firewall, Docker & Storage, System; a logout item pinned at the bottom. Main area has a top bar showing a generic hostname placeholder, kernel version, uptime, two status pills for WAN IPv4 and WAN IPv6 addresses in monospace-style numerals, and a Reboot button on the right. Behind everything, a deep dark backdrop with two large soft glowing ambient orbs (one upper area, one lower area) visible through translucent frosted-glass cards. Use a generic placeholder wherever a hostname or device model would appear; never invent a specific hostname or hardware model name. Mark Proxy & Routing as the active navigation pill instead of Dashboard.
2. **Status Strip:** Glass strip showing proxy core running status pill, current mode selector (Rule / Global / Direct segmented control), and an overall latency readout.
3. **Node Tiles Grid:** Grid of proxy node tiles, each with node name, protocol tag, region label, latency pill in milliseconds, and a selected state with glowing outline on one tile; one tile shows a timeout state.
4. **Latency Checks card:** Rows for Google, GitHub, and Streaming with latency pills and a Run test button.
5. **Routing Rules card:** Compact glass list of routing rules with match type, target policy pill, and enable toggles.
6. **Footer:** Small muted centered text line.
```

### glass-firewall（实际发送的生成文本，无 hex/字体）

```
A dark frosted-glass router Firewall settings form page, desktop-first web page.

**PLATFORM:** Web, Desktop-first

**PAGE STRUCTURE:**
1. **Shell:** Shared shell for every desktop screen: a floating frosted-glass sidebar detached from the screen edges with rounded corners, containing a logo mark and generic router name placeholder at the top, then icon navigation items in this order: Dashboard (active state shown as a glowing pill), Network, Proxy & Routing, Firewall, Docker & Storage, System; a logout item pinned at the bottom. Main area has a top bar showing a generic hostname placeholder, kernel version, uptime, two status pills for WAN IPv4 and WAN IPv6 addresses in monospace-style numerals, and a Reboot button on the right. Behind everything, a deep dark backdrop with two large soft glowing ambient orbs (one upper area, one lower area) visible through translucent frosted-glass cards. Use a generic placeholder wherever a hostname or device model would appear; never invent a specific hostname or hardware model name. Mark Firewall as the active navigation pill instead of Dashboard.
2. **Page Header:** Title Firewall with a short description.
3. **General Settings card:** Form rows with label column and field column: enable toggle switch, default input policy dropdown, default forward policy dropdown, SYN-flood protection toggle, each with small muted help text under the field.
4. **Zones card:** Glass table of firewall zones (LAN, WAN, guest) with input/output/forward policy pills and masquerading toggle.
5. **Port Forwards card:** Compact glass table of port-forward rules with name, external port, internal address placeholder, internal port, protocol pill, enable toggle, and Edit/Delete actions.
6. **Page Actions:** Right-aligned Reset button and primary Save & Apply button separated by a hairline divider.
7. **Footer:** Small muted centered text line.
```

### glass-system（实际发送的生成文本，无 hex/字体）

```
A dark frosted-glass router System settings form page, desktop-first web page.

**PLATFORM:** Web, Desktop-first

**PAGE STRUCTURE:**
1. **Shell:** Shared shell for every desktop screen: a floating frosted-glass sidebar detached from the screen edges with rounded corners, containing a logo mark and generic router name placeholder at the top, then icon navigation items in this order: Dashboard (active state shown as a glowing pill), Network, Proxy & Routing, Firewall, Docker & Storage, System; a logout item pinned at the bottom. Main area has a top bar showing a generic hostname placeholder, kernel version, uptime, two status pills for WAN IPv4 and WAN IPv6 addresses in monospace-style numerals, and a Reboot button on the right. Behind everything, a deep dark backdrop with two large soft glowing ambient orbs (one upper area, one lower area) visible through translucent frosted-glass cards. Use a generic placeholder wherever a hostname or device model would appear; never invent a specific hostname or hardware model name. Mark System as the active navigation pill instead of Dashboard.
2. **Page Header:** Title System with a short description.
3. **General Settings card:** Form rows with label column and field column: hostname text input with a generic placeholder value (never a specific hostname or hardware model), timezone dropdown, NTP server inputs, each with small muted help text.
4. **Administration card:** Form rows for admin password change (current, new, confirm password fields), SSH access toggle, and SSH port number input.
5. **Backup / Firmware card:** Two action rows with descriptions and buttons: Download backup archive, and Flash new firmware with a file-picker style control and a warning note.
6. **Page Actions:** Right-aligned Reset button and primary Save & Apply button separated by a hairline divider.
7. **Footer:** Small muted centered text line.
```

### glass-mobile（实际发送的生成文本，无 hex/字体）

```
A dark frosted-glass mobile router admin dashboard, mobile-first web page in a narrow phone viewport, single-column layout over a deep dark backdrop with soft glowing ambient orbs.

**PLATFORM:** Web, Mobile-first

**PAGE STRUCTURE:**
1. **Top Bar:** Compact translucent glass bar with a hamburger icon button, generic router name placeholder (never a specific hostname or hardware model), and a status dot.
2. **Status Pills Row:** Horizontally scrollable pills for WAN IPv4, WAN IPv6, uptime, and kernel version in monospace-style numerals.
3. **Traffic Card:** Full-width frosted-glass card with a dual-line download/upload area chart, legend, and large current counters.
4. **Hardware Card:** Ring gauges for CPU and Memory side by side, per-core mini bars, and temperature pills.
5. **Proxy Latency Card:** Rows for Google, GitHub, and Streaming with latency pills, plus the current node tile.
6. **Interfaces Card:** Compact stacked list of interfaces with status pills and addresses.
7. **Bottom Navigation:** Floating frosted-glass bottom bar with icon items Dashboard (active glowing pill), Network, Proxy, Firewall, System.
```
