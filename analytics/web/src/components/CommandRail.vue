<template>
  <!-- Desktop Floating Apple Glass Dock -->
  <aside
    class="no-print glass-chrome fixed left-4 top-4 bottom-4 z-40 hidden w-[74px] flex-col items-center justify-between rounded-[26px] py-4 lg:flex"
  >
    <div class="flex flex-col items-center gap-5">
      <button
        type="button"
        title="spool 运营统计"
        class="glass-well flex h-11 w-11 items-center justify-center rounded-2xl transition hover:scale-[1.03]"
        @click="$emit('update:activeView', 'cockpit')"
      >
        <SpoolLogo size="sm" />
      </button>

      <nav class="flex flex-col items-center gap-1.5" aria-label="视图切换">
        <button
          v-for="item in navItems"
          :key="item.id"
          type="button"
          class="flex w-[56px] flex-col items-center gap-1 rounded-2xl px-1 py-2.5 text-[11px] font-medium transition"
          :class="
            activeView === item.id
              ? 'glass-pill-active text-hud-accent'
              : 'text-hud-muted hover:bg-white/40 hover:text-hud-ink dark:hover:bg-white/10'
          "
          @click="$emit('update:activeView', item.id)"
        >
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            class="h-[18px] w-[18px]"
          >
            <path v-for="(d, idx) in item.paths" :key="idx" :d="d" />
          </svg>
          <span>{{ item.label }}</span>
        </button>
      </nav>
    </div>

    <div class="flex flex-col items-center gap-2.5">
      <button
        type="button"
        :title="palette.isDark ? '切换清透浅色玻璃' : '切换深邃暗色玻璃'"
        :aria-label="palette.isDark ? '切换清透浅色玻璃' : '切换深邃暗色玻璃'"
        class="glass-btn flex h-9 w-9 items-center justify-center text-hud-ink"
        @click="toggleTheme"
      >
        <svg
          v-if="palette.isDark"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          class="h-4 w-4"
        >
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2" />
          <path d="M12 20v2" />
          <path d="m4.93 4.93 1.41 1.41" />
          <path d="m17.66 17.66 1.41 1.41" />
          <path d="M2 12h2" />
          <path d="M20 12h2" />
          <path d="m6.34 17.66-1.41 1.41" />
          <path d="m19.07 4.93-1.41 1.41" />
        </svg>
        <svg
          v-else
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          class="h-4 w-4"
        >
          <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
        </svg>
      </button>

      <button
        v-if="!noAuth"
        type="button"
        title="退出登录"
        class="glass-btn flex h-9 w-9 items-center justify-center text-hud-muted hover:text-hud-danger"
        @click="$emit('logout')"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" class="h-4 w-4">
          <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
          <path d="M16 17l5-5-5-5" />
          <path d="M21 12H9" />
        </svg>
      </button>
    </div>
  </aside>

  <!-- Mobile Floating Glass Bottom Dock -->
  <nav
    class="no-print glass-chrome fixed inset-x-4 bottom-3 z-40 flex items-center justify-around rounded-full px-2 py-1.5 lg:hidden"
    aria-label="移动端视图切换"
  >
    <button
      v-for="item in navItems"
      :key="item.id"
      type="button"
      class="flex items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-medium transition"
      :class="activeView === item.id ? 'glass-pill-active text-hud-accent' : 'text-hud-muted'"
      @click="$emit('update:activeView', item.id)"
    >
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" class="h-4 w-4">
        <path v-for="(d, idx) in item.paths" :key="idx" :d="d" />
      </svg>
      <span>{{ item.label }}</span>
    </button>
  </nav>
</template>

<script setup lang="ts">
import SpoolLogo from './SpoolLogo.vue'
import { useHudTheme } from '../composables/useHudTheme'

export type CockpitView = 'cockpit' | 'personnel' | 'forecast' | 'matrix'

defineProps<{
  activeView: CockpitView
  noAuth: boolean
}>()

defineEmits<{
  (e: 'update:activeView', value: CockpitView): void
  (e: 'logout'): void
}>()

const { palette, toggleTheme } = useHudTheme()

const navItems: Array<{ id: CockpitView; label: string; paths: string[] }> = [
  {
    id: 'cockpit',
    label: '总览',
    paths: ['M12 2a10 10 0 1 0 10 10', 'M12 6v6l4 2', 'M22 2l-5 5']
  },
  {
    id: 'personnel',
    label: '人员',
    paths: ['M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2', 'M9 7a4 4 0 1 0 0-8 4 4 0 0 0 0 8', 'M22 21v-2a4 4 0 0 0-3-3.87', 'M16 3.13a4 4 0 0 1 0 7.75']
  },
  {
    id: 'forecast',
    label: '预测',
    paths: ['M3 17l6-6 4 4 8-8', 'M17 7h4v4']
  },
  {
    id: 'matrix',
    label: '明细',
    paths: ['M3 3h7v7H3z', 'M14 3h7v7h-7z', 'M14 14h7v7h-7z', 'M3 14h7v7H3z']
  }
]
</script>
