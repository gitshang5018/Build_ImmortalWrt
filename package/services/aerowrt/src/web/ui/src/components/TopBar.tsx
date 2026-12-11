import { useState } from 'react';
import { Link } from 'react-router-dom';
import { APP_SUBTITLE, APP_TITLE } from '../data/labels';
import { useApp } from '../state/appStore';
import { useTheme } from '../hooks/useTheme';
import { Button, Icon, StatusPill } from './ui';

interface TopBarProps {
  readonly onPingAll: () => void;
  readonly pinging: boolean;
  readonly onOpenSidebar: () => void;
}

export function TopBar({ onPingAll, pinging, onOpenSidebar }: TopBarProps): JSX.Element {
  const { status, settings, restartCore } = useApp();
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
    <header className="flex h-14 shrink-0 items-center gap-2 border-b border-hairline bg-card px-3 sm:h-16 sm:gap-4 sm:px-6">
      {/* 移动端汉堡菜单（桌面端侧栏常驻，不需要） */}
      <button
        type="button"
        onClick={onOpenSidebar}
        aria-label="打开菜单"
        className="rounded-control p-2 text-secondary hover:bg-surface hover:text-ink md:hidden"
      >
        <Icon name="menu" className="h-5 w-5" />
      </button>

      <Link to="/" className="flex min-w-0 items-center gap-2.5 sm:gap-3">
        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-inner bg-gradient-to-br from-accent to-[#0ea5e9] text-label-lg font-semibold text-white shadow-sm">
          AW
        </span>
        <span className="min-w-0 leading-tight">
          <span className="block truncate text-headline-sm text-ink">{APP_TITLE}</span>
          <span className="hidden text-label-sm text-secondary sm:block">{APP_SUBTITLE}</span>
        </span>
      </Link>

      <div className="ml-1 flex min-w-0 items-center gap-2 sm:ml-2">
        <button
          type="button"
          onClick={() => void handleGatewayClick()}
          title={coreRunning ? undefined : '点击尝试启动 / 重启 Sing-box 核心进程'}
          className={coreRunning ? undefined : 'cursor-pointer'}
        >
          <StatusPill tone={coreRunning ? 'success' : 'error'} pulse={coreRunning}>
            {restarting ? (
              '启动内核中...'
            ) : (
              <>
                <span className="hidden sm:inline">{gatewayLabel}</span>
                <span className="sm:hidden">{coreRunning ? '运行中' : '未运行'}</span>
              </>
            )}
          </StatusPill>
        </button>
        <span className="hidden items-center rounded-full bg-neutral-bg px-2.5 py-0.5 font-mono text-mono-sm text-on-neutral lg:inline-flex">
          DNS: {settings?.dns_mode === 'smart' ? 'Smart DNS' : settings?.dns_mode === 'custom' ? '自定义 DNS' : `MosDNS (${status?.mosdns_port ?? 5335})`}
        </span>
      </div>

      <div className="ml-auto flex shrink-0 items-center gap-1.5 sm:gap-2">
        <Button variant="secondary" size="sm" onClick={onPingAll} disabled={pinging} className="px-2 sm:px-3">
          <Icon name="bolt" className="h-4 w-4" />
          <span className="hidden lg:inline">{pinging ? '真延迟测速中...' : '批量真延迟测速'}</span>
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
