import type { SystemSettings } from '../../api/types';
import { Card, Field, SectionHeader, TextInput, Toggle } from '../../components/ui';
import { LinesTextArea, SettingsLoading, SettingsSaveBar, useSettingsForm } from './shared';

// 本页拥有的字段 (保存时只覆盖这些, 其余取服务器最新值, 见 shared.tsx)
const OWNED_KEYS: readonly (keyof SystemSettings)[] = [
  'ts_enabled',
  'ts_auth_key',
  'ts_hostname',
  'ts_advertise_routes',
  'ts_exit_node',
  'ts_control_url',
  'ts_advertise_exit_node',
  'ts_accept_routes',
];

// Tailscale: sing-box 内置 endpoint, 路由器自己做子网路由 / 出口节点
export function TailscaleSettingsPage(): JSX.Element {
  const { form, set, saving, saveMsg, saveOk, handleSave } = useSettingsForm(OWNED_KEYS);

  if (!form) return <SettingsLoading />;

  return (
    <div className="flex flex-col gap-5">
      <h1 className="text-headline-md text-ink">Tailscale</h1>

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

      <SettingsSaveBar label="保存并应用 Tailscale 设置" saving={saving} saveMsg={saveMsg} saveOk={saveOk} onSave={handleSave} />
    </div>
  );
}
