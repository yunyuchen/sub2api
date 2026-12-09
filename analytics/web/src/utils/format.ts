import type { MetricDelta } from '../types/stats'

export function formatUSD(value: number | undefined | null, decimals = 2): string {
  const n = Number(value ?? 0)
  if (!Number.isFinite(n)) return '$0.00'
  const abs = Math.abs(n)
  const sign = n < 0 ? '-' : ''
  return `${sign}$${abs.toLocaleString('en-US', {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals
  })}`
}

export function formatUSDCompact(value: number | undefined | null): string {
  const n = Number(value ?? 0)
  if (!Number.isFinite(n)) return '$0'
  const abs = Math.abs(n)
  const sign = n < 0 ? '-' : ''
  if (abs >= 1_000_000) return `${sign}$${(abs / 1_000_000).toFixed(2)}M`
  if (abs >= 10_000) return `${sign}$${(abs / 1_000).toFixed(1)}K`
  if (abs >= 1_000) return `${sign}$${(abs / 1_000).toFixed(2)}K`
  return formatUSD(n, 2)
}

export function formatTokens(value: number | undefined | null): string {
  const n = Number(value ?? 0)
  if (!Number.isFinite(n)) return '0'
  const abs = Math.abs(n)
  if (abs >= 1_000_000_000) return `${(n / 1_000_000_000).toFixed(2)}B`
  if (abs >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`
  if (abs >= 1_000) return `${(n / 1_000).toFixed(1)}K`
  return Math.round(n).toLocaleString('en-US')
}

export function formatCount(value: number | undefined | null): string {
  const n = Number(value ?? 0)
  if (!Number.isFinite(n)) return '0'
  if (Math.abs(n) >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`
  return Math.round(n).toLocaleString('en-US')
}

export function formatPct(ratio: number | undefined | null, decimals = 1): string {
  const n = Number(ratio ?? 0)
  if (!Number.isFinite(n)) return '0.0%'
  return `${(n * 100).toFixed(decimals)}%`
}

export function formatDeltaPct(delta: MetricDelta | undefined): { text: string; tone: 'up' | 'down' | 'neutral' } {
  if (!delta || !delta.has_base) {
    return { text: '暂无基期', tone: 'neutral' }
  }
  const pct = delta.pct * 100
  if (Math.abs(pct) < 0.05) {
    return { text: '0.0%', tone: 'neutral' }
  }
  const arrow = pct > 0 ? '▲' : '▼'
  const sign = pct > 0 ? '+' : ''
  return {
    text: `${arrow} ${sign}${pct.toFixed(1)}%`,
    tone: pct > 0 ? 'up' : 'down'
  }
}

export function formatDurationMs(ms: number | undefined | null): string {
  const n = Number(ms ?? 0)
  if (!Number.isFinite(n) || n <= 0) return '—'
  if (n >= 1000) return `${(n / 1000).toFixed(2)}s`
  return `${Math.round(n)}ms`
}

export function formatDateTimeShort(iso: string | undefined | null): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
}
