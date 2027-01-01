// 与 Go 后端 internal/model 对齐的类型定义（字段名与 JSON 保持一致）

export type ProtocolType = 'vless' | 'vmess' | 'trojan' | 'shadowsocks' | 'hysteria2' | 'tuic' | 'anytls' | 'wireguard' | 'socks' | 'tsubasa';
export type GroupType = 'urltest' | 'failover' | 'loadbalance' | 'selector';
export type DnsMode = 'mosdns' | 'smart' | 'custom';
export type RoutingMode = 'bypass_cn' | 'global' | 'direct';
export type StrategyMode = 'manual' | 'urltest';

export interface Node {
  id: string;
  tag: string;
  protocol: ProtocolType;
  server: string;
  port: number;
  uuid?: string;
  username?: string;
  disable_udp?: boolean;
  password?: string;
  method?: string;
  cipher?: string;
  plugin?: string;
  plugin_opts?: string;
  network?: string;
  path?: string;
  security?: string;
  sni?: string;
  public_key?: string;
  short_id?: string;
  flow?: string;
  mode?: string;
  encryption?: string;
  spider_x?: string;
  host?: string;
  insecure?: boolean;
  alpn?: string[];
  fingerprint?: string;
  obfs?: string;
  obfs_password?: string;
  pin_sha256?: string;
  congestion_control?: string;
  udp_relay_mode?: string;
  zero_rtt?: boolean;
  server_ports?: string;
  hop_interval?: string;
  up_mbps?: number;
  down_mbps?: number;
  private_key?: string;
  peer_public_key?: string;
  pre_shared_key?: string;
  local_address?: string;
  reserved?: number[];
  mtu?: number;
  tsubasa_transport?: string;
  tsubasa_obfs?: string;
  tsubasa_look?: string;
  tsubasa_hello?: string;
  tsubasa_ip?: string;
  tsubasa_also?: string;
  tsubasa_ports?: string;
  tsubasa_via?: string;
  delay_ms: number;
  chain_node?: string;
  sub_id?: string;
}

export interface OutboundGroup {
  id: string;
  tag: string;
  type: GroupType;
  nodes: string[];
  selected?: string;
  interval?: number;
  tolerance?: number;
}

export interface Subscription {
  id: string;
  name: string;
  url: string;
  updated_at: string;
  node_count: number;
}

export interface SystemSettings {
  active_node_id: string;
  active_group: string;
  routing_mode: RoutingMode;
  dns_mode: DnsMode;
  mosdns_port: number;
  http_port: number;
  test_url: string;
  strategy_mode: StrategyMode;
  urltest_interval_mins: number;
  auto_update_sub_hours: number;
  custom_dns_servers: string[];
  direct_domains: string[];
  proxy_domains: string[];
  direct_ips: string[];
  proxy_ips: string[];
  device_direct_ips?: string[];
  device_proxy_ips?: string[];
  hosts_entries?: string[];
  remote_rule_sets?: string[];
  bt_direct?: boolean;
  quic_reject?: boolean;
  proxy_ipv6?: boolean;
  ts_enabled?: boolean;
  ts_auth_key?: string;
  ts_auth_key_set?: boolean;
  ts_hostname?: string;
  ts_control_url?: string;
  ts_advertise_routes?: string[];
  ts_advertise_exit_node?: boolean;
  ts_accept_routes?: boolean;
  ts_exit_node?: string;
  acme_enabled?: boolean;
  acme_domain?: string;
  acme_email?: string;
  acme_dns_token?: string;
  acme_dns_token_set?: boolean;
  dns_optimistic_cache: boolean;
  fake_ip: boolean;
  adblock: boolean;
  adblock_sources: string[];
  adblock_custom_domains: string[];
  block_type65: boolean;
  block_doh: boolean;
  block_dot: boolean;
  dot_port: number;
  dot_tls: boolean;
  adg_port: number;
  dns_hijack: boolean;
  // 已废弃: 内核级 CN 绕过写死常开, 仅兼容存量 store, 前端不再展示/修改
  kernel_cn_bypass?: boolean;
  // 已废弃: HY2 改走 xray sidecar, 仅兼容存量 store, 前端不再展示/修改
  hy2_hysteria_core?: boolean;
  xray_core?: boolean;
  // 回退三核模式: 默认关 = fork 内核原生承载 xhttp/tsubasa/HY2
  sidecar_fallback?: boolean;
  inbound_mode?: string;
  tun_stack?: string;
  tun_mtu?: number;
  local_service_ports: string;
  console_password_set?: boolean;
}

export interface StatusResponse {
  status: string;
  core: string;
  core_version: string;
  active_node: string;
  routing_mode: RoutingMode;
  strategy_mode: StrategyMode;
  mosdns_port: number;
  dns_mode?: string;
  inbound_mode?: string;
  tun_stack?: string;
  mem_limit?: string;
  adg_port: number;
  test_url: string;
  urltest_interval_mins: number;
  auto_update_sub_hours: number;
  total_nodes: number;
  total_subs: number;
  core_running: boolean;
}

export interface AuthStatus {
  password_set: boolean;
  authenticated: boolean;
}

export interface ImportResult {
  success: boolean;
  imported: number;
  updated: number;
  removed: number;
  total: number;
}

export interface CoreCheckResult {
  current_version: string;
  latest_version: string;
  has_update: boolean;
  download_url: string;
  asset_name: string;
  proxy_used: string;
  note?: string;
}

export interface CoreUpgradeResult {
  success: boolean;
  message: string;
  status: string;
  old_version?: string;
  current_version?: string;
  latest_version?: string;
}

export interface ApiError {
  success: false;
  error: string;
}
