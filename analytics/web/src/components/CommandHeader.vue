<template>
  <div class="sticky top-3 z-30 mx-auto w-full max-w-[1440px] px-4 sm:px-6">
    <header
      class="glass-chrome flex flex-wrap items-center justify-between gap-3 rounded-[22px] px-4 py-2.5 sm:px-5"
    >
      <!-- Title & Live Meta -->
      <div class="flex items-center gap-3">
        <div class="flex items-center lg:hidden">
          <SpoolLogo size="sm" />
        </div>
        <div>
          <div class="flex items-center gap-2">
            <span class="text-sm font-semibold tracking-tight text-hud-ink">
              spool 运营统计报告
            </span>
            <span
              v-if="meta?.mode === 'demo'"
              class="rounded-full border border-hud-border bg-hud-sub px-2.5 py-0.5 text-[11px] font-medium text-hud-muted"
            >
              演示数据
            </span>
            <span
              v-else-if="meta?.mode === 'postgres'"
              class="rounded-full border border-hud-border bg-hud-sub px-2.5 py-0.5 text-[11px] font-medium text-hud-muted"
            >
              生产实时库
            </span>
          </div>
          <div class="mt-0.5 flex items-center gap-1.5 text-xs text-hud-muted">
            <span>{{ viewTitle }}</span>
            <span v-if="meta?.last_aggregated_at" class="hidden sm:inline">
              · 更新于 {{ formatDateTimeShort(meta.last_aggregated_at) }}
            </span>
          </div>
        </div>
      </div>

      <!-- Apple Liquid Glass Capsule Period Switcher -->
      <div class="no-print flex flex-wrap items-center gap-2">
        <div class="glass-pill-track inline-flex p-0.5" role="tablist" aria-label="统计周期">
          <button
            v-for="tab in granularityTabs"
            :key="tab.value"
            type="button"
            role="tab"
            :aria-selected="period === tab.value"
            class="rounded-full px-3.5 py-1.5 text-xs font-medium transition"
            :class="
              period === tab.value
                ? 'glass-pill-active text-hud-ink font-semibold'
                : 'text-hud-muted hover:text-hud-ink'
            "
            @click="$emit('update:period', tab.value)"
          >
            {{ tab.label }}
          </button>
        </div>

        <div class="glass-btn flex items-center px-1 py-0.5">
          <button
            type="button"
            title="上一周期"
            :disabled="!canGoPrev"
            class="rounded-full px-2 py-1 text-xs text-hud-muted transition hover:text-hud-ink disabled:opacity-30"
            @click="stepPeriod(1)"
          >
            ◀
          </button>
          <select
            :value="selectedKey"
            aria-label="选择具体周期"
            class="tabular-nums bg-transparent py-1 pr-1 text-xs font-medium text-hud-ink outline-none"
            @change="$emit('update:selectedKey', ($event.target as HTMLSelectElement).value)"
          >
            <option
              v-for="opt in periodOptions"
              :key="opt.key"
              :value="opt.key"
              style="background-color: var(--hud-panel-solid); color: var(--hud-ink)"
            >
              {{ opt.label }}{{ opt.is_current ? '（当期）' : '' }}
            </option>
          </select>
          <button
            type="button"
            title="下一周期"
            :disabled="!canGoNext"
            class="rounded-full px-2 py-1 text-xs text-hud-muted transition hover:text-hud-ink disabled:opacity-30"
            @click="stepPeriod(-1)"
          >
            ▶
          </button>
        </div>

        <button
          v-if="!isCurrentPeriod"
          type="button"
          class="glass-btn px-3 py-1.5 text-xs font-medium text-hud-accent"
          @click="$emit('go-current')"
        >
          回到当期
        </button>
      </div>

      <!-- Actions -->
      <div class="no-print flex items-center gap-2">
        <button
          type="button"
          class="glass-btn px-2.5 py-1.5 text-xs font-medium text-hud-ink lg:hidden"
          @click="toggleTheme"
        >
          {{ palette.isDark ? '☀' : '☾' }}
        </button>

        <button
          type="button"
          :disabled="loading"
          class="glass-btn px-3.5 py-1.5 text-xs font-medium text-hud-ink disabled:opacity-50"
          @click="$emit('refresh')"
        >
          {{ loading ? '刷新中...' : '刷新' }}
        </button>

        <button
          type="button"
          class="glass-btn px-3.5 py-1.5 text-xs font-medium text-hud-ink"
          @click="printReport"
        >
          打印 / PDF
        </button>

        <a :href="exportUrl" class="glass-btn-primary px-3.5 py-1.5 text-xs font-medium">
          导出 CSV
        </a>
      </div>
    </header>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import SpoolLogo from './SpoolLogo.vue'
import type { CockpitView } from './CommandRail.vue'
import type { Granularity, MetaInfo, PeriodOption } from '../types/stats'
import { useHudTheme } from '../composables/useHudTheme'
import { formatDateTimeShort } from '../utils/format'

const props = defineProps<{
  activeView: CockpitView
  period: Granularity
  selectedKey: string
  periodOptions: PeriodOption[]
  isCurrentPeriod: boolean
  meta: MetaInfo | null
  loading: boolean
  exportUrl: string
}>()

const emit = defineEmits<{
  (e: 'update:period', value: Granularity): void
  (e: 'update:selectedKey', value: string): void
  (e: 'go-current'): void
  (e: 'refresh'): void
}>()

const { palette, toggleTheme } = useHudTheme()

const granularityTabs: Array<{ value: Granularity; label: string }> = [
  { value: 'week', label: '每周' },
  { value: 'month', label: '每月' },
  { value: 'quarter', label: '每季' },
  { value: 'year', label: '每年' }
]

const viewTitle = computed(() => {
  switch (props.activeView) {
    case 'personnel':
      return '人员消费统计与排行'
    case 'forecast':
      return '全周期费用趋势与预测'
    case 'matrix':
      return '模型 / 分组 / 渠道 / 账号明细'
    default:
      return '周期用量总览与费用预测'
  }
})

const currentIndex = computed(() =>
  props.periodOptions.findIndex((opt) => opt.key === props.selectedKey)
)
const canGoPrev = computed(
  () => currentIndex.value >= 0 && currentIndex.value < props.periodOptions.length - 1
)
const canGoNext = computed(() => currentIndex.value > 0)

function stepPeriod(offset: number) {
  const idx = currentIndex.value + offset
  if (idx >= 0 && idx < props.periodOptions.length) {
    emit('update:selectedKey', props.periodOptions[idx].key)
  }
}

function printReport() {
  window.print()
}
</script>
