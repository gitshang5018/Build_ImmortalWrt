import { useState } from 'react';
import type { OutboundGroup } from '../api/types';
import { GROUP_TYPE_LABELS } from '../data/labels';
import { useApp } from '../state/appStore';
import { Button, Card, EmptyState, Icon, StatusPill } from '../components/ui';
import { GroupEditorModal } from '../components/modals/GroupEditorModal';

// 出站分组：urltest / selector / loadbalance / failover
export function GroupsPage(): JSX.Element {
  const { groups, nodes, deleteGroup, loadGroups } = useApp();
  const [editorOpen, setEditorOpen] = useState(false);
  const [editorGroup, setEditorGroup] = useState<OutboundGroup | null>(null);
  const [notice, setNotice] = useState('');

  const nodeName = (id: string): string => nodes.find((n) => n.id === id)?.tag ?? id;

  const openAdd = (): void => {
    setEditorGroup(null);
    setEditorOpen(true);
  };

  const openEdit = (g: OutboundGroup): void => {
    setEditorGroup(g);
    setEditorOpen(true);
  };

  const handleDelete = (g: OutboundGroup): void => {
    if (!window.confirm(`确定要删除分组 ${g.tag} 吗？\n删除后相关策略将回退到自动最优（auto-best）。`)) return;
    deleteGroup(g.id)
      .then((ok) => {
        if (!ok) setNotice('删除失败');
      })
      .catch(() => setNotice('删除失败'));
  };

  const typeTone = (type: string): 'success' | 'warning' | 'accent' | 'neutral' =>
    type === 'urltest' ? 'success' : type === 'selector' ? 'warning' : type === 'loadbalance' ? 'accent' : 'neutral';

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-headline-md text-ink">出站分组</h1>
        <span className="text-body-sm text-secondary">共 {groups.length} 个分组</span>
        <div className="ml-auto flex items-center gap-2">
          <Button variant="secondary" size="sm" onClick={() => void loadGroups()}>
            刷新
          </Button>
          <Button variant="primary" size="sm" onClick={openAdd}>
            <Icon name="plus" className="h-4 w-4" />
            新建分组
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
        {groups.length === 0 ? (
          <EmptyState
            message="暂无分组，请新建一个出站分组"
            actionLabel="新建分组"
            onAction={openAdd}
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[760px] text-left text-body-md">
              <thead>
                <tr className="border-b border-hairline text-label-md text-secondary">
                  <th className="px-4 py-3">分组名称</th>
                  <th className="px-2 py-3">类型</th>
                  <th className="px-2 py-3">包含节点</th>
                  <th className="px-2 py-3">测速周期</th>
                  <th className="px-2 py-3">切换容差</th>
                  <th className="px-2 py-3 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                {groups.map((g) => (
                  <tr key={g.id} className="border-b border-hairline last:border-0 hover:bg-surface">
                    <td className="px-4 py-3 font-mono text-mono-md font-medium text-ink">group-{g.tag}</td>
                    <td className="px-2 py-3">
                      <StatusPill tone={typeTone(g.type)}>
                        {GROUP_TYPE_LABELS[g.type] ?? g.type}
                        {g.type === 'urltest' ? ' 自动测速' : ''}
                      </StatusPill>
                    </td>
                    <td className="max-w-[320px] px-2 py-3 text-secondary">
                      <span className="mr-2 rounded-full bg-accent-soft px-2 py-0.5 text-label-md text-on-accent-soft">
                        {g.nodes.length} 个节点
                      </span>
                      {g.nodes.map(nodeName).join('、')}
                    </td>
                    <td className="px-2 py-3 font-mono text-ink">{g.interval ?? 300}s</td>
                    <td className="px-2 py-3 font-mono text-ink">{g.tolerance ?? 50}ms</td>
                    <td className="px-2 py-3">
                      <div className="flex justify-end gap-1">
                        <Button variant="ghost" size="sm" onClick={() => openEdit(g)}>
                          编辑
                        </Button>
                        <Button variant="ghost" size="sm" className="text-on-error" onClick={() => handleDelete(g)}>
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

      <GroupEditorModal open={editorOpen} onClose={() => setEditorOpen(false)} group={editorGroup} />
    </div>
  );
}
