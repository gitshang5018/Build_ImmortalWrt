import { NavLink } from 'react-router-dom';
import { NAV_ITEMS } from '../data/labels';
import { useApp } from '../state/appStore';
import { Button, Icon } from './ui';

interface SidebarProps {
  readonly onOpenUpgrade: () => void;
}

export function Sidebar({ onOpenUpgrade }: SidebarProps): JSX.Element {
  const { auth, coreVersion, logout } = useApp();
  const showLogout = Boolean(auth?.password_set && auth?.authenticated);

  return (
    <aside className="flex w-sidebar shrink-0 flex-col border-r border-hairline bg-card">
      <nav className="flex flex-col gap-1 p-3">
        {NAV_ITEMS.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.to === '/'}
            className={({ isActive }) =>
              `flex items-center gap-3 rounded-control px-3 py-2.5 text-label-lg transition-colors ${
                isActive ? 'bg-accent-soft font-medium text-on-accent-soft' : 'text-secondary hover:bg-surface hover:text-ink'
              }`
            }
          >
            <Icon name={item.icon} className="h-5 w-5" />
            {item.label}
          </NavLink>
        ))}
      </nav>

      <div className="mt-auto p-3">
        <div className="rounded-inner border border-hairline bg-surface p-4">
          <div className="mb-3 flex items-center justify-between">
            <span className="text-label-lg font-medium text-ink">内核信息</span>
            <Button variant="secondary" size="sm" onClick={onOpenUpgrade} title="检查并在线更新内核">
              <Icon name="refresh" className="h-3.5 w-3.5" />
              升级
            </Button>
          </div>
          <dl className="flex flex-col gap-2 text-body-sm">
            <div className="flex items-center justify-between gap-2">
              <dt className="text-secondary">引擎：</dt>
              <dd className="font-mono text-mono-sm text-on-success">Sing-box {coreVersion || '检测中…'}</dd>
            </div>
            <div className="flex items-center justify-between gap-2">
              <dt className="text-secondary">内存保护：</dt>
              <dd className="text-ink">GOMEMLIMIT 20MB</dd>
            </div>
            <div className="flex items-center justify-between gap-2">
              <dt className="text-secondary">驱动模式：</dt>
              <dd className="text-ink">TUN (Auto-Route)</dd>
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
    </aside>
  );
}
