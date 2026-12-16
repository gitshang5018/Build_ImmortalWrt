import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch, apiGet } from '../api/client';

// 连接/流量数据（后端转发 sing-box Clash API）：仪表盘流量曲线与
// 「连接与流量」面板共用。速率由累计流量差分算出，history 保留最近
// 40 个采样点供 SVG 曲线绘制；全部为真实接口数据，无数据时如实为空。

export interface Conn {
  id: string;
  upload: number;
  download: number;
  chains?: string[];
  rule?: string;
  metadata: {
    network?: string;
    sourceIP?: string;
    destinationIP?: string;
    destinationPort?: string;
    host?: string;
  };
}

export interface ConnData {
  success: boolean;
  error?: string;
  download_total: number;
  upload_total: number;
  total: number;
  connections: Conn[];
}

export interface TrafficSample {
  up: number;
  down: number;
}

export function fmtBytes(n: number): string {
  if (n < 1024) return `${Math.round(n)} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

export interface UseConnections {
  readonly data: ConnData | null;
  readonly speed: TrafficSample;
  readonly history: TrafficSample[];
  readonly reload: () => Promise<void>;
  readonly closeConn: (id?: string) => Promise<void>;
}

export function useConnections(intervalMs = 3000): UseConnections {
  const [data, setData] = useState<ConnData | null>(null);
  const [speed, setSpeed] = useState<TrafficSample>({ up: 0, down: 0 });
  const [history, setHistory] = useState<TrafficSample[]>([]);
  const prev = useRef<{ up: number; down: number; t: number } | null>(null);

  const load = useCallback(async () => {
    try {
      const d = await apiGet<ConnData>('/api/connections');
      setData(d);
      const now = Date.now();
      if (prev.current && d.success) {
        const dt = (now - prev.current.t) / 1000;
        if (dt > 0) {
          const sample: TrafficSample = {
            up: Math.max(0, (d.upload_total - prev.current.up) / dt),
            down: Math.max(0, (d.download_total - prev.current.down) / dt),
          };
          setSpeed(sample);
          setHistory((h) => [...h.slice(-39), sample]);
        }
      }
      if (d.success) prev.current = { up: d.upload_total, down: d.download_total, t: now };
    } catch {
      /* 忽略轮询失败 */
    }
  }, []);

  useEffect(() => {
    void load();
    const timer = window.setInterval(() => void load(), intervalMs);
    return () => window.clearInterval(timer);
  }, [load, intervalMs]);

  const closeConn = useCallback(
    async (id?: string): Promise<void> => {
      await apiFetch(id ? `/api/connections?id=${encodeURIComponent(id)}` : '/api/connections', {
        method: 'DELETE',
      });
      void load();
    },
    [load],
  );

  return { data, speed, history, reload: load, closeConn };
}
