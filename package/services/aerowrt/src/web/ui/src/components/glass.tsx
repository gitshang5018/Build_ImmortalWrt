import type { ReactNode } from 'react';
import type { Node } from '../api/types';
import { PROTOCOL_LABELS } from '../data/labels';
import type { TrafficSample } from '../hooks/useConnections';
import { Icon } from './ui';

// ============================================================
// 暗夜毛玻璃共享组件（设计系统见 .stitch/DESIGN.md）
// 玻璃层级：GlassPanel = L1 主容器（blur 24px，仅侧栏/顶栏/主区/
// 抽屉/弹窗/登录卡）；GlassCard / NodeCard = L2 子卡（无 blur）。
// ============================================================

/** 环境光晕背景：青 + 靛蓝径向渐变光球，固定定位、不拦截指针 */
export function AmbientBackground(): JSX.Element {
  return (
    <div className="ambient-bg" aria-hidden="true">
      <div className="ambient-orb ambient-orb-cyan" />
      <div className="ambient-orb ambient-orb-indigo" />
    </div>
  );
}

export interface GlassPanelProps {
  readonly children: ReactNode;
  readonly className?: string;
}

/** L1 玻璃主容器：rgba(15,20,30,0.55) + blur(24px) + 1px 高光边 + 16px 圆角 */
export function GlassPanel({ children, className = '' }: GlassPanelProps): JSX.Element {
  return <section className={`glass-panel ${className}`}>{children}</section>;
}

/** L2 玻璃子卡：rgba(255,255,255,0.04) 填充，无 backdrop-filter（性能） */
export function GlassCard({ children, className = '' }: GlassPanelProps): JSX.Element {
  return <section className={`glass-card ${className}`}>{children}</section>;
}

// ---- 徽标 ----
export type BadgeTone = 'success' | 'warning' | 'error' | 'neutral' | 'accent';

const BADGE_TONES: Record<BadgeTone, string> = {
  success: 'bg-success-bg text-on-success',
  warning: 'bg-warning-bg text-on-warning',
  error: 'bg-error-bg text-on-error',
  neutral: 'bg-neutral-bg text-on-neutral',
  accent: 'bg-accent-soft text-on-accent-soft',
};
const BADGE_DOTS: Record<BadgeTone, string> = {
  success: 'bg-on-success',
  warning: 'bg-on-warning',
  error: 'bg-on-error',
  neutral: 'bg-on-neutral',
  accent: 'bg-accent',
};

export interface BadgeProps {
  readonly tone?: BadgeTone;
  readonly children: ReactNode;
  readonly pulse?: boolean;
  readonly dot?: boolean;
  readonly mono?: boolean;
  readonly title?: string;
}

/** 状态徽标：圆点 + 文本，绝不单独依赖颜色 */
export function Badge({ tone = 'neutral', children, pulse = false, dot = true, mono = false, title }: BadgeProps): JSX.Element {
  return (
    <span
      title={title}
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-0.5 text-label-md ${mono ? 'font-mono' : ''} ${BADGE_TONES[tone]}`}
    >
      {dot ? <span className={`h-1.5 w-1.5 shrink-0 rounded-full ${BADGE_DOTS[tone]} ${pulse ? 'animate-status-pulse' : ''}`} /> : null}
      {children}
    </span>
  );
}

const PROTOCOL_TONES: Record<string, string> = {
  vless: 'bg-accent-soft text-on-accent-soft',
  vmess: 'bg-[#6366F1]/15 text-[#4338CA] dark:text-[#A5B4FC]',
  trojan: 'bg-[#A855F7]/15 text-[#7E22CE] dark:text-[#D8B4FE]',
  shadowsocks: 'bg-success-bg text-on-success',
  hysteria2: 'bg-warning-bg text-on-warning',
  tuic: 'bg-[#EC4899]/15 text-[#BE185D] dark:text-[#F9A8D4]',
  anytls: 'bg-[#14B8A6]/15 text-[#0F766E] dark:text-[#5EEAD4]',
  wireguard: 'bg-neutral-bg text-on-neutral',
  socks: 'bg-[#F59E0B]/15 text-[#92400E] dark:text-[#FCD34D]',
  tsubasa: 'bg-[#0EA5E9]/15 text-[#0369A1] dark:text-[#7DD3FC]',
};

/** 协议徽标：等宽字体小标签 */
export function ProtocolBadge({ protocol }: { readonly protocol: string }): JSX.Element {
  return (
    <span
      className={`inline-flex items-center whitespace-nowrap rounded-md px-1.5 py-0.5 font-mono text-[11px] font-medium leading-4 ${PROTOCOL_TONES[protocol] ?? 'bg-neutral-bg text-on-neutral'}`}
    >
      {PROTOCOL_LABELS[protocol] ?? protocol}
    </span>
  );
}

/**
 * 延迟徽标（等宽字体色码）：<300ms 绿、300–800ms 黄、>800ms 红、
 * -1 超时/失败红、0 未测速中性。
 */
export function LatencyBadge({ delayMs }: { readonly delayMs: number }): JSX.Element {
  if (delayMs === -1) {
    return (
      <span title="连接超时或失败">
        <Badge tone="error" mono>超时 / 失败</Badge>
      </span>
    );
  }
  if (delayMs === 0) return <Badge tone="neutral" mono>未测速</Badge>;
  const tone: BadgeTone = delayMs < 300 ? 'success' : delayMs <= 800 ? 'warning' : 'error';
  return (
    <Badge tone={tone} mono>
      {`${delayMs}ms`}
    </Badge>
  );
}

// ---- 分段 pill 开关 ----
export interface SegmentedOption<T extends string> {
  readonly value: T;
  readonly label: string;
  readonly title?: string;
}

export interface SegmentedControlProps<T extends string> {
  readonly options: readonly SegmentedOption<T>[];
  readonly value: T;
  readonly onChange: (value: T) => void;
  readonly disabled?: boolean;
  readonly ariaLabel: string;
  readonly className?: string;
}

/** 分段 pill 开关：选中段青色玻璃染色 + 发光描边 */
export function SegmentedControl<T extends string>({
  options,
  value,
  onChange,
  disabled = false,
  ariaLabel,
  className = '',
}: SegmentedControlProps<T>): JSX.Element {
  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className={`glass-sub inline-flex items-center gap-1 rounded-full p-1 ${className}`}
    >
      {options.map((o) => {
        const active = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={active}
            title={o.title ?? o.label}
            disabled={disabled}
            onClick={() => onChange(o.value)}
            className={`whitespace-nowrap rounded-full px-3 py-1 text-label-md transition-all focus:outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50 ${
              active
                ? 'bg-accent-soft font-medium text-on-accent-soft shadow-glow'
                : 'text-secondary hover:text-ink'
            }`}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}

// ---- 节点玻璃卡 ----
export interface NodeCardProps {
  readonly node: Node;
  /** 当前出站节点（青色玻璃染色 + 发光描边） */
  readonly active?: boolean;
  /** 批量选择勾选态 */
  readonly checked?: boolean;
  readonly onToggleCheck?: () => void;
  /** 整卡点击（仪表盘快速切换） */
  readonly onSelect?: () => void;
  readonly busy?: boolean;
  /** 链式前置节点名（有则显示链式徽标） */
  readonly chainName?: string;
  /** 状态徽标（活跃中/备用），不传不显示 */
  readonly statusBadge?: ReactNode;
  /** 卡片底部操作区 */
  readonly actions?: ReactNode;
}

export function NodeCard({
  node,
  active = false,
  checked,
  onToggleCheck,
  onSelect,
  busy = false,
  chainName,
  statusBadge,
  actions,
}: NodeCardProps): JSX.Element {
  return (
    <div
      role={onSelect ? 'button' : undefined}
      tabIndex={onSelect ? 0 : undefined}
      aria-pressed={onSelect ? active : undefined}
      onClick={onSelect}
      onKeyDown={
        onSelect
          ? (e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                onSelect();
              }
            }
          : undefined
      }
      className={`glass-card glass-selectable flex flex-col gap-2 p-3.5 text-left ${active ? 'glass-selected' : ''} ${
        onSelect ? 'cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-accent' : ''
      } ${busy ? 'opacity-60' : ''}`}
    >
      <div className="flex items-start gap-2">
        <span className="min-w-0 flex-1 truncate text-label-lg font-medium text-ink" title={node.tag}>
          {node.sub_id ? <Icon name="link" className="mr-1 inline h-3.5 w-3.5 align-[-2px] text-secondary" /> : null}
          {node.tag}
        </span>
        {onToggleCheck ? (
          <input
            type="checkbox"
            checked={Boolean(checked)}
            onChange={onToggleCheck}
            onClick={(e) => e.stopPropagation()}
            aria-label={`选择 ${node.tag}`}
            className="mt-0.5 h-4 w-4 shrink-0"
          />
        ) : null}
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        <ProtocolBadge protocol={node.protocol} />
        <LatencyBadge delayMs={node.delay_ms ?? 0} />
        {statusBadge}
        {chainName ? (
          <span
            className="max-w-full truncate rounded-full bg-[#A855F7]/15 px-2 py-0.5 text-label-md text-[#7E22CE] dark:text-[#D8B4FE]"
            title={`链式组合：${chainName} → ${node.tag}`}
          >
            {chainName} → {node.tag}
          </span>
        ) : null}
      </div>
      <p className="truncate font-mono text-mono-sm text-secondary" title={`${node.server}:${node.port}`}>
        {node.server}:{node.port}
      </p>
      {actions ? (
        <div className="mt-auto flex flex-wrap gap-1 border-t border-hairline pt-2" onClick={(e) => e.stopPropagation()}>
          {actions}
        </div>
      ) : null}
    </div>
  );
}

// ---- 实时流量平滑曲线（SVG，真实采样点） ----
function smoothPath(values: number[], width: number, height: number, max: number): string {
  if (values.length === 0) return '';
  const stepX = values.length > 1 ? width / (values.length - 1) : width;
  const pts = values.map((v, i) => [i * stepX, height - (Math.min(v, max) / max) * (height - 4) - 2] as const);
  if (pts.length === 1) return `M0 ${pts[0][1]} L${width} ${pts[0][1]}`;
  let d = `M${pts[0][0]} ${pts[0][1]}`;
  for (let i = 0; i < pts.length - 1; i += 1) {
    const p0 = pts[Math.max(0, i - 1)];
    const p1 = pts[i];
    const p2 = pts[i + 1];
    const p3 = pts[Math.min(pts.length - 1, i + 2)];
    const c1x = p1[0] + (p2[0] - p0[0]) / 6;
    const c1y = p1[1] + (p2[1] - p0[1]) / 6;
    const c2x = p2[0] - (p3[0] - p1[0]) / 6;
    const c2y = p2[1] - (p3[1] - p1[1]) / 6;
    d += ` C${c1x.toFixed(1)} ${c1y.toFixed(1)}, ${c2x.toFixed(1)} ${c2y.toFixed(1)}, ${p2[0].toFixed(1)} ${p2[1].toFixed(1)}`;
  }
  return d;
}

export interface TrafficChartProps {
  readonly history: readonly TrafficSample[];
  readonly className?: string;
}

/** 上传（靛蓝）/下载（青）双线平滑曲线 + 渐变面积填充 */
export function TrafficChart({ history, className = '' }: TrafficChartProps): JSX.Element {
  const width = 320;
  const height = 84;
  const max = Math.max(1024, ...history.map((s) => Math.max(s.up, s.down))) * 1.15;
  const downPath = smoothPath(history.map((s) => s.down), width, height, max);
  const upPath = smoothPath(history.map((s) => s.up), width, height, max);
  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="none"
      className={`w-full ${className}`}
      role="img"
      aria-label="实时流量曲线"
    >
      <defs>
        <linearGradient id="traffic-down-fill" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#00E5FF" stopOpacity="0.32" />
          <stop offset="100%" stopColor="#00E5FF" stopOpacity="0" />
        </linearGradient>
        <linearGradient id="traffic-up-fill" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#6366F1" stopOpacity="0.3" />
          <stop offset="100%" stopColor="#6366F1" stopOpacity="0" />
        </linearGradient>
      </defs>
      {downPath ? <path d={`${downPath} L${width} ${height} L0 ${height} Z`} fill="url(#traffic-down-fill)" /> : null}
      {upPath ? <path d={`${upPath} L${width} ${height} L0 ${height} Z`} fill="url(#traffic-up-fill)" /> : null}
      {downPath ? <path d={downPath} fill="none" stroke="#00E5FF" strokeWidth="2" strokeLinejoin="round" /> : null}
      {upPath ? <path d={upPath} fill="none" stroke="#818CF8" strokeWidth="1.6" strokeLinejoin="round" /> : null}
    </svg>
  );
}
