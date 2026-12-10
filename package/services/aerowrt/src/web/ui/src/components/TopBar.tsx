import { useState } from 'react';
import { Link } from 'react-router-dom';
import { APP_SUBTITLE, APP_TITLE } from '../data/labels';
import { useApp } from '../state/appStore';
import { useTheme } from '../hooks/useTheme';
import { Button, Icon, StatusPill } from './ui';

interface TopBarProps {
  readonly onPingAll: () => void;
  readonly pinging: boolean;
}

export function TopBar({ onPingAll, pinging }: TopBarProps): JSX.Element {
  const { status, restartCore } = useApp();
  const { mode, cycleTheme } = useTheme();
  const [restarting, setRestarting] = useState(false);

  const coreRunning = status?.core_running ?? false;
  const gatewayLabel = coreRunning ? '透明网关：运行中 (Sing-box)' : '内核未运行 (点击启动)';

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
    <header className="flex h-16 shrink-0 items-center gap-4 border-b border-hairline bg-card px-6">
      <Link to="/" className="flex items-center gap-3">
        <span className="flex h-9 w-9 items-center justify-center rounded-inner bg-accent-soft text-label-lg font-semibold text-on-accent-soft">
          AW
        </span>
        <span className="leading-tight">
          <span className="block text-headline-sm text-ink">{APP_TITLE}</span>
          <span className="block text-label-sm text-secondary">{APP_SUBTITLE}</span>
        </span>
      </Link>

      <div className="ml-2 flex items-center gap-2">
        <button
          type="button"
          onClick={() => void handleGatewayClick()}
          title={coreRunning ? undefined : '点击尝试启动 / 重启 Sing-box 核心进程'}
          className={coreRunning ? undefined : 'cursor-pointer'}
        >
          <StatusPill tone={coreRunning ? 'success' : 'error'} pulse={coreRunning}>
            {restarting ? '启动内核中...' : gatewayLabel}
          </StatusPill>
        </button>
        <span className="hidden items-center rounded-full bg-neutral-bg px-2.5 py-0.5 font-mono text-mono-sm text-on-neutral md:inline-flex">
          DNS: MosDNS ({status?.mosdns_port ?? 5335})
        </span>
      </div>

      <div className="ml-auto flex items-center gap-2">
        <Button variant="secondary" size="sm" onClick={onPingAll} disabled={pinging}>
          <Icon name="bolt" className="h-4 w-4" />
          {pinging ? '真延迟测速中...' : '批量真延迟测速'}
        </Button>
        <Button variant="secondary" size="sm" onClick={() => void handleRestart()} disabled={restarting}>
          <Icon name="refresh" className="h-4 w-4" />
          重启核心
        </Button>
        <Button variant="ghost" size="sm" onClick={cycleTheme} title="切换主题：自动 / 暗黑 / 浅色">
          <Icon name={mode === 'dark' ? 'moon' : 'sun'} className="h-4 w-4" />
          {themeLabel}
        </Button>
      </div>
    </header>
  );
}
