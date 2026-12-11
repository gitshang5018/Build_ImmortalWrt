import { useMemo, useState } from 'react';
import type { Node } from '../api/types';
import { NODE_STATUS_LABELS, PROTOCOL_LABELS } from '../data/labels';
import { useApp } from '../state/appStore';
import { Button, Card, DelayBadge, EmptyState, Icon, StatusPill, TextInput } from '../components/ui';
import { ChainModal } from '../components/modals/ChainModal';
import { ImportModal } from '../components/modals/ImportModal';
import { NodeEditorModal } from '../components/modals/NodeEditorModal';

// 节点管理：9 列表格 + 搜索 + 批量删除 + Alt+点击自定义测速 URL
export function NodesPage(): JSX.Element {
  const { nodes, activeNodeId, switchNode, pingSingleNode, deleteNode, deleteSelectedNodes, loadNodes } = useApp();
  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [importOpen, setImportOpen] = useState(false);
  const [editorOpen, setEditorOpen] = useState(false);
  const [editorNode, setEditorNode] = useState<Node | null>(null);
  const [chainOpen, setChainOpen] = useState(false);
  const [chainNode, setChainNode] = useState<Node | null>(null);
  const [pingingId, setPingingId] = useState('');
  const [switchingId, setSwitchingId] = useState('');
  const [notice, setNotice] = useState('');

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return nodes;
    return nodes.filter(
      (n) =>
        n.tag.toLowerCase().includes(q) ||
        n.server.toLowerCase().includes(q) ||
        n.protocol.toLowerCase().includes(q),
    );
  }, [nodes, query]);

  const allSelected = filtered.length > 0 && filtered.every((n) => selected.has(n.id));

  const toggleAll = (): void => {
    if (allSelected) {
      const next = new Set(selected);
      filtered.forEach((n) => next.delete(n.id));
      setSelected(next);
    } else {
      const next = new Set(selected);
      filtered.forEach((n) => next.add(n.id));
      setSelected(next);
    }
  };

  const toggleOne = (id: string): void => {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setSelected(next);
  };

  const handlePing = (e: React.MouseEvent, n: Node): void => {
    // Alt+点击：弹出自定义测速 URL 输入（与旧版隐藏功能一致）
    let testUrl: string | undefined;
    if (e.altKey) {
      const input = window.prompt('请输入自定义测速 URL', 'https://www.gstatic.com/generate_204');
      if (input === null) return;
      testUrl = input.trim() || undefined;
    }
    setPingingId(n.id);
    pingSingleNode(n.id, testUrl)
      .catch(() => setNotice('测速失败'))
      .finally(() => setPingingId(''));
  };

  const handleSwitch = (n: Node): void => {
    setSwitchingId(n.id);
    switchNode(n.id)
      .catch(() => setNotice('切换失败'))
      .finally(() => setSwitchingId(''));
  };

  const handleDelete = (n: Node): void => {
    if (!window.confirm(`确定要删除节点 ${n.tag} 吗？`)) return;
    deleteNode(n.id)
      .then((ok) => {
        if (!ok) setNotice('删除失败');
      })
      .catch(() => setNotice('删除失败'));
  };

  const handleBatchDelete = (): void => {
    if (selected.size === 0) return;
    if (!window.confirm(`确定要删除选中的 ${selected.size} 个节点吗？`)) return;
    deleteSelectedNodes(Array.from(selected))
      .then((ok) => {
        if (ok) setSelected(new Set());
        else setNotice('批量删除失败');
      })
      .catch(() => setNotice('批量删除失败'));
  };

  const openAdd = (): void => {
    setEditorNode(null);
    setEditorOpen(true);
  };

  const openEdit = (n: Node): void => {
    setEditorNode(n);
    setEditorOpen(true);
  };

  const openChain = (n: Node): void => {
    setChainNode(n);
    setChainOpen(true);
  };

  const chainName = (id: string): string => nodes.find((n) => n.id === id)?.tag ?? '';

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-headline-md text-ink">节点管理</h1>
        <span className="text-body-sm text-secondary">
          共 {nodes.length} 个节点{selected.size > 0 ? ` · 已选 ${selected.size} 个` : ''}
        </span>
        <div className="ml-auto flex w-full flex-wrap items-center gap-2 sm:ml-auto sm:w-auto">
          <div className="relative w-full sm:w-auto">
            <Icon name="search" className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-tertiary" />
            <TextInput
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="搜索节点名称 / 服务器 / 协议"
              className="w-full pl-9 sm:w-64"
              aria-label="搜索节点"
            />
          </div>
          <Button variant="secondary" size="sm" onClick={() => void loadNodes()}>
            <Icon name="refresh" className="h-4 w-4" />
            刷新
          </Button>
          <Button variant="secondary" size="sm" onClick={handleBatchDelete} disabled={selected.size === 0}>
            <Icon name="trash" className="h-4 w-4" />
            批量删除
          </Button>
          <Button variant="secondary" size="sm" onClick={() => setImportOpen(true)}>
            <Icon name="link" className="h-4 w-4" />
            导入订阅 / 节点
          </Button>
          <Button variant="primary" size="sm" onClick={openAdd}>
            <Icon name="plus" className="h-4 w-4" />
            手动添加节点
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
        {filtered.length === 0 ? (
          <EmptyState
            message={nodes.length === 0 ? '暂无节点，请先导入订阅或手动添加节点' : '没有匹配的节点'}
            actionLabel={nodes.length === 0 ? '导入订阅 / 节点' : undefined}
            onAction={nodes.length === 0 ? () => setImportOpen(true) : undefined}
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[900px] text-left text-body-md">
              <thead>
                <tr className="border-b border-hairline text-label-md text-secondary">
                  <th className="w-10 px-4 py-3">
                    <input type="checkbox" checked={allSelected} onChange={toggleAll} aria-label="全选" className="h-4 w-4 accent-[#0284C7]" />
                  </th>
                  <th className="px-2 py-3">节点名称</th>
                  <th className="px-2 py-3">协议</th>
                  <th className="px-2 py-3">服务器</th>
                  <th className="px-2 py-3">端口</th>
                  <th className="px-2 py-3">延迟</th>
                  <th className="px-2 py-3">链式</th>
                  <th className="px-2 py-3">状态</th>
                  <th className="px-2 py-3 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                {filtered.map((n) => {
                  const isActive = n.id === activeNodeId;
                  return (
                    <tr key={n.id} className="border-b border-hairline last:border-0 hover:bg-surface">
                      <td className="px-4 py-3">
                        <input
                          type="checkbox"
                          checked={selected.has(n.id)}
                          onChange={() => toggleOne(n.id)}
                          aria-label={`选择 ${n.tag}`}
                          className="h-4 w-4 accent-[#0284C7]"
                        />
                      </td>
                      <td className="max-w-[240px] truncate px-2 py-3 font-medium text-ink" title={n.tag}>
                        {n.sub_id ? <Icon name="link" className="mr-1 inline h-3.5 w-3.5 align-[-2px] text-secondary" /> : null}
                        {n.tag}
                      </td>
                      <td className="px-2 py-3 text-secondary">{PROTOCOL_LABELS[n.protocol] ?? n.protocol}</td>
                      <td className="max-w-[200px] truncate px-2 py-3 font-mono text-mono-sm text-ink" title={n.server}>
                        {n.server}
                      </td>
                      <td className="px-2 py-3 font-mono text-mono-sm text-ink">{n.port}</td>
                      <td className="px-2 py-3">
                        <DelayBadge delayMs={n.delay_ms ?? 0} />
                      </td>
                      <td className="max-w-[160px] truncate px-2 py-3 text-secondary" title={n.chain_node ? chainName(n.chain_node) : ''}>
                        {n.chain_node ? (
                          <span className="rounded-full bg-[#a371f7]/15 px-2 py-0.5 text-label-md text-[#a371f7] dark:text-[#c4b5fd]">
                            {chainName(n.chain_node)}
                          </span>
                        ) : (
                          <span className="text-tertiary">—</span>
                        )}
                      </td>
                      <td className="px-2 py-3">
                        {isActive ? (
                          <StatusPill tone="success">活跃中</StatusPill>
                        ) : (
                          <StatusPill tone="neutral">{NODE_STATUS_LABELS.standby}</StatusPill>
                        )}
                      </td>
                      <td className="px-2 py-3">
                        <div className="flex justify-end gap-1">
                          <Button variant="ghost" size="sm" disabled={isActive || switchingId === n.id} onClick={() => handleSwitch(n)}>
                            设为主
                          </Button>
                          <Button variant="ghost" size="sm" disabled={pingingId === n.id} onClick={(e) => handlePing(e, n)} title="Alt+点击可自定义测速 URL">
                            测速
                          </Button>
                          <Button variant="ghost" size="sm" onClick={() => openChain(n)}>
                            链式
                          </Button>
                          <Button variant="ghost" size="sm" onClick={() => openEdit(n)}>
                            编辑
                          </Button>
                          <Button variant="ghost" size="sm" className="text-on-error" onClick={() => handleDelete(n)}>
                            删除
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ImportModal open={importOpen} onClose={() => setImportOpen(false)} />
      <NodeEditorModal open={editorOpen} onClose={() => setEditorOpen(false)} node={editorNode} />
      <ChainModal open={chainOpen} onClose={() => setChainOpen(false)} target={chainNode} />
    </div>
  );
}
