<template>
  <svg
    xmlns="http://www.w3.org/2000/svg"
    viewBox="0 0 512 512"
    role="img"
    aria-label="spool"
    :class="sizeClass"
  >
    <path
      fill="var(--hud-accent)"
      fill-rule="evenodd"
      d="M200 96a160 160 0 1 0 0 320 160 160 0 1 0 0-320Zm0 68a92 92 0 1 1 0 184 92 92 0 1 1 0-184Z"
    />
    <rect x="200" y="352" width="280" height="64" fill="var(--hud-accent)" />
    <circle cx="200" cy="256" r="42" fill="var(--hud-ink)" />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{ size?: 'sm' | 'md' | 'lg' }>(), {
  size: 'md'
})

const sizeClass = computed(() => {
  switch (props.size) {
    case 'sm':
      return 'h-6 w-6'
    case 'lg':
      return 'h-10 w-10'
    default:
      return 'h-7 w-7'
  }
})
</script>
