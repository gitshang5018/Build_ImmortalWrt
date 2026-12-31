// 全部中文文案集中于此（与旧版 dist/index.html、app.js 的文案保持一致）
import type { DnsMode, GroupType, RoutingMode, StrategyMode } from '../api/types';

export interface NavItem {
  readonly to: string;
  readonly label: string;
  readonly icon: string;
}

export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/', label: '概览仪表盘', icon: 'dashboard' },
  { to: '/nodes', label: '节点管理', icon: 'globe' },
  { to: '/subscriptions', label: '订阅管理', icon: 'package' },
  { to: '/settings/routing', label: '分流设置', icon: 'route' },
  { to: '/settings/dns', label: 'DNS 设置', icon: 'server' },
  { to: '/settings/direct', label: '直连与拦截', icon: 'shield' },
  { to: '/settings/tailscale', label: 'Tailscale', icon: 'network' },
  { to: '/settings/dot', label: 'DoT 服务', icon: 'key' },
  { to: '/settings/password', label: '登录密码', icon: 'lock' },
  { to: '/groups', label: '出站分组', icon: 'puzzle' },
  { to: '/connections', label: '连接与流量', icon: 'activity' },
  { to: '/logs', label: '实时日志', icon: 'logs' },
];

export const APP_TITLE = 'AeroWrt';
export const APP_SUBTITLE = 'OpenWrt 现代透明网关控制中心';

export const ROUTING_MODE_LABELS: Readonly<Record<string, string>> = {
  bypass_cn: '绕过中国大陆 (推荐分流)',
  global: '全局代理模式 (全部走代理)',
  direct: '全局直连模式 (代理直通)',
};

export const ROUTING_MODE_SUBS: Readonly<Record<string, string>> = {
  bypass_cn: '国内直连 / 海外走代理',
  global: '所有局域网流量均经由代理出口',
  direct: '所有局域网流量直连外网',
};

export const ROUTING_MODE_OPTIONS: ReadonlyArray<{ readonly value: RoutingMode; readonly label: string }> = [
  { value: 'bypass_cn', label: '绕过中国大陆 (推荐分流)' },
  { value: 'global', label: '全局代理模式 (全部走代理)' },
  { value: 'direct', label: '全局直连模式 (代理直通)' },
];

export const STRATEGY_MODE_OPTIONS: ReadonlyArray<{ readonly value: StrategyMode; readonly label: string }> = [
  // 文案与旧版 app.js 逐字一致 (2026-12-11 复核: 勿再改写)
  { value: 'manual', label: '手动指定主节点 (在仪表盘中手动点选)' },
  { value: 'urltest', label: '自动优选最低延迟 (urltest 自动切换最优节点)' },
];

export const DNS_MODE_OPTIONS: ReadonlyArray<{ readonly value: DnsMode; readonly label: string }> = [
  { value: 'mosdns', label: 'MosDNS (推荐)' },
  { value: 'smart', label: 'Smart DNS' },
  { value: 'custom', label: '自定义 DNS' },
];

export const URLTEST_INTERVAL_OPTIONS: ReadonlyArray<{ readonly value: number; readonly label: string }> = [
  { value: 5, label: '每 5 分钟' },
  { value: 10, label: '每 10 分钟' },
  { value: 30, label: '每 30 分钟' },
  { value: 60, label: '每 60 分钟' },
];

export const AUTO_UPDATE_OPTIONS: ReadonlyArray<{ readonly value: number; readonly label: string }> = [
  // 文案与旧版 app.js 逐字一致 (2026-12-11 复核: 勿再改写)
  { value: 0, label: '禁用自动更新 (仅手动同步)' },
  { value: 2, label: '每 2 小时自动同步一次' },
  { value: 6, label: '每 6 小时自动同步一次' },
  { value: 12, label: '每 12 小时自动同步一次' },
  { value: 24, label: '每天 (24小时) 自动同步一次' },
];

export const NODE_STATUS_LABELS: Readonly<Record<string, string>> = {
  active: '活跃中',
  standby: '备用',
};

export const GROUP_TYPE_LABELS: Readonly<Record<GroupType, string>> = {
  urltest: 'URLTest 自动测速',
  selector: 'Selector 手选',
  loadbalance: 'LoadBalance 负载均衡',
  failover: 'Failover 故障转移',
};

export const GROUP_TYPE_OPTIONS: ReadonlyArray<{ readonly value: GroupType; readonly label: string }> = [
  { value: 'urltest', label: 'URLTest - 周期测速，自动选延迟最低节点（默认，类似故障转移）' },
  { value: 'selector', label: 'Selector - 手动从分组中挑选具体节点（在 Clash API / 主 selector 中切换）' },
  { value: 'loadbalance', label: 'LoadBalance - 多节点负载均衡（ sing-box 1.9+ 需实验特性）' },
  { value: 'failover', label: 'Failover - 故障转移（与 urltest 低容差近似）' },
];

export const PROTOCOL_LABELS: Readonly<Record<string, string>> = {
  vless: 'VLESS',
  vmess: 'VMess',
  trojan: 'Trojan',
  shadowsocks: 'SS',
  hysteria2: 'HY2',
  tuic: 'TUIC',
  anytls: 'AnyTLS',
  wireguard: 'WG',
  socks: 'SOCKS5',
  tsubasa: 'TSUBASA',
};

export const NODE_METHOD_OPTIONS: readonly string[] = [
  'aes-128-gcm',
  'aes-256-gcm',
  'chacha20-ietf-poly1305',
  '2022-blake3-aes-128-gcm',
  '2022-blake3-aes-256-gcm',
];

export const UTLS_FP_OPTIONS: readonly string[] = [
  '',
  'chrome',
  'firefox',
  'safari',
  'ios',
  'edge',
  'random',
];

export const PROXY_OPTIONS: readonly { readonly value: string; readonly label: string }[] = [
  { value: 'https://ghproxy.net/', label: 'https://ghproxy.net/ (推荐)' },
  { value: 'https://ghfast.top/', label: 'https://ghfast.top/ (高速镜像)' },
  { value: 'https://gh.ddlc.top/', label: 'https://gh.ddlc.top/ (备用镜像)' },
  { value: 'direct', label: '直连官方 GitHub (海外/已翻墙路由)' },
  { value: 'custom', label: '自定义代理前缀...' },
];

export const EMPTY_NODES = '暂无节点，请点击上方「+ 手动添加节点」或「导入订阅 / 文本」';
export const EMPTY_QUICK_NODES = '暂无代理节点，请点击右上角「+ 导入订阅 / 节点」导入';
export const EMPTY_SUBSCRIPTIONS = '暂无已保存的订阅源';
export const EMPTY_GROUPS = '暂无分组，点击右上角「+ 新建分组」创建';

// 顶栏分流模式分段开关的短标签（title 仍用 ROUTING_MODE_LABELS 全称）
export const ROUTING_MODE_SHORT: ReadonlyArray<{ readonly value: RoutingMode; readonly label: string }> = [
  { value: 'bypass_cn', label: '分流' },
  { value: 'global', label: '全局' },
  { value: 'direct', label: '直连' },
];
