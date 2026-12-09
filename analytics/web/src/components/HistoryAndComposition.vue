<template>
  <section class="grid grid-cols-1 gap-4 xl:grid-cols-12">
    <!-- Left 8 cols -->
    <div class="glass-sheet p-5 sm:p-6 xl:col-span-8">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold text-hud-ink">历期费用对比</h2>
          <p class="text-xs text-hud-muted">点击任意柱条可切换至对应历史周期</p>
        </div>
        <div class="flex items-center gap-3 text-xs text-hud-muted">
          <span class="flex items-center gap-1.5">
            <span class="h-2.5 w-2.5 rounded-full bg-hud-accent" />实际扣费
          </span>
          <span class="flex items-center gap-1.5">
            <span class="h-2.5 w-2.5 rounded-full" :style="{ backgroundColor: palette.chartRamp[3] }" />账号成本
          </span>
        </div>
      </div>

      <div ref="barEl" class="mt-3 h-[260px] w-full" />
    </div>

    <!-- Right 4 cols -->
    <div class="glass-sheet flex flex-col justify-between p-5 sm:p-6 xl:col-span-4">
      <div>
        <h2 class="text-sm font-semibold text-hud-ink">费用构成拆解</h2>
        <p class="mt-0.5 text-xs text-hud-muted">标准计费项占比与计费方式拆分</p>

        <div class="mt-4 space-y-3.5">
          <div v-for="item in costRows" :key="item.label">
            <div class="flex items-center justify-between text-xs">
              <span class="text-hud-muted">{{ item.label }}</span>
              <span class="tabular-nums font-medium text-hud-ink">
                {{ formatUSD(item.value, 2) }}
                <span class="ml-1 text-hud-muted">({{ formatPct(item.share, 1) }})</span>
              </span>
            </div>
            <div class="mt-1.5 h-2 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
              <div
                class="h-full rounded-full transition-all duration-500"
                :style="{ width: `${Math.max(2, item.share * 100)}%`, backgroundColor: item.color }"
              />
            </div>
          </div>
        </div>
      </div>

      <div class="glass-well mt-5 p-4">
        <div class="flex items-center justify-between text-xs text-hud-muted">
          <span>钱包余额 vs 订阅套餐</span>
          <span class="tabular-nums font-medium text-hud-ink">{{ formatPct(balanceRatio, 0) }} / {{ formatPct(1 - balanceRatio, 0) }}</span>
        </div>
        <div class="mt-2 flex h-2 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
          <div class="glass-bar h-full" :style="{ width: `${balanceRatio * 100}%` }" />
          <div class="h-full" :style="{ width: `${(1 - balanceRatio) * 100}%`, backgroundColor: palette.chartRamp[2] }" />
        </div>
        <div class="mt-3 grid grid-cols-2 gap-3 text-xs">
          <div>
            <div class="text-hud-muted">余额扣费</div>
            <div class="tabular-nums mt-0.5 text-sm font-semibold text-hud-ink">{{ formatUSD(components.balance_actual_cost, 2) }}</div>
            <div class="tabular-nums text-hud-muted">{{ formatCount(components.balance_requests) }} 次</div>
          </div>
          <div>
            <div class="text-hud-muted">订阅套餐</div>
            <div class="tabular-nums mt-0.5 text-sm font-semibold text-hud-ink">{{ formatUSD(components.sub_actual_cost, 2) }}</div>
            <div class="tabular-nums text-hud-muted">{{ formatCount(components.sub_requests) }} 次</div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import type { CostComponents, HistoryPoint } from '../types/stats'
import { useHudTheme } from '../composables/useHudTheme'
import { formatCount, formatPct, formatUSD } from '../utils/format'

const props = defineProps<{
  history: HistoryPoint[]
  components: CostComponents
}>()

const emit = defineEmits<{
  (e: 'select-key', key: string): void
}>()

const { palette } = useHudTheme()
const barEl = ref<HTMLElement | null>(null)
let chart: echarts.ECharts | null = null
let resizeObserver: ResizeObserver | null = null

const costRows = computed(() => {
  const c = props.components
  const [c0, c1, c2, c3] = palette.value.chartRamp
  const total = Math.max(c.input_cost + c.output_cost + c.cache_creation_cost + c.cache_read_cost, 0.000001)
  return [
    { label: '输出费用（Output）', value: c.output_cost, share: c.output_cost / total, color: c0 },
    { label: '输入费用（Input）', value: c.input_cost, share: c.input_cost / total, color: c1 },
    { label: '缓存读取（Cache Read）', value: c.cache_read_cost, share: c.cache_read_cost / total, color: c2 },
    { label: '缓存写入（Cache Write）', value: c.cache_creation_cost, share: c.cache_creation_cost / total, color: c3 }
  ]
})

const balanceRatio = computed(() => {
  const tot = props.components.balance_actual_cost + props.components.sub_actual_cost
  if (tot <= 0) return 1
  return Math.min(1, Math.max(0, props.components.balance_actual_cost / tot))
})

function renderBarChart() {
  if (!chart) return
  const p = palette.value
  const [, , c2, c3] = p.chartRamp
  const splitLineColor = p.isDark ? 'rgba(255, 255, 255, 0.08)' : 'rgba(15, 23, 42, 0.06)'
  const axisLineColor = p.isDark ? 'rgba(255, 255, 255, 0.14)' : 'rgba(15, 23, 42, 0.12)'
  const tooltipBg = p.isDark ? 'rgba(28, 34, 46, 0.92)' : 'rgba(255, 255, 255, 0.92)'
  const tooltipBorder = p.isDark ? 'rgba(255, 255, 255, 0.16)' : 'rgba(15, 23, 42, 0.1)'

  chart.setOption(
    {
      animationDuration: 220,
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: tooltipBg,
        borderColor: tooltipBorder,
        extraCssText: 'backdrop-filter: blur(18px); border-radius: 14px;',
        padding: [10, 14],
        textStyle: { color: p.ink, fontSize: 13 },
        formatter: (params: any) => {
          const items = Array.isArray(params) ? params : [params]
          if (!items.length) return ''
          const pt = props.history[items[0].dataIndex]
          if (!pt) return ''
          return [
            `<div style="font-weight:600;margin-bottom:6px">${pt.key} (${pt.start_date} ~ ${pt.end_date})</div>`,
            `实际扣费：<b>${formatUSD(pt.actual_cost)}</b>`,
            `账号成本：${formatUSD(pt.account_cost)}`,
            `标准计费：${formatUSD(pt.total_cost)}`,
            `请求数：${formatCount(pt.requests)}`
          ].join('<br/>')
        }
      },
      grid: { left: 54, right: 16, top: 18, bottom: 26 },
      xAxis: {
        type: 'category',
        data: props.history.map((h) => h.label),
        axisLine: { lineStyle: { color: axisLineColor } },
        axisLabel: { color: p.muted, fontSize: 12 }
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: splitLineColor } },
        axisLabel: {
          color: p.muted,
          fontSize: 12,
          formatter: (v: number) => `$${v >= 1000 ? `${(v / 1000).toFixed(1)}k` : v}`
        }
      },
      series: [
        {
          name: '实际扣费',
          type: 'bar',
          barMaxWidth: 22,
          data: props.history.map((h) => ({
            value: h.actual_cost,
            itemStyle: {
              color: h.is_selected ? p.accent : c2,
              borderRadius: [6, 6, 0, 0]
            }
          }))
        },
        {
          name: '账号成本',
          type: 'bar',
          barMaxWidth: 22,
          data: props.history.map((h) => ({
            value: h.account_cost,
            itemStyle: {
              color: h.is_selected ? p.secondary : c3,
              borderRadius: [6, 6, 0, 0]
            }
          }))
        }
      ]
    },
    true
  )
}

onMounted(() => {
  if (!barEl.value) return
  chart = echarts.init(barEl.value)
  chart.on('click', (params: any) => {
    const pt = props.history[params.dataIndex]
    if (pt) emit('select-key', pt.key)
  })
  renderBarChart()
  resizeObserver = new ResizeObserver(() => chart?.resize())
  resizeObserver.observe(barEl.value)
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  chart?.dispose()
  chart = null
})

watch([() => props.history, palette], () => renderBarChart())
</script>
