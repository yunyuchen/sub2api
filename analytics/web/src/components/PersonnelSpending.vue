<template>
  <section class="space-y-4">
    <!-- Section Header -->
    <div class="flex flex-wrap items-center justify-between gap-3 px-1">
      <div>
        <h2 class="text-sm font-semibold text-hud-ink">人员消费统计与排行</h2>
        <p class="text-xs text-hud-muted">
          点击任意人员可展开透明玻璃详情面板，查看三口径成本、计费占比与余额水位
        </p>
      </div>

      <div class="no-print flex flex-wrap items-center gap-2">
        <input
          :value="search"
          type="search"
          placeholder="搜索姓名 / 邮箱 / 备注 / 模型..."
          class="glass-input w-64 px-3.5 py-1.5 text-xs text-hud-ink outline-none transition placeholder:text-hud-muted/75 focus:border-hud-accent"
          @input="$emit('update:search', ($event.target as HTMLInputElement).value)"
        />

        <select
          :value="sortBy"
          aria-label="人员排序"
          class="glass-btn px-3 py-1.5 text-xs font-medium text-hud-ink outline-none"
          @change="$emit('update:sortBy', ($event.target as HTMLSelectElement).value as UserSortBy)"
        >
          <option value="actual_cost" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按实际扣费</option>
          <option value="projected_actual_cost" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按预计本周期</option>
          <option value="account_cost" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按账号成本</option>
          <option value="total_tokens" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按总 Token</option>
          <option value="requests" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按请求数</option>
          <option value="active_days" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按活跃天数</option>
          <option value="balance" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按当前余额</option>
        </select>

        <a :href="exportUrl" class="glass-btn px-3.5 py-1.5 text-xs font-medium text-hud-ink">
          导出人员 CSV
        </a>
      </div>
    </div>

    <!-- Top 3 Frosted Spender Cards -->
    <div v-if="podium.length > 0" class="grid grid-cols-1 gap-4 md:grid-cols-3">
      <button
        v-for="(u, idx) in podium"
        :key="u.user_id"
        type="button"
        class="glass-sheet p-5 text-left hover:-translate-y-0.5"
        @click="$emit('select-user', u)"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="flex items-center gap-3">
            <span
              class="flex h-8 w-8 items-center justify-center rounded-full text-xs font-semibold"
              :class="idx === 0 ? 'bg-hud-accent text-white' : 'glass-well text-hud-ink'"
            >
              {{ idx + 1 }}
            </span>
            <div>
              <div class="flex items-center gap-2">
                <span class="text-sm font-semibold text-hud-ink">{{ u.display_name }}</span>
                <span
                  v-if="u.notes"
                  class="rounded-full border border-hud-border bg-hud-sub px-2 py-0.5 text-[11px] text-hud-muted"
                >
                  {{ u.notes }}
                </span>
              </div>
              <div class="mt-0.5 font-mono text-xs text-hud-muted">
                {{ u.top_model || '—' }}
              </div>
            </div>
          </div>

          <span
            v-if="u.has_prev"
            class="tabular-nums rounded-full px-2.5 py-0.5 text-xs font-medium"
            :class="u.mom_pct >= 0 ? 'bg-hud-mint/12 text-hud-mint' : 'bg-hud-danger/12 text-hud-danger'"
          >
            {{ u.mom_pct >= 0 ? '+' : '' }}{{ (u.mom_pct * 100).toFixed(1) }}%
          </span>
        </div>

        <div class="mt-4 flex items-baseline justify-between gap-2">
          <div>
            <div class="text-xs text-hud-muted">实际扣费（占 {{ formatPct(u.share_actual_cost, 1) }}）</div>
            <div class="tabular-nums mt-0.5 text-2xl font-semibold tracking-tight text-hud-ink">
              {{ formatUSD(u.actual_cost, 2) }}
            </div>
          </div>
          <div class="text-right">
            <div class="text-xs text-hud-muted">{{ isCurrent ? '预计本周期' : '账号成本' }}</div>
            <div class="tabular-nums mt-0.5 text-base font-medium text-hud-muted">
              {{ formatUSD(isCurrent ? u.projected_actual_cost : u.account_cost, 2) }}
            </div>
          </div>
        </div>

        <div class="tabular-nums mt-3 flex items-center justify-between border-t border-hud-border pt-2.5 text-xs text-hud-muted">
          <span>活跃 {{ u.active_days }} 天 · {{ formatTokens(u.total_tokens) }}</span>
          <span :class="u.balance < 15 ? 'font-semibold text-hud-danger' : 'text-hud-ink'">
            余额 {{ formatUSD(u.balance, 2) }}
          </span>
        </div>
      </button>
    </div>

    <!-- Charts Row -->
    <div v-if="data && data.items.length > 0" class="grid grid-cols-1 gap-4 xl:grid-cols-12">
      <div class="glass-sheet p-5 sm:p-6 xl:col-span-7">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm font-semibold text-hud-ink">Top 10 人员消费对比</span>
          <div class="flex items-center gap-3 text-xs text-hud-muted">
            <span class="flex items-center gap-1.5">
              <span class="h-2.5 w-2.5 rounded-full bg-hud-accent" />实际扣费
            </span>
            <span class="flex items-center gap-1.5">
              <span class="h-2.5 w-2.5 rounded-full" :style="{ backgroundColor: palette.chartRamp[3] }" />账号成本
            </span>
          </div>
        </div>
        <div ref="barChartEl" class="mt-2 h-[280px] w-full" />
      </div>

      <div class="glass-sheet flex flex-col justify-between p-5 sm:p-6 xl:col-span-5">
        <div>
          <div class="text-sm font-semibold text-hud-ink">消费集中度分布</div>
          <div ref="donutEl" class="mt-2 h-[185px] w-full" />
        </div>

        <div class="mt-3 grid grid-cols-2 gap-3">
          <div class="glass-well px-4 py-3">
            <div class="text-xs text-hud-muted">活跃人数 / 人均消费</div>
            <div class="tabular-nums mt-1 text-base font-semibold text-hud-ink">
              {{ data.summary.active_users }} 人 · {{ formatUSD(data.summary.avg_actual_cost, 2) }}
            </div>
          </div>
          <div class="glass-well px-4 py-3">
            <div class="text-xs text-hud-muted">中位数 / Top 5 占比</div>
            <div class="tabular-nums mt-1 text-base font-semibold text-hud-ink">
              {{ formatUSD(data.summary.median_actual_cost, 2) }} · {{ formatPct(data.summary.top5_share, 1) }}
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Full Glass Personnel Table -->
    <div class="glass-sheet p-5 sm:p-6">
      <div v-if="loading && !data" class="py-12 text-center text-sm text-hud-muted">
        正在加载人员消费数据...
      </div>
      <div v-else-if="!data || data.items.length === 0" class="py-12 text-center text-sm text-hud-muted">
        当前周期与筛选条件下暂无人员消费记录
      </div>
      <div v-else class="overflow-x-auto">
        <table class="w-full min-w-[1060px] border-collapse text-left text-[13px]">
          <thead>
            <tr class="border-b border-hud-border text-xs font-medium text-hud-muted">
              <th class="py-3 pr-2">排名</th>
              <th class="px-2.5 py-3">人员 / 备注</th>
              <th class="px-2.5 py-3 text-right">占比</th>
              <th class="px-2.5 py-3 text-right">实际扣费</th>
              <th class="px-2.5 py-3 text-right">同进度环比</th>
              <th class="px-2.5 py-3 text-right">{{ isCurrent ? '预计本周期' : '期结金额' }}</th>
              <th class="px-2.5 py-3 text-right">账号成本</th>
              <th class="px-2.5 py-3">主力模型</th>
              <th class="px-2.5 py-3 text-right">活跃天数</th>
              <th class="px-2.5 py-3 text-right">总 Token / 缓存</th>
              <th class="py-3 pl-2.5 text-right">当前余额</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-hud-border">
            <tr
              v-for="(row, idx) in data.items"
              :key="row.user_id"
              class="cursor-pointer transition"
              :style="idx % 2 === 1 ? { backgroundColor: 'var(--hud-row-alt)' } : undefined"
              @mouseenter="($event.currentTarget as HTMLElement).style.backgroundColor = 'var(--hud-hover)'"
              @mouseleave="($event.currentTarget as HTMLElement).style.backgroundColor = idx % 2 === 1 ? 'var(--hud-row-alt)' : ''"
              @click="$emit('select-user', row)"
            >
              <td class="tabular-nums py-3 pr-2">
                <span
                  class="inline-flex h-6 min-w-[26px] items-center justify-center rounded-full text-xs font-semibold"
                  :class="idx === 0 ? 'bg-hud-accent text-white' : 'bg-hud-sub text-hud-muted'"
                >
                  {{ idx + 1 }}
                </span>
              </td>
              <td class="px-2.5 py-3">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="font-semibold text-hud-ink">{{ row.display_name }}</span>
                  <span
                    v-if="row.notes"
                    class="rounded-full border border-hud-border bg-hud-sub px-2 py-0.5 text-[11px] text-hud-muted"
                  >
                    {{ row.notes }}
                  </span>
                  <span
                    v-if="row.status && row.status !== 'active'"
                    class="rounded-full bg-hud-danger/10 px-2 py-0.5 text-[11px] text-hud-danger"
                  >
                    {{ row.status }}
                  </span>
                </div>
                <div v-if="row.email" class="mt-0.5 text-xs text-hud-muted">
                  {{ row.email }}
                </div>
              </td>
              <td class="tabular-nums px-2.5 py-3 text-right">
                <div class="flex items-center justify-end gap-2">
                  <div class="h-1.5 w-12 overflow-hidden rounded-full" style="background-color: var(--hud-track)">
                    <div
                      class="glass-bar h-full rounded-full"
                      :style="{ width: `${Math.min(100, Math.max(3, row.share_actual_cost * 100))}%` }"
                    />
                  </div>
                  <span class="w-11 text-right text-hud-ink">{{ formatPct(row.share_actual_cost, 1) }}</span>
                </div>
              </td>
              <td class="tabular-nums px-2.5 py-3 text-right font-semibold text-hud-ink">
                {{ formatUSD(row.actual_cost, 2) }}
              </td>
              <td class="tabular-nums px-2.5 py-3 text-right">
                <span
                  v-if="row.has_prev"
                  class="rounded-full px-2 py-0.5 text-xs font-medium"
                  :class="row.mom_pct >= 0 ? 'bg-hud-mint/12 text-hud-mint' : 'bg-hud-danger/12 text-hud-danger'"
                >
                  {{ row.mom_pct >= 0 ? '+' : '' }}{{ (row.mom_pct * 100).toFixed(1) }}%
                </span>
                <span v-else class="text-hud-muted">—</span>
              </td>
              <td class="tabular-nums px-2.5 py-3 text-right font-medium text-hud-ink">
                {{ formatUSD(row.projected_actual_cost, 2) }}
              </td>
              <td class="tabular-nums px-2.5 py-3 text-right text-hud-muted">
                {{ formatUSD(row.account_cost, 2) }}
              </td>
              <td class="px-2.5 py-3">
                <span
                  v-if="row.top_model"
                  class="inline-block max-w-[165px] truncate rounded-full border border-hud-border bg-hud-sub px-2.5 py-0.5 font-mono text-xs text-hud-ink"
                  :title="row.top_model"
                >
                  {{ row.top_model }}
                </span>
                <span v-else class="text-hud-muted">—</span>
              </td>
              <td class="tabular-nums px-2.5 py-3 text-right text-hud-ink">{{ row.active_days }} 天</td>
              <td class="tabular-nums px-2.5 py-3 text-right">
                <div class="text-hud-ink">{{ formatTokens(row.total_tokens) }}</div>
                <div class="text-xs text-hud-muted">
                  命中 {{ formatPct(row.cache_hit_rate, 0) }} · {{ formatCount(row.requests) }}次
                </div>
              </td>
              <td class="tabular-nums py-3 pl-2.5 text-right">
                <span :class="row.balance < 15 ? 'font-semibold text-hud-danger' : 'text-hud-ink'">
                  {{ formatUSD(row.balance, 2) }}
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import type { UserSortBy, UserSpendingResponse, UserSpendingRow } from '../types/stats'
import { useHudTheme } from '../composables/useHudTheme'
import { formatCount, formatPct, formatTokens, formatUSD } from '../utils/format'

const props = defineProps<{
  data: UserSpendingResponse | null
  sortBy: UserSortBy
  search: string
  loading: boolean
  isCurrent: boolean
  exportUrl: string
}>()

const emit = defineEmits<{
  (e: 'update:sortBy', value: UserSortBy): void
  (e: 'update:search', value: string): void
  (e: 'select-user', user: UserSpendingRow): void
}>()

const { palette } = useHudTheme()

const barChartEl = ref<HTMLElement | null>(null)
const donutEl = ref<HTMLElement | null>(null)
let barChart: echarts.ECharts | null = null
let donutChart: echarts.ECharts | null = null
let resizeObserver: ResizeObserver | null = null

const podium = computed(() => (props.data?.items ?? []).slice(0, 3))
const top10 = computed(() => (props.data?.items ?? []).slice(0, 10))

function renderCharts() {
  const p = palette.value
  const [c0, c1, c2, c3] = p.chartRamp
  const splitLineColor = p.isDark ? 'rgba(255, 255, 255, 0.08)' : 'rgba(15, 23, 42, 0.06)'
  const axisLineColor = p.isDark ? 'rgba(255, 255, 255, 0.14)' : 'rgba(15, 23, 42, 0.12)'
  const tooltipBg = p.isDark ? 'rgba(28, 34, 46, 0.92)' : 'rgba(255, 255, 255, 0.92)'
  const tooltipBorder = p.isDark ? 'rgba(255, 255, 255, 0.16)' : 'rgba(15, 23, 42, 0.1)'

  const rows = [...top10.value].reverse()
  if (barChartEl.value && rows.length > 0) {
    if (!barChart) {
      barChart = echarts.init(barChartEl.value)
      barChart.on('click', (params: any) => {
        const u = rows[params.dataIndex]
        if (u) emit('select-user', u)
      })
    }
    barChart.setOption(
      {
        animationDuration: 240,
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
            const u = rows[items[0].dataIndex]
            if (!u) return ''
            return [
              `<div style="font-weight:600;margin-bottom:6px">${u.display_name}${u.notes ? ` · ${u.notes}` : ''}</div>`,
              `实际扣费：<b>${formatUSD(u.actual_cost)}</b>（${formatPct(u.share_actual_cost, 1)}）`,
              `账号成本：${formatUSD(u.account_cost)}`,
              `预计本周期：<b>${formatUSD(u.projected_actual_cost)}</b>`,
              `<span style="color:${p.muted};font-size:11px">点击查看完整明细</span>`
            ].join('<br/>')
          }
        },
        grid: { left: 96, right: 24, top: 8, bottom: 24 },
        xAxis: {
          type: 'value',
          splitLine: { lineStyle: { color: splitLineColor } },
          axisLabel: {
            color: p.muted,
            fontSize: 12,
            formatter: (v: number) => `$${v >= 1000 ? `${(v / 1000).toFixed(1)}k` : v}`
          }
        },
        yAxis: {
          type: 'category',
          data: rows.map((r) => r.display_name),
          axisLine: { lineStyle: { color: axisLineColor } },
          axisLabel: { color: p.ink, fontSize: 12 }
        },
        series: [
          {
            name: '实际扣费',
            type: 'bar',
            barMaxWidth: 12,
            data: rows.map((r) => r.actual_cost),
            itemStyle: { color: p.accent, borderRadius: [0, 6, 6, 0] }
          },
          {
            name: '账号成本',
            type: 'bar',
            barMaxWidth: 9,
            data: rows.map((r) => r.account_cost),
            itemStyle: { color: c3, borderRadius: [0, 5, 5, 0] }
          }
        ]
      },
      true
    )
  }

  if (donutEl.value && props.data) {
    if (!donutChart) {
      donutChart = echarts.init(donutEl.value)
    }
    const s = props.data.summary
    const top1 = Math.max(0, s.top1_share)
    const top2to5 = Math.max(0, s.top5_share - s.top1_share)
    const top6to10 = Math.max(0, s.top10_share - s.top5_share)
    const rest = Math.max(0, 1 - s.top10_share)

    donutChart.setOption(
      {
        tooltip: {
          trigger: 'item',
          backgroundColor: tooltipBg,
          borderColor: tooltipBorder,
          extraCssText: 'backdrop-filter: blur(18px); border-radius: 12px;',
          textStyle: { color: p.ink, fontSize: 13 },
          formatter: (d: any) => `${d.name}：<b>${(d.value * 100).toFixed(1)}%</b>`
        },
        legend: {
          orient: 'vertical',
          right: 8,
          top: 'middle',
          textStyle: { color: p.muted, fontSize: 12 }
        },
        series: [
          {
            type: 'pie',
            center: ['36%', '50%'],
            radius: ['54%', '78%'],
            avoidLabelOverlap: true,
            label: { show: false },
            itemStyle: { borderColor: p.isDark ? '#181D27' : '#FFFFFF', borderWidth: 2 },
            data: [
              { name: 'Top 1', value: top1, itemStyle: { color: c0 } },
              { name: 'Top 2–5', value: top2to5, itemStyle: { color: c1 } },
              { name: 'Top 6–10', value: top6to10, itemStyle: { color: c2 } },
              { name: '其他人员', value: rest, itemStyle: { color: c3 } }
            ]
          }
        ]
      },
      true
    )
  }
}

onMounted(() => {
  resizeObserver = new ResizeObserver(() => {
    barChart?.resize()
    donutChart?.resize()
  })
  if (barChartEl.value) resizeObserver.observe(barChartEl.value)
  if (donutEl.value) resizeObserver.observe(donutEl.value)
  renderCharts()
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  barChart?.dispose()
  donutChart?.dispose()
  barChart = null
  donutChart = null
})

watch([() => props.data, palette], async () => {
  await nextTick()
  if (barChartEl.value && resizeObserver) resizeObserver.observe(barChartEl.value)
  if (donutEl.value && resizeObserver) resizeObserver.observe(donutEl.value)
  renderCharts()
})
</script>
