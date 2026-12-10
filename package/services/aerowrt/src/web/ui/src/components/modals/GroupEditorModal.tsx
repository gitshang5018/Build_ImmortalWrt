import { useEffect, useState } from 'react';
import type { GroupType, OutboundGroup } from '../../api/types';
import { GROUP_TYPE_OPTIONS, PROTOCOL_LABELS } from '../../data/labels';
import { useApp } from '../../state/appStore';
import { Button, Field, Modal, SelectInput, TextInput } from '../ui';

interface GroupEditorModalProps {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly group: OutboundGroup | null;
}

// 分组编辑器（与旧版 #modal-group 一致）
export function GroupEditorModal({ open, onClose, group }: GroupEditorModalProps): JSX.Element {
  const { nodes, saveGroup } = useApp();
  const [tag, setTag] = useState('');
  const [type, setType] = useState<GroupType>('urltest');
  const [selectedNodes, setSelectedNodes] = useState<string[]>([]);
  const [interval, setInterval] = useState(300);
  const [tolerance, setTolerance] = useState(50);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');

  useEffect(() => {
    if (open) {
      setTag(group?.tag ?? '');
      setType(group?.type ?? 'urltest');
      setSelectedNodes(group?.nodes ?? []);
      setInterval(group?.interval && group.interval > 0 ? group.interval : 300);
      setTolerance(group?.tolerance && group.tolerance > 0 ? group.tolerance : 50);
      setMsg('');
    }
  }, [open, group]);

  const title = group ? `编辑分组 ${group.tag}` : '新建出站分组';

  const handleSave = async (): Promise<void> => {
    if (tag.trim() === '') {
      setMsg('请填写分组名称 (Tag)');
      return;
    }
    if (selectedNodes.length === 0) {
      setMsg('请至少选择一个节点');
      return;
    }
    setBusy(true);
    setMsg('');
    const payload: OutboundGroup = {
      id: group?.id ?? '',
      tag: tag.trim(),
      type,
      nodes: selectedNodes,
      interval,
      tolerance,
    };
    const ok = await saveGroup(payload);
    setBusy(false);
    if (ok) {
      window.setTimeout(onClose, 500);
    } else {
      setMsg('保存失败');
    }
  };

  return (
    <Modal open={open} onClose={onClose} title={title} wide>
      <div className="flex flex-col gap-4">
        <Field label="分组名称 (Tag，唯一)" hint="会以前缀 group- 拼接到 sing-box outbound tag，例如 group-hk-pool">
          <TextInput value={tag} onChange={(e) => setTag(e.target.value)} placeholder="hk-pool" />
        </Field>
        <Field label="分组类型">
          <SelectInput value={type} onChange={(e) => setType(e.target.value as GroupType)}>
            {GROUP_TYPE_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </SelectInput>
        </Field>
        <Field
          label="包含节点 (按住 Ctrl/Cmd 多选)"
          hint="至少选择一个节点。分组内所有节点的链式代理（detour）配置仍然生效。"
        >
          <select
            multiple
            size={8}
            value={selectedNodes}
            onChange={(e) => setSelectedNodes(Array.from(e.target.selectedOptions, (o) => o.value))}
            className="w-full rounded-control border border-hairline bg-surface px-3 py-2 text-body-md text-ink focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
          >
            {nodes.map((n) => (
              <option key={n.id} value={n.id}>
                {n.tag} ({PROTOCOL_LABELS[n.protocol] ?? n.protocol} · {n.server}:{n.port})
              </option>
            ))}
          </select>
        </Field>
        <div className="grid grid-cols-2 gap-4">
          <Field label="测速周期 (秒)">
            <TextInput
              type="number"
              min={30}
              value={interval}
              onChange={(e) => setInterval(parseInt(e.target.value, 10) || 0)}
            />
          </Field>
          <Field
            label="切换容差 (ms)"
            hint="urltest 模式：当前节点与新最优差值超过该阈值才切换，越小越灵敏"
          >
            <TextInput
              type="number"
              min={0}
              value={tolerance}
              onChange={(e) => setTolerance(parseInt(e.target.value, 10) || 0)}
            />
          </Field>
        </div>
      </div>
      {msg ? <p className="mt-4 text-body-md text-on-error">{msg}</p> : null}
      <div className="mt-5 flex justify-end gap-2">
        <Button variant="secondary" onClick={onClose}>
          取消
        </Button>
        <Button variant="primary" disabled={busy} onClick={() => void handleSave()}>
          {busy ? '保存中...' : '保存分组'}
        </Button>
      </div>
    </Modal>
  );
}
