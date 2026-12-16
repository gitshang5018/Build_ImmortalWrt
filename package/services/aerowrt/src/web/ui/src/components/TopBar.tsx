import { useState } from 'react';
import { Link } from 'react-router-dom';
import type { RoutingMode, SystemSettings } from '../api/types';
import { apiGet } from '../api/client';
import { APP_SUBTITLE, APP_TITLE, ROUTING_MODE_LABELS, ROUTING_MODE_SHORT } from '../data/labels';
import { useApp } from '../state/appStore';
import { useTheme } from '../hooks/useTheme';
import { Badge, SegmentedControl } from './glass';
import { Button, Icon } from './ui';

interface TopBarProps {
  readonly onPingAll: () => void;
  readonly pinging: boolean;
  readonly onOpenSidebar: () => void;
}

// 顶部浮动玻璃控制栏：分流模式分段开关（走与分流设置页相同的保存逻辑：
// 先 GET 最新全量设置、只覆盖 routing_mode 再整包 POST）、核心/sidecar
// 状态徽标（sing-box 为真实运行状态；sidecar 为设置开关状态，如实标注）、
// 入站/端口信息（真实数据）、快捷按钮（更新全部订阅/全部测速/重启核心，
// 均接现有 API；后端无清 Fake-IP 接口，故不提供该按钮）。
export function TopBar({ onPingAll, pinging, onOpenSidebar }: TopBarProps): JSX.Element {
  const { status, settings, subscriptions, restartCore, saveSettings, updateSubscription } = useApp();
  const { mode, cycleTheme } = useTheme();
  const [restarting, setRestarting] = useState(false);
  const [routingBusy, setRoutingBusy] = useState(false);
  const [updatingSubs, setUpdatingSubs] = useState(false);
  const [notice, setNotice] = useState('');

  const coreRunning = status?.core_running ?? false;
  const routingMode: RoutingMode = settings?.routing_mode ?? status?.routing_mode ?? 'bypass_cn';
  const inboundMode = status?.inbound_mode === 'tproxy' ? 'tproxy' : 'tun';
  const tunStack = status?.tun_stack === 'system' || status?.tun_stack === 'gvisor' ? status.tun_stack : 'mixed';
  const inboundLabel = status ? (inboundMode === 'tproxy' ? 'TProxy (nft)' : `TUN (${tunStack})`) : '检测中…';
  const dnsLabel =
    settings?.dns_mode === 'smart'
      ? 'Smart DNS'
      : settings?.dns_mode === 'custom'
        ? '自定义 DNS'
        : `MosDNS :${status?.mosdns_port ?? settings?.mosdns_port ?? 5335}`;
  // sidecar 开关状态（与分流设置页一致：hy2 默认开、xray 默认关）
  const hy2Sidecar = settings ? settings.hy2_hysteria_core !== false : null;
  const xraySidecar = settings ? Boolean(settings.xray_core) : null;

  const flashNotice = (msg: string): void => {
    setNotice(msg);
    window.setTimeout(() => setNotice(''), 4000);
  };

  const handleRoutingChange = async (value: RoutingMode): Promise<void> => {
    if (value === routingMode || routingBusy) return;
    setRoutingBusy(true);
    try {
      const fresh = await apiGet<SystemSettings>('/api/settings');
      if (fresh && typeof fresh.routing_mode === 'string') {
        const ok = await saveSettings({ ...fresh, routing_mode: value });
        flashNotice(ok ? `已切换为${ROUTING_MODE_LABELS[value]}` : '分流模式保存失败');
      } else {
        flashNotice('分流模式保存失败');
      }
    } catch {
      flashNotice('分流模式保存失败');
    } finally {
      setRoutingBusy(false);
    }
  };

  const handleUpdateAllSubs = async (): Promise<void> => {
    if (subscriptions.length === 0 || updatingSubs) return;
    setUpdatingSubs(true);
    let okCount = 0;
    try {
      for (const sub of subscriptions) {
        const res = await updateSubscription(sub.url);
        if (res) okCount += 1;
      }
      flashNotice(`订阅更新完成：${okCount}/${subscriptions.length} 成功`);
    } catch {
      flashNotice(`订阅更新完成：${okCount}/${subscriptions.length} 成功`);
    } finally {
      setUpdatingSubs(false);
    }
  };

  const handleGatewayClick = async (): Promise<void> => {
    if (coreRunning) return;
    setRestarting(true);
    try {
      await restartCore();
    } finally {
      setRestarting(false);
    }
  };

  const handleRestart = async (): Promise<void> => {
    setRestarting(true);
    try {
      await restartCore();
    } finally {
      setRestarting(false);
    }
  };

  const themeLabel = mode === 'system' ? '自动' : mode === 'dark' ? '暗黑' : '浅色';

  return (
    <header className="glass-panel flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2.5 sm:px-4">
      {/* 移动端汉堡菜单（桌面端侧栏常驻，不需要） */}
      <button
        type="button"
        onClick={onOpenSidebar}
        aria-label="打开菜单"
        className="rounded-control p-2 text-secondary hover:bg-surface hover:text-ink md:hidden"
      >
        <Icon name="menu" className="h-5 w-5" />
      </button>

      <Link to="/" className="flex min-w-0 items-center gap-2.5">
        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-inner bg-gradient-to-br from-[#00E5FF] to-[#6366F1] text-label-lg font-semibold text-[#06080D] shadow-glow">
          AW
        </span>
        <span className="min-w-0 leading-tight">
          <span className="block truncate text-headline-sm text-ink">{APP_TITLE}</span>
          <span className="hidden text-label-sm text-secondary min-[1700px]:block">{APP_SUBTITLE}</span>
        </span>
      </Link>

      {/* 分流模式分段 pill 开关 */}
      <SegmentedControl
        ariaLabel="分流模式"
        options={ROUTING_MODE_SHORT.map((o) => ({ ...o, title: ROUTING_MODE_LABELS[o.value] }))}
        value={routingMode}
        disabled={routingBusy}
        onChange={(v) => void handleRoutingChange(v)}
      />

      {/* 核心状态徽标 */}
      <div className="flex min-w-0 items-center gap-1.5">
        <button
          type="button"
          onClick={() => void handleGatewayClick()}
          title={coreRunning ? `sing-box ${status?.core_version ?? ''} 运行中` : '点击尝试启动 / 重启 Sing-box 核心进程'}
          className={coreRunning ? undefined : 'cursor-pointer'}
        >
          <Badge tone={coreRunning ? 'success' : 'error'} pulse={coreRunning} mono>
            {restarting ? '启动内核中...' : coreRunning ? `sing-box 运行中` : '内核未运行'}
          </Badge>
        </button>
        {hy2Sidecar !== null ? (
          <span className="hidden lg:inline-flex">
            <Badge
              tone={hy2Sidecar ? 'success' : 'neutral'}
              mono
              title={hy2Sidecar ? 'HY2 节点走 hysteria 官方核心（分流设置开关已开）' : 'HY2 走 sing-box 内置（分流设置开关已关）'}
            >
              hysteria {hy2Sidecar ? '已启用' : '未启用'}
            </Badge>
          </span>
        ) : null}
        {xraySidecar !== null ? (
          <span className="hidden lg:inline-flex">
            <Badge
              tone={xraySidecar ? 'success' : 'neutral'}
              mono
              title={xraySidecar ? 'VLESS 等节点走 xray 核心（分流设置开关已开，xhttp 强制走 xray）' : 'xray 核心开关已关（xhttp 节点仍强制走 xray）'}
            >
              xray {xraySidecar ? '已启用' : '未启用'}
            </Badge>
          </span>
        ) : null}
      </div>

      {/* 入站模式 / 端口信息（真实数据） */}
      <span className="hidden items-center gap-2 font-mono text-mono-sm text-secondary min-[1700px]:inline-flex">
        <span>入站 {inboundLabel}</span>
        <span aria-hidden="true">·</span>
        <span>DNS {dnsLabel}</span>
        {settings?.http_port ? (
          <>
            <span aria-hidden="true">·</span>
            <span>控制台 :{settings.http_port}</span>
          </>
        ) : null}
      </span>

      {notice ? <span className="text-body-sm text-on-accent-soft">{notice}</span> : null}

      <div className="ml-auto flex shrink-0 items-center gap-1.5 sm:gap-2">
        <Button
          variant="secondary"
          size="sm"
          onClick={() => void handleUpdateAllSubs()}
          disabled={updatingSubs || subscriptions.length === 0}
          title={subscriptions.length === 0 ? '暂无订阅源' : `同步更新全部 ${subscriptions.length} 个订阅`}
          className="px-2 sm:px-3"
        >
          <Icon name="package" className="h-4 w-4" />
          <span className="hidden lg:inline">{updatingSubs ? '更新订阅中...' : '更新订阅'}</span>
        </Button>
        <Button variant="secondary" size="sm" onClick={onPingAll} disabled={pinging} className="px-2 sm:px-3">
          <Icon name="bolt" className="h-4 w-4" />
          <span className="hidden lg:inline">{pinging ? '真延迟测速中...' : '全部测速'}</span>
        </Button>
        <Button variant="secondary" size="sm" onClick={() => void handleRestart()} disabled={restarting} className="px-2 sm:px-3">
          <Icon name="refresh" className="h-4 w-4" />
          <span className="hidden lg:inline">重启核心</span>
        </Button>
        <Button variant="ghost" size="sm" onClick={cycleTheme} title="切换主题：自动 / 暗黑 / 浅色" className="px-2 sm:px-3">
          <Icon name={mode === 'dark' ? 'moon' : 'sun'} className="h-4 w-4" />
          <span className="hidden md:inline">{themeLabel}</span>
        </Button>
      </div>
    </header>
  );
}
