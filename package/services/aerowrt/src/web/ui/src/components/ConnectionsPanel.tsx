import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch, apiGet } from '../api/client';
import { Button, Card, SectionHeader, StatusPill } from './ui';

interface Conn {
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

interface ConnData {
  success: boolean;
  error?: string;
  download_total: number;
  upload_total: number;
  total: number;
  connections: Conn[];
}

function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

// 连接/流量统计: 每 3 秒轮询 /api/connections (后端转发 sing-box Clash API),
// 速率由累计流量差分算出。排查"这个站走没走代理"看 chains 列即可。
export function ConnectionsPanel(): JSX.Element {
  const [data, setData] = useState<ConnData | null>(null);
  const [speed, setSpeed] = useState({ up: 0, down: 0 });
  const prev = useRef<{ up: number; down: number; t: number } | null>(null);

  const load = useCallback(async () => {
    try {
      const d = await apiGet<ConnData>('/api/connections');
      setData(d);
      const now = Date.now();
      if (prev.current && d.success) {
        const dt = (now - prev.current.t) / 1000;
        if (dt > 0) {
          setSpeed({
            up: Math.max(0, (d.upload_total - prev.current.up) / dt),
            down: Math.max(0, (d.download_total - prev.current.down) / dt),
          });
        }
      }
      if (d.success) prev.current = { up: d.upload_total, down: d.download_total, t: now };
    } catch {
      /* 忽略轮询失败 */
    }
  }, []);

  useEffect(() => {
    void load();
    const timer = window.setInterval(() => void load(), 3000);
    return () => window.clearInterval(timer);
  }, [load]);

  const closeConn = async (id?: string): Promise<void> => {
    await apiFetch(id ? `/api/connections?id=${encodeURIComponent(id)}` : '/api/connections', { method: 'DELETE' });
    void load();
  };

  return (
    <Card>
      <SectionHeader
        title="连接与流量"
        subtitle={
          data?.success
            ? `活动连接 ${data.total} · ↓ ${fmtBytes(speed.down)}/s ↑ ${fmtBytes(speed.up)}/s · 累计 ↓ ${fmtBytes(data.download_total)} ↑ ${fmtBytes(data.upload_total)}`
            : (data?.error ?? '加载中...')
        }
        actions={
          <Button variant="ghost" size="sm" onClick={() => void closeConn()}>
            关闭全部连接
          </Button>
        }
      />
      <div className="overflow-x-auto px-5 pb-5 pt-2">
        {!data?.success || data.connections.length === 0 ? (
          <p className="py-3 text-body-md text-secondary">{data?.success ? '暂无活动连接' : '内核未运行，暂无连接数据'}</p>
        ) : (
          <table className="w-full min-w-[640px] text-left text-body-sm">
            <thead>
              <tr className="border-b border-hairline text-secondary">
                <th className="py-2 pr-3 font-medium">目标</th>
                <th className="py-2 pr-3 font-medium">来源</th>
                <th className="py-2 pr-3 font-medium">出站链</th>
                <th className="py-2 pr-3 font-medium">规则</th>
                <th className="py-2 pr-3 font-medium">↓ 下载</th>
                <th className="py-2 pr-3 font-medium">↑ 上传</th>
                <th className="py-2 font-medium" />
              </tr>
            </thead>
            <tbody>
              {data.connections.slice(0, 30).map((c) => (
                <tr key={c.id} className="border-b border-hairline/60">
                  <td className="max-w-[220px] truncate py-2 pr-3 font-mono" title={c.metadata.host || c.metadata.destinationIP}>
                    {c.metadata.host || c.metadata.destinationIP}
                    {c.metadata.destinationPort ? `:${c.metadata.destinationPort}` : ''}
                  </td>
                  <td className="py-2 pr-3 font-mono text-secondary">{c.metadata.sourceIP}</td>
                  <td className="py-2 pr-3">
                    <StatusPill tone={c.chains?.includes('direct') ? 'neutral' : 'accent'}>
                      {(c.chains ?? []).join(' → ') || '-'}
                    </StatusPill>
                  </td>
                  <td className="max-w-[140px] truncate py-2 pr-3 text-secondary" title={c.rule}>{c.rule || '-'}</td>
                  <td className="py-2 pr-3 font-mono">{fmtBytes(c.download)}</td>
                  <td className="py-2 pr-3 font-mono">{fmtBytes(c.upload)}</td>
                  <td className="py-2">
                    <Button variant="ghost" size="sm" onClick={() => void closeConn(c.id)}>
                      关闭
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </Card>
  );
}
