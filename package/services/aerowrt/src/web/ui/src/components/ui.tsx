import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes, TextareaHTMLAttributes } from 'react';

// ---- 线性图标（SVG paths，24x24，stroke 风格；不用 Emoji 做 UI 图标） ----
const ICON_PATHS: Readonly<Record<string, ReactNode>> = {
  dashboard: (
    <>
      <rect x="3" y="3" width="7" height="9" rx="1.5" />
      <rect x="14" y="3" width="7" height="5" rx="1.5" />
      <rect x="14" y="12" width="7" height="9" rx="1.5" />
      <rect x="3" y="16" width="7" height="5" rx="1.5" />
    </>
  ),
  globe: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M3 12h18M12 3c2.5 2.6 3.9 5.7 3.9 9S14.5 18.4 12 21c-2.5-2.6-3.9-5.7-3.9-9S9.5 5.6 12 3z" />
    </>
  ),
  package: (
    <>
      <path d="M21 8l-9-5-9 5v8l9 5 9-5V8z" />
      <path d="M3 8l9 5 9-5M12 13v8" />
    </>
  ),
  settings: (
    <>
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.65 1.65 0 00.33 1.82l.06.06a2 2 0 11-2.83 2.83l-.06-.06a1.65 1.65 0 00-1.82-.33 1.65 1.65 0 00-1 1.51V21a2 2 0 11-4 0v-.09A1.65 1.65 0 009 19.4a1.65 1.65 0 00-1.82.33l-.06.06a2 2 0 11-2.83-2.83l.06-.06a1.65 1.65 0 00.33-1.82 1.65 1.65 0 00-1.51-1H3a2 2 0 110-4h.09A1.65 1.65 0 004.6 9a1.65 1.65 0 00-.33-1.82l-.06-.06a2 2 0 112.83-2.83l.06.06a1.65 1.65 0 001.82.33H9a1.65 1.65 0 001-1.51V3a2 2 0 114 0v.09a1.65 1.65 0 001 1.51 1.65 1.65 0 001.82-.33l.06-.06a2 2 0 112.83 2.83l-.06.06a1.65 1.65 0 00-.33 1.82V9a1.65 1.65 0 001.51 1H21a2 2 0 110 4h-.09a1.65 1.65 0 00-1.51 1z" />
    </>
  ),
  puzzle: (
    <>
      <path d="M14 7h3a2 2 0 012 2v3M10 7H7a2 2 0 00-2 2v3M14 17h3a2 2 0 002-2v-3M10 17H7a2 2 0 01-2-2v-3" />
      <rect x="9" y="9" width="6" height="6" rx="1" />
    </>
  ),
  route: (
    <>
      <circle cx="6" cy="19" r="3" />
      <circle cx="18" cy="5" r="3" />
      <path d="M6 16V9a3 3 0 013-3h6M18 8v7a3 3 0 01-3 3H9" />
    </>
  ),
  server: (
    <>
      <rect x="3" y="4" width="18" height="7" rx="2" />
      <rect x="3" y="13" width="18" height="7" rx="2" />
      <path d="M7 7.5h.01M7 16.5h.01" />
    </>
  ),
  shield: (
    <>
      <path d="M12 3l7 3v5c0 4.5-3 8.5-7 10-4-1.5-7-5.5-7-10V6l7-3z" />
      <path d="M9.5 12l2 2 3.5-4" />
    </>
  ),
  network: (
    <>
      <circle cx="12" cy="5" r="2.5" />
      <circle cx="5" cy="19" r="2.5" />
      <circle cx="19" cy="19" r="2.5" />
      <path d="M12 7.5L6.2 16.8M12 7.5l5.8 9.3M7.5 19h9" />
    </>
  ),
  key: (
    <>
      <circle cx="8" cy="15" r="4.5" />
      <path d="M11.2 11.8L20 3M16 7l3 3M13.5 9.5l2.5 2.5" />
    </>
  ),
  logs: (
    <>
      <path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01" />
    </>
  ),
  activity: <path d="M22 12h-4l-3 9L9 3l-3 9H2" />,
  plus: <path d="M12 5v14M5 12h14" />,
  bolt: <path d="M13 2L3 14h7l-1 8 10-12h-7l1-8z" />,
  refresh: (
    <>
      <path d="M21 12a9 9 0 11-2.64-6.36" />
      <path d="M21 3v6h-6" />
    </>
  ),
  logout: (
    <>
      <path d="M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4" />
      <path d="M16 17l5-5-5-5M21 12H9" />
    </>
  ),
  sun: (
    <>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
    </>
  ),
  moon: <path d="M21 12.8A9 9 0 1111.2 3a7 7 0 009.8 9.8z" />,
  search: (
    <>
      <circle cx="11" cy="11" r="7" />
      <path d="M21 21l-4.3-4.3" />
    </>
  ),
  x: <path d="M18 6L6 18M6 6l12 12" />,
  check: <path d="M20 6L9 17l-5-5" />,
  link: (
    <>
      <path d="M10 13a5 5 0 007.54.54l3-3a5 5 0 00-7.07-7.07l-1.72 1.71" />
      <path d="M14 11a5 5 0 00-7.54-.54l-3 3a5 5 0 007.07 7.07l1.71-1.71" />
    </>
  ),
  trash: (
    <>
      <path d="M3 6h18M8 6V4a1 1 0 011-1h6a1 1 0 011 1v2M19 6l-1 14a2 2 0 01-2 2H8a2 2 0 01-2-2L5 6" />
    </>
  ),
  edit: (
    <>
      <path d="M17 3a2.83 2.83 0 114 4L7.5 20.5 2 22l1.5-5.5L17 3z" />
    </>
  ),
  eye: (
    <>
      <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
      <circle cx="12" cy="12" r="3" />
    </>
  ),
  eyeOff: (
    <>
      <path d="M17.94 17.94A10.07 10.07 0 0112 20c-7 0-11-8-11-8a18.45 18.45 0 015.06-5.94M9.9 4.24A9.12 9.12 0 0112 4c7 0 11 8 11 8a18.5 18.5 0 01-2.16 3.19M14.12 14.12a3 3 0 11-4.24-4.24" />
      <path d="M1 1l22 22" />
    </>
  ),
  lock: (
    <>
      <rect x="3" y="11" width="18" height="11" rx="2" />
      <path d="M7 11V7a5 5 0 0110 0v4" />
    </>
  ),
  alert: (
    <>
      <path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z" />
      <path d="M12 9v4M12 17h.01" />
    </>
  ),
  chevronDown: <path d="M6 9l6 6 6-6" />,
  menu: (
    <>
      <path d="M4 6h16M4 12h16M4 18h16" />
    </>
  ),
  panelLeft: (
    <>
      <rect x="3" y="3" width="18" height="18" rx="2" />
      <path d="M9 3v18" />
    </>
  ),
};

export interface IconProps {
  readonly name: string;
  readonly className?: string;
}

export function Icon({ name, className }: IconProps): JSX.Element {
  return (
    <svg
      className={className ?? 'h-4 w-4'}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {ICON_PATHS[name] ?? null}
    </svg>
  );
}

// ---- 按钮 ----
type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'ghost';
type ButtonSize = 'sm' | 'md';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  readonly variant?: ButtonVariant;
  readonly size?: ButtonSize;
}

export function Button({ variant = 'secondary', size = 'md', className = '', ...rest }: ButtonProps): JSX.Element {
  const base =
    'inline-flex items-center justify-center gap-1.5 rounded-control font-medium transition-all focus:outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50';
  const sizes: Record<ButtonSize, string> = {
    sm: 'h-8 px-3 text-label-md',
    md: 'h-10 px-4 text-label-lg',
  };
  const variants: Record<ButtonVariant, string> = {
    primary: 'bg-gradient-to-br from-[#00E5FF] to-[#6366F1] font-medium text-[#06080D] shadow-glow hover:brightness-110',
    secondary: 'glass-sub text-ink hover:border-accent/60 hover:text-on-accent-soft',
    danger: 'glass-sub text-on-error hover:bg-error-bg',
    ghost: 'text-secondary hover:bg-surface hover:text-ink',
  };
  return <button className={`${base} ${sizes[size]} ${variants[variant]} ${className}`} {...rest} />;
}

// ---- 卡片（L2 玻璃子卡，无 backdrop-filter） ----
export interface CardProps {
  readonly children: ReactNode;
  readonly className?: string;
}

export function Card({ children, className = '' }: CardProps): JSX.Element {
  return (
    <section className={`glass-card ${className}`}>{children}</section>
  );
}

export interface SectionHeaderProps {
  readonly title: string;
  readonly subtitle?: string;
  readonly actions?: ReactNode;
}

export function SectionHeader({ title, subtitle, actions }: SectionHeaderProps): JSX.Element {
  return (
    <div className="flex flex-wrap items-start justify-between gap-3 px-5 pt-5">
      <div>
        <h2 className="text-headline-sm text-ink">{title}</h2>
        {subtitle ? <p className="mt-0.5 text-body-sm text-secondary">{subtitle}</p> : null}
      </div>
      {actions ? <div className="flex items-center gap-2">{actions}</div> : null}
    </div>
  );
}

// ---- 状态徽章（圆点 + 文本，绝不单独依赖颜色） ----
export type PillTone = 'success' | 'warning' | 'error' | 'neutral' | 'accent';

export interface StatusPillProps {
  readonly tone: PillTone;
  readonly children: ReactNode;
  readonly pulse?: boolean;
}

export function StatusPill({ tone, children, pulse = false }: StatusPillProps): JSX.Element {
  const tones: Record<PillTone, string> = {
    success: 'bg-success-bg text-on-success',
    warning: 'bg-warning-bg text-on-warning',
    error: 'bg-error-bg text-on-error',
    neutral: 'bg-neutral-bg text-on-neutral',
    accent: 'bg-accent-soft text-on-accent-soft',
  };
  const dots: Record<PillTone, string> = {
    success: 'bg-on-success',
    warning: 'bg-on-warning',
    error: 'bg-on-error',
    neutral: 'bg-on-neutral',
    accent: 'bg-accent',
  };
  return (
    <span
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-0.5 text-label-md ${tones[tone]}`}
    >
      <span className={`h-1.5 w-1.5 rounded-full ${dots[tone]} ${pulse ? 'animate-status-pulse' : ''}`} />
      {children}
    </span>
  );
}

// ---- 延迟徽章（等宽字体色码：<100ms 绿、100–300ms 琥珀、>300ms/超时 红） ----
export interface DelayBadgeProps {
  readonly delayMs: number;
}

export function DelayBadge({ delayMs }: DelayBadgeProps): JSX.Element {
  if (delayMs === -1) {
    return (
      <span title="连接超时或失败">
        <StatusPill tone="error">超时 / 失败</StatusPill>
      </span>
    );
  }
  if (delayMs === 0) {
    return <StatusPill tone="neutral">未测速</StatusPill>;
  }
  const tone: PillTone = delayMs < 100 ? 'success' : delayMs <= 300 ? 'warning' : 'error';
  return (
    <span className="font-mono">
      <StatusPill tone={tone}>{`${delayMs}ms`}</StatusPill>
    </span>
  );
}

// ---- 表单 ----
export interface FieldProps {
  readonly label: string;
  readonly hint?: string;
  readonly children: ReactNode;
  readonly htmlFor?: string;
}

export function Field({ label, hint, children, htmlFor }: FieldProps): JSX.Element {
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={htmlFor} className="text-label-lg text-ink">
        {label}
      </label>
      {children}
      {hint ? <p className="text-body-sm text-tertiary">{hint}</p> : null}
    </div>
  );
}

const inputCls =
  'glass-sub h-10 w-full rounded-control px-3 text-body-md text-ink placeholder:text-tertiary focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/40 disabled:cursor-not-allowed disabled:opacity-50';

export function TextInput(props: InputHTMLAttributes<HTMLInputElement>): JSX.Element {
  return <input {...props} className={`${inputCls} ${props.className ?? ''}`} />;
}

export function SelectInput(props: SelectHTMLAttributes<HTMLSelectElement>): JSX.Element {
  return <select {...props} className={`${inputCls} ${props.className ?? ''}`} />;
}

export function TextAreaInput(props: TextareaHTMLAttributes<HTMLTextAreaElement>): JSX.Element {
  return (
    <textarea
      {...props}
      className={`glass-sub w-full rounded-control px-3 py-2 font-mono text-mono-sm text-ink placeholder:text-tertiary focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/40 ${props.className ?? ''}`}
    />
  );
}

export interface ToggleProps {
  readonly checked: boolean;
  readonly onChange: (checked: boolean) => void;
  readonly disabled?: boolean;
  readonly label: string;
}

export function Toggle({ checked, onChange, disabled, label }: ToggleProps): JSX.Element {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative h-6 w-11 shrink-0 rounded-full transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50 ${
        checked ? 'bg-gradient-to-r from-[#00E5FF] to-[#6366F1] shadow-glow' : 'bg-surface-high'
      }`}
    >
      <span
        className={`absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-all ${
          checked ? 'left-[22px]' : 'left-0.5'
        }`}
      />
    </button>
  );
}

// ---- 弹窗 ----
export interface ModalProps {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly title: string;
  readonly children: ReactNode;
  readonly wide?: boolean;
}

export function Modal({ open, onClose, title, children, wide = false }: ModalProps): JSX.Element | null {
  if (!open) return null;
  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[#04060B]/60 p-4 backdrop-blur-[3px]"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-label={title}
    >
      <div
        className={`glass-panel max-h-[85vh] w-full ${wide ? 'max-w-[620px]' : 'max-w-[520px]'} overflow-y-auto !rounded-dialog`}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="glass-modal-head sticky top-0 z-10 flex items-center justify-between border-b border-hairline px-5 py-4">
          <h3 className="text-headline-sm text-ink">{title}</h3>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭"
            className="rounded-control p-1.5 text-secondary hover:bg-surface hover:text-ink"
          >
            <Icon name="x" className="h-5 w-5" />
          </button>
        </div>
        <div className="px-5 py-4">{children}</div>
      </div>
    </div>
  );
}

// ---- 空态 ----
export interface EmptyStateProps {
  readonly message: string;
  readonly actionLabel?: string;
  readonly onAction?: () => void;
}

export function EmptyState({ message, actionLabel, onAction }: EmptyStateProps): JSX.Element {
  return (
    <div className="flex flex-col items-center gap-4 px-5 py-12 text-center">
      <p className="text-body-md text-secondary">{message}</p>
      {actionLabel && onAction ? (
        <Button variant="primary" onClick={onAction}>
          {actionLabel}
        </Button>
      ) : null}
    </div>
  );
}

// ---- 加载骨架 ----
export function Spinner({ className = '' }: { readonly className?: string }): JSX.Element {
  return (
    <span
      className={`inline-block h-4 w-4 animate-spin rounded-full border-2 border-hairline border-t-accent ${className}`}
      aria-label="加载中"
    />
  );
}
