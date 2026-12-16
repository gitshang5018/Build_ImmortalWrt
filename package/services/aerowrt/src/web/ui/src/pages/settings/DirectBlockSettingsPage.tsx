import type { SystemSettings } from '../../api/types';
import { Card, Field, SectionHeader, TextInput } from '../../components/ui';
import { LinesTextArea, SettingsLoading, SettingsSaveBar, ToggleBox, ToggleRow, useSettingsForm } from './shared';

// 本页拥有的字段 (保存时只覆盖这些, 其余取服务器最新值, 见 shared.tsx)
const OWNED_KEYS: readonly (keyof SystemSettings)[] = [
  'direct_domains',
  'proxy_domains',
  'direct_ips',
  'proxy_ips',
  'device_direct_ips',
  'device_proxy_ips',
  'hosts_entries',
  'remote_rule_sets',
  'local_service_ports',
  'adblock',
  'adblock_sources',
  'adblock_custom_domains',
  'bt_direct',
  'quic_reject',
  'proxy_ipv6',
];

// 直连与拦截: 自定义直连域名/IP 段/按设备直连、本机服务端口、广告拦截、自定义拦截域名、
// BT 直连、拒绝 QUIC、IPv4 优先 (代理域名/IP 段、按设备代理、本地 hosts、远程规则集与
// 自定义分流规则同卡, 一并放在本页)
export function DirectBlockSettingsPage(): JSX.Element {
  const { form, set, saving, saveMsg, saveOk, handleSave } = useSettingsForm(OWNED_KEYS);

  if (!form) return <SettingsLoading />;

  return (
    <div className="flex flex-col gap-5">
      <h1 className="text-headline-md text-ink">直连与拦截</h1>

      <Card>
        <SectionHeader title="自定义分流规则" subtitle="每行一个域名或 IP 段，保存后自动重载核心配置" />
        <div className="grid grid-cols-1 gap-4 p-5 pt-4 md:grid-cols-2">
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
      </Card>

      <Card>
        <SectionHeader title="本机服务与拦截" subtitle="本机服务端口直连与各类拦截开关，保存后自动重载核心配置" />
        <div className="flex flex-col gap-4 p-5 pt-4">
          <Field label="本机服务端口" hint="本机监听端口、端口转发的服务端口都会自动直连，这里只需填服务还没启动、当时没监听的端口，逗号分隔，如 8080,8443。22/80/443 与控制台端口已默认直连。">
            <TextInput
              value={form.local_service_ports}
              onChange={(e) => set('local_service_ports', e.target.value)}
              placeholder="如 8080,8443，一般留空"
            />
          </Field>

          <ToggleBox>
            <ToggleRow
              title="广告拦截"
              description="DNS 层 + 路由层拦截广告域名；所有 DNS 模式均可用"
              checked={Boolean(form.adblock)}
              onChange={(v) => set('adblock', v)}
              label="广告拦截"
            >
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
            </ToggleRow>
            <ToggleRow
              title="BT 协议直连"
              description="识别 BitTorrent 流量并直连，不占代理带宽（加密 BT 可能识别不到）"
              checked={Boolean(form.bt_direct)}
              onChange={(v) => set('bt_direct', v)}
              label="BT 协议直连"
            />
            <ToggleRow
              title="拒绝 QUIC（回落 TCP）"
              description="拒绝 QUIC/HTTP3，迫使浏览器回落 TCP，域名分流更准；个别站点可能变慢"
              checked={Boolean(form.quic_reject)}
              onChange={(v) => set('quic_reject', v)}
              label="拒绝 QUIC"
            />
            <ToggleRow
              title="IPv4 优先访问"
              description="境外域名有 IPv4 时不返回 IPv6，避免 IPv6 路径不稳导致加载中断；只有 IPv6 的站点照常可访问，国内域名不受影响。需开启 Fake-IP（MosDNS 模式自动生效）。默认开启"
              checked={!form.proxy_ipv6}
              onChange={(v) => set('proxy_ipv6', !v)}
              label="IPv4 优先访问"
            />
          </ToggleBox>
        </div>
      </Card>

      <SettingsSaveBar label="保存并应用直连与拦截设置" saving={saving} saveMsg={saveMsg} saveOk={saveOk} onSave={handleSave} />
    </div>
  );
}
