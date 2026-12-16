import { fmtBytes, useConnections } from '../hooks/useConnections';
import { Badge } from './glass';
import { Button, Card, SectionHeader } from './ui';

// 连接/流量统计: 每 3 秒轮询 /api/connections (后端转发 sing-box Clash API),
// 速率由累计流量差分算出。排查"这个站走没走代理"看 chains 列即可。
// embedded=true 时用于底部抽屉（不套外层卡片，标题行更紧凑）。
export function ConnectionsPanel({ embedded = false }: { readonly embedded?: boolean }): JSX.Element {
  const { data, speed, closeConn } = useConnections(3000);

  const body = (
    <>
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
                <tr key={c.id} className="border-b border-hairline/60 transition-colors hover:bg-surface">
                  <td className="max-w-[220px] truncate py-2 pr-3 font-mono" title={c.metadata.host || c.metadata.destinationIP}>
                    {c.metadata.host || c.metadata.destinationIP}
                    {c.metadata.destinationPort ? `:${c.metadata.destinationPort}` : ''}
                  </td>
                  <td className="py-2 pr-3 font-mono text-secondary">{c.metadata.sourceIP}</td>
                  <td className="py-2 pr-3">
                    <Badge tone={c.chains?.includes('direct') ? 'neutral' : 'accent'} mono>
                      {(c.chains ?? []).join(' → ') || '-'}
                    </Badge>
                  </td>
                  <td className="max-w-[140px] truncate py-2 pr-3 font-mono text-secondary" title={c.rule}>{c.rule || '-'}</td>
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
    </>
  );

  return embedded ? <div>{body}</div> : <Card>{body}</Card>;
}
