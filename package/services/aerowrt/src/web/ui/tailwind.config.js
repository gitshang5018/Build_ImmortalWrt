/** @type {import('tailwindcss').Config} */
// Tokens 来自暗夜毛玻璃设计系统（.stitch/DESIGN.md），以 CSS 变量承载，
// :root 为浅色、.dark 为深色，Tailwind dark: 变体由 html 上的 .dark class 驱动。
function cssVar(name) {
  // 每层 token 自带基础不透明度（--<name>-a），Tailwind 的 /<alpha> 再乘上去：
  // bg-card = rgba(15,20,30,0.55) 玻璃填充，bg-card/50 = 再减半。
  return `rgb(var(--${name}) / calc(<alpha-value> * var(--${name}-a, 1)))`;
}
export default {
  darkMode: 'class',
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        canvas: cssVar('canvas'),
        card: cssVar('card'),
        surface: cssVar('surface'),
        'surface-high': cssVar('surface-high'),
        ink: cssVar('ink'),
        secondary: cssVar('secondary'),
        tertiary: cssVar('tertiary'),
        hairline: cssVar('hairline'),
        accent: cssVar('accent'),
        'on-accent': cssVar('on-accent'),
        'accent-soft': cssVar('accent-soft'),
        'on-accent-soft': cssVar('on-accent-soft'),
        'success-bg': cssVar('success-bg'),
        'on-success': cssVar('on-success'),
        'warning-bg': cssVar('warning-bg'),
        'on-warning': cssVar('on-warning'),
        'error-bg': cssVar('error-bg'),
        'on-error': cssVar('on-error'),
        'error-solid': cssVar('error-solid'),
        'on-error-solid': cssVar('on-error-solid'),
        'neutral-bg': cssVar('neutral-bg'),
        'glow-indigo': '#6366F1',
        'on-neutral': cssVar('on-neutral'),
      },
      borderRadius: {
        control: '10px',
        inner: '12px',
        card: '16px',
        dialog: '20px',
      },
      fontFamily: {
        sans: ['Inter', 'system-ui', '"PingFang SC"', '"Hiragino Sans GB"', '"Microsoft YaHei"', 'sans-serif'],
        mono: ['"JetBrains Mono"', 'ui-monospace', 'SFMono-Regular', 'Menlo', 'Consolas', 'monospace'],
      },
      fontSize: {
        'headline-lg': ['24px', { lineHeight: '32px', letterSpacing: '-0.02em', fontWeight: '600' }],
        'headline-md': ['20px', { lineHeight: '28px', letterSpacing: '-0.015em', fontWeight: '600' }],
        'headline-sm': ['18px', { lineHeight: '26px', letterSpacing: '-0.01em', fontWeight: '600' }],
        'body-lg': ['15px', { lineHeight: '22px' }],
        'body-md': ['14px', { lineHeight: '20px' }],
        'body-sm': ['13px', { lineHeight: '18px' }],
        'label-lg': ['14px', { lineHeight: '20px', fontWeight: '500' }],
        'label-md': ['12px', { lineHeight: '16px', fontWeight: '500' }],
        'label-sm': ['11px', { lineHeight: '14px', fontWeight: '500' }],
        'mono-md': ['13px', { lineHeight: '18px' }],
        'mono-sm': ['12px', { lineHeight: '16px' }],
      },
      boxShadow: {
        glow: '0 0 0 1px rgb(var(--accent) / 0.4), 0 10px 28px -12px rgb(var(--accent) / 0.55)',
      },
      spacing: {
        sidebar: '232px',
        page: '24px',
      },
      animation: {
        'status-pulse': 'status-pulse 1.6s ease-in-out infinite',
        shimmer: 'shimmer 1.5s linear infinite',
      },
      keyframes: {
        'status-pulse': {
          '0%, 100%': { opacity: '1' },
          '50%': { opacity: '0.35' },
        },
        shimmer: {
          '0%': { backgroundPosition: '-400px 0' },
          '100%': { backgroundPosition: '400px 0' },
        },
      },
    },
  },
  plugins: [],
};
