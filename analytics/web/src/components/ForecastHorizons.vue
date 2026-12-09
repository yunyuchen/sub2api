<template>
  <section class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2 px-1">
      <h2 class="text-sm font-semibold text-hud-ink">
        全周期费用预计（周 · 月 · 季 · 年）
      </h2>
      <div class="tabular-nums text-xs text-hud-muted">
        30日均线年化：实际
        <strong class="font-semibold text-hud-ink">{{ formatUSDCompact(horizons.annualized_30d_actual) }}</strong>
        <span class="mx-1.5 opacity-40">/</span>
        账号成本
        <strong class="font-semibold text-hud-ink">{{ formatUSDCompact(horizons.annualized_30d_account) }}</strong>
      </div>
    </div>

    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <button
        v-for="item in cards"
        :key="item.granularity"
        type="button"
        class="glass-sheet flex flex-col justify-between p-5 text-left hover:-translate-y-0.5"
        :style="
          activePeriod === item.granularity
            ? {
                borderColor: 'rgba(var(--hud-accent-rgb), 0.55)',
                boxShadow:
                  'inset 0 1px 0 var(--hud-rim), 0 0 0 1px rgba(var(--hud-accent-rgb), 0.28), 0 14px 32px -14px rgba(var(--hud-accent-rgb), 0.24)'
              }
            : undefined
        "
        @click="$emit('select-period', item.granularity)"
      >
        <div class="flex w-full items-center justify-between">
          <span class="text-sm font-semibold text-hud-ink">{{ item.title }}</span>
          <span class="tabular-nums text-xs text-hud-muted">
            {{ item.card.key }} · {{ formatPct(item.card.progress_ratio, 0) }}
          </span>
        </div>

        <div class="mt-3.5 flex items-baseline justify-between gap-2.5">
          <div>
            <div class="text-xs text-hud-muted">预计实际扣费</div>
            <div class="mt-0.5 text-[21px] font-semibold tracking-tight text-hud-ink 2xl:text-2xl">
              <AnimatedNumber :value="item.card.projected_actual_cost" kind="usd" />
            </div>
          </div>
          <div class="text-right">
            <div class="text-xs text-hud-muted">预计账号成本</div>
            <div class="tabular-nums mt-0.5 text-[15px] font-medium text-hud-muted">
              {{ formatUSD(item.card.projected_account_cost, 2) }}
            </div>
          </div>
        </div>

        <div class="mt-3.5 h-1.5 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
          <div
            class="glass-bar h-full rounded-full transition-all duration-500"
            :style="{ width: `${Math.min(100, Math.max(4, item.card.progress_ratio * 100))}%` }"
          />
        </div>

        <div class="tabular-nums mt-2.5 flex w-full items-center justify-between text-xs text-hud-muted">
          <span>已发生 {{ formatUSDCompact(item.card.actual_cost_to_date) }}</span>
          <span>{{ formatUSDCompact(item.card.projected_actual_low) }} – {{ formatUSDCompact(item.card.projected_actual_high) }}</span>
        </div>
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import AnimatedNumber from './AnimatedNumber.vue'
import type { Granularity, HorizonEstimates } from '../types/stats'
import { formatPct, formatUSD, formatUSDCompact } from '../utils/format'

const props = defineProps<{
  horizons: HorizonEstimates
  activePeriod: Granularity
}>()

defineEmits<{
  (e: 'select-period', value: Granularity): void
}>()

const cards = computed(() => [
  { granularity: 'week' as Granularity, title: '本周预计', card: props.horizons.week },
  { granularity: 'month' as Granularity, title: '本月预计', card: props.horizons.month },
  { granularity: 'quarter' as Granularity, title: '本季预计', card: props.horizons.quarter },
  { granularity: 'year' as Granularity, title: '全年预计', card: props.horizons.year }
])
</script>
