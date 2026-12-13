import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import type {
  AuthStatus,
  CoreCheckResult,
  CoreUpgradeResult,
  ImportResult,
  Node,
  OutboundGroup,
  StatusResponse,
  Subscription,
  SystemSettings,
} from '../api/types';
import { apiGet, apiPost } from '../api/client';

// 全局应用状态：与旧版 app.js 的全局变量 + load*/save* 函数一一对应。
// 数据加载策略：初始化时并行拉取；常驻轮询：日志 3 秒、状态 5 秒、节点 30 秒；
// 切回页面时立即刷新状态与节点；其余数据在初始化与操作成功后刷新。

export interface AppStore {
  readonly status: StatusResponse | null;
  readonly nodes: Node[];
  readonly subscriptions: Subscription[];
  readonly groups: OutboundGroup[];
  readonly settings: SystemSettings | null;
  readonly logs: string[];
  readonly auth: AuthStatus | null;
  readonly coreVersion: string;
  readonly activeNodeId: string;
  readonly loadStatus: () => Promise<void>;
  readonly loadNodes: () => Promise<void>;
  readonly loadSubscriptions: () => Promise<void>;
  readonly loadGroups: () => Promise<void>;
  readonly loadSettings: () => Promise<void>;
  readonly loadLogs: () => Promise<void>;
  readonly checkAuthStatus: () => Promise<void>;
  readonly clearLogsDisplay: () => void;
  readonly pingSingleNode: (nodeId: string, testUrl?: string) => Promise<Record<string, number>>;
  readonly pingAllNodes: () => Promise<Record<string, number>>;
  readonly switchNode: (nodeId: string) => Promise<boolean>;
  readonly deleteNode: (nodeId: string) => Promise<boolean>;
  readonly deleteSelectedNodes: (ids: string[]) => Promise<boolean>;
  readonly importNodes: (payload: { url?: string; content?: string; name?: string }) => Promise<ImportResult | null>;
  readonly updateSubscription: (url: string) => Promise<ImportResult | null>;
  readonly deleteSubscription: (id: string, url: string, alsoDeleteNodes: boolean) => Promise<boolean>;
  readonly saveChain: (nodeId: string, chainNodeId: string) => Promise<boolean>;
  readonly saveNode: (node: Node) => Promise<boolean>;
  readonly saveGroup: (group: OutboundGroup) => Promise<boolean>;
  readonly deleteGroup: (id: string) => Promise<boolean>;
  readonly saveSettings: (payload: Partial<SystemSettings>) => Promise<boolean>;
  readonly saveConsolePassword: (currentPassword: string, newPassword: string) => Promise<{ ok: boolean; message: string }>;
  readonly logout: () => Promise<void>;
  readonly checkUpdate: (proxy: string) => Promise<CoreCheckResult | null>;
  readonly triggerUpgrade: (proxy: string) => Promise<CoreUpgradeResult | null>;
  readonly restartCore: () => Promise<boolean>;
  readonly setActiveNodeId: (id: string) => void;
}

const AppContext = createContext<AppStore | null>(null);

export function useApp(): AppStore {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used inside AppProvider');
  return ctx;
}

interface AppProviderProps {
  readonly children: ReactNode;
}

export function AppProvider({ children }: AppProviderProps): JSX.Element {
  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [nodes, setNodes] = useState<Node[]>([]);
  const [subscriptions, setSubscriptions] = useState<Subscription[]>([]);
  const [groups, setGroups] = useState<OutboundGroup[]>([]);
  const [settings, setSettings] = useState<SystemSettings | null>(null);
  const [logs, setLogs] = useState<string[]>([]);
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [activeNodeId, setActiveNodeId] = useState('');
  const logTimerRef = useRef<number | null>(null);
  const statusTimerRef = useRef<number | null>(null);
  const nodesTimerRef = useRef<number | null>(null);

  const coreVersion = status?.core_version ?? '';

  const loadStatus = useCallback(async () => {
    try {
      const data = await apiGet<StatusResponse>('/api/status');
      setStatus(data);
      if (data.active_node) setActiveNodeId(data.active_node);
    } catch {
      /* 忽略，界面保持旧值 */
    }
  }, []);

  const loadNodes = useCallback(async () => {
    try {
      const data = await apiGet<Node[]>('/api/nodes');
      setNodes(Array.isArray(data) ? data : []);
    } catch {
      /* 忽略 */
    }
  }, []);

  const loadSubscriptions = useCallback(async () => {
    try {
      const data = await apiGet<Subscription[]>('/api/subscriptions');
      setSubscriptions(Array.isArray(data) ? data : []);
    } catch {
      /* 忽略 */
    }
  }, []);

  const loadGroups = useCallback(async () => {
    try {
      const data = await apiGet<OutboundGroup[]>('/api/groups');
      setGroups(Array.isArray(data) ? data : []);
    } catch {
      /* 忽略 */
    }
  }, []);

  const loadSettings = useCallback(async () => {
    try {
      const data = await apiGet<SystemSettings>('/api/settings');
      setSettings(data);
    } catch {
      /* 忽略 */
    }
  }, []);

  const loadLogs = useCallback(async () => {
    try {
      const data = await apiGet<{ logs: string[] }>('/api/logs');
      setLogs(Array.isArray(data.logs) ? data.logs : []);
    } catch {
      /* 忽略 */
    }
  }, []);

  const checkAuthStatus = useCallback(async () => {
    try {
      const data = await apiGet<AuthStatus>('/api/auth/status');
      setAuth(data);
    } catch {
      /* 忽略 */
    }
  }, []);

  const clearLogsDisplay = useCallback(() => {
    setLogs(['控制台日志已清空']);
  }, []);

  const applyPingResult = useCallback((result: Record<string, number>) => {
    setNodes((prev) =>
      prev.map((n) => (result[n.id] !== undefined ? { ...n, delay_ms: result[n.id] } : n)),
    );
  }, []);

  const pingSingleNode = useCallback(
    async (nodeId: string, testUrl?: string) => {
      const data = await apiPost('/api/nodes/ping', testUrl ? { id: nodeId, test_url: testUrl } : { id: nodeId });
      const result = data as Record<string, number>;
      applyPingResult(result);
      return result;
    },
    [applyPingResult],
  );

  const pingAllNodes = useCallback(async () => {
    const data = await apiPost('/api/nodes/ping');
    const result = data as Record<string, number>;
    applyPingResult(result);
    return result;
  }, [applyPingResult]);

  const switchNode = useCallback(
    async (nodeId: string) => {
      const data = await apiPost('/api/nodes/switch', { node_id: nodeId });
      if (data.success) {
        setActiveNodeId(nodeId);
        await loadLogs();
        return true;
      }
      return false;
    },
    [loadLogs],
  );

  const deleteNode = useCallback(async (nodeId: string) => {
    const data = await apiPost('/api/nodes/delete', { id: nodeId });
    if (data.success) {
      setNodes((prev) => prev.filter((n) => n.id !== nodeId));
      return true;
    }
    return false;
  }, []);

  const deleteSelectedNodes = useCallback(
    async (ids: string[]) => {
      const data = await apiPost('/api/nodes/delete', { ids });
      if (data.success) {
        await loadNodes();
        return true;
      }
      return false;
    },
    [loadNodes],
  );

  const importNodes = useCallback(
    async (payload: { url?: string; content?: string; name?: string }) => {
      const res = await fetch('/api/nodes/import', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      if (!res.ok) {
        const errText = await res.text();
        throw new Error(errText || `HTTP ${res.status}`);
      }
      const data = (await res.json()) as ImportResult;
      await Promise.all([loadNodes(), loadStatus(), loadSubscriptions(), loadLogs()]);
      return data;
    },
    [loadNodes, loadStatus, loadSubscriptions, loadLogs],
  );

  const updateSubscription = useCallback(
    async (url: string) => {
      const data = await apiPost('/api/nodes/import', { url });
      if (data.success) {
        await Promise.all([loadNodes(), loadStatus(), loadSubscriptions()]);
        return data as unknown as ImportResult;
      }
      return null;
    },
    [loadNodes, loadStatus, loadSubscriptions],
  );

  const deleteSubscription = useCallback(
    async (id: string, url: string, alsoDeleteNodes: boolean) => {
      const data = await apiPost('/api/subscriptions/delete', { id, url, also_delete_nodes: alsoDeleteNodes });
      if (data.success) {
        await Promise.all([loadSubscriptions(), loadNodes(), loadStatus()]);
        return true;
      }
      return false;
    },
    [loadSubscriptions, loadNodes, loadStatus],
  );

  const saveChain = useCallback(
    async (nodeId: string, chainNodeId: string) => {
      const data = await apiPost('/api/nodes/chain', { node_id: nodeId, chain_node_id: chainNodeId });
      if (data.success) {
        await Promise.all([loadNodes(), loadLogs()]);
        return true;
      }
      return false;
    },
    [loadNodes, loadLogs],
  );

  const saveNode = useCallback(
    async (node: Node) => {
      const isEdit = node.id !== '';
      const data = await apiPost(isEdit ? '/api/nodes/edit' : '/api/nodes/add', node);
      if (data.success) {
        await Promise.all([loadNodes(), loadStatus(), loadLogs()]);
        return true;
      }
      return false;
    },
    [loadNodes, loadStatus, loadLogs],
  );

  const saveGroup = useCallback(
    async (group: OutboundGroup) => {
      const data = await apiPost('/api/groups', group);
      if (data.success) {
        await Promise.all([loadGroups(), loadLogs()]);
        return true;
      }
      return false;
    },
    [loadGroups, loadLogs],
  );

  const deleteGroup = useCallback(
    async (id: string) => {
      const data = await apiPost('/api/groups/delete', { id });
      if (data.success) {
        await Promise.all([loadGroups(), loadLogs()]);
        return true;
      }
      return false;
    },
    [loadGroups, loadLogs],
  );

  const saveSettings = useCallback(
    async (payload: Partial<SystemSettings>) => {
      const data = await apiPost('/api/settings', payload);
      if (data.success) {
        // 必须重新拉 settings: 否则全局 settings 仍是旧值, 切到别的页面再回来表单被旧值覆盖
        await Promise.all([loadStatus(), loadSettings(), loadLogs()]);
        return true;
      }
      return false;
    },
    [loadStatus, loadSettings, loadLogs],
  );

  const saveConsolePassword = useCallback(async (currentPassword: string, newPassword: string) => {
    const data = await apiPost('/api/auth/password', {
      current_password: currentPassword,
      new_password: newPassword,
    });
    if (data.success) {
      return { ok: true, message: String(data.message ?? '登录密码已保存，请重新登录') };
    }
    return { ok: false, message: String(data.message ?? data.error ?? '保存失败') };
  }, []);

  const logout = useCallback(async () => {
    try {
      await apiPost('/api/auth/logout');
    } catch {
      /* 无论成功与否都跳登录页（与旧版一致） */
    }
    window.location.href = '/#/login';
  }, []);

  const checkUpdate = useCallback(async (proxy: string) => {
    try {
      const data = await apiGet<CoreCheckResult>(
        `/api/core/check?core=sing-box&proxy=${encodeURIComponent(proxy)}`,
      );
      return data;
    } catch {
      return null;
    }
  }, []);

  const triggerUpgrade = useCallback(async (proxy: string) => {
    const data = await apiPost('/api/core/upgrade', { core: 'sing-box', proxy });
    return data as unknown as CoreUpgradeResult;
  }, []);

  const restartCore = useCallback(async () => {
    const data = await apiPost('/api/core/restart');
    await loadStatus();
    return Boolean(data.success);
  }, [loadStatus]);

  // 初始化：与旧版 DOMContentLoaded 顺序一致，并行拉取；常驻轮询：日志 3 秒、
  // 状态 5 秒、节点 30 秒；切回页面时立即刷新状态与节点（开着页面回来不再是旧数据）
  useEffect(() => {
    const loadAll = (): void => {
      void checkAuthStatus();
      void loadStatus();
      void loadNodes();
      void loadSubscriptions();
      void loadSettings();
      void loadGroups();
      void loadLogs();
    };
    loadAll();
    // 首屏偶发请求失败/竞态时自动补拉, 不用手动刷新页面
    const retry1 = window.setTimeout(loadAll, 1000);
    const retry2 = window.setTimeout(loadAll, 3000);
    if (logTimerRef.current === null) {
      logTimerRef.current = window.setInterval(() => {
        void loadLogs();
      }, 3000);
    }
    if (statusTimerRef.current === null) {
      statusTimerRef.current = window.setInterval(() => {
        void loadStatus();
      }, 5000);
    }
    if (nodesTimerRef.current === null) {
      nodesTimerRef.current = window.setInterval(() => {
        void loadNodes();
      }, 30000);
    }
    const onVisible = (): void => {
      if (document.visibilityState === 'visible') {
        void loadStatus();
        void loadNodes();
      }
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      window.clearTimeout(retry1);
      window.clearTimeout(retry2);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [checkAuthStatus, loadStatus, loadNodes, loadSettings, loadGroups, loadLogs]);

  const value = useMemo<AppStore>(
    () => ({
      status,
      nodes,
      subscriptions,
      groups,
      settings,
      logs,
      auth,
      coreVersion,
      activeNodeId,
      loadStatus,
      loadNodes,
      loadSubscriptions,
      loadGroups,
      loadSettings,
      loadLogs,
      checkAuthStatus,
      clearLogsDisplay,
      pingSingleNode,
      pingAllNodes,
      switchNode,
      deleteNode,
      deleteSelectedNodes,
      importNodes,
      updateSubscription,
      deleteSubscription,
      saveChain,
      saveNode,
      saveGroup,
      deleteGroup,
      saveSettings,
      saveConsolePassword,
      logout,
      checkUpdate,
      triggerUpgrade,
      restartCore,
      setActiveNodeId,
    }),
    [
      status, nodes, subscriptions, groups, settings, logs, auth, coreVersion, activeNodeId,
      loadStatus, loadNodes, loadSubscriptions, loadGroups, loadSettings, loadLogs,
      checkAuthStatus, clearLogsDisplay, pingSingleNode, pingAllNodes, switchNode,
      deleteNode, deleteSelectedNodes, importNodes, updateSubscription, deleteSubscription,
      saveChain, saveNode, saveGroup, deleteGroup, saveSettings, saveConsolePassword,
      logout, checkUpdate, triggerUpgrade, restartCore,
    ],
  );

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}
