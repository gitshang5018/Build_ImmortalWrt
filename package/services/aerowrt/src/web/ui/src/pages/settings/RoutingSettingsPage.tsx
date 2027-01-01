import type { RoutingMode, StrategyMode, SystemSettings } from '../../api/types';
import { AUTO_UPDATE_OPTIONS, ROUTING_MODE_OPTIONS, STRATEGY_MODE_OPTIONS, URLTEST_INTERVAL_OPTIONS } from '../../data/labels';
import { Card, Field, SectionHeader, SelectInput, TextInput } from '../../components/ui';
import { Badge } from '../../components/glass';
import { SettingsLoading, SettingsSaveBar, ToggleBox, ToggleRow, useSettingsForm } from './shared';

// 本页拥有的字段 (保存时只覆盖这些, 其余取服务器最新值, 见 shared.tsx)
const OWNED_KEYS: readonly (keyof SystemSettings)[] = [
  'routing_mode',
  'inbound_mode',
  'tun_stack',
  'tun_mtu',
  'strategy_mode',
  'test_url',
  'urltest_interval_mins',
  'auto_update_sub_hours',
  'xray_core',
  'sidecar_fallback',
];

// 分流设置: 分流模式、入站模式、TUN 协议栈/MTU、出站策略、sidecar 回退开关 (内核级 CN 绕过常开, 仅状态展示; 默认 fork 内核原生承载全部节点)
// (测速地址/自动测速间隔/订阅自动更新与出站策略相关, 一并放在本页)
export function RoutingSettingsPage(): JSX.Element {
  const { form, set, saving, saveMsg, saveOk, handleSave } = useSettingsForm(OWNED_KEYS);

  if (!form) return <SettingsLoading />;

  return (
    <div className="flex flex-col gap-5">
      <h1 className="text-headline-md text-ink">分流设置</h1>

      <Card>
        <SectionHeader title="分流与入站" subtitle="分流模式立即生效，保存后自动重载核心配置" />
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
          </div>

          <ToggleBox>
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-body-md text-ink">内核级 CN 绕过（NSS 硬件加速）</p>
                <p className="text-body-sm text-secondary">
                  中国 IP 流量在内核层直接走主路由、不进 TUN，国内直连可被 NSS/ECM 硬件加速，大幅降低 CPU 占用；仅 bypass_cn 分流模式生效。代理流量不受影响；自定义「代理 IP」若落在国内段内将不再走代理
                </p>
              </div>
              <Badge tone="success">常开</Badge>
            </div>
            <ToggleRow
              title="sidecar 回退模式（三核）"
              description="默认关闭：xhttp、tsubasa、HY2 全部由 sing-box fork 内核原生承载，只跑一个代理进程。开启后回退旧三核：xhttp/HY2 走 xray 进程、tsubasa 走 yamabiko 进程（需系统已装 xray-core 与 yamabiko）。原生异常时开启回退"
              checked={Boolean(form.sidecar_fallback)}
              onChange={(v) => set('sidecar_fallback', v)}
              label="sidecar 回退模式（三核）"
            />
            <ToggleRow
              title="VLESS 等节点走 xray 核心（仅回退模式）"
              description="仅 sidecar 回退模式生效：开启后 VLESS/VMess/Trojan 节点由 xray 进程承载；回退模式下 xhttp 与 HY2 无论此开关都强制走 xray。默认关闭"
              checked={Boolean(form.sidecar_fallback) && Boolean(form.xray_core)}
              disabled={!form.sidecar_fallback}
              onChange={(v) => set('xray_core', v)}
              label="VLESS 等节点走 xray 核心（仅回退模式）"
            />
          </ToggleBox>
        </div>
      </Card>

      <Card>
        <SectionHeader title="测速与订阅更新" subtitle="自动优选测速与订阅自动同步的周期" />
        <div className="grid grid-cols-1 gap-4 p-5 pt-4 md:grid-cols-2">
          <Field label="测速地址">
            <TextInput
              value={form.test_url}
              onChange={(e) => set('test_url', e.target.value)}
              placeholder="https://cp.cloudflare.com/generate_204"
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
        </div>
      </Card>

      <SettingsSaveBar label="保存并应用分流设置" saving={saving} saveMsg={saveMsg} saveOk={saveOk} onSave={handleSave} />
    </div>
  );
}
