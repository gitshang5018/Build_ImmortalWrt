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
  'hy2_hysteria_core',
  'xray_core',
];

// 分流设置: 分流模式、入站模式、TUN 协议栈/MTU、出站策略、HY2/xray 核心开关 (内核级 CN 绕过常开, 仅状态展示)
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
              title="HY2 节点走 hysteria 官方核心"
              description="sing-box 内置 HY2 在部分线路上速度远不如 hysteria 官方核心；开启后 HY2 节点由 hysteria 进程承载（需系统已装 hysteria，如 PassWall 自带），未装时自动回退内置。默认开启"
              checked={form.hy2_hysteria_core !== false}
              onChange={(v) => set('hy2_hysteria_core', v)}
              label="HY2 走 hysteria 核心"
            />
            <ToggleRow
              title="VLESS 等节点走 xray 核心"
              description="开启后 VLESS/VMess/Trojan 节点由 xray 进程承载（需系统已装 xray-core）；xhttp 节点 sing-box 不支持，无论开关都强制走 xray，未装 xray 时 xhttp 节点不可用。默认关闭"
              checked={Boolean(form.xray_core)}
              onChange={(v) => set('xray_core', v)}
              label="VLESS 等节点走 xray 核心"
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
        </div>
      </Card>

      <SettingsSaveBar label="保存并应用分流设置" saving={saving} saveMsg={saveMsg} saveOk={saveOk} onSave={handleSave} />
    </div>
  );
}
