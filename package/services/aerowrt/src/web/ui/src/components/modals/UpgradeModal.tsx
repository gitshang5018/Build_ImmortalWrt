import { useEffect, useRef, useState } from 'react';
import { apiGet, apiPost } from '../../api/client';
import { PROXY_OPTIONS } from '../../data/labels';
import { useApp } from '../../state/appStore';
import { Button, Field, Modal, SelectInput, TextInput } from '../ui';

interface UpgradeModalProps {
  readonly open: boolean;
  readonly onClose: () => void;
}

// 在线更新弹窗: 插件本体 + sing-box 内核, 打开即自动检测
export function UpgradeModal({ open, onClose }: UpgradeModalProps): JSX.Element {
  const { coreVersion, checkUpdate, triggerUpgrade, loadStatus, loadLogs } = useApp();
  const [proxy, setProxy] = useState('https://ghproxy.net/');
  const [customProxy, setCustomProxy] = useState('');
  const [latestText, setLatestText] = useState('正在检测最新版本...');
  const [msg, setMsg] = useState('');
  const [msgOk, setMsgOk] = useState(true);
  const [busy, setBusy] = useState(false);
  const [pluginCurrent, setPluginCurrent] = useState('');
  const [pluginLatest, setPluginLatest] = useState('');
  const [pluginHasUpdate, setPluginHasUpdate] = useState(false);
  const [pluginMsg, setPluginMsg] = useState('');
  const [pluginMsgOk, setPluginMsgOk] = useState(true);
  const [pluginBusy, setPluginBusy] = useState(false);
  const pollRef = useRef<number | null>(null);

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

  const doPluginCheck = async (): Promise<void> => {
    setPluginLatest('正在检测...');
    try {
      const data = await apiGet<Record<string, any>>(
        `/api/plugin/check?proxy=${encodeURIComponent(effectiveProxy)}`,
      );
      setPluginCurrent(String(data.current_version || ''));
      if (!data.success) {
        setPluginLatest('检测失败');
        setPluginMsg(String(data.message || ''));
        setPluginMsgOk(false);
        return;
      }
      setPluginLatest(String(data.latest_version || ''));
      setPluginHasUpdate(Boolean(data.has_update));
      setPluginMsg('');
    } catch {
      setPluginLatest('检测失败');
    }
  };

  const stopPoll = (): void => {
    if (pollRef.current !== null) {
      window.clearInterval(pollRef.current);
      pollRef.current = null;
    }
  };

  const pollPluginStatus = (): void => {
    stopPoll();
    pollRef.current = window.setInterval(() => {
      void (async () => {
        try {
          const data = await apiGet<Record<string, any>>('/api/plugin/update/status');
          const status = String(data.status || '');
          setPluginMsg(String(data.message || ''));
          if (data.current_version) setPluginCurrent(String(data.current_version));
          if (status === 'done' || status === 'up_to_date') {
            stopPoll();
            setPluginBusy(false);
            setPluginMsgOk(true);
            setPluginHasUpdate(false);
            void loadStatus();
            void loadLogs();
            void doPluginCheck();
          } else if (status === 'failed') {
            stopPoll();
            setPluginBusy(false);
            setPluginMsgOk(false);
          } else {
            setPluginMsgOk(true);
          }
        } catch {
          // 安装中服务重启, 接口暂时不可达, 继续等
          setPluginMsg('服务重启中，等待恢复');
          setPluginMsgOk(true);
        }
      })();
    }, 2000);
  };

  useEffect(() => {
    if (open) {
      setMsg('');
      setPluginMsg('');
      void doCheck();
      void doPluginCheck();
    } else {
      stopPoll();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open ]);

  useEffect(() => stopPoll, []);

  const handlePluginUpdate = async (): Promise<void> => {
    setPluginBusy(true);
    setPluginMsgOk(true);
    setPluginMsg('正在开始更新');
    try {
      const data = await apiPost('/api/plugin/update', { proxy: effectiveProxy });
      if (!data.success) {
        setPluginBusy(false);
        setPluginMsgOk(false);
        setPluginMsg(String(data.message || '更新触发失败'));
        return;
      }
      pollPluginStatus();
    } catch (err) {
      setPluginBusy(false);
      setPluginMsgOk(false);
      setPluginMsg(`更新触发失败: ${err instanceof Error ? err.message : '未知错误'}`);
    }
  };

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
    <Modal open={open} onClose={onClose} title="在线更新">
      <div className="flex flex-col gap-4">
        <div className="flex items-center justify-between border-b border-hairline pb-3">
          <span className="text-body-md text-secondary">插件当前版本</span>
          <span className="font-mono text-mono-md font-medium text-ink">{pluginCurrent || '未知'}</span>
        </div>
        <div className="flex items-center justify-between border-b border-hairline pb-3">
          <span className="text-body-md text-secondary">插件最新版本</span>
          <span className="font-mono text-mono-md font-medium text-ink">
            {pluginLatest}
            {pluginLatest && pluginLatest !== '正在检测...' && pluginLatest !== '检测失败'
              ? pluginHasUpdate
                ? '，发现更新'
                : '，已是最新'
              : ''}
          </span>
        </div>
        {pluginMsg ? (
          <p className={`break-all font-mono text-mono-sm ${pluginMsgOk ? 'text-on-success' : 'text-on-error'}`}>
            {pluginMsg}
          </p>
        ) : null}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" disabled={pluginBusy} onClick={() => void doPluginCheck()}>
            检查插件更新
          </Button>
          <Button
            variant="primary"
            disabled={pluginBusy || !pluginHasUpdate}
            onClick={() => void handlePluginUpdate()}
          >
            {pluginBusy ? '更新中...' : '更新插件'}
          </Button>
        </div>
        <div className="flex items-center justify-between border-b border-hairline pb-3">
          <span className="text-body-md text-secondary">内核当前版本</span>
          <span className="font-mono text-mono-md font-medium text-ink">Sing-box {coreVersion || '未知'}</span>
        </div>
        <div className="flex items-center justify-between border-b border-hairline pb-3">
          <span className="text-body-md text-secondary">内核最新版本</span>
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
          重新检测内核
        </Button>
        <Button variant="primary" disabled={busy} onClick={() => void handleUpgrade()}>
          {busy ? '升级中...' : '一键升级内核'}
        </Button>
      </div>
    </Modal>
  );
}
