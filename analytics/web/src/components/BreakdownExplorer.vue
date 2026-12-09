<template>
  <section class="glass-sheet p-5 sm:p-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-3">
        <h2 class="text-sm font-semibold text-hud-ink">多维用量与成本拆解</h2>

        <div class="no-print glass-pill-track inline-flex p-0.5">
          <button
            v-for="tab in dimensionTabs"
            :key="tab.value"
            type="button"
            class="rounded-full px-3.5 py-1 text-xs font-medium transition"
            :class="
              dimension === tab.value
                ? 'glass-pill-active text-hud-ink font-semibold'
                : 'text-hud-muted hover:text-hud-ink'
            "
            @click="$emit('update:dimension', tab.value)"
          >
            {{ tab.label }}
          </button>
        </div>

        <div v-if="dimension === 'model'" class="no-print glass-pill-track inline-flex p-0.5">
          <button
            type="button"
            class="rounded-full px-3 py-1 text-xs font-medium transition"
            :class="modelSource === 'requested' ? 'glass-pill-active text-hud-ink font-semibold' : 'text-hud-muted'"
            @click="$emit('update:modelSource', 'requested')"
          >
            请求模型
          </button>
          <button
            type="button"
            class="rounded-full px-3 py-1 text-xs font-medium transition"
            :class="modelSource === 'upstream' ? 'glass-pill-active text-hud-ink font-semibold' : 'text-hud-muted'"
            @click="$emit('update:modelSource', 'upstream')"
          >
            上游模型
          </button>
        </div>
      </div>

      <div class="no-print flex flex-wrap items-center gap-2">
        <input
          :value="search"
          type="search"
          placeholder="筛选名称..."
          class="glass-input w-44 px-3.5 py-1.5 text-xs text-hud-ink outline-none transition placeholder:text-hud-muted/75 focus:border-hud-accent"
          @input="$emit('update:search', ($event.target as HTMLInputElement).value)"
        />

        <select
          :value="sortBy"
          aria-label="排序字段"
          class="glass-btn px-3 py-1.5 text-xs font-medium text-hud-ink outline-none"
          @change="$emit('update:sortBy', ($event.target as HTMLSelectElement).value as BreakdownSortBy)"
        >
          <option value="actual_cost" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按实际扣费</option>
          <option value="account_cost" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按账号成本</option>
          <option value="total_cost" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按标准计费</option>
          <option value="total_tokens" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按总 Token</option>
          <option value="requests" style="background-color: var(--hud-panel-solid); color: var(--hud-ink)">按请求数</option>
        </select>

        <a :href="exportUrl" class="glass-btn px-3.5 py-1.5 text-xs font-medium text-hud-ink">
          导出当前表
        </a>
      </div>
    </div>

    <!-- Top-4 Frosted Strip -->
    <div
      v-if="topStrip.length > 0"
      class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4"
    >
      <div
        v-for="item in topStrip"
        :key="`strip-${item.key}-${item.name}`"
        class="glass-well px-4 py-3"
      >
        <div class="flex items-center justify-between gap-2 text-xs">
          <span class="truncate font-semibold text-hud-ink" :title="item.name">{{ item.name }}</span>
          <span class="tabular-nums font-medium text-hud-muted">
            {{ formatPct(item.share_actual_cost, 1) }}
          </span>
        </div>
        <div class="mt-2 h-1.5 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
          <div
            class="glass-bar h-full rounded-full"
            :style="{ width: `${Math.min(100, Math.max(3, item.share_actual_cost * 100))}%` }"
          />
        </div>
        <div class="tabular-nums mt-2 flex items-center justify-between text-xs text-hud-muted">
          <span class="font-semibold text-hud-ink">{{ formatUSD(item.actual_cost, 2) }}</span>
          <span>成本 {{ formatUSD(item.account_cost, 2) }}</span>
        </div>
      </div>
    </div>

    <div v-if="loading" class="py-12 text-center text-sm text-hud-muted">
      正在聚合数据...
    </div>

    <div
      v-else-if="!breakdown || breakdown.items.length === 0"
      class="py-12 text-center text-sm text-hud-muted"
    >
      该周期与筛选条件下暂无明细记录
    </div>

    <div v-else class="mt-4 overflow-x-auto">
      <table class="w-full min-w-[880px] border-collapse text-left text-[13px]">
        <thead>
          <tr class="border-b border-hud-border text-xs font-medium text-hud-muted">
            <th class="py-3 pr-3">名称</th>
            <th class="px-3 py-3 text-right">占比</th>
            <th class="px-3 py-3 text-right">请求数</th>
            <th class="px-3 py-3 text-right">总 Token</th>
            <th class="px-3 py-3 text-right">缓存命中</th>
            <th class="px-3 py-3 text-right">标准计费</th>
            <th class="px-3 py-3 text-right">实际扣费</th>
            <th class="px-3 py-3 text-right">账号成本</th>
            <th class="px-3 py-3 text-right">估算净差额</th>
            <th class="py-3 pl-3 text-right">平均耗时</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-hud-border">
          <tr
            v-for="(row, idx) in breakdown.items"
            :key="`${row.key}-${row.name}`"
            class="transition"
            :style="idx % 2 === 1 ? { backgroundColor: 'var(--hud-row-alt)' } : undefined"
          >
            <td class="py-3 pr-3">
              <div class="font-semibold text-hud-ink">{{ row.name }}</div>
              <div v-if="row.meta" class="text-xs text-hud-muted">
                {{ row.meta }}
              </div>
            </td>
            <td class="tabular-nums px-3 py-3 text-right">
              <div class="flex items-center justify-end gap-2">
                <div class="h-1.5 w-14 overflow-hidden rounded-full" style="background-color: var(--hud-track)">
                  <div
                    class="glass-bar h-full rounded-full"
                    :style="{ width: `${Math.min(100, Math.max(3, row.share_actual_cost * 100))}%` }"
                  />
                </div>
                <span class="w-11 text-right text-hud-ink">{{ formatPct(row.share_actual_cost, 1) }}</span>
              </div>
            </td>
            <td class="tabular-nums px-3 py-3 text-right text-hud-ink">{{ formatCount(row.requests) }}</td>
            <td class="tabular-nums px-3 py-3 text-right text-hud-ink">{{ formatTokens(row.total_tokens) }}</td>
            <td class="tabular-nums px-3 py-3 text-right text-hud-ink">{{ formatPct(row.cache_hit_rate, 1) }}</td>
            <td class="tabular-nums px-3 py-3 text-right text-hud-muted">
              {{ formatUSD(row.total_cost, 2) }}
            </td>
            <td class="tabular-nums px-3 py-3 text-right font-semibold text-hud-ink">
              {{ formatUSD(row.actual_cost, 2) }}
            </td>
            <td class="tabular-nums px-3 py-3 text-right text-hud-muted">
              {{ formatUSD(row.account_cost, 2) }}
            </td>
            <td class="tabular-nums px-3 py-3 text-right font-medium text-hud-ink">
              {{ formatUSD(row.actual_cost - row.account_cost, 2) }}
            </td>
            <td class="tabular-nums py-3 pl-3 text-right text-hud-muted">
              {{ formatDurationMs(row.avg_duration_ms) }}
            </td>
          </tr>
        </tbody>
        <tfoot>
          <tr class="border-t-2 border-hud-border bg-hud-sub font-semibold text-hud-ink">
            <td class="py-3 pr-3">合计（{{ breakdown.total_count }} 项）</td>
            <td class="tabular-nums px-3 py-3 text-right">100.0%</td>
            <td class="tabular-nums px-3 py-3 text-right">{{ formatCount(breakdown.totals.requests) }}</td>
            <td class="tabular-nums px-3 py-3 text-right">{{ formatTokens(breakdown.totals.total_tokens) }}</td>
            <td class="px-3 py-3 text-right text-hud-muted">—</td>
            <td class="tabular-nums px-3 py-3 text-right text-hud-muted">
              {{ formatUSD(breakdown.totals.total_cost, 2) }}
            </td>
            <td class="tabular-nums px-3 py-3 text-right">
              {{ formatUSD(breakdown.totals.actual_cost, 2) }}
            </td>
            <td class="tabular-nums px-3 py-3 text-right text-hud-muted">
              {{ formatUSD(breakdown.totals.account_cost, 2) }}
            </td>
            <td class="tabular-nums px-3 py-3 text-right">
              {{ formatUSD(breakdown.totals.actual_cost - breakdown.totals.account_cost, 2) }}
            </td>
            <td class="py-3 pl-3 text-right text-hud-muted">—</td>
          </tr>
        </tfoot>
      </table>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type {
  BreakdownDimension,
  BreakdownResponse,
  BreakdownSortBy,
  ModelSource
} from '../types/stats'
import {
  formatCount,
  formatDurationMs,
  formatPct,
  formatTokens,
  formatUSD
} from '../utils/format'

const props = defineProps<{
  dimension: BreakdownDimension
  modelSource: ModelSource
  sortBy: BreakdownSortBy
  search: string
  breakdown: BreakdownResponse | null
  loading: boolean
  exportUrl: string
}>()

defineEmits<{
  (e: 'update:dimension', value: BreakdownDimension): void
  (e: 'update:modelSource', value: ModelSource): void
  (e: 'update:sortBy', value: BreakdownSortBy): void
  (e: 'update:search', value: string): void
}>()

const dimensionTabs: Array<{ value: BreakdownDimension; label: string }> = [
  { value: 'model', label: '按模型' },
  { value: 'group', label: '按分组' },
  { value: 'channel', label: '按渠道' },
  { value: 'account', label: '按账号' },
  { value: 'user', label: '按人员' }
]

const topStrip = computed(() => (props.breakdown?.items ?? []).slice(0, 4))
</script>
