import { useEffect, useMemo, useState } from 'react';
import type { Node } from '../../api/types';
import { PROTOCOL_LABELS } from '../../data/labels';
import { useApp } from '../../state/appStore';
import { Button, Field, Modal, SelectInput } from '../ui';

interface ChainModalProps {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly target: Node | null;
}

// 链式弹窗：给落地节点设置前置跳板代理（与旧版 #modal-chain 一致）
export function ChainModal({ open, onClose, target }: ChainModalProps): JSX.Element {
  const { nodes, saveChain } = useApp();
  const [parentId, setParentId] = useState('');
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');

  useEffect(() => {
    if (open && target) {
      setParentId(target.chain_node ?? '');
      setMsg('');
    }
  }, [open, target]);

  const candidates = useMemo(
    () => nodes.filter((n) => target && n.id !== target.id),
    [nodes, target],
  );

  if (!target) return <Modal open={open} onClose={onClose} title="设置链式前置跳板代理"><p /></Modal>;

  const handleSave = async (): Promise<void> => {
    setBusy(true);
    setMsg('');
    try {
      const ok = await saveChain(target.id, parentId);
      if (ok) {
        window.setTimeout(onClose, 500);
      } else {
        setMsg('保存失败');
      }
    } catch (err) {
      setMsg(err instanceof Error ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal open={open} onClose={onClose} title="设置链式前置跳板代理 (Detour)">
      <div className="mb-4 rounded-inner border border-hairline bg-surface p-3">
        <p className="text-label-lg font-medium text-ink">{target.tag}</p>
        <p className="mt-0.5 font-mono text-mono-sm text-secondary">
          {PROTOCOL_LABELS[target.protocol] ?? target.protocol} · {target.server}:{target.port}
        </p>
      </div>
      <Field label="前置跳板代理节点 (Detour)">
        <SelectInput value={parentId} onChange={(e) => setParentId(e.target.value)}>
          <option value="">(直连 - 不使用前置代理)</option>
          {candidates.map((n) => (
            <option key={n.id} value={n.id}>
              {n.tag} ({PROTOCOL_LABELS[n.protocol] ?? n.protocol} · {n.server}:{n.port})
            </option>
          ))}
        </SelectInput>
      </Field>
      <p className="mt-3 text-body-sm text-secondary">
        设置后，发往当前落地节点的网络流量将首先经由选定的前置跳板节点代理转发，形成链式出站通道。
      </p>
      {msg ? <p className="mt-3 text-body-md text-on-error">{msg}</p> : null}
      <div className="mt-5 flex justify-end gap-2">
        <Button variant="secondary" onClick={onClose}>
          取消
        </Button>
        <Button variant="primary" disabled={busy} onClick={() => void handleSave()}>
          {busy ? '保存中...' : '保存链式代理'}
        </Button>
      </div>
    </Modal>
  );
}
