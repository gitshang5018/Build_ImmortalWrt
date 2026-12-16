import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ROUTING_MODE_OPTIONS, STRATEGY_MODE_OPTIONS } from '../data/labels';
import { useApp } from '../state/appStore';
import { fmtBytes, useConnections } from '../hooks/useConnections';
import { Badge, GlassCard, LatencyBadge, NodeCard, ProtocolBadge, TrafficChart } from '../components/glass';
import { LogConsole } from '../components/LogConsole';
import { Button, Card, Icon, SectionHeader } from '../components/ui';

// 总览仪表盘：三列 Bento 遥测条（当前出站 / 实时流量曲线 / DNS 与规则摘要，
// 全部真实接口数据）+ 常用出站节点（最多 12 张玻璃卡）+ 迷你日志控制台
export function DashboardPage(): JSX.Element {
  const { status, nodes, subscriptions, settings, logs, activeNodeId, switchNode } = useApp();
  const [switchingId, setSwitchingId] = useState('');
  const { data: connData, speed, history } = useConnections(3000);

  const activeNode = nodes.find((n) => n.id === activeNodeId);
  const routingLabel =
    ROUTING_MODE_OPTIONS.find((o) => o.value === settings?.routing_mode)?.label ?? settings?.routing_mode ?? '—';
  const strategyLabel =
    STRATEGY_MODE_OPTIONS.find((o) => o.value === settings?.strategy_mode)?.label ?? settings?.strategy_mode ?? '—';
  const dnsMode = settings?.dns_mode ?? 'mosdns';
  const dnsLabel = dnsMode === 'mosdns' ? 'MosDNS' : dnsMode === 'smart' ? 'Smart DNS' : '自定义 DNS';
  // Fake-IP 仅 smart/custom 生效，MosDNS 模式下与真实 IP 分流互斥（如实标注）
  const fakeIpLabel = !settings
    ? '—'
    : dnsMode === 'mosdns'
      ? '不生效（MosDNS 真实 IP 分流）'
      : settings.fake_ip
        ? '已开启（198.18.0.0/15）'
        : '已关闭';

  const handleSwitch = async (id: string): Promise<void> => {
    setSwitchingId(id);
    try {
      await switchNode(id);
    } finally {
      setSwitchingId('');
    }
  };

  const quickNodes = nodes.slice(0, 12);

  return (
    <div className="flex flex-col gap-4">
      {/* Bento 遥测条 */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        {/* 当前出站节点 */}
        <GlassCard className="flex flex-col gap-2 p-5">
          <div className="flex items-start justify-between gap-2">
            <p className="text-label-md text-secondary">当前出站节点</p>
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-inner bg-accent-soft text-on-accent-soft">
              <Icon name="globe" className="h-4 w-4" />
            </span>
          </div>
          <p className="truncate text-headline-sm text-ink" title={activeNode?.tag ?? '未选择节点'}>
            {activeNode?.tag ?? '未选择节点'}
          </p>
          {activeNode ? (
            <>
              <div className="flex flex-wrap items-center gap-1.5">
                <ProtocolBadge protocol={activeNode.protocol} />
                <LatencyBadge delayMs={activeNode.delay_ms ?? 0} />
                <Badge tone={status?.core_running ? 'success' : 'error'} pulse={Boolean(status?.core_running)}>
                  {status?.core_running ? '核心运行中' : '核心未运行'}
                </Badge>
              </div>
              <p className="truncate font-mono text-mono-sm text-secondary" title={`${activeNode.server}:${activeNode.port}`}>
                {activeNode.server}:{activeNode.port}
              </p>
            </>
          ) : (
            <div>
              <Badge tone="neutral">未选择</Badge>
            </div>
          )}
          <p className="mt-auto truncate text-body-sm text-secondary" title={strategyLabel}>
            出站策略：{settings?.strategy_mode === 'urltest' ? '自动优选最低延迟' : settings?.strategy_mode === 'manual' ? '手动指定主节点' : strategyLabel}
          </p>
        </GlassCard>

        {/* 实时流量 */}
        <GlassCard className="flex flex-col gap-2 p-5">
          <div className="flex items-start justify-between gap-2">
            <p className="text-label-md text-secondary">实时流量</p>
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-inner bg-accent-soft text-on-accent-soft">
              <Icon name="activity" className="h-4 w-4" />
            </span>
          </div>
          {connData?.success ? (
            <>
              <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 font-mono">
                <span className="text-body-md text-on-accent-soft">↓ {fmtBytes(speed.down)}/s</span>
                <span className="text-body-md text-[#4338CA] dark:text-[#A5B4FC]">↑ {fmtBytes(speed.up)}/s</span>
                <span className="text-mono-sm text-secondary">连接 {connData.total}</span>
              </div>
              <TrafficChart history={history} className="h-[72px]" />
              <p className="mt-auto font-mono text-mono-sm text-secondary">
                累计 ↓ {fmtBytes(connData.download_total)} · ↑ {fmtBytes(connData.upload_total)}
              </p>
            </>
          ) : (
            <>
              <p className="text-body-md text-secondary">{connData?.error ?? '加载中...'}</p>
              <p className="mt-auto text-body-sm text-tertiary">内核未运行时无流量数据</p>
            </>
          )}
        </GlassCard>

        {/* DNS / 规则摘要 */}
        <GlassCard className="flex flex-col gap-2 p-5">
          <div className="flex items-start justify-between gap-2">
            <p className="text-label-md text-secondary">DNS / 规则摘要</p>
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-inner bg-accent-soft text-on-accent-soft">
              <Icon name="server" className="h-4 w-4" />
            </span>
          </div>
          <p className="truncate font-mono text-mono-md text-ink">
            {dnsMode === 'mosdns' ? `MosDNS 127.0.0.1:${status?.mosdns_port ?? 5335}` : dnsMode === 'smart' ? 'Smart DNS（内置分流）' : '自定义 DNS'}
          </p>
          <dl className="flex flex-col gap-1.5 text-body-sm">
            <div className="flex items-center justify-between gap-2">
              <dt className="text-secondary">分流模式</dt>
              <dd className="truncate text-ink" title={routingLabel}>{routingLabel}</dd>
            </div>
            <div className="flex items-center justify-between gap-2">
              <dt className="text-secondary">Fake-IP</dt>
              <dd className="text-ink">{fakeIpLabel}</dd>
            </div>
            <div className="flex items-center justify-between gap-2">
              <dt className="text-secondary">广告拦截</dt>
              <dd className="text-ink">{settings ? (settings.adblock ? '已开启' : '已关闭') : '—'}</dd>
            </div>
            <div className="flex items-center justify-between gap-2">
              <dt className="text-secondary">DNS 转发（劫持）</dt>
              <dd className="text-ink">{settings ? (settings.dns_hijack ? '已开启' : '已关闭') : '—'}</dd>
            </div>
          </dl>
          <div className="mt-auto flex flex-wrap gap-1.5">
            <Badge tone="accent">{dnsLabel}</Badge>
            <Badge tone="neutral" mono>{nodes.length} 个节点</Badge>
            <Badge tone="neutral" mono>{subscriptions.length} 个订阅</Badge>
          </div>
        </GlassCard>
      </div>

      <Card>
        <SectionHeader title="常用出站节点" subtitle="点击卡片即切换当前出站节点" />
        {quickNodes.length === 0 ? (
          <p className="px-5 pb-5 pt-1 text-body-md text-secondary">暂无节点，请先导入订阅或手动添加节点。</p>
        ) : (
          <div className="grid grid-cols-1 gap-3 p-5 pt-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
            {quickNodes.map((n) => (
              <NodeCard
                key={n.id}
                node={n}
                active={n.id === activeNodeId}
                busy={switchingId === n.id}
                onSelect={() => void handleSwitch(n.id)}
              />
            ))}
          </div>
        )}
      </Card>

      <Card>
        <SectionHeader
          title="实时日志"
          actions={
            <Link to="/logs">
              <Button variant="ghost" size="sm">
                查看完整日志
              </Button>
            </Link>
          }
        />
        <div className="p-5 pt-4">
          <LogConsole lines={logs} className="h-[120px]" />
        </div>
      </Card>
    </div>
  );
}
