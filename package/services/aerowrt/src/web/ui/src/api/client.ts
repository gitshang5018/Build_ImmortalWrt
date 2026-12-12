// 统一的 API 请求层：与旧版 app.js 的 readJSON() 行为一致，
// 后端出错时可能返回纯文本；401 时跳 #/login（已在登录页时不重复跳转）。
// 注意：不能跳 /login.html 再由垫片跳回 #/login——AuthGate 不再拦静态文件，
// 但旧垫片路径多一次往返；直接跳 #/login 最短且无循环。
import type { ApiError, AuthStatus } from './types';

export type JsonValue = Record<string, unknown> | unknown[] | string | number | boolean | null;

function isLoginHash(): boolean {
  return window.location.hash.startsWith('#/login');
}

export async function readJSON(res: Response): Promise<Record<string, any>> {
  if (res.status === 401 && !isLoginHash()) {
    window.location.href = '/#/login';
    return { success: false, error: 'unauthorized' };
  }
  const text = await res.text();
  try {
    return JSON.parse(text) as Record<string, any>;
  } catch {
    return { success: false, error: (text || '').trim() || `HTTP ${res.status}` };
  }
}

export async function apiFetch(path: string, init?: RequestInit): Promise<Record<string, any>> {
  const res = await fetch(path, { cache: 'no-store', ...init });
  return readJSON(res);
}

export async function apiGet<T>(path: string): Promise<T> {
  // no-store: 否则浏览器可能拿缓存的旧 API 响应, 打开控制台要手动刷新才有内容
  const res = await fetch(path, { cache: 'no-store' });
  const data = await readJSON(res);
  return data as T;
}

export async function apiPost(path: string, body?: unknown): Promise<Record<string, any>> {
  return apiFetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

// 登录页专用：直接返回鉴权状态，由页面决定是否跳转回总览
export async function checkAuthStatus(): Promise<AuthStatus> {
  return apiGet<AuthStatus>('/api/auth/status');
}

export async function login(password: string): Promise<boolean> {
  const data = await apiPost('/api/auth/login', { password });
  return Boolean(data.success);
}

// DoT 服务 (Android 私人 DNS) 状态与证书上传
export interface DotStatus {
  success: boolean;
  enabled: boolean;
  running: boolean;
  cert: boolean;
  key: boolean;
}

export async function getDotStatus(): Promise<DotStatus> {
  return apiGet<DotStatus>('/api/dot/status');
}

export async function saveDotCert(cert: string, key: string): Promise<Record<string, any>> {
  return apiPost('/api/dot/cert', { cert, key });
}

export function isApiError(data: unknown): data is ApiError {
  return typeof data === 'object' && data !== null && (data as ApiError).success === false;
}

export function escapeHtml(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}
