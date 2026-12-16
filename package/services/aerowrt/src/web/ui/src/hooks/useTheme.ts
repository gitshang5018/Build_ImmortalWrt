import { useCallback, useEffect, useState } from 'react';

// 主题三态：system（跟随系统）/ dark / light，深色为默认（无存储偏好时 dark），
// 与旧版 localStorage 键 aerowrt-theme 兼容
// （旧版还兼容 v2rayn-theme 读键，写入只写新键）。
export type ThemeMode = 'system' | 'dark' | 'light';

const STORAGE_KEY = 'aerowrt-theme';
const LEGACY_KEY = 'v2rayn-theme';

function readStoredMode(): ThemeMode {
  try {
    const v = localStorage.getItem(STORAGE_KEY) || localStorage.getItem(LEGACY_KEY) || 'dark';
    if (v === 'dark' || v === 'light' || v === 'system') return v;
    return 'dark';
  } catch {
    return 'dark';
  }
}

function isSystemDark(): boolean {
  return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

export function useTheme(): { mode: ThemeMode; cycleTheme: () => void; isDark: boolean } {
  const [mode, setMode] = useState<ThemeMode>(readStoredMode);
  const [isDark, setIsDark] = useState<boolean>(
    () => mode === 'dark' || (mode === 'system' && isSystemDark()),
  );

  useEffect(() => {
    const apply = (m: ThemeMode): void => {
      const dark = m === 'dark' || (m === 'system' && isSystemDark());
      setIsDark(dark);
      document.documentElement.classList.toggle('dark', dark);
    };
    apply(mode);
    try {
      localStorage.setItem(STORAGE_KEY, mode);
    } catch {
      /* 忽略 */
    }
    if (mode !== 'system') return;
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = (): void => apply('system');
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, [mode]);

  const cycleTheme = useCallback(() => {
    setMode((m) => (m === 'system' ? 'dark' : m === 'dark' ? 'light' : 'system'));
  }, []);

  return { mode, cycleTheme, isDark };
}
