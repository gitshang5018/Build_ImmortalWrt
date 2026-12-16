import { NavLink } from 'react-router-dom';
import { NAV_ITEMS } from '../data/labels';
import { useApp } from '../state/appStore';
import { Button, Icon } from './ui';

interface SidebarProps {
  readonly onOpenUpgrade: () => void;
  /** 移动端抽屉是否打开 */
  readonly open: boolean;
  readonly onClose: () => void;
  /** 桌面端是否收起为图标栏 */
  readonly collapsed: boolean;
  readonly onToggleCollapse: () => void;
}

export function Sidebar({ onOpenUpgrade, open, onClose, collapsed, onToggleCollapse }: SidebarProps): JSX.Element {
  const { auth, coreVersion, logout, status } = useApp();
  // 驱动模式/内存保护按后端实际状态显示 (原先写死 TUN / 20MB, 切 TProxy 后不变)
  const inboundMode = status?.inbound_mode === 'tproxy' ? 'tproxy' : 'tun';
  const tunStack = status?.tun_stack === 'system' || status?.tun_stack === 'gvisor' ? status.tun_stack : 'mixed';
  const driverLabel = status ? (inboundMode === 'tproxy' ? 'TProxy (nft)' : `TUN (${tunStack})`) : '检测中…';
  const memLabel = status?.mem_limit ? `GOMEMLIMIT ${status.mem_limit}` : '检测中…';
  const showLogout = Boolean(auth?.password_set && auth?.authenticated);

  return (
    <>
      {/* 移动端遮罩：点空白处收起抽屉 */}
      {open ? <div className="fixed inset-0 z-40 bg-black/50 md:hidden" onClick={onClose} aria-hidden="true" /> : null}
      <aside
        className={`glass-panel flex shrink-0 flex-col overflow-hidden transition-all duration-200 ${
          collapsed ? 'md:w-[68px]' : 'md:w-sidebar'
        } fixed inset-y-3 left-3 z-50 w-sidebar ${open ? 'translate-x-0' : '-translate-x-[calc(100%+1rem)]'} md:static md:z-auto md:translate-x-0`}
      >
        {/* 移动端抽屉顶栏（桌面端不显示） */}
        <div className="flex items-center justify-between border-b border-hairline px-4 py-3 md:hidden">
          <span className="flex items-center gap-2.5">
            <span className="flex h-8 w-8 items-center justify-center rounded-inner bg-gradient-to-br from-[#00E5FF] to-[#6366F1] text-label-md font-semibold text-[#06080D] shadow-glow">
              AW
            </span>
            <span className="text-headline-sm text-ink">AeroWrt</span>
          </span>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭菜单"
            className="rounded-control p-1.5 text-secondary hover:bg-surface hover:text-ink"
          >
            <Icon name="x" className="h-5 w-5" />
          </button>
        </div>

        <nav className={`flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto ${collapsed ? 'p-2 md:items-center' : 'p-3'}`}>
          {NAV_ITEMS.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.to === '/'}
              title={collapsed ? item.label : undefined}
              onClick={onClose}
              className={({ isActive }) =>
                `flex items-center gap-3 rounded-inner border py-2.5 text-label-lg transition-all ${
                  collapsed ? 'justify-center px-2' : 'px-3'
                } ${
                  isActive
                    ? 'border-accent/50 bg-accent-soft font-medium text-on-accent-soft shadow-glow'
                    : 'border-transparent text-secondary hover:bg-surface hover:text-ink'
                }`
              }
            >
              <Icon name={item.icon} className="h-5 w-5 shrink-0" />
              {collapsed ? null : item.label}
            </NavLink>
          ))}
        </nav>

        {/* 收起时只留图标按钮，内核信息卡片隐藏 */}
        {collapsed ? (
          <div className="mt-auto flex flex-col items-center gap-2 p-2">
            <Button
              variant="secondary"
              size="sm"
              className="px-2"
              onClick={onOpenUpgrade}
              title="检查并在线更新内核"
              aria-label="升级内核"
            >
              <Icon name="refresh" className="h-4 w-4" />
            </Button>
            {showLogout ? (
              <Button
                variant="ghost"
                size="sm"
                className="px-2 text-on-error"
                onClick={() => void logout()}
                title="退出登录"
                aria-label="退出登录"
              >
                <Icon name="logout" className="h-4 w-4" />
              </Button>
            ) : null}
          </div>
        ) : (
          <div className="mt-auto p-3">
            <div className="glass-sub rounded-inner p-4">
              <div className="mb-3 flex items-center justify-between">
                <span className="text-label-lg font-medium text-ink">内核信息</span>
                <Button variant="secondary" size="sm" onClick={onOpenUpgrade} title="检查并在线更新内核">
                  <Icon name="refresh" className="h-3.5 w-3.5" />
                  升级
                </Button>
              </div>
              <dl className="flex flex-col gap-2 text-body-sm">
                <div className="flex items-center justify-between gap-2">
                  <dt className="shrink-0 whitespace-nowrap text-secondary">引擎：</dt>
                  <dd className="font-mono text-mono-sm text-on-accent-soft">Sing-box {coreVersion || '检测中…'}</dd>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <dt className="shrink-0 whitespace-nowrap text-secondary">内存保护：</dt>
                  <dd className="truncate text-right font-mono text-[11px] text-ink" title={memLabel}>{memLabel}</dd>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <dt className="shrink-0 whitespace-nowrap text-secondary">驱动模式：</dt>
                  <dd className="text-ink">{driverLabel}</dd>
                </div>
              </dl>
              {showLogout ? (
                <Button
                  variant="ghost"
                  size="sm"
                  className="mt-3 w-full justify-start text-on-error"
                  onClick={() => void logout()}
                >
                  <Icon name="logout" className="h-4 w-4" />
                  退出登录
                </Button>
              ) : null}
            </div>
          </div>
        )}

        {/* 桌面端收起/展开开关（移动端抽屉里不需要） */}
        <div className="hidden border-t border-hairline p-2 md:block">
          <button
            type="button"
            onClick={onToggleCollapse}
            title={collapsed ? '展开侧栏' : '收起侧栏'}
            aria-label={collapsed ? '展开侧栏' : '收起侧栏'}
            className="flex w-full items-center justify-center rounded-control py-2 text-secondary transition-colors hover:bg-surface hover:text-ink"
          >
            <Icon name="panelLeft" className="h-5 w-5" />
          </button>
        </div>
      </aside>
    </>
  );
}
