<template>
  <section class="glass-hero p-6 sm:p-7">
    <!-- Top Header -->
    <div class="flex flex-wrap items-baseline justify-between gap-3 border-b border-hud-border pb-4">
      <div class="flex flex-wrap items-baseline gap-3">
        <h1 class="text-2xl font-semibold tracking-tight text-hud-ink sm:text-[26px]">
          {{ data.window.label }}
        </h1>
        <span class="tabular-nums text-xs text-hud-muted">
          {{ data.window.start_date }} 至 {{ data.window.end_date }}
        </span>
        <span class="rounded-full border border-hud-border bg-hud-sub px-2.5 py-0.5 text-xs font-medium text-hud-muted">
          {{ data.window.is_current ? '进行中周期' : '已结算周期' }}
        </span>
      </div>

      <div class="flex flex-wrap items-center gap-2 text-xs">
        <span class="text-hud-muted">同进度环比 ({{ data.comparison.prev_label }})</span>
        <span
          class="tabular-nums rounded-full px-2.5 py-0.5 font-semibold"
          :class="deltaChipClass(momActual.tone)"
        >
          {{ momActual.text }}
        </span>
        <span
          v-if="data.comparison.actual_cost_yoy.has_base"
          class="tabular-nums rounded-full px-2.5 py-0.5 font-semibold"
          :class="deltaChipClass(yoyActual.tone)"
        >
          同比 {{ yoyActual.text }}
        </span>
      </div>
    </div>

    <!-- 3-Column Glass Executive Grid -->
    <div class="mt-6 grid grid-cols-1 gap-6 xl:grid-cols-12">
      <!-- Column 1 (4 cols): Primary Actual Spend & Forecast -->
      <div class="flex flex-col justify-between xl:col-span-4 xl:border-r xl:border-hud-border xl:pr-6">
        <div class="flex items-start justify-between gap-4">
          <div>
            <div class="text-xs font-medium text-hud-muted">实际扣费（Actual Cost）</div>
            <div class="mt-1.5 text-4xl font-semibold tracking-tight text-hud-ink">
              <AnimatedNumber :value="data.summary.actual_cost" kind="usd" :decimals="2" />
            </div>
            <div class="tabular-nums mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-hud-muted">
              <span>日均 <strong class="font-semibold text-hud-ink">{{ formatUSD(dailyActualAvg, 2) }}</strong></span>
              <span>有效折合率 <strong class="font-semibold text-hud-ink">{{ formatPct(data.summary.effective_discount_rate, 1) }}</strong></span>
            </div>
          </div>

          <!-- Apple-style Clean Progress Ring -->
          <div class="relative flex h-[74px] w-[74px] shrink-0 items-center justify-center">
            <svg viewBox="0 0 80 80" class="h-full w-full">
              <circle cx="40" cy="40" r="33" fill="none" stroke="var(--hud-track)" stroke-width="5.5" />
              <circle
                cx="40"
                cy="40"
                r="33"
                fill="none"
                stroke="var(--hud-accent)"
                stroke-width="5.5"
                stroke-linecap="round"
                :stroke-dasharray="ringCirc"
                :stroke-dashoffset="ringOffset"
                transform="rotate(-90 40 40)"
                class="transition-all duration-500"
              />
            </svg>
            <div class="absolute inset-0 flex flex-col items-center justify-center text-center">
              <span class="tabular-nums text-sm font-semibold text-hud-ink">
                {{ formatPct(data.window.progress_ratio, 0) }}
              </span>
              <span class="text-[10px] text-hud-muted">进度</span>
            </div>
          </div>
        </div>

        <div class="glass-well mt-5 p-4">
          <div class="flex items-center justify-between text-xs">
            <span class="font-medium text-hud-ink">
              {{ data.window.is_current ? '预计本周期实际总费用' : '本周期结算实际费用' }}
            </span>
            <span class="tabular-nums text-hud-muted">
              已过 {{ data.window.elapsed_days.toFixed(1) }} / {{ data.window.total_days }} 天
            </span>
          </div>

          <div class="mt-2 flex items-baseline justify-between gap-2">
            <div class="text-2xl font-semibold text-hud-accent">
              <AnimatedNumber :value="data.forecast.projected_actual_cost" kind="usd" />
            </div>
            <div v-if="data.window.is_current" class="tabular-nums text-xs text-hud-muted">
              区间 {{ formatUSDCompact(data.forecast.projected_actual_low) }} – {{ formatUSDCompact(data.forecast.projected_actual_high) }}
            </div>
          </div>

          <div class="mt-2.5 h-1.5 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
            <div
              class="glass-bar h-full rounded-full transition-all duration-500"
              :style="{ width: `${Math.min(100, Math.max(3, data.window.progress_ratio * 100))}%` }"
            />
          </div>

          <p class="mt-2 text-xs text-hud-muted">{{ data.forecast.note }}</p>
        </div>
      </div>

      <!-- Column 2 (4 cols): 3-Caliber Accounting -->
      <div class="flex flex-col justify-between space-y-4 xl:col-span-4 xl:border-r xl:border-hud-border xl:pr-6">
        <div class="space-y-4">
          <div>
            <div class="flex items-baseline justify-between text-sm">
              <span class="text-hud-muted">标准计费（Standard）</span>
              <span class="tabular-nums text-lg font-semibold text-hud-ink">
                <AnimatedNumber :value="data.summary.total_cost" kind="usd" />
              </span>
            </div>
            <div class="mt-1.5 h-2 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
              <div
                class="h-full rounded-full transition-all duration-500"
                :style="{ width: `${meterWidth(data.summary.total_cost)}%`, backgroundColor: palette.chartRamp[2] }"
              />
            </div>
          </div>

          <div>
            <div class="flex items-baseline justify-between text-sm">
              <span class="text-hud-muted">实际扣费（Actual）</span>
              <span class="tabular-nums text-lg font-semibold text-hud-accent">
                <AnimatedNumber :value="data.summary.actual_cost" kind="usd" />
              </span>
            </div>
            <div class="mt-1.5 h-2 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
              <div
                class="glass-bar h-full rounded-full transition-all duration-500"
                :style="{ width: `${meterWidth(data.summary.actual_cost)}%` }"
              />
            </div>
          </div>

          <div>
            <div class="flex items-baseline justify-between text-sm">
              <span class="text-hud-muted">账号估算成本（Account）</span>
              <span class="tabular-nums text-lg font-semibold text-hud-ink">
                <AnimatedNumber :value="data.summary.account_cost" kind="usd" />
              </span>
            </div>
            <div class="mt-1.5 h-2 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
              <div
                class="h-full rounded-full transition-all duration-500"
                :style="{ width: `${meterWidth(data.summary.account_cost)}%`, backgroundColor: palette.secondary }"
              />
            </div>
          </div>
        </div>

        <div class="glass-well grid grid-cols-2 gap-4 p-4 text-xs">
          <div>
            <div class="text-hud-muted">估算净差额（毛利）</div>
            <div class="tabular-nums mt-1 text-lg font-semibold text-hud-ink">
              {{ formatUSD(data.summary.gross_margin, 2) }}
            </div>
            <div class="tabular-nums mt-0.5 text-hud-muted">
              毛利率 {{ formatPct(data.summary.gross_margin_rate, 1) }}
            </div>
          </div>
          <div>
            <div class="text-hud-muted">{{ data.window.is_current ? '预计账号成本' : '结算账号成本' }}</div>
            <div class="tabular-nums mt-1 text-lg font-semibold text-hud-ink">
              {{ formatUSD(data.forecast.projected_account_cost, 2) }}
            </div>
            <div class="tabular-nums mt-0.5 text-hud-muted">
              预计标准 {{ formatUSDCompact(data.forecast.projected_total_cost) }}
            </div>
          </div>
        </div>
      </div>

      <!-- Column 3 (4 cols): 2x2 Frosted Telemetry Tiles -->
      <div class="grid grid-cols-2 gap-3.5 xl:col-span-4">
        <div class="glass-well flex flex-col justify-between p-4">
          <div class="flex items-center justify-between gap-2 text-xs">
            <span class="text-hud-muted">总请求数</span>
            <span class="tabular-nums font-medium" :class="deltaTextClass(momReq.tone)">{{ momReq.text }}</span>
          </div>
          <div class="mt-3 text-2xl font-semibold tracking-tight text-hud-ink">
            <AnimatedNumber :value="data.summary.requests" kind="count" />
          </div>
          <div class="tabular-nums mt-1.5 text-xs text-hud-muted">
            平均耗时 {{ formatDurationMs(data.summary.avg_duration_ms) }}
          </div>
        </div>

        <div class="glass-well flex flex-col justify-between p-4">
          <div class="flex items-center justify-between gap-2 text-xs">
            <span class="text-hud-muted">总 Token 消耗</span>
            <span class="tabular-nums font-medium" :class="deltaTextClass(momTok.tone)">{{ momTok.text }}</span>
          </div>
          <div class="mt-3 text-2xl font-semibold tracking-tight text-hud-ink">
            <AnimatedNumber :value="data.summary.total_tokens" kind="tokens" />
          </div>
          <div class="tabular-nums mt-1.5 text-xs text-hud-muted">
            输出 {{ formatTokens(data.summary.output_tokens) }}
          </div>
        </div>

        <div class="glass-well flex flex-col justify-between p-4">
          <div class="flex items-center justify-between gap-2 text-xs">
            <span class="text-hud-muted">缓存命中率</span>
            <span class="text-hud-muted">Read / Prompt</span>
          </div>
          <div class="mt-3 text-2xl font-semibold tracking-tight text-hud-ink">
            <AnimatedNumber :value="data.summary.cache_hit_rate" kind="pct" :decimals="1" />
          </div>
          <div class="tabular-nums mt-1.5 text-xs text-hud-muted">
            缓存读 {{ formatTokens(data.summary.cache_read_tokens) }}
          </div>
        </div>

        <div class="glass-well flex flex-col justify-between p-4">
          <div class="flex items-center justify-between gap-2 text-xs">
            <span class="text-hud-muted">活跃人员</span>
            <span class="tabular-nums font-medium" :class="deltaTextClass(momUsers.tone)">{{ momUsers.text }}</span>
          </div>
          <div class="mt-3 text-2xl font-semibold tracking-tight text-hud-ink">
            <AnimatedNumber :value="data.summary.active_users" kind="count" />
          </div>
          <div class="tabular-nums mt-1.5 text-xs text-hud-muted">
            注册 {{ data.meta.active_users_count }} · 账号 {{ data.meta.accounts_count }}
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import AnimatedNumber from './AnimatedNumber.vue'
import type { OverviewResponse } from '../types/stats'
import { useHudTheme } from '../composables/useHudTheme'
import {
  formatDeltaPct,
  formatDurationMs,
  formatPct,
  formatTokens,
  formatUSD,
  formatUSDCompact
} from '../utils/format'

const props = defineProps<{
  data: OverviewResponse
}>()

const { palette } = useHudTheme()

const ringCirc = 2 * Math.PI * 33
const ringOffset = computed(() => {
  const r = Math.min(1, Math.max(0.02, props.data.window.progress_ratio))
  return ringCirc * (1 - r)
})

const maxCaliber = computed(() =>
  Math.max(
    props.data.summary.total_cost,
    props.data.summary.actual_cost,
    props.data.summary.account_cost,
    0.0001
  )
)

function meterWidth(val: number) {
  return Math.min(100, Math.max(4, (val / maxCaliber.value) * 100))
}

const dailyActualAvg = computed(() => {
  const days = Math.max(props.data.window.elapsed_days, 0.25)
  return props.data.summary.actual_cost / days
})

const momActual = computed(() => formatDeltaPct(props.data.comparison.actual_cost_mom))
const yoyActual = computed(() => formatDeltaPct(props.data.comparison.actual_cost_yoy))
const momReq = computed(() => formatDeltaPct(props.data.comparison.requests_mom))
const momTok = computed(() => formatDeltaPct(props.data.comparison.tokens_mom))
const momUsers = computed(() => formatDeltaPct(props.data.comparison.active_users_mom))

function deltaChipClass(tone: 'up' | 'down' | 'neutral') {
  if (tone === 'up') return 'bg-hud-mint/12 text-hud-mint'
  if (tone === 'down') return 'bg-hud-danger/12 text-hud-danger'
  return 'bg-hud-sub text-hud-muted'
}

function deltaTextClass(tone: 'up' | 'down' | 'neutral') {
  if (tone === 'up') return 'text-hud-mint'
  if (tone === 'down') return 'text-hud-danger'
  return 'text-hud-muted'
}
</script>
