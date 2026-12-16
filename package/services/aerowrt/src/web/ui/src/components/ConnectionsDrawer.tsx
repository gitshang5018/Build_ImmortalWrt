import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ConnectionsPanel } from './ConnectionsPanel';
import { Button, Icon } from './ui';

// 底部可折叠抽屉：内嵌现有连接数据（/api/connections，展开时才挂载轮询）。
// 后端无独立「规则日志」接口，规则命中在连接表的「规则」列中如实呈现。
export function ConnectionsDrawer(): JSX.Element {
  const [open, setOpen] = useState(false);
  return (
    <div className="glass-panel shrink-0 overflow-hidden">
      <div className="flex items-center gap-2 px-4 py-2">
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          className="flex items-center gap-2 text-label-lg font-medium text-ink focus:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        >
          <Icon name="activity" className="h-4 w-4 text-on-accent-soft" />
          实时连接
          <Icon name="chevronDown" className={`h-4 w-4 text-secondary transition-transform ${open ? 'rotate-180' : ''}`} />
        </button>
        <span className="hidden text-body-sm text-secondary sm:inline">活动连接、出站链与规则命中</span>
        <Link to="/connections" className="ml-auto">
          <Button variant="ghost" size="sm">
            打开连接与流量页
          </Button>
        </Link>
      </div>
      {open ? (
        <div className="max-h-[42vh] overflow-y-auto border-t border-hairline px-3 py-3">
          <ConnectionsPanel embedded />
        </div>
      ) : null}
    </div>
  );
}
