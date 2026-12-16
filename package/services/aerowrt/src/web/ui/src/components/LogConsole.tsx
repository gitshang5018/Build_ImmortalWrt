import { useEffect, useRef } from 'react';

interface LogConsoleProps {
  readonly lines: readonly string[];
  readonly className?: string;
}

// 日志控制台：始终深色底 + 等宽字体；每次更新后自动滚动到底部（与旧版一致）
export function LogConsole({ lines, className = '' }: LogConsoleProps): JSX.Element {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = ref.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [lines]);

  return (
    <div
      ref={ref}
      className={`overflow-y-auto rounded-inner border border-hairline bg-[#04060B]/70 p-3 font-mono text-mono-sm leading-relaxed text-slate-300 ${className}`}
    >
      {lines.length === 0 ? (
        <p className="text-slate-500">暂无日志</p>
      ) : (
        lines.map((line, i) => <p key={`${i}-${line.slice(0, 24)}`} className="whitespace-pre-wrap break-all">{line}</p>)
      )}
    </div>
  );
}
