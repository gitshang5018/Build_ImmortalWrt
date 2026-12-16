import { useEffect, useState } from 'react';
import type { SystemSettings } from '../../api/types';
import { getDotStatus, saveDotCert } from '../../api/client';
import type { DotStatus } from '../../api/client';
import { Button, Card, Field, SectionHeader, TextAreaInput, TextInput, Toggle } from '../../components/ui';
import { SettingsLoading, SettingsSaveBar, useSettingsForm } from './shared';

// 本页拥有的字段 (保存时只覆盖这些, 其余取服务器最新值, 见 shared.tsx)。
// DoT 入口端口 (dot_port) 在「DNS 设置」页; 证书/私钥不随主设置保存, 单独提交。
const OWNED_KEYS: readonly (keyof SystemSettings)[] = [
  'dot_tls',
  'acme_enabled',
  'acme_domain',
  'acme_email',
  'acme_dns_token',
];

// DoT 服务 (Android 私人 DNS): 853 TLS 终止开关、ACME 自动证书、手工证书上传
export function DotSettingsPage(): JSX.Element {
  const { form, set, saving, saveMsg, saveOk, handleSave } = useSettingsForm(OWNED_KEYS);

  // DoT 服务证书状态与上传表单 (证书不随主设置保存, 单独提交)
  const [dotStatus, setDotStatus] = useState<DotStatus | null>(null);
  const [certText, setCertText] = useState('');
  const [keyText, setKeyText] = useState('');
  const [dotMsg, setDotMsg] = useState('');
  const [dotOk, setDotOk] = useState(true);
  const [dotSaving, setDotSaving] = useState(false);

  const refreshDotStatus = async (): Promise<void> => {
    try {
      setDotStatus(await getDotStatus());
    } catch {
      setDotStatus(null);
    }
  };

  useEffect(() => {
    void refreshDotStatus();
  }, []);

  const handleSaveDotCert = async (): Promise<void> => {
    if (certText.trim() === '' || keyText.trim() === '') {
      setDotOk(false);
      setDotMsg('请同时粘贴证书与私钥内容');
      return;
    }
    setDotSaving(true);
    setDotMsg('');
    try {
      const res = await saveDotCert(certText, keyText);
      const ok = Boolean(res.success);
      setDotOk(ok);
      setDotMsg(ok ? '证书已保存，DoT 服务会自动重载（不用重启）' : `保存失败：${String(res.error ?? '请重试')}`);
      if (ok) {
        setCertText('');
        setKeyText('');
        await refreshDotStatus();
      }
    } catch {
      setDotOk(false);
      setDotMsg('保存失败，请重试');
    } finally {
      setDotSaving(false);
    }
  };

  if (!form) return <SettingsLoading />;

  return (
    <div className="flex flex-col gap-5">
      <h1 className="text-headline-md text-ink">DoT 服务</h1>

      <Card>
        <SectionHeader
          title="DoT 服务 (Android 私人 DNS)"
          subtitle="外网手机把私人 DNS 填你的域名，走路由器 DNS。Lucky 只能原样转发 853 的加密流量、不能终止 TLS，所以 TLS 在路由器上终止：Lucky 端口转发 TCP 853 → 路由器 853，证书从 Lucky 复制到这里。证书续期后重新粘贴即可，不用重启。DoT 入口端口在「DNS 设置」页修改。"
        />
        <div className="flex flex-col gap-4 p-5 pt-4">
          <div className="flex items-center justify-between gap-3">
            <div>
              <p className="text-body-md text-ink">启用 DoT 服务 (853 端口)</p>
              <p className="text-body-sm text-secondary">
                打开后路由器在 853 上终止 TLS，解密后走 DoT 入口端口（未填时自动用 8853）。还需在路由器防火墙放行外网 TCP 853（LuCI → 网络 → 防火墙 → 通信规则：允许 WAN → 本设备 TCP 853）。
              </p>
            </div>
            <Toggle checked={Boolean(form.dot_tls)} onChange={(v) => set('dot_tls', v)} label="启用 DoT 服务" />
          </div>
          <div className="flex items-center justify-between gap-3">
            <div>
              <p className="text-body-md text-ink">ACME 自动证书</p>
              <p className="text-body-sm text-secondary">sing-box 自动申请/续期 Let's Encrypt 证书并在 853 终止 TLS，不用再从 Lucky 粘贴。目前只支持 Cloudflare Token 的 DNS-01 验证（Token 必填，不用开 80/443 端口）；没填 Token 时 ACME 不生效，下方手工证书继续服务。TLS-ALPN 验证走的是 443 端口、到不了 853，所以暂不支持。</p>
            </div>
            <Toggle checked={Boolean(form.acme_enabled)} onChange={(v) => set('acme_enabled', v)} label="ACME 自动证书" />
          </div>
          {form.acme_enabled ? (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Field label="证书域名" hint="Android 私人 DNS 填的域名">
                <TextInput value={form.acme_domain ?? ''} onChange={(e) => set('acme_domain', e.target.value)} placeholder="dns.example.com" />
              </Field>
              <Field label="邮箱" hint="ACME 账户邮箱">
                <TextInput value={form.acme_email ?? ''} onChange={(e) => set('acme_email', e.target.value)} placeholder="you@example.com" />
              </Field>
              <Field label="Cloudflare API Token" hint={form.acme_dns_token_set ? '已保存，留空不修改' : '必填，DNS-01 验证用，需该域名 DNS 编辑权限'}>
                <TextInput type="password" autoComplete="new-password" value={form.acme_dns_token ?? ''} onChange={(e) => set('acme_dns_token', e.target.value)} placeholder={form.acme_dns_token_set ? '已保存（留空不改）' : 'CF Token'} />
              </Field>
            </div>
          ) : null}
          <p className="text-body-sm text-secondary">
            状态：
            {dotStatus
              ? `开关${dotStatus.enabled ? '已开' : '未开'}，服务${dotStatus.running ? '运行中' : '未运行'}，证书${dotStatus.cert ? '已上传' : '未上传'}，私钥${dotStatus.key ? '已上传' : '未上传'}`
              : '读取中…'}
          </p>
          <Field label="证书 (fullchain.pem 内容)" hint="从 Lucky 的 SSL 证书里导出（安全管理 → SSL证书 → 下载/查看），粘贴 -----BEGIN CERTIFICATE----- 开头的全部内容。">
            <TextAreaInput
              rows={5}
              value={certText}
              onChange={(e) => setCertText(e.target.value)}
              placeholder="-----BEGIN CERTIFICATE-----&#10;...&#10;-----END CERTIFICATE-----"
            />
          </Field>
          <Field label="私钥 (privkey.pem 内容)" hint="与上面证书配对的私钥，粘贴 -----BEGIN PRIVATE KEY-----（或 RSA PRIVATE KEY）开头的全部内容。私钥只存路由器，不会回传。">
            <TextAreaInput
              rows={5}
              value={keyText}
              onChange={(e) => setKeyText(e.target.value)}
              placeholder="-----BEGIN PRIVATE KEY-----&#10;...&#10;-----END PRIVATE KEY-----"
            />
          </Field>
          <div className="flex items-center gap-3">
            <Button onClick={() => void handleSaveDotCert()} disabled={dotSaving}>
              {dotSaving ? '保存中…' : '保存证书'}
            </Button>
            {dotMsg !== '' && <p className={`text-body-sm ${dotOk ? 'text-on-success' : 'text-on-error'}`}>{dotMsg}</p>}
          </div>
        </div>
      </Card>

      <SettingsSaveBar label="保存并应用 DoT 设置" saving={saving} saveMsg={saveMsg} saveOk={saveOk} onSave={handleSave} />
    </div>
  );
}
