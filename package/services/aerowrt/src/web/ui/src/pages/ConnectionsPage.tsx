import { ConnectionsPanel } from '../components/ConnectionsPanel';

// 连接与流量：独立页承载 ConnectionsPanel (3 秒轮询, 离开页面即卸载停轮询)
export function ConnectionsPage(): JSX.Element {
  return (
    <div className="flex flex-col gap-5">
      <ConnectionsPanel />
    </div>
  );
}
