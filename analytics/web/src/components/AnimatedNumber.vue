<template>
  <span class="tabular-nums">{{ formatted }}</span>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { formatCount, formatPct, formatTokens, formatUSD, formatUSDCompact } from '../utils/format'

const props = withDefaults(
  defineProps<{
    value: number
    kind?: 'usd' | 'usd_compact' | 'tokens' | 'count' | 'pct'
    decimals?: number
    duration?: number
  }>(),
  {
    kind: 'usd',
    decimals: 2,
    duration: 320
  }
)

const display = ref(props.value)
let rafId = 0

function animateTo(target: number) {
  cancelAnimationFrame(rafId)
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  if (reduced || !Number.isFinite(target)) {
    display.value = target
    return
  }
  const from = Number.isFinite(display.value) ? display.value : 0
  const start = performance.now()
  const dur = props.duration

  const step = (now: number) => {
    const t = Math.min(1, (now - start) / dur)
    const eased = 1 - Math.pow(1 - t, 3)
    display.value = from + (target - from) * eased
    if (t < 1) {
      rafId = requestAnimationFrame(step)
    } else {
      display.value = target
    }
  }
  rafId = requestAnimationFrame(step)
}

watch(
  () => props.value,
  (val) => animateTo(val),
  { immediate: true }
)

onBeforeUnmount(() => cancelAnimationFrame(rafId))

const formatted = computed(() => {
  switch (props.kind) {
    case 'usd_compact':
      return formatUSDCompact(display.value)
    case 'tokens':
      return formatTokens(display.value)
    case 'count':
      return formatCount(display.value)
    case 'pct':
      return formatPct(display.value, props.decimals)
    default:
      return formatUSD(display.value, props.decimals)
  }
})
</script>
