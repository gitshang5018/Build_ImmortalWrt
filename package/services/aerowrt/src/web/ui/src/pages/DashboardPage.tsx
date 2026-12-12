import { useState } from 'react';
import { Link } from 'react-router-dom';
import { PROTOCOL_LABELS, ROUTING_MODE_OPTIONS } from '../data/labels';
import { useApp } from '../state/appStore';
import { LogConsole } from '../components/LogConsole';
import { ConnectionsPanel } from '../components/ConnectionsPanel';
import { Button, Card, DelayBadge, Icon, SectionHeader, StatusPill } from '../components/ui';

// 总览仪表盘：4 张状态卡 + 常用出站节点（最多 12 张卡片）+ 迷你日志控制台
export function DashboardPage(): JSX.Element {
  const { status, nodes, subscriptions, settings, logs, activeNodeId, switchNode } = useApp();
  const [switchingId, setSwitchingId] = useState('');

  const activeNode = nodes.find((n) => n.id === activeNodeId);
  const routingLabel =
    ROUTING_MODE_OPTIONS.find((o) => o.value === settings?.routing_mode)?.label ?? settings?.routing_mode ?? '—';
  const dnsMode = settings?.dns_mode ?? 'mosdns';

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
    <div className="flex flex-col gap-5">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Card className="p-5">
          <div className="flex items-start justify-between gap-2">
            <p className="text-label-md text-secondary">当前出站节点</p>
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-inner bg-accent-soft text-on-accent-soft">
              <Icon name="globe" className="h-4 w-4" />
            </span>
          </div>
          <p className="mt-2 truncate text-headline-sm text-ink" title={activeNode?.tag ?? '未选择节点'}>
            {activeNode?.tag ?? '未选择节点'}
          </p>
          <div className="mt-2">
            {activeNode ? (
              <DelayBadge delayMs={activeNode.delay_ms ?? 0} />
            ) : (
              <StatusPill tone="neutral">未选择</StatusPill>
            )}
          </div>
        </Card>
        <Card className="p-5">
          <div className="flex items-start justify-between gap-2">
            <p className="text-label-md text-secondary">分流模式</p>
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-inner bg-accent-soft text-on-accent-soft">
              <Icon name="puzzle" className="h-4 w-4" />
            </span>
          </div>
          <p className="mt-2 text-headline-sm text-ink">{routingLabel}</p>
          <div className="mt-2">
            <StatusPill tone="accent">{dnsMode === 'mosdns' ? 'MosDNS' : dnsMode === 'smart' ? 'Smart DNS' : '自定义 DNS'}</StatusPill>
          </div>
        </Card>
        <Card className="p-5">
          <div className="flex items-start justify-between gap-2">
            <p className="text-label-md text-secondary">节点总数</p>
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-inner bg-accent-soft text-on-accent-soft">
              <Icon name="package" className="h-4 w-4" />
            </span>
          </div>
          <p className="mt-2 text-headline-sm text-ink">
            {nodes.length} <span className="text-body-md text-secondary">个</span>
          </p>
          <p className="mt-2 text-body-sm text-secondary">已保存 {subscriptions.length} 个订阅</p>
        </Card>
        <Card className="p-5">
          <div className="flex items-start justify-between gap-2">
            <p className="text-label-md text-secondary">DNS 服务</p>
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-inner bg-accent-soft text-on-accent-soft">
              <Icon name="bolt" className="h-4 w-4" />
            </span>
          </div>
          <p className="mt-2 truncate font-mono text-mono-md text-ink">{dnsMode === 'mosdns' ? `MosDNS 127.0.0.1:${status?.mosdns_port ?? 5335}` : dnsMode === 'smart' ? 'Smart DNS（内置分流）' : '自定义 DNS'}</p>
          <div className="mt-2">
            <StatusPill tone="success">防污染已生效</StatusPill>
          </div>
        </Card>
      </div>

      <Card>
        <SectionHeader title="常用出站节点" subtitle="点击卡片即切换当前出站节点" />
        {quickNodes.length === 0 ? (
          <p className="px-5 pb-5 pt-1 text-body-md text-secondary">暂无节点，请先导入订阅或手动添加节点。</p>
        ) : (
          <div className="grid grid-cols-1 gap-3 p-5 pt-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
            {quickNodes.map((n) => {
              const isActive = n.id === activeNodeId;
              return (
                <button
                  key={n.id}
                  type="button"
                  onClick={() => void handleSwitch(n.id)}
                  disabled={switchingId === n.id}
                  className={`rounded-inner border p-3 text-left transition-all hover:-translate-y-px hover:shadow-card ${
                    isActive
                      ? 'border-accent bg-accent-soft'
                      : 'border-hairline bg-surface hover:border-accent hover:bg-surface-high'
                  }`}
                >
                  <span className="block truncate text-label-lg font-medium text-ink" title={n.tag}>
                    {n.tag}
                  </span>
                  <span className="mt-0.5 block font-mono text-mono-sm text-secondary">
                    {PROTOCOL_LABELS[n.protocol] ?? n.protocol} · {n.server}:{n.port}
                  </span>
                  <span className="mt-2 block">
                    <DelayBadge delayMs={n.delay_ms ?? 0} />
                  </span>
                </button>
              );
            })}
          </div>
        )}
      </Card>

      <ConnectionsPanel />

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
