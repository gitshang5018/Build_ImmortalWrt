import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { checkAuthStatus, login } from '../api/client';
import { APP_SUBTITLE, APP_TITLE } from '../data/labels';
import { AmbientBackground } from '../components/glass';
import { Button, Icon, TextInput } from '../components/ui';

// 登录页：与旧版 login.html 一致的独立深色卡片。
// 加载时先查 /api/auth/status：未设密码或已登录 → 直接回总览。
export function LoginPage(): JSX.Element {
  const navigate = useNavigate();
  const [password, setPassword] = useState('');
  const [showPw, setShowPw] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [checking, setChecking] = useState(true);

  useEffect(() => {
    let cancelled = false;
    checkAuthStatus()
      .then((st) => {
        if (cancelled) return;
        if (!st.password_set || st.authenticated) {
          navigate('/', { replace: true });
        } else {
          setChecking(false);
        }
      })
      .catch(() => {
        if (!cancelled) setChecking(false);
      });
    return () => {
      cancelled = true;
    };
  }, [navigate]);

  const handleSubmit = async (e: React.FormEvent): Promise<void> => {
    e.preventDefault();
    if (password.trim() === '') {
      setError('请输入登录密码');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const ok = await login(password);
      if (ok) {
        navigate('/', { replace: true });
      } else {
        setError('密码错误，请重试');
        setPassword('');
      }
    } catch {
      setError('登录失败，请检查网络后重试');
    } finally {
      setBusy(false);
    }
  };

  if (checking) {
    return (
      <div className="relative flex min-h-screen items-center justify-center">
        <AmbientBackground />
        <p className="relative z-10 text-body-md text-secondary">正在检查登录状态...</p>
      </div>
    );
  }

  return (
    <div className="relative flex min-h-screen items-center justify-center px-4">
      <AmbientBackground />
      <div className="glass-panel relative z-10 w-full max-w-sm p-8">
        <div className="mb-6 text-center">
          <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-inner bg-gradient-to-br from-[#00E5FF] to-[#6366F1] text-label-lg font-semibold text-[#06080D] shadow-glow">
            AW
          </div>
          <h1 className="text-headline-md text-ink">{APP_TITLE}</h1>
          <p className="mt-1 text-body-sm text-secondary">{APP_SUBTITLE}</p>
        </div>
        <form onSubmit={(e) => void handleSubmit(e)} className="flex flex-col gap-4">
          <div>
            <label htmlFor="login-password" className="mb-1.5 block text-label-lg text-ink">
              登录密码
            </label>
            <div className="relative">
              <TextInput
                id="login-password"
                type={showPw ? 'text' : 'password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="请输入控制中心登录密码"
                autoComplete="current-password"
                autoFocus
                className="pr-10"
              />
              <button
                type="button"
                aria-label={showPw ? '隐藏密码' : '显示密码'}
                onClick={() => setShowPw(!showPw)}
                className="absolute right-2 top-1/2 -translate-y-1/2 rounded-control p-1 text-secondary hover:text-ink"
              >
                <Icon name={showPw ? 'eyeOff' : 'eye'} className="h-4 w-4" />
              </button>
            </div>
          </div>
          {error ? (
            <p role="alert" className="rounded-inner bg-error-bg px-3 py-2 text-body-md text-on-error">
              {error}
            </p>
          ) : null}
          <Button type="submit" variant="primary" disabled={busy} className="w-full">
            {busy ? '登录中...' : '进入控制中心'}
          </Button>
        </form>
        <p className="mt-4 text-center text-body-sm text-tertiary">
          首次使用请在「设置」页面中设置登录密码
        </p>
      </div>
    </div>
  );
}
