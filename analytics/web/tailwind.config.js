/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,ts,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        hud: {
          bg: 'var(--hud-bg)',
          panel: 'var(--hud-panel)',
          sub: 'var(--hud-sub)',
          border: 'var(--hud-border)',
          accent: 'var(--hud-accent)',
          secondary: 'var(--hud-secondary)',
          danger: 'var(--hud-danger)',
          gold: 'var(--hud-gold)',
          mint: 'var(--hud-mint)',
          ink: 'var(--hud-ink)',
          muted: 'var(--hud-muted)'
        }
      },
      fontFamily: {
        sans: [
          '-apple-system',
          'BlinkMacSystemFont',
          '"SF Pro Text"',
          '"SF Pro Display"',
          '"PingFang SC"',
          '"Hiragino Sans GB"',
          '"Noto Sans SC"',
          'system-ui',
          'sans-serif'
        ],
        display: [
          '-apple-system',
          'BlinkMacSystemFont',
          '"SF Pro Display"',
          '"PingFang SC"',
          'system-ui',
          'sans-serif'
        ],
        mono: ['"SF Mono"', 'JetBrains Mono', 'Menlo', 'ui-monospace', 'monospace']
      }
    }
  },
  plugins: []
}
