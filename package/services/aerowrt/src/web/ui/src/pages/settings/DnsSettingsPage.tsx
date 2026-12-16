import type { DnsMode, SystemSettings } from '../../api/types';
import { DNS_MODE_OPTIONS } from '../../data/labels';
import { Card, Field, SectionHeader, SelectInput, TextInput } from '../../components/ui';
import { LinesTextArea, SettingsLoading, SettingsSaveBar, ToggleBox, ToggleRow, useSettingsForm } from './shared';

// 本页拥有的字段 (保存时只覆盖这些, 其余取服务器最新值, 见 shared.tsx)
const OWNED_KEYS: readonly (keyof SystemSettings)[] = [
  'dns_mode',
  'mosdns_port',
  'custom_dns_servers',
  'adg_port',
  'dot_port',
  'dns_optimistic_cache',
  'fake_ip',
  'dns_hijack',
  'block_type65',
  'block_doh',
  'block_dot',
];

// DNS 设置: DNS 解析模式、上游 DNS、MosDNS 端口、Fake-IP、乐观缓存、DNS 劫持、
// AdGuard/DoT 入口端口、Type65/DoH/DoT 拦截
export function DnsSettingsPage(): JSX.Element {
  const { form, set, saving, saveMsg, saveOk, handleSave } = useSettingsForm(OWNED_KEYS);

  if (!form) return <SettingsLoading />;

  // 乐观缓存与 Fake-IP 仅在 smart/custom 模式生效；MosDNS 模式下灰显（值仍保存，切换回 smart/custom 后生效）
  const dnsOptDisabled = form.dns_mode === 'mosdns';

  return (
    <div className="flex flex-col gap-5">
      <h1 className="text-headline-md text-ink">DNS 设置</h1>

      <Card>
        <SectionHeader title="DNS 解析" subtitle="DNS 模式立即生效，保存后自动重载核心配置" />
        <div className="flex flex-col gap-4 p-5 pt-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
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
          </div>

          {form.dns_mode === 'custom' ? (
            <Field label="自定义上游 DNS 服务器（每行一个）">
              <LinesTextArea
                rows={4} value={form.custom_dns_servers} onChange={(lines) => set('custom_dns_servers', lines)}
                placeholder="https://dns.google/dns-query&#10;tls://1.1.1.1"
              />
            </Field>
          ) : null}

          <ToggleBox>
            <ToggleRow
              title="乐观 DNS 缓存"
              description="过期缓存先返回、后台刷新；仅 smart / custom 模式生效"
              checked={Boolean(form.dns_optimistic_cache)}
              disabled={dnsOptDisabled}
              onChange={(v) => set('dns_optimistic_cache', v)}
              label="乐观 DNS 缓存"
            />
            <ToggleRow
              title="Fake-IP"
              description="为域名分配 198.18.0.0/15 假 IP；仅 smart / custom 模式生效，与 MosDNS 真实 IP 分流互斥"
              checked={Boolean(form.fake_ip)}
              disabled={dnsOptDisabled}
              onChange={(v) => set('fake_ip', v)}
              label="Fake-IP"
            />
            <ToggleRow
              title="DNS 转发（DNS 劫持）"
              description="dnsmasq 把本地查询转发到 AeroWrt，强制所有本地 DNS 走 AeroWrt；MosDNS 模式下可选，与 MosDNS 共存；Smart/自定义模式（或 MosDNS 未运行）时自动强制开启，防止 dnsmasq 仍指向已关闭的 MosDNS 导致断网"
              checked={Boolean(form.dns_hijack)}
              onChange={(v) => set('dns_hijack', v)}
              label="DNS 转发（DNS 劫持）"
            />
            <ToggleRow
              title="禁用 HTTPS 记录 (Type 65)"
              description="DNS 层直接拒绝 HTTPS/SVCB 查询，客户端回退到 A/AAAA；同时阻断 ECH 配置发现"
              checked={Boolean(form.block_type65)}
              onChange={(v) => set('block_type65', v)}
              label="禁用 HTTPS 记录 (Type 65)"
            />
            <ToggleRow
              title="拦截 DoH 端点"
              description="内置知名公共 DoH 服务商域名，DNS 层 + 路由层 (SNI) 同时拦截，迫使客户端走路由器 DNS；自定义域名可用广告拦截的自定义域名补充"
              checked={Boolean(form.block_doh)}
              onChange={(v) => set('block_doh', v)}
              label="拦截 DoH 端点"
            />
            <ToggleRow
              title="拦截 DoT (853 端口)"
              description="拒绝所有发往 853 端口的连接，迫使客户端回落到明文 DNS；Android 私人 DNS 等自建 DoT 会失效"
              checked={Boolean(form.block_dot)}
              onChange={(v) => set('block_dot', v)}
              label="拦截 DoT (853 端口)"
            />
          </ToggleBox>
        </div>
      </Card>

      <SettingsSaveBar label="保存并应用 DNS 设置" saving={saving} saveMsg={saveMsg} saveOk={saveOk} onSave={handleSave} />
    </div>
  );
}
