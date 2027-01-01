import { useMemo, useState } from 'react';
import type { Node } from '../api/types';
import { NODE_STATUS_LABELS } from '../data/labels';
import { useApp } from '../state/appStore';
import { Badge, NodeCard, ProtocolBadge, SegmentedControl } from '../components/glass';
import { Button, Card, EmptyState, Icon, TextInput } from '../components/ui';
import { ChainModal } from '../components/modals/ChainModal';
import { ImportModal } from '../components/modals/ImportModal';
import { NodeEditorModal } from '../components/modals/NodeEditorModal';

// 节点管理：来源分类标签（全部/手动/各订阅）+ 3-4 列玻璃卡网格 + 搜索 +
// 批量删除 + Alt+点击自定义测速 URL（原表格全部字段与操作保留在卡片上）
export function NodesPage(): JSX.Element {
  const { nodes, subscriptions, activeNodeId, switchNode, pingSingleNode, deleteNode, deleteSelectedNodes, loadNodes } = useApp();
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
  const [sourceTab, setSourceTab] = useState('all');

  // 来源分类标签：全部 / 手动节点 / 每个订阅（按 sub_id 对应订阅名），
  // 订阅已删但节点仍带 sub_id 时归入「订阅节点」
  const sourceTabs = useMemo(() => {
    const tabs: { value: string; label: string }[] = [
      { value: 'all', label: `全部 ${nodes.length}` },
      { value: 'manual', label: `手动 ${nodes.filter((n) => !n.sub_id).length}` },
      { value: 'chain', label: `链式组合 ${nodes.filter((n) => n.chain_node).length}` },
    ];
    for (const sub of subscriptions) {
      const count = nodes.filter((n) => n.sub_id === sub.id).length;
      if (count > 0) tabs.push({ value: sub.id, label: `${sub.name} ${count}` });
    }
    const orphan = nodes.filter((n) => n.sub_id && !subscriptions.some((sub) => sub.id === n.sub_id)).length;
    if (orphan > 0) tabs.push({ value: 'orphan', label: `订阅节点 ${orphan}` });
    return tabs;
  }, [nodes, subscriptions]);

  const filtered = useMemo(() => {
    const bySource =
      sourceTab === 'all'
        ? nodes
        : sourceTab === 'manual'
          ? nodes.filter((n) => !n.sub_id)
          : sourceTab === 'chain'
            ? nodes.filter((n) => n.chain_node)
          : sourceTab === 'orphan'
            ? nodes.filter((n) => n.sub_id && !subscriptions.some((sub) => sub.id === n.sub_id))
            : nodes.filter((n) => n.sub_id === sourceTab);
    const q = query.trim().toLowerCase();
    if (!q) return bySource;
    return bySource.filter(
      (n) =>
        n.tag.toLowerCase().includes(q) ||
        n.server.toLowerCase().includes(q) ||
        n.protocol.toLowerCase().includes(q),
    );
  }, [nodes, subscriptions, sourceTab, query]);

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
      const input = window.prompt('请输入自定义测速 URL', 'https://cp.cloudflare.com/generate_204');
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

      {nodes.length > 0 ? (
        <div className="flex flex-wrap items-center gap-3">
          <SegmentedControl
            ariaLabel="节点来源分类"
            options={sourceTabs}
            value={sourceTabs.some((t) => t.value === sourceTab) ? sourceTab : 'all'}
            onChange={setSourceTab}
            className="max-w-full overflow-x-auto"
          />
          <label className="flex cursor-pointer items-center gap-2 text-body-sm text-secondary">
            <input type="checkbox" checked={allSelected} onChange={toggleAll} aria-label="全选当前列表" className="h-4 w-4" />
            全选当前列表（{filtered.length}）
          </label>
        </div>
      ) : null}

      {sourceTab === 'chain' && nodes.some((n) => n.chain_node) ? (
        <Card>
          <div className="flex flex-col gap-2">
            <h2 className="text-label-lg font-medium text-ink">链式组合（前置节点 → 落地节点）</h2>
            {nodes
              .filter((n) => n.chain_node)
              .map((n) => {
                const parent = nodes.find((p) => p.id === n.chain_node);
                return (
                  <div
                    key={n.id}
                    className="glass-card flex flex-wrap items-center gap-2 px-3 py-2"
                  >
                    {parent ? (
                      <>
                        <ProtocolBadge protocol={parent.protocol} />
                        <span className="max-w-[180px] truncate text-body-md text-ink" title={parent.tag}>{parent.tag}</span>
                      </>
                    ) : (
                      <Badge tone="error">前置节点已删除</Badge>
                    )}
                    <span aria-hidden="true" className="text-secondary">→</span>
                    <ProtocolBadge protocol={n.protocol} />
                    <span className="max-w-[180px] truncate text-body-md font-medium text-ink" title={n.tag}>{n.tag}</span>
                    {n.id === activeNodeId ? <Badge tone="success">活跃中</Badge> : null}
                    <span className="ml-auto flex gap-1">
                      <Button variant="ghost" size="sm" onClick={() => openChain(n)}>编辑前置</Button>
                      <Button variant="ghost" size="sm" onClick={() => openEdit(n)}>编辑节点</Button>
                    </span>
                  </div>
                );
              })}
          </div>
        </Card>
      ) : null}

      {filtered.length === 0 ? (
        <Card>
          <EmptyState
            message={nodes.length === 0 ? '暂无节点，请先导入订阅或手动添加节点' : sourceTab === 'chain' ? '暂无链式组合，在节点卡上点「链式」给落地节点挂前置' : '没有匹配的节点'}
            actionLabel={nodes.length === 0 ? '导入订阅 / 节点' : undefined}
            onAction={nodes.length === 0 ? () => setImportOpen(true) : undefined}
          />
        </Card>
      ) : (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
          {filtered.map((n) => {
            const isActive = n.id === activeNodeId;
            return (
              <NodeCard
                key={n.id}
                node={n}
                active={isActive}
                checked={selected.has(n.id)}
                onToggleCheck={() => toggleOne(n.id)}
                chainName={n.chain_node ? chainName(n.chain_node) : undefined}
                statusBadge={
                  isActive ? (
                    <Badge tone="success">活跃中</Badge>
                  ) : (
                    <Badge tone="neutral">{NODE_STATUS_LABELS.standby}</Badge>
                  )
                }
                actions={
                  <>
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
                  </>
                }
              />
            );
          })}
        </div>
      )}

      <ImportModal open={importOpen} onClose={() => setImportOpen(false)} />
      <NodeEditorModal open={editorOpen} onClose={() => setEditorOpen(false)} node={editorNode} />
      <ChainModal open={chainOpen} onClose={() => setChainOpen(false)} target={chainNode} />
    </div>
  );
}
