<template>
  <Teleport to="body">
    <Transition name="drawer-fade">
      <div
        v-if="user"
        class="fixed inset-0 z-50 flex justify-end bg-black/25 p-3 backdrop-blur-sm sm:p-4"
        @click.self="$emit('close')"
      >
        <div
          role="dialog"
          aria-modal="true"
          :aria-label="`${user.display_name} 消费详情`"
          class="glass-hero relative flex h-full w-full max-w-[460px] flex-col overflow-y-auto p-6"
        >
          <!-- Header -->
          <div class="flex items-start justify-between gap-3 border-b border-hud-border pb-4">
            <div class="flex items-center gap-3">
              <div
                class="glass-well flex h-11 w-11 items-center justify-center rounded-2xl text-sm font-semibold text-hud-ink"
              >
                {{ initials(user.display_name) }}
              </div>
              <div>
                <div class="flex flex-wrap items-center gap-2">
                  <h3 class="text-lg font-semibold text-hud-ink">{{ user.display_name }}</h3>
                  <span
                    v-if="user.notes"
                    class="rounded-full border border-hud-border bg-hud-sub px-2.5 py-0.5 text-xs text-hud-muted"
                  >
                    {{ user.notes }}
                  </span>
                </div>
                <div class="mt-0.5 text-xs text-hud-muted">
                  {{ user.email || `UID #${user.user_id}` }}
                </div>
              </div>
            </div>

            <button
              type="button"
              class="glass-btn px-3 py-1 text-xs font-medium text-hud-ink"
              @click="$emit('close')"
            >
              关闭
            </button>
          </div>

          <!-- Primary Spend Cards -->
          <div class="mt-5 grid grid-cols-2 gap-3">
            <div class="glass-well p-4">
              <div class="text-xs text-hud-muted">本周期实际扣费</div>
              <div class="tabular-nums mt-1.5 text-2xl font-semibold text-hud-ink">
                {{ formatUSD(user.actual_cost, 2) }}
              </div>
              <div class="tabular-nums mt-1 text-xs text-hud-muted">
                全站占比 <strong class="font-semibold text-hud-ink">{{ formatPct(user.share_actual_cost, 1) }}</strong>
              </div>
            </div>

            <div class="glass-well p-4">
              <div class="text-xs text-hud-muted">{{ isCurrent ? '预计本周期总额' : '期结实际总额' }}</div>
              <div class="tabular-nums mt-1.5 text-2xl font-semibold text-hud-accent">
                {{ formatUSD(user.projected_actual_cost, 2) }}
              </div>
              <div class="tabular-nums mt-1 text-xs">
                <span v-if="user.has_prev" :class="user.mom_pct >= 0 ? 'text-hud-mint font-medium' : 'text-hud-danger font-medium'">
                  环比 {{ user.mom_pct >= 0 ? '+' : '' }}{{ (user.mom_pct * 100).toFixed(1) }}%
                </span>
                <span v-else class="text-hud-muted">上期无基数</span>
              </div>
            </div>
          </div>

          <!-- Balance Card -->
          <div
            class="mt-4 flex items-center justify-between rounded-2xl border px-4 py-3.5"
            :class="
              user.balance < 15
                ? 'border-hud-danger/30 bg-hud-danger/10'
                : 'glass-well'
            "
          >
            <div>
              <div class="text-xs text-hud-muted">账户当前可用余额</div>
              <div
                class="tabular-nums mt-0.5 text-xl font-semibold"
                :class="user.balance < 15 ? 'text-hud-danger' : 'text-hud-ink'"
              >
                {{ formatUSD(user.balance, 2) }}
              </div>
            </div>
            <span
              v-if="user.balance < 15"
              class="rounded-full bg-hud-danger/15 px-2.5 py-1 text-xs font-semibold text-hud-danger"
            >
              余额偏低
            </span>
            <span v-else class="text-xs font-medium text-hud-muted">水位正常</span>
          </div>

          <!-- 3-Caliber Financial Breakdown -->
          <div class="mt-5 space-y-2">
            <div class="text-xs font-semibold text-hud-ink">三口径成本核算</div>
            <div class="glass-well divide-y divide-hud-border text-sm">
              <div class="flex items-center justify-between px-4 py-2.5">
                <span class="text-hud-muted">标准计费</span>
                <span class="tabular-nums text-hud-ink">{{ formatUSD(user.total_cost, 4) }}</span>
              </div>
              <div class="flex items-center justify-between px-4 py-2.5">
                <span class="text-hud-muted">实际扣费</span>
                <span class="tabular-nums font-semibold text-hud-ink">{{ formatUSD(user.actual_cost, 4) }}</span>
              </div>
              <div class="flex items-center justify-between px-4 py-2.5">
                <span class="text-hud-muted">账号估算成本</span>
                <span class="tabular-nums text-hud-muted">{{ formatUSD(user.account_cost, 4) }}</span>
              </div>
              <div class="flex items-center justify-between px-4 py-2.5">
                <span class="text-hud-muted">估算净差额</span>
                <span class="tabular-nums font-semibold text-hud-ink">
                  {{ formatUSD(user.gross_margin, 4) }}
                </span>
              </div>
            </div>
          </div>

          <!-- Billing Mode Split -->
          <div class="mt-5 space-y-2">
            <div class="flex items-center justify-between text-xs">
              <span class="font-semibold text-hud-ink">计费方式拆分</span>
              <span class="tabular-nums text-hud-muted">
                余额 {{ formatPct(balanceShare, 0) }} / 订阅 {{ formatPct(1 - balanceShare, 0) }}
              </span>
            </div>
            <div class="flex h-2 w-full overflow-hidden rounded-full" style="background-color: var(--hud-track)">
              <div class="glass-bar h-full" :style="{ width: `${balanceShare * 100}%` }" />
              <div class="h-full" :style="{ width: `${(1 - balanceShare) * 100}%`, backgroundColor: palette.chartRamp[2] }" />
            </div>
            <div class="tabular-nums flex justify-between text-xs text-hud-muted">
              <span>余额扣费 {{ formatUSD(user.balance_actual_cost, 2) }}</span>
              <span>订阅扣费 {{ formatUSD(user.sub_actual_cost, 2) }}</span>
            </div>
          </div>

          <!-- Usage Details -->
          <div class="mt-5 space-y-2.5">
            <div class="text-xs font-semibold text-hud-ink">使用行为与 Token 明细</div>
            <div class="grid grid-cols-2 gap-2.5 text-xs">
              <div class="glass-well p-3.5">
                <div class="text-hud-muted">主力模型</div>
                <div class="mt-1 truncate font-mono text-xs font-semibold text-hud-ink" :title="user.top_model">
                  {{ user.top_model || '—' }}
                </div>
              </div>
              <div class="glass-well p-3.5">
                <div class="text-hud-muted">活跃天数 / 平均耗时</div>
                <div class="tabular-nums mt-1 font-semibold text-hud-ink">
                  {{ user.active_days }} 天 · {{ formatDurationMs(user.avg_duration_ms) }}
                </div>
              </div>
              <div class="glass-well p-3.5">
                <div class="text-hud-muted">总请求 / 总 Token</div>
                <div class="tabular-nums mt-1 font-semibold text-hud-ink">
                  {{ formatCount(user.requests) }} · {{ formatTokens(user.total_tokens) }}
                </div>
              </div>
              <div class="glass-well p-3.5">
                <div class="text-hud-muted">缓存命中率</div>
                <div class="tabular-nums mt-1 font-semibold text-hud-ink">
                  {{ formatPct(user.cache_hit_rate, 1) }}
                </div>
              </div>
            </div>

            <div class="glass-well grid grid-cols-4 gap-2 p-3.5 text-center text-xs">
              <div>
                <div class="text-hud-muted">Input</div>
                <div class="tabular-nums mt-1 font-semibold text-hud-ink">{{ formatTokens(user.input_tokens) }}</div>
              </div>
              <div>
                <div class="text-hud-muted">Output</div>
                <div class="tabular-nums mt-1 font-semibold text-hud-ink">{{ formatTokens(user.output_tokens) }}</div>
              </div>
              <div>
                <div class="text-hud-muted">缓存写</div>
                <div class="tabular-nums mt-1 font-semibold text-hud-ink">{{ formatTokens(user.cache_creation_tokens) }}</div>
              </div>
              <div>
                <div class="text-hud-muted">缓存读</div>
                <div class="tabular-nums mt-1 font-semibold text-hud-ink">{{ formatTokens(user.cache_read_tokens) }}</div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import type { UserSpendingRow } from '../types/stats'
import { useHudTheme } from '../composables/useHudTheme'
import { formatCount, formatDurationMs, formatPct, formatTokens, formatUSD } from '../utils/format'

const props = defineProps<{
  user: UserSpendingRow | null
  isCurrent: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { palette } = useHudTheme()

const balanceShare = computed(() => {
  if (!props.user) return 0
  const tot = props.user.balance_actual_cost + props.user.sub_actual_cost
  if (tot <= 0) return 1
  return Math.min(1, Math.max(0, props.user.balance_actual_cost / tot))
})

function initials(name: string) {
  const s = (name || '?').trim()
  return s.slice(0, 2).toUpperCase()
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.user) {
    emit('close')
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<style scoped>
.drawer-fade-enter-active,
.drawer-fade-leave-active {
  transition: opacity 180ms ease;
}
.drawer-fade-enter-from,
.drawer-fade-leave-to {
  opacity: 0;
}
</style>
