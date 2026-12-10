import { useState } from 'react';
import { useApp } from '../../state/appStore';
import { Button, Field, Modal, TextAreaInput, TextInput } from '../ui';

interface ImportModalProps {
  readonly open: boolean;
  readonly onClose: () => void;
}

type ImportTab = 'url' | 'text';

// 导入弹窗：URL 订阅链接导入 / 单节点·Base64 文本导入（与旧版 #modal-import 一致）
export function ImportModal({ open, onClose }: ImportModalProps): JSX.Element {
  const { importNodes } = useApp();
  const [tab, setTab] = useState<ImportTab>('url');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [content, setContent] = useState('');
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');
  const [msgOk, setMsgOk] = useState(true);

  const reset = (): void => {
    setName('');
    setUrl('');
    setContent('');
    setMsg('');
    setTab('url');
  };

  const handleClose = (): void => {
    reset();
    onClose();
  };

  const handleImport = async (): Promise<void> => {
    setBusy(true);
    setMsg('');
    try {
      const payload =
        tab === 'url' ? { url: url.trim(), name: name.trim() } : { content: content.trim() };
      const result = await importNodes(payload);
      if (result) {
        setMsgOk(true);
        setMsg(`成功解析并导入 ${result.imported} 个节点！`);
        window.setTimeout(handleClose, 800);
      }
    } catch (err) {
      setMsgOk(false);
      setMsg(err instanceof Error ? err.message : '导入失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal open={open} onClose={handleClose} title="导入代理节点 / 订阅链接">
      <div className="mb-4 flex gap-2 border-b border-hairline pb-3">
        <Button variant={tab === 'url' ? 'primary' : 'ghost'} size="sm" onClick={() => setTab('url')}>
          URL 订阅链接导入
        </Button>
        <Button variant={tab === 'text' ? 'primary' : 'ghost'} size="sm" onClick={() => setTab('text')}>
          单节点 / Base64 文本导入
        </Button>
      </div>

      {tab === 'url' ? (
        <div className="flex flex-col gap-4">
          <Field label="订阅名称 (可选)">
            <TextInput value={name} onChange={(e) => setName(e.target.value)} placeholder="优质机场 01" />
          </Field>
          <Field label="订阅链接 (HTTP / HTTPS)">
            <TextInput
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://example.com/subscribe/xxx"
              inputMode="url"
            />
          </Field>
        </div>
      ) : (
        <div className="flex flex-col gap-4">
          <Field label="粘贴订阅 Base64 文本或单节点链接" hint="支持 vless://, trojan://, ss://, 或 Base64 订阅全文">
            <TextAreaInput
              rows={8}
              value={content}
              onChange={(e) => setContent(e.target.value)}
              placeholder="vless://...&#10;trojan://...&#10;ss://..."
            />
          </Field>
        </div>
      )}

      {msg ? (
        <p className={`mt-4 text-body-md ${msgOk ? 'text-on-success' : 'text-on-error'}`}>{msg}</p>
      ) : null}

      <div className="mt-5 flex justify-end gap-2">
        <Button variant="secondary" onClick={handleClose}>
          取消
        </Button>
        <Button
          variant="primary"
          disabled={busy || (tab === 'url' ? url.trim() === '' : content.trim() === '')}
          onClick={() => void handleImport()}
        >
          {busy ? '导入中...' : '立即导入'}
        </Button>
      </div>
    </Modal>
  );
}
