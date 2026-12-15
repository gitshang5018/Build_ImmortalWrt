import { useEffect, useState } from 'react';
import type { DnsMode, RoutingMode, StrategyMode, SystemSettings } from '../api/types';
import { getDotStatus, saveDotCert } from '../api/client';
import type { DotStatus } from '../api/client';
import { AUTO_UPDATE_OPTIONS, DNS_MODE_OPTIONS, ROUTING_MODE_OPTIONS, STRATEGY_MODE_OPTIONS, URLTEST_INTERVAL_OPTIONS } from '../data/labels';
import { useApp } from '../state/appStore';
import { Button, Card, Field, SectionHeader, SelectInput, TextAreaInput, TextInput, Toggle } from '../components/ui';


// 每行一条的列表文本框: 必须保留原始文本状态, 否则受控 value=join(split(text))
// 会把刚敲的换行/空行立刻吃掉, 表现为"不能换行"。解析后的数组仍实时回写 form。
function LinesTextArea(props: {
  value: readonly string[] | undefined;
  onChange: (lines: string[]) => void;
  rows?: number;
  placeholder?: string;
}): JSX.Element {
  const parse = (v: string): string[] =>
    v
      .split('\n')
      .map((s) => s.trim())
      .filter((s) => s !== '');
  const [text, setText] = useState<string>(() => (props.value ?? []).join('\n'));
  const external = (props.value ?? []).join('\n');
  useEffect(() => {
    // 外部值变化 (如设置重新加载) 且与当前文本解析结果不一致时才同步, 不打断输入
    if (external !== parse(text).join('\n')) setText(external);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [external]);
  return (
    <TextAreaInput
      rows={props.rows}
      value={text}
      placeholder={props.placeholder}
      onChange={(e) => {
        setText(e.target.value);
        props.onChange(parse(e.target.value));
      }}
    />
  );
}

// 设置页：核心与 DNS、分流规则、登录密码三张卡片（含新增的 DNS 可选功能与 ADG 上游端口）
export function SettingsPage(): JSX.Element {
  const { settings, auth, saveSettings, saveConsolePassword } = useApp();
  const [form, setForm] = useState<SystemSettings | null>(null);
  const [saveMsg, setSaveMsg] = useState('');
  const [saveOk, setSaveOk] = useState(true);
  const [saving, setSaving] = useState(false);

  const [curPw, setCurPw] = useState('');
  const [newPw, setNewPw] = useState('');
  const [confirmPw, setConfirmPw] = useState('');
  const [pwMsg, setPwMsg] = useState('');
  const [pwOk, setPwOk] = useState(true);
  const [pwSaving, setPwSaving] = useState(false);

  // DoT 服务 (Android 私人 DNS): 证书状态与上传表单 (证书不随主设置保存, 单独提交)
  const [dotStatus, setDotStatus] = useState<DotStatus | null>(null);
  const [certText, setCertText] = useState('');
  const [keyText, setKeyText] = useState('');
  const [dotMsg, setDotMsg] = useState('');
  const [dotOk, setDotOk] = useState(true);
  const [dotSaving, setDotSaving] = useState(false);

  const refreshDotStatus = async (): Promise<void> => {
    try {
      setDotStatus(await getDotStatus());
    } catch {
      setDotStatus(null);
    }
  };

  useEffect(() => {
    void refreshDotStatus();
  }, []);

  const handleSaveDotCert = async (): Promise<void> => {
    if (certText.trim() === '' || keyText.trim() === '') {
      setDotOk(false);
      setDotMsg('请同时粘贴证书与私钥内容');
      return;
    }
    setDotSaving(true);
    setDotMsg('');
    try {
      const res = await saveDotCert(certText, keyText);
      const ok = Boolean(res.success);
      setDotOk(ok);
      setDotMsg(ok ? '证书已保存，DoT 服务会自动重载（不用重启）' : `保存失败：${String(res.error ?? '请重试')}`);
      if (ok) {
        setCertText('');
        setKeyText('');
        await refreshDotStatus();
      }
    } catch {
      setDotOk(false);
      setDotMsg('保存失败，请重试');
    } finally {
      setDotSaving(false);
    }
  };

  useEffect(() => {
    if (settings) setForm(settings);
  }, [settings]);

  if (!form) {
    return <p className="text-body-md text-secondary">正在加载设置...</p>;
  }

  const set = <K extends keyof SystemSettings>(key: K, value: SystemSettings[K]): void => {
    setForm((prev) => (prev ? { ...prev, [key]: value } : prev));
  };

  const dnsModeMosdns = form.dns_mode === 'mosdns';
  // 乐观缓存与 Fake-IP 仅在 smart/custom 模式生效；MosDNS 模式下灰显（值仍保存，切换回 smart/custom 后生效）
  const dnsOptDisabled = dnsModeMosdns;

  const handleSaveSettings = async (): Promise<void> => {
    setSaving(true);
    setSaveMsg('');
    const ok = await saveSettings(form);
    setSaving(false);
    setSaveOk(ok);
    setSaveMsg(ok ? '设置保存成功！' : '保存失败，请重试');
    window.setTimeout(() => setSaveMsg(''), 4000);
  };


  const handleSavePassword = async (): Promise<void> => {
    if (newPw === '' || confirmPw === '') {
      setPwOk(false);
      setPwMsg('请完整填写新密码和确认密码');
      return;
    }
    if (newPw !== confirmPw) {
      setPwOk(false);
      setPwMsg('两次输入的新密码不一致，请重新输入');
      return;
    }
    setPwSaving(true);
    setPwMsg('');
    try {
      const res = await saveConsolePassword(curPw, newPw);
      setPwOk(res.ok);
      if (res.ok) {
        setPwMsg('登录密码已保存，即将跳转到登录页，请使用新密码重新登录');
        setCurPw('');
        setNewPw('');
        setConfirmPw('');
        window.setTimeout(() => {
          window.location.hash = '#/login';
          window.location.reload();
        }, 1200);
      } else {
        setPwMsg('保存失败：当前密码错误或新密码至少 4 位');
      }
    } catch {
      setPwOk(false);
      setPwMsg('保存失败，请重试');
    } finally {
      setPwSaving(false);
    }
  };


  return (
    <div className="flex flex-col gap-5">
      <h1 className="text-headline-md text-ink">分流与网络设置</h1>

      <Card>
        <SectionHeader title="核心与 DNS" subtitle="DNS 与分流模式立即生效，保存后自动重载核心配置" />
        <div className="flex flex-col gap-4 p-5 pt-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field label="分流模式">
              <SelectInput value={form.routing_mode} onChange={(e) => set('routing_mode', e.target.value as RoutingMode)}>
                {ROUTING_MODE_OPTIONS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </SelectInput>
            </Field>
            <Field label="入站模式" hint="TProxy 由 nft 劫持转发流量、走内核协议栈，CPU 占用更低（UDP 改善明显）；与内核级 CN 绕过互补。切换后保存即生效，异常时切回 TUN">
              <SelectInput value={form.inbound_mode || 'tun'} onChange={(e) => set('inbound_mode', e.target.value)}>
                <option value="tun">TUN（默认）</option>
                <option value="tproxy">TProxy（低 CPU）</option>
              </SelectInput>
            </Field>
            <Field label="TUN 协议栈" hint="仅 TUN 模式。mixed：TCP 内核栈+UDP gVisor；system：全内核栈，UDP 更快但个别环境兼容性差">
              <SelectInput value={form.tun_stack || 'mixed'} onChange={(e) => set('tun_stack', e.target.value)}>
                <option value="mixed">mixed（默认）</option>
                <option value="system">system（低 CPU）</option>
                <option value="gvisor">gvisor</option>
              </SelectInput>
            </Field>
            <Field label="TUN MTU" hint="0 为 1400。原 9000 在 PPPoE 上内层大包分片，UDP/视频更慢">
              <TextInput type="number" min={0} max={9000} value={form.tun_mtu ?? 0} onChange={(e) => set('tun_mtu', parseInt(e.target.value, 10) || 0)} />
            </Field>
            <Field label="出站策略">
              <SelectInput value={form.strategy_mode} onChange={(e) => set('strategy_mode', e.target.value as StrategyMode)}>
                {STRATEGY_MODE_OPTIONS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </SelectInput>
            </Field>
            <Field label="DNS 解析模式">
              <SelectInput value={form.dns_mode} onChange={(e) => set('dns_mode', e.target.value as DnsMode)}>
                {DNS_MODE_OPTIONS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </SelectInput>
            </Field>
            <Field label="MosDNS 监听端口">
              <TextInput
                type="number"
                min={1}
                max={65535}
                value={form.mosdns_port}
                onChange={(e) => set('mosdns_port', parseInt(e.target.value, 10) || 0)}
              />
            </Field>
          </div>

          {form.dns_mode === 'custom' ? (
            <Field label="自定义上游 DNS 服务器（每行一个）">
              <LinesTextArea
                rows={4} value={form.custom_dns_servers} onChange={(lines) => set('custom_dns_servers', lines)}
                placeholder="https://dns.google/dns-query&#10;tls://1.1.1.1"
              />
            </Field>
          ) : null}

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field label="测速地址">
              <TextInput
                value={form.test_url}
                onChange={(e) => set('test_url', e.target.value)}
                placeholder="https://www.gstatic.com/generate_204"
              />
            </Field>
            <Field label="自动测速间隔">
              <SelectInput
                value={String(form.urltest_interval_mins)}
                onChange={(e) => set('urltest_interval_mins', parseInt(e.target.value, 10))}
              >
                {URLTEST_INTERVAL_OPTIONS.map((o) => (
                  <option key={o.value} value={String(o.value)}>
                    {o.label}
                  </option>
                ))}
              </SelectInput>
            </Field>
            <Field label="订阅自动更新">
              <SelectInput
                value={String(form.auto_update_sub_hours)}
                onChange={(e) => set('auto_update_sub_hours', parseInt(e.target.value, 10))}
              >
                {AUTO_UPDATE_OPTIONS.map((o) => (
                  <option key={o.value} value={String(o.value)}>
                    {o.label}
                  </option>
                ))}
              </SelectInput>
            </Field>
            <Field label="AdGuard Home 上游端口" hint="填 5353，让局域网其他设备上的 AdGuard Home 把 路由器IP:5353 当上游；填 0 关闭。绝不要填 53（dnsmasq 占用）。">
              <TextInput
                type="number"
                min={0}
                max={65535}
                value={form.adg_port}
                onChange={(e) => set('adg_port', parseInt(e.target.value, 10) || 0)}
              />
            </Field>
            <Field label="DoT 入口端口" hint="填 8853，供 NAS 反代把解密后的 DoT 转发到 路由器IP:8853（Android 私人 DNS 走 NAS 证书）；填 0 关闭。仅 TCP、仅供局域网 (NAS) 访问，不要转发到外网；不要填 53 / MosDNS 端口 / ADG 端口。">
              <TextInput
                type="number"
                min={0}
                max={65535}
                value={form.dot_port}
                onChange={(e) => set('dot_port', parseInt(e.target.value, 10) || 0)}
              />
            </Field>
            <Field label="本机服务端口" hint="本机监听端口、端口转发的服务端口都会自动直连，这里只需填服务还没启动、当时没监听的端口，逗号分隔，如 8080,8443。22/80/443 与控制台端口已默认直连。">
              <TextInput
                value={form.local_service_ports}
                onChange={(e) => set('local_service_ports', e.target.value)}
                placeholder="如 8080,8443，一般留空"
              />
            </Field>
          </div>

          <div className="flex flex-col gap-3 rounded-inner border border-hairline bg-surface p-4">
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">乐观 DNS 缓存</p>
                <p className="text-body-sm text-secondary">过期缓存先返回、后台刷新；仅 smart / custom 模式生效</p>
              </div>
              <Toggle
                checked={Boolean(form.dns_optimistic_cache)}
                disabled={dnsOptDisabled}
                onChange={(v) => set('dns_optimistic_cache', v)}
                label="乐观 DNS 缓存"
              />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">Fake-IP</p>
                <p className="text-body-sm text-secondary">为域名分配 198.18.0.0/15 假 IP；仅 smart / custom 模式生效，与 MosDNS 真实 IP 分流互斥</p>
              </div>
              <Toggle
                checked={Boolean(form.fake_ip)}
                disabled={dnsOptDisabled}
                onChange={(v) => set('fake_ip', v)}
                label="Fake-IP"
              />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">广告拦截</p>
                <p className="text-body-sm text-secondary">DNS 层 + 路由层拦截广告域名；所有 DNS 模式均可用</p>
              </div>
              <Toggle checked={Boolean(form.adblock)} onChange={(v) => set('adblock', v)} label="广告拦截" />
            </div>
            {form.adblock ? (
              <div className="flex flex-col gap-4 border-t border-hairline pt-3">
                <Field
                  label="自定义规则来源"
                  hint="每行一个 .srs 或 .txt 订阅地址（.txt 支持 MosDNS v5 的 full:/domain:/keyword: 格式与纯域名列表，如 AWAvenue）；下载后与内置规则集一起拦截，单个来源失败不影响其他，7 天自动刷新一次。"
                >
                  <LinesTextArea
                    rows={3} value={form.adblock_sources} onChange={(lines) => set('adblock_sources', lines)}
                    placeholder="https://example.com/my-ads.srs"
                  />
                </Field>
                <Field label="自定义拦截域名" hint="每行一个域名（含子域名），DNS 层 + 路由层直接拦截；不用下载，保存即生效。">
                  <LinesTextArea
                    rows={3} value={form.adblock_custom_domains} onChange={(lines) => set('adblock_custom_domains', lines)}
                    placeholder="ads.example.com"
                  />
                </Field>
              </div>
            ) : null}
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">禁用 HTTPS 记录 (Type 65)</p>
                <p className="text-body-sm text-secondary">DNS 层直接拒绝 HTTPS/SVCB 查询，客户端回退到 A/AAAA；同时阻断 ECH 配置发现</p>
              </div>
              <Toggle checked={Boolean(form.block_type65)} onChange={(v) => set('block_type65', v)} label="禁用 HTTPS 记录 (Type 65)" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">拦截 DoH 端点</p>
                <p className="text-body-sm text-secondary">内置知名公共 DoH 服务商域名，DNS 层 + 路由层 (SNI) 同时拦截，迫使客户端走路由器 DNS；自定义域名可用广告拦截的自定义域名补充</p>
              </div>
              <Toggle checked={Boolean(form.block_doh)} onChange={(v) => set('block_doh', v)} label="拦截 DoH 端点" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">拦截 DoT (853 端口)</p>
                <p className="text-body-sm text-secondary">拒绝所有发往 853 端口的连接，迫使客户端回落到明文 DNS；Android 私人 DNS 等自建 DoT 会失效</p>
              </div>
              <Toggle checked={Boolean(form.block_dot)} onChange={(v) => set('block_dot', v)} label="拦截 DoT (853 端口)" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">BT 协议直连</p>
                <p className="text-body-sm text-secondary">识别 BitTorrent 流量并直连，不占代理带宽（加密 BT 可能识别不到）</p>
              </div>
              <Toggle checked={Boolean(form.bt_direct)} onChange={(v) => set('bt_direct', v)} label="BT 协议直连" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">拒绝 QUIC（回落 TCP）</p>
                <p className="text-body-sm text-secondary">拒绝 QUIC/HTTP3，迫使浏览器回落 TCP，域名分流更准；个别站点可能变慢</p>
              </div>
              <Toggle checked={Boolean(form.quic_reject)} onChange={(v) => set('quic_reject', v)} label="拒绝 QUIC" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">IPv4 优先访问</p>
                <p className="text-body-sm text-secondary">境外域名有 IPv4 时不返回 IPv6，避免 IPv6 路径不稳导致加载中断；只有 IPv6 的站点照常可访问，国内域名不受影响。需开启 Fake-IP（MosDNS 模式自动生效）。默认开启</p>
              </div>
              <Toggle checked={!form.proxy_ipv6} onChange={(v) => set('proxy_ipv6', !v)} label="IPv4 优先访问" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">DNS 转发（DNS 劫持）</p>
                <p className="text-body-sm text-secondary">dnsmasq 把本地查询转发到 AeroWrt，强制所有本地 DNS 走 AeroWrt；MosDNS 模式下可选，与 MosDNS 共存；Smart/自定义模式（或 MosDNS 未运行）时自动强制开启，防止 dnsmasq 仍指向已关闭的 MosDNS 导致断网</p>
              </div>
              <Toggle checked={Boolean(form.dns_hijack)} onChange={(v) => set('dns_hijack', v)} label="DNS 转发（DNS 劫持）" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">内核级 CN 绕过（NSS 硬件加速）</p>
                <p className="text-body-sm text-secondary">中国 IP 流量在内核层直接走主路由、不进 TUN，国内直连可被 NSS/ECM 硬件加速，大幅降低 CPU 占用；仅 bypass_cn 分流模式生效，默认开启。代理流量不受影响；自定义「代理 IP」若落在国内段内将不再走代理</p>
              </div>
              <Toggle checked={form.kernel_cn_bypass !== false} onChange={(v) => set('kernel_cn_bypass', v)} label="内核级 CN 绕过" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">HY2 节点走 hysteria 官方核心</p>
                <p className="text-body-sm text-secondary">sing-box 内置 HY2 在部分线路上速度远不如 hysteria 官方核心；开启后 HY2 节点由 hysteria 进程承载（需系统已装 hysteria，如 PassWall 自带），未装时自动回退内置。默认开启</p>
              </div>
              <Toggle checked={form.hy2_hysteria_core !== false} onChange={(v) => set('hy2_hysteria_core', v)} label="HY2 走 hysteria 核心" />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">VLESS 等节点走 xray 核心</p>
                <p className="text-body-sm text-secondary">开启后 VLESS/VMess/Trojan 节点由 xray 进程承载（需系统已装 xray-core）；xhttp 节点 sing-box 不支持，无论开关都强制走 xray，未装 xray 时 xhttp 节点不可用。默认关闭</p>
              </div>
              <Toggle checked={Boolean(form.xray_core)} onChange={(v) => set('xray_core', v)} label="VLESS 等节点走 xray 核心" />
            </div>
          </div>
        </div>
      </Card>

      <Card>
        <SectionHeader title="Tailscale" subtitle="sing-box 内置 endpoint，路由器自己做子网路由 / 出口节点，不用 NAS 广播" />
        <div className="flex flex-col gap-4 p-5 pt-4">
          <div className="flex items-center justify-between gap-3">
            <div>
              <p className="text-body-md text-ink">启用 Tailscale</p>
              <p className="text-body-sm text-secondary">首次启用需填 auth key 注册节点（Tailscale 后台 Settings → Keys 生成）；状态保存在路由器，重启不掉线</p>
            </div>
            <Toggle checked={Boolean(form.ts_enabled)} onChange={(v) => set('ts_enabled', v)} label="启用 Tailscale" />
          </div>
          {form.ts_enabled ? (
            <>
              <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                <Field label="Auth Key" hint={form.ts_auth_key_set ? '已保存，留空不修改' : 'tskey-auth-...'}>
                  <TextInput type="password" autoComplete="new-password" value={form.ts_auth_key ?? ''} onChange={(e) => set('ts_auth_key', e.target.value)} placeholder={form.ts_auth_key_set ? '已保存（留空不改）' : 'tskey-auth-...'} />
                </Field>
                <Field label="节点名 (Hostname)" hint="留空用系统主机名">
                  <TextInput value={form.ts_hostname ?? ''} onChange={(e) => set('ts_hostname', e.target.value)} placeholder="router" />
                </Field>
                <Field label="通告子网" hint="每行一个 CIDR，如 10.10.10.0/24，通告后需在 Tailscale 后台批准">
                  <LinesTextArea rows={2} value={form.ts_advertise_routes ?? []} onChange={(lines) => set('ts_advertise_routes', lines)} placeholder="10.10.10.0/24" />
                </Field>
                <Field label="使用出口节点" hint="出口节点名或 100.x 地址，留空不用">
                  <TextInput value={form.ts_exit_node ?? ''} onChange={(e) => set('ts_exit_node', e.target.value)} placeholder="留空不用" />
                </Field>
                <Field label="Headscale 地址" hint="自建控制面才填，留空用官方">
                  <TextInput value={form.ts_control_url ?? ''} onChange={(e) => set('ts_control_url', e.target.value)} placeholder="https://headscale.example.com" />
                </Field>
              </div>
              <div className="flex flex-wrap gap-6">
                <label className="flex cursor-pointer items-center gap-2 text-body-md text-ink">
                  <input type="checkbox" checked={Boolean(form.ts_advertise_exit_node)} onChange={(e) => set('ts_advertise_exit_node', e.target.checked)} className="h-4 w-4 accent-[#0284C7]" />
                  通告为出口节点
                </label>
                <label className="flex cursor-pointer items-center gap-2 text-body-md text-ink">
                  <input type="checkbox" checked={Boolean(form.ts_accept_routes)} onChange={(e) => set('ts_accept_routes', e.target.checked)} className="h-4 w-4 accent-[#0284C7]" />
                  接受其他节点的子网路由
                </label>
              </div>
            </>
          ) : null}
        </div>
      </Card>

      <Card>
        <SectionHeader
          title="DoT 服务 (Android 私人 DNS)"
          subtitle="外网手机把私人 DNS 填你的域名，走路由器 DNS。Lucky 只能原样转发 853 的加密流量、不能终止 TLS，所以 TLS 在路由器上终止：Lucky 端口转发 TCP 853 → 路由器 853，证书从 Lucky 复制到这里。证书续期后重新粘贴即可，不用重启。"
        />
        <div className="flex flex-col gap-4 p-5 pt-4">
          <div className="flex items-center justify-between gap-3">
            <div>
              <p className="text-body-md text-ink">启用 DoT 服务 (853 端口)</p>
              <p className="text-body-sm text-secondary">
                打开后路由器在 853 上终止 TLS，解密后走 DoT 入口端口（未填时自动用 8853）。还需在路由器防火墙放行外网 TCP 853（LuCI → 网络 → 防火墙 → 通信规则：允许 WAN → 本设备 TCP 853）。
              </p>
            </div>
            <Toggle checked={Boolean(form.dot_tls)} onChange={(v) => set('dot_tls', v)} label="启用 DoT 服务" />
          </div>
          <div className="flex items-center justify-between gap-3">
            <div>
              <p className="text-body-md text-ink">ACME 自动证书</p>
              <p className="text-body-sm text-secondary">sing-box 自动申请/续期 Let's Encrypt 证书并在 853 终止 TLS，不用再从 Lucky 粘贴。目前只支持 Cloudflare Token 的 DNS-01 验证（Token 必填，不用开 80/443 端口）；没填 Token 时 ACME 不生效，下方手工证书继续服务。TLS-ALPN 验证走的是 443 端口、到不了 853，所以暂不支持。</p>
            </div>
            <Toggle checked={Boolean(form.acme_enabled)} onChange={(v) => set('acme_enabled', v)} label="ACME 自动证书" />
          </div>
          {form.acme_enabled ? (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Field label="证书域名" hint="Android 私人 DNS 填的域名">
                <TextInput value={form.acme_domain ?? ''} onChange={(e) => set('acme_domain', e.target.value)} placeholder="dns.example.com" />
              </Field>
              <Field label="邮箱" hint="ACME 账户邮箱">
                <TextInput value={form.acme_email ?? ''} onChange={(e) => set('acme_email', e.target.value)} placeholder="you@example.com" />
              </Field>
              <Field label="Cloudflare API Token" hint={form.acme_dns_token_set ? '已保存，留空不修改' : '必填，DNS-01 验证用，需该域名 DNS 编辑权限'}>
                <TextInput type="password" autoComplete="new-password" value={form.acme_dns_token ?? ''} onChange={(e) => set('acme_dns_token', e.target.value)} placeholder={form.acme_dns_token_set ? '已保存（留空不改）' : 'CF Token'} />
              </Field>
            </div>
          ) : null}
          <p className="text-body-sm text-secondary">
            状态：
            {dotStatus
              ? `开关${dotStatus.enabled ? '已开' : '未开'}，服务${dotStatus.running ? '运行中' : '未运行'}，证书${dotStatus.cert ? '已上传' : '未上传'}，私钥${dotStatus.key ? '已上传' : '未上传'}`
              : '读取中…'}
          </p>
          <Field label="证书 (fullchain.pem 内容)" hint="从 Lucky 的 SSL 证书里导出（安全管理 → SSL证书 → 下载/查看），粘贴 -----BEGIN CERTIFICATE----- 开头的全部内容。">
            <TextAreaInput
              rows={5}
              value={certText}
              onChange={(e) => setCertText(e.target.value)}
              placeholder="-----BEGIN CERTIFICATE-----&#10;...&#10;-----END CERTIFICATE-----"
            />
          </Field>
          <Field label="私钥 (privkey.pem 内容)" hint="与上面证书配对的私钥，粘贴 -----BEGIN PRIVATE KEY-----（或 RSA PRIVATE KEY）开头的全部内容。私钥只存路由器，不会回传。">
            <TextAreaInput
              rows={5}
              value={keyText}
              onChange={(e) => setKeyText(e.target.value)}
              placeholder="-----BEGIN PRIVATE KEY-----&#10;...&#10;-----END PRIVATE KEY-----"
            />
          </Field>
          <div className="flex items-center gap-3">
            <Button onClick={() => void handleSaveDotCert()} disabled={dotSaving}>
              {dotSaving ? '保存中…' : '保存证书'}
            </Button>
            {dotMsg !== '' && <p className={`text-body-sm ${dotOk ? 'text-on-success' : 'text-on-error'}`}>{dotMsg}</p>}
          </div>
        </div>
      </Card>

      <Card>
        <SectionHeader
          title="控制中心登录密码"
          subtitle={
            auth?.password_set
              ? '已设置登录密码。修改密码后所有已登录会话立即失效，需重新登录。'
              : '尚未设置登录密码，控制中心目前无需登录即可访问。设置后访问控制中心需先登录。'
          }
        />
        <div className="flex flex-col gap-4 p-5 pt-4">
          {auth?.password_set ? (
            <Field label="当前密码">
              <TextInput type="password" value={curPw} onChange={(e) => setCurPw(e.target.value)} autoComplete="current-password" />
            </Field>
          ) : null}
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field label="新密码" hint="至少 4 位">
              <TextInput type="password" value={newPw} onChange={(e) => setNewPw(e.target.value)} autoComplete="new-password" />
            </Field>
            <Field label="确认新密码">
              <TextInput type="password" value={confirmPw} onChange={(e) => setConfirmPw(e.target.value)} autoComplete="new-password" />
            </Field>
          </div>
          <p className="text-body-sm text-secondary">
            仅保存加盐哈希，服务端不保存明文密码；修改密码后所有已登录会话立即失效。
          </p>
          {pwMsg ? (
            <p className={`text-body-md ${pwOk ? 'text-on-success' : 'text-on-error'}`}>{pwMsg}</p>
          ) : null}
          <div>
            <Button variant="primary" disabled={pwSaving} onClick={() => void handleSavePassword()}>
              {pwSaving ? '保存中...' : '保存登录密码'}
            </Button>
          </div>
        </div>
      </Card>

      <Card>
        <SectionHeader title="自定义分流规则" subtitle="每行一个域名或 IP 段，保存后自动重载核心配置" />
        <div className="flex flex-col gap-4 p-5 pt-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field label="直连域名">
              <LinesTextArea
                rows={6} value={form.direct_domains} onChange={(lines) => set('direct_domains', lines)}
                placeholder="example.com"
              />
            </Field>
            <Field label="代理域名">
              <LinesTextArea
                rows={6} value={form.proxy_domains} onChange={(lines) => set('proxy_domains', lines)}
                placeholder="example.org"
              />
            </Field>
            <Field label="直连 IP 段">
              <LinesTextArea
                rows={6} value={form.direct_ips} onChange={(lines) => set('direct_ips', lines)}
                placeholder="10.0.0.0/8"
              />
            </Field>
            <Field label="代理 IP 段">
              <LinesTextArea
                rows={6} value={form.proxy_ips} onChange={(lines) => set('proxy_ips', lines)}
                placeholder="203.0.113.0/24"
              />
            </Field>
            <Field label="按设备直连（源 IP）" hint="每行一个设备 IP 或网段，如 NAS 填 10.10.10.102，该设备全部直连">
              <LinesTextArea
                rows={4} value={form.device_direct_ips ?? []} onChange={(lines) => set('device_direct_ips', lines)}
                placeholder="10.10.10.102"
              />
            </Field>
            <Field label="按设备代理（源 IP）" hint="每行一个设备 IP 或网段，如电视盒子，该设备全部走代理">
              <LinesTextArea
                rows={4} value={form.device_proxy_ips ?? []} onChange={(lines) => set('device_proxy_ips', lines)}
                placeholder="10.10.10.150"
              />
            </Field>
            <Field label="本地 hosts" hint="每行 域名=IP，如 nas.lan=10.10.10.102，局域网用名字访问设备">
              <LinesTextArea
                rows={4} value={form.hosts_entries ?? []} onChange={(lines) => set('hosts_entries', lines)}
                placeholder="nas.lan=10.10.10.102"
              />
            </Field>
            <Field label="远程规则集 (.srs)" hint="每行一个 .srs 地址，可加 |direct 或 |proxy（默认 proxy），如流媒体/AI 分流集；本地下载后生效，7 天自动更新">
              <LinesTextArea
                rows={4} value={form.remote_rule_sets ?? []} onChange={(lines) => set('remote_rule_sets', lines)}
                placeholder="https://example.com/geosite-netflix.srs|proxy"
              />
            </Field>
          </div>
          {saveMsg ? (
            <p className={`text-body-md ${saveOk ? 'text-on-success' : 'text-on-error'}`}>{saveMsg}</p>
          ) : null}
          <div>
            <Button variant="primary" disabled={saving} onClick={() => void handleSaveSettings()}>
              {saving ? '保存中...' : '保存并应用所有设置'}
            </Button>
          </div>
        </div>
      </Card>
    </div>
  );
}
