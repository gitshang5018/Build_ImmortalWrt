import { useEffect, useState } from 'react';
import { PROXY_OPTIONS } from '../../data/labels';
import { useApp } from '../../state/appStore';
import { Button, Field, Modal, SelectInput, TextInput } from '../ui';

interface UpgradeModalProps {
  readonly open: boolean;
  readonly onClose: () => void;
}

// 内核升级弹窗（与旧版 #modal-upgrade 一致）：打开即自动检测
export function UpgradeModal({ open, onClose }: UpgradeModalProps): JSX.Element {
  const { coreVersion, checkUpdate, triggerUpgrade, loadStatus, loadLogs } = useApp();
  const [proxy, setProxy] = useState('https://ghproxy.net/');
  const [customProxy, setCustomProxy] = useState('');
  const [latestText, setLatestText] = useState('正在检测最新版本...');
  const [msg, setMsg] = useState('');
  const [msgOk, setMsgOk] = useState(true);
  const [busy, setBusy] = useState(false);

  const effectiveProxy = proxy === 'custom' ? customProxy.trim() : proxy === 'direct' ? '' : proxy;

  const doCheck = async (): Promise<void> => {
    setLatestText('正在检测最新版本...');
    setMsg('');
    const data = await checkUpdate(effectiveProxy);
    if (!data) {
      setLatestText('检测超时，可选择 GitHub 镜像代理重试');
      return;
    }
    setLatestText(`${data.latest_version || '检测失败'} (${data.has_update ? '发现更新' : '已是最新'})`);
    if (data.download_url) {
      setMsg(`下载地址: ${data.download_url}`);
    }
  };

  useEffect(() => {
    if (open) {
      setMsg('');
      void doCheck();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open ]);

  const handleUpgrade = async (): Promise<void> => {
    setBusy(true);
    setMsg('正在向后台发送升级指令并拉取二进制包...');
    setMsgOk(true);
    try {
      const data = await triggerUpgrade(effectiveProxy);
      if (!data) {
        setMsgOk(false);
        setMsg('升级触发失败: 无响应');
        return;
      }
      if (!data.success) {
        setMsgOk(false);
        setMsg(`升级失败: ${data.message || '未知错误'}`);
        return;
      }
      setMsgOk(true);
      setMsg(data.message || '升级成功！');
      window.setTimeout(() => {
        onClose();
        void loadStatus();
        void loadLogs();
      }, 1500);
    } catch (err) {
      setMsgOk(false);
      setMsg(`升级触发失败: ${err instanceof Error ? err.message : '未知错误'}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal open={open} onClose={onClose} title="在线升级内核 (Sing-box / Xray)">
      <div className="flex flex-col gap-4">
        <div className="flex items-center justify-between border-b border-hairline pb-3">
          <span className="text-body-md text-secondary">当前运行版本</span>
          <span className="font-mono text-mono-md font-medium text-ink">Sing-box {coreVersion || '未知'}</span>
        </div>
        <div className="flex items-center justify-between border-b border-hairline pb-3">
          <span className="text-body-md text-secondary">GitHub 官方最新版本</span>
          <span className="font-mono text-mono-md font-medium text-ink">{latestText}</span>
        </div>
        <Field label="GitHub 加速代理镜像源">
          <SelectInput value={proxy} onChange={(e) => setProxy(e.target.value)}>
            {PROXY_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </SelectInput>
        </Field>
        {proxy === 'custom' ? (
          <Field label="自定义代理前缀 URL">
            <TextInput value={customProxy} onChange={(e) => setCustomProxy(e.target.value)} placeholder="https://ghproxy.example.com/" />
          </Field>
        ) : null}
        {msg ? (
          <p className={`break-all font-mono text-mono-sm ${msgOk ? 'text-on-success' : 'text-on-error'}`}>
            {msg}
          </p>
        ) : null}
      </div>
      <div className="mt-5 flex justify-between gap-2">
        <Button variant="secondary" onClick={() => void doCheck()}>
          重新检测
        </Button>
        <Button variant="primary" disabled={busy} onClick={() => void handleUpgrade()}>
          {busy ? '升级中...' : '一键升级'}
        </Button>
      </div>
    </Modal>
  );
}
