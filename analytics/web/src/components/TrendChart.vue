<template>
  <section class="glass-sheet p-5 sm:p-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-sm font-semibold text-hud-ink">周期用量与费用趋势</h2>
        <p class="text-xs text-hud-muted">
          {{ granularity === 'year' ? '按自然月聚合' : '按自然日聚合' }}
          <span v-if="isCurrent"> · 虚线为当期剩余时段预计走势及置信区间</span>
        </p>
      </div>

      <div class="no-print glass-pill-track inline-flex p-0.5">
        <button
          v-for="tab in metricTabs"
          :key="tab.value"
          type="button"
          class="rounded-full px-3.5 py-1 text-xs font-medium transition"
          :class="
            metricMode === tab.value
              ? 'glass-pill-active text-hud-ink font-semibold'
              : 'text-hud-muted hover:text-hud-ink'
          "
          @click="metricMode = tab.value"
        >
          {{ tab.label }}
        </button>
      </div>
    </div>

    <div ref="chartEl" class="mt-4 w-full" :class="tall ? 'h-[400px]' : 'h-[320px]'" />
  </section>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import type { ChartPoint, Granularity } from '../types/stats'
import { useHudTheme } from '../composables/useHudTheme'
import { formatCount, formatTokens, formatUSD } from '../utils/format'

type MetricMode = 'cost' | 'tokens' | 'traffic'

const props = withDefaults(
  defineProps<{
    series: ChartPoint[]
    granularity: Granularity
    isCurrent: boolean
    tall?: boolean
  }>(),
  { tall: false }
)

const { palette } = useHudTheme()

const metricTabs: Array<{ value: MetricMode; label: string }> = [
  { value: 'cost', label: '费用三口径与预测' },
  { value: 'tokens', label: 'Token 构成' },
  { value: 'traffic', label: '请求与活跃人员' }
]

const metricMode = ref<MetricMode>('cost')
const chartEl = ref<HTMLElement | null>(null)
let chart: echarts.ECharts | null = null
let resizeObserver: ResizeObserver | null = null

function renderChart() {
  if (!chart) return
  const p = palette.value
  const [c0, c1, c2, c3] = p.chartRamp
  const splitLineColor = p.isDark ? 'rgba(255, 255, 255, 0.08)' : 'rgba(15, 23, 42, 0.06)'
  const axisLineColor = p.isDark ? 'rgba(255, 255, 255, 0.14)' : 'rgba(15, 23, 42, 0.12)'
  const tooltipBg = p.isDark ? 'rgba(28, 34, 46, 0.92)' : 'rgba(255, 255, 255, 0.92)'
  const tooltipBorder = p.isDark ? 'rgba(255, 255, 255, 0.16)' : 'rgba(15, 23, 42, 0.1)'

  const labels = props.series.map((pt) => pt.label)
  const baseGrid = { left: 58, right: 20, top: 38, bottom: 28, containLabel: false }

  if (metricMode.value === 'cost') {
    const actualData = props.series.map((pt) => (pt.is_forecast ? null : pt.actual_cost))
    const totalData = props.series.map((pt) => (pt.is_forecast ? null : pt.total_cost))
    const accountData = props.series.map((pt) => (pt.is_forecast ? null : pt.account_cost))
    const forecastData = props.series.map((pt) =>
      pt.forecast_actual != null && (pt.is_forecast || pt.forecast_actual > 0) ? pt.forecast_actual : null
    )
    const bandBase = props.series.map((pt) =>
      pt.forecast_actual_low != null && (pt.is_forecast || pt.forecast_actual_low > 0)
        ? pt.forecast_actual_low
        : null
    )
    const bandSpread = props.series.map((pt) => {
      if (pt.forecast_actual_high == null || pt.forecast_actual_low == null) return null
      if (!pt.is_forecast && pt.forecast_actual_high === 0) return null
      return Math.max(0, pt.forecast_actual_high - pt.forecast_actual_low)
    })

    chart.setOption(
      {
        animationDuration: 260,
        tooltip: {
          trigger: 'axis',
          backgroundColor: tooltipBg,
          borderColor: tooltipBorder,
          extraCssText: 'backdrop-filter: blur(18px); border-radius: 14px; box-shadow: 0 12px 30px rgba(0,0,0,0.12);',
          padding: [10, 14],
          textStyle: { color: p.ink, fontSize: 13 },
          formatter: (params: any) => {
            const items = Array.isArray(params) ? params : [params]
            if (!items.length) return ''
            const pt = props.series[items[0].dataIndex]
            if (!pt) return ''
            const lines = [
              `<div style="font-weight:600;margin-bottom:6px">${pt.bucket}${pt.is_forecast ? '（预计）' : ''}</div>`
            ]
            if (!pt.is_forecast) {
              lines.push(`实际扣费：<b>${formatUSD(pt.actual_cost)}</b>`)
              lines.push(`标准计费：${formatUSD(pt.total_cost)}`)
              lines.push(`账号成本：${formatUSD(pt.account_cost)}`)
            }
            if (pt.forecast_actual != null && (pt.is_forecast || pt.forecast_actual > 0)) {
              lines.push(`预计实际：<b>${formatUSD(pt.forecast_actual)}</b>`)
              if (pt.forecast_actual_low != null && pt.forecast_actual_high != null && pt.is_forecast) {
                lines.push(`置信区间：${formatUSD(pt.forecast_actual_low)} – ${formatUSD(pt.forecast_actual_high)}`)
              }
            }
            return lines.join('<br/>')
          }
        },
        legend: {
          top: 0,
          right: 0,
          itemWidth: 14,
          itemHeight: 8,
          textStyle: { color: p.muted, fontSize: 12 },
          data: ['实际扣费', '标准计费', '账号成本', ...(props.isCurrent ? ['预计走势'] : [])]
        },
        grid: baseGrid,
        xAxis: {
          type: 'category',
          data: labels,
          boundaryGap: false,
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
            name: '预测下界',
            type: 'line',
            stack: 'forecast-band',
            data: bandBase,
            symbol: 'none',
            lineStyle: { opacity: 0 },
            silent: true,
            tooltip: { show: false }
          },
          {
            name: '预测带宽',
            type: 'line',
            stack: 'forecast-band',
            data: bandSpread,
            symbol: 'none',
            lineStyle: { opacity: 0 },
            areaStyle: { color: `rgba(${p.accentRgb}, 0.12)` },
            silent: true,
            tooltip: { show: false }
          },
          {
            name: '标准计费',
            type: 'line',
            data: totalData,
            smooth: 0.25,
            symbol: 'none',
            lineStyle: { width: 1.5, color: c2 },
            itemStyle: { color: c2 }
          },
          {
            name: '实际扣费',
            type: 'line',
            data: actualData,
            smooth: 0.25,
            symbol: 'circle',
            symbolSize: 5,
            lineStyle: { width: 2.5, color: p.accent },
            itemStyle: { color: p.accent },
            areaStyle: {
              color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                { offset: 0, color: `rgba(${p.accentRgb}, 0.16)` },
                { offset: 1, color: `rgba(${p.accentRgb}, 0.0)` }
              ])
            }
          },
          {
            name: '账号成本',
            type: 'line',
            data: accountData,
            smooth: 0.25,
            symbol: 'none',
            lineStyle: { width: 1.8, color: p.secondary },
            itemStyle: { color: p.secondary }
          },
          {
            name: '预计走势',
            type: 'line',
            data: forecastData,
            smooth: 0.25,
            symbol: 'none',
            lineStyle: { width: 2, type: 'dashed', color: p.accent },
            itemStyle: { color: p.accent }
          }
        ]
      },
      true
    )
    return
  }

  if (metricMode.value === 'tokens') {
    chart.setOption(
      {
        animationDuration: 260,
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
            const pt = props.series[items[0].dataIndex]
            if (!pt) return ''
            return [
              `<div style="font-weight:600;margin-bottom:6px">${pt.bucket}</div>`,
              `输入 Token：<b>${formatTokens(pt.input_tokens)}</b>`,
              `输出 Token：<b>${formatTokens(pt.output_tokens)}</b>`,
              `缓存写入：<b>${formatTokens(pt.cache_creation_tokens)}</b>`,
              `缓存读取：<b>${formatTokens(pt.cache_read_tokens)}</b>`,
              `合计：<b>${formatTokens(pt.total_tokens)}</b>`
            ].join('<br/>')
          }
        },
        legend: { top: 0, right: 0, textStyle: { color: p.muted, fontSize: 12 } },
        grid: baseGrid,
        xAxis: {
          type: 'category',
          data: labels,
          axisLine: { lineStyle: { color: axisLineColor } },
          axisLabel: { color: p.muted, fontSize: 12 }
        },
        yAxis: {
          type: 'value',
          splitLine: { lineStyle: { color: splitLineColor } },
          axisLabel: { color: p.muted, fontSize: 12, formatter: (v: number) => formatTokens(v) }
        },
        series: [
          { name: '输入', type: 'bar', stack: 'tok', data: props.series.map((pt) => pt.input_tokens), itemStyle: { color: c0 } },
          { name: '输出', type: 'bar', stack: 'tok', data: props.series.map((pt) => pt.output_tokens), itemStyle: { color: c1 } },
          { name: '缓存写入', type: 'bar', stack: 'tok', data: props.series.map((pt) => pt.cache_creation_tokens), itemStyle: { color: c2 } },
          { name: '缓存读取', type: 'bar', stack: 'tok', data: props.series.map((pt) => pt.cache_read_tokens), itemStyle: { color: c3 } }
        ]
      },
      true
    )
    return
  }

  chart.setOption(
    {
      animationDuration: 260,
      tooltip: {
        trigger: 'axis',
        backgroundColor: tooltipBg,
        borderColor: tooltipBorder,
        extraCssText: 'backdrop-filter: blur(18px); border-radius: 14px;',
        padding: [10, 14],
        textStyle: { color: p.ink, fontSize: 13 },
        formatter: (params: any) => {
          const items = Array.isArray(params) ? params : [params]
          if (!items.length) return ''
          const pt = props.series[items[0].dataIndex]
          if (!pt) return ''
          return [
            `<div style="font-weight:600;margin-bottom:6px">${pt.bucket}</div>`,
            `请求次数：<b>${formatCount(pt.requests)}</b>`,
            `活跃人员：<b>${formatCount(pt.active_users)}</b>`
          ].join('<br/>')
        }
      },
      legend: { top: 0, right: 0, textStyle: { color: p.muted, fontSize: 12 } },
      grid: { left: 58, right: 48, top: 38, bottom: 28 },
      xAxis: {
        type: 'category',
        data: labels,
        axisLine: { lineStyle: { color: axisLineColor } },
        axisLabel: { color: p.muted, fontSize: 12 }
      },
      yAxis: [
        {
          type: 'value',
          splitLine: { lineStyle: { color: splitLineColor } },
          axisLabel: { color: p.muted, fontSize: 12, formatter: (v: number) => formatCount(v) }
        },
        {
          type: 'value',
          splitLine: { show: false },
          axisLabel: { color: p.muted, fontSize: 12 }
        }
      ],
      series: [
        {
          name: '请求次数',
          type: 'bar',
          data: props.series.map((pt) => pt.requests),
          itemStyle: { color: c2, borderRadius: [5, 5, 0, 0] }
        },
        {
          name: '活跃人员',
          type: 'line',
          yAxisIndex: 1,
          data: props.series.map((pt) => pt.active_users),
          smooth: 0.25,
          symbolSize: 5,
          lineStyle: { width: 2.2, color: p.accent },
          itemStyle: { color: p.accent }
        }
      ]
    },
    true
  )
}

onMounted(() => {
  if (!chartEl.value) return
  chart = echarts.init(chartEl.value)
  renderChart()
  resizeObserver = new ResizeObserver(() => chart?.resize())
  resizeObserver.observe(chartEl.value)
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  chart?.dispose()
  chart = null
})

watch([() => props.series, () => props.isCurrent, palette, metricMode], () => {
  renderChart()
})
</script>
