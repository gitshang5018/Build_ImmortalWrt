import { useState } from 'react';
import { useApp } from '../state/appStore';
import { Button, Card, EmptyState, StatusPill } from '../components/ui';

// 订阅管理：同步更新 / 删除（删除时二次确认是否同时删除其节点）
export function SubscriptionsPage(): JSX.Element {
  const { subscriptions, deleteSubscription, updateSubscription, loadSubscriptions } = useApp();
  const [syncingId, setSyncingId] = useState('');
  const [notice, setNotice] = useState('');

  const handleSync = (id: string, url: string): void => {
    setSyncingId(id);
    updateSubscription(url)
      .then((ok) => {
        if (!ok) setNotice('同步失败');
      })
      .catch(() => setNotice('同步失败'))
      .finally(() => setSyncingId(''));
  };

  const handleDelete = (id: string, url: string, name: string): void => {
    if (!window.confirm(`确定要删除订阅源 ${name} 吗？`)) return;
    const also = window.confirm('是否同时删除该订阅下的所有节点？\n（选择“取消”则保留节点并转为手动节点）');
    deleteSubscription(id, url, also)
      .then((ok) => {
        if (!ok) setNotice('删除失败');
      })
      .catch(() => setNotice('删除失败'));
  };

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-headline-md text-ink">订阅管理</h1>
        <span className="text-body-sm text-secondary">共 {subscriptions.length} 个订阅源</span>
        <div className="ml-auto">
          <Button variant="secondary" size="sm" onClick={() => void loadSubscriptions()}>
            刷新
          </Button>
        </div>
      </div>

      {notice ? (
        <p role="alert" className="rounded-inner bg-error-bg px-3 py-2 text-body-md text-on-error">
          {notice}
          <button type="button" className="ml-3 underline" onClick={() => setNotice('')}>
            关闭
          </button>
        </p>
      ) : null}

      <Card>
        {subscriptions.length === 0 ? (
          <EmptyState message="暂无订阅，请先在节点管理页导入订阅链接" />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[720px] text-left text-body-md">
              <thead>
                <tr className="border-b border-hairline text-label-md text-secondary">
                  <th className="px-4 py-3">订阅名称</th>
                  <th className="px-2 py-3">订阅链接</th>
                  <th className="px-2 py-3">节点数</th>
                  <th className="px-2 py-3">最后同步</th>
                  <th className="px-2 py-3 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                {subscriptions.map((s) => (
                  <tr key={s.id} className="border-b border-hairline last:border-0 hover:bg-surface">
                    <td className="px-4 py-3 font-medium text-ink">{s.name}</td>
                    <td className="max-w-[320px] break-all px-2 py-3 font-mono text-mono-sm text-secondary" title={s.url}>
                      {s.url}
                    </td>
                    <td className="px-2 py-3">
                      <StatusPill tone="accent">{s.node_count ?? 0} 个节点</StatusPill>
                    </td>
                    <td className="px-2 py-3 text-secondary">{s.updated_at || '未同步'}</td>
                    <td className="px-2 py-3">
                      <div className="flex justify-end gap-1">
                        <Button variant="ghost" size="sm" disabled={syncingId === s.id} onClick={() => handleSync(s.id, s.url)}>
                          {syncingId === s.id ? '同步中...' : '同步更新'}
                        </Button>
                        <Button variant="ghost" size="sm" className="text-on-error" onClick={() => handleDelete(s.id, s.url, s.name)}>
                          删除
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
