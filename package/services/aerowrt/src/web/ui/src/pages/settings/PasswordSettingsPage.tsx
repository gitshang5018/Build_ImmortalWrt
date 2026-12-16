import { useState } from 'react';
import { useApp } from '../../state/appStore';
import { Button, Card, Field, SectionHeader, TextInput } from '../../components/ui';

// 登录密码: 控制中心登录密码 (单独 API, 不随主设置保存)
export function PasswordSettingsPage(): JSX.Element {
  const { auth, saveConsolePassword } = useApp();
  const [curPw, setCurPw] = useState('');
  const [newPw, setNewPw] = useState('');
  const [confirmPw, setConfirmPw] = useState('');
  const [pwMsg, setPwMsg] = useState('');
  const [pwOk, setPwOk] = useState(true);
  const [pwSaving, setPwSaving] = useState(false);

  const handleSavePassword = async (): Promise<void> => {
    if (newPw === '' || confirmPw === '') {
      setPwOk(false);
      setPwMsg('请完整填写新密码和确认密码');
      return;
    }
    if (newPw !== confirmPw) {
      setPwOk(false);
      setPwMsg('两次输入的新密码不一致，请重新输入');
      return;
    }
    setPwSaving(true);
    setPwMsg('');
    try {
      const res = await saveConsolePassword(curPw, newPw);
      setPwOk(res.ok);
      if (res.ok) {
        setPwMsg('登录密码已保存，即将跳转到登录页，请使用新密码重新登录');
        setCurPw('');
        setNewPw('');
        setConfirmPw('');
        window.setTimeout(() => {
          window.location.hash = '#/login';
          window.location.reload();
        }, 1200);
      } else {
        setPwMsg('保存失败：当前密码错误或新密码至少 4 位');
      }
    } catch {
      setPwOk(false);
      setPwMsg('保存失败，请重试');
    } finally {
      setPwSaving(false);
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <h1 className="text-headline-md text-ink">登录密码</h1>

      <Card>
        <SectionHeader
          title="控制中心登录密码"
          subtitle={
            auth?.password_set
              ? '已设置登录密码。修改密码后所有已登录会话立即失效，需重新登录。'
              : '尚未设置登录密码，控制中心目前无需登录即可访问。设置后访问控制中心需先登录。'
          }
        />
        <div className="flex flex-col gap-4 p-5 pt-4">
          {auth?.password_set ? (
            <Field label="当前密码">
              <TextInput type="password" value={curPw} onChange={(e) => setCurPw(e.target.value)} autoComplete="current-password" />
            </Field>
          ) : null}
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field label="新密码" hint="至少 4 位">
              <TextInput type="password" value={newPw} onChange={(e) => setNewPw(e.target.value)} autoComplete="new-password" />
            </Field>
            <Field label="确认新密码">
              <TextInput type="password" value={confirmPw} onChange={(e) => setConfirmPw(e.target.value)} autoComplete="new-password" />
            </Field>
          </div>
          <p className="text-body-sm text-secondary">
            仅保存加盐哈希，服务端不保存明文密码；修改密码后所有已登录会话立即失效。
          </p>
          {pwMsg ? (
            <p className={`text-body-md ${pwOk ? 'text-on-success' : 'text-on-error'}`}>{pwMsg}</p>
          ) : null}
          <div>
            <Button variant="primary" disabled={pwSaving} onClick={() => void handleSavePassword()}>
              {pwSaving ? '保存中...' : '保存登录密码'}
            </Button>
          </div>
        </div>
      </Card>
    </div>
  );
}
