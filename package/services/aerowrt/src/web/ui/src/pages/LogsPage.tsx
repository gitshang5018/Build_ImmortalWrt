import { useEffect, useState } from 'react';
import { useApp } from '../state/appStore';
import { LogConsole } from '../components/LogConsole';
import { Button, Card, SectionHeader } from '../components/ui';

// 实时日志：480px 控制台；“清屏”只清除前端显示（与旧版一致），下次轮询恢复
export function LogsPage(): JSX.Element {
  const { logs, loadLogs } = useApp();
  const [cleared, setCleared] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    if (logs.length > 0) setCleared(false);
  }, [logs.length]);

  const handleRefresh = (): void => {
    setRefreshing(true);
    loadLogs().finally(() => setRefreshing(false));
  };

  const shown = cleared ? ['控制台日志已清空'] : logs;

  return (
    <div className="flex flex-col gap-5">
      <Card>
        <SectionHeader
          title="Sing-box 核心运行控制台"
          subtitle="实时监控代理流量与连接建立状态"
          actions={
            <>
              <Button variant="secondary" size="sm" onClick={handleRefresh} disabled={refreshing}>
                {refreshing ? '刷新中...' : '刷新日志'}
              </Button>
              <Button variant="secondary" size="sm" onClick={() => setCleared(true)}>
                清屏
              </Button>
            </>
          }
        />
        <div className="p-5 pt-4">
          <LogConsole lines={shown} className="h-[480px] max-h-[65vh]" />
        </div>
      </Card>
    </div>
  );
}
