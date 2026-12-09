import { computed, ref } from 'vue'

export type HudPaletteId = 'apple-light' | 'apple-dark'

export interface HudPaletteTokens {
  id: HudPaletteId
  name: string
  isDark: boolean
  bg: string
  panel: string
  sub: string
  border: string
  accent: string
  accentRgb: string
  secondary: string
  danger: string
  gold: string
  mint: string
  ink: string
  muted: string
  chartRamp: [string, string, string, string]
}

export const HUD_PALETTES: Record<HudPaletteId, HudPaletteTokens> = {
  'apple-light': {
    id: 'apple-light',
    name: '清透浅色玻璃',
    isDark: false,
    bg: '#EDF1F7',
    panel: '#FFFFFF',
    sub: '#F5F7FA',
    border: 'rgba(15, 23, 42, 0.08)',
    accent: '#0071E3',
    accentRgb: '0, 113, 227',
    secondary: '#6E6E73',
    danger: '#D70015',
    gold: '#0055B3',
    mint: '#1D8348',
    ink: '#1D1D1F',
    muted: '#6E6E73',
    chartRamp: ['#0055B3', '#0071E3', '#64A8F5', '#C7D2E2']
  },
  'apple-dark': {
    id: 'apple-dark',
    name: '深邃暗色玻璃',
    isDark: true,
    bg: '#0C0F16',
    panel: '#181D27',
    sub: '#212734',
    border: 'rgba(255, 255, 255, 0.12)',
    accent: '#0A84FF',
    accentRgb: '10, 132, 255',
    secondary: '#98989D',
    danger: '#FF453A',
    gold: '#64A8F5',
    mint: '#30D158',
    ink: '#F5F5F7',
    muted: '#98989D',
    chartRamp: ['#0A84FF', '#5AC8FA', '#8E8E93', '#3A3F4B']
  }
}

const STORAGE_KEY = 'spool_apple_glass_v6'

function readInitialPalette(): HudPaletteId {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved === 'apple-light' || saved === 'apple-dark') {
      return saved
    }
  } catch {
    // ignore storage errors
  }
  return 'apple-light'
}

const currentPaletteId = ref<HudPaletteId>(readInitialPalette())

function applyToDom(id: HudPaletteId) {
  const tok = HUD_PALETTES[id]
  document.documentElement.classList.toggle('dark', tok.isDark)
  document.documentElement.setAttribute('data-hud-palette', id)
  try {
    localStorage.setItem(STORAGE_KEY, id)
  } catch {
    // ignore
  }
}

export function useHudTheme() {
  const palette = computed<HudPaletteTokens>(() => HUD_PALETTES[currentPaletteId.value])

  function setPalette(id: HudPaletteId) {
    currentPaletteId.value = id
    applyToDom(id)
  }

  function toggleTheme() {
    setPalette(currentPaletteId.value === 'apple-light' ? 'apple-dark' : 'apple-light')
  }

  function initPalette() {
    applyToDom(currentPaletteId.value)
  }

  return {
    paletteId: currentPaletteId,
    palette,
    palettes: Object.values(HUD_PALETTES),
    setPalette,
    toggleTheme,
    initPalette
  }
}
