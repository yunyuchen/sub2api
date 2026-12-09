<template>
  <div class="apple-glass-bg flex min-h-screen items-center justify-center px-4 py-12">
    <div class="glass-hero w-full max-w-[400px] p-8 sm:p-9">
      <div class="flex flex-col items-center text-center">
        <div class="glass-well flex h-14 w-14 items-center justify-center rounded-2xl">
          <SpoolLogo size="md" />
        </div>
        <h1 class="mt-4 text-xl font-semibold tracking-tight text-hud-ink">
          spool 运营统计报告
        </h1>
        <p class="mt-1 text-xs text-hud-muted">
          周期用量核算 · 人员消费统计 · 费用预测
        </p>
      </div>

      <form class="mt-7 space-y-4" @submit.prevent="submit">
        <div>
          <label for="admin-password" class="block pl-1 text-xs font-medium text-hud-muted">
            管理员密码
          </label>
          <input
            id="admin-password"
            v-model="password"
            type="password"
            autocomplete="current-password"
            required
            autofocus
            placeholder="请输入访问密码"
            class="glass-input mt-1.5 w-full px-4 py-2.5 text-sm text-hud-ink outline-none transition placeholder:text-hud-muted/70 focus:border-hud-accent focus:ring-2 focus:ring-hud-accent/15"
          />
        </div>

        <p
          v-if="errorMessage"
          class="rounded-2xl border border-hud-danger/25 bg-hud-danger/10 px-3.5 py-2 text-xs text-hud-danger"
        >
          {{ errorMessage }}
        </p>

        <button
          type="submit"
          :disabled="submitting"
          class="glass-btn-primary flex w-full items-center justify-center px-4 py-2.5 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-60"
        >
          {{ submitting ? '验证中...' : '登录查看报告' }}
        </button>
      </form>

      <div class="mt-6 flex items-center justify-between border-t border-hud-border pt-4 text-[11px] text-hud-muted">
        <span>生产库只读隔离</span>
        <span>仅内部管理汇报使用</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import SpoolLogo from './SpoolLogo.vue'
import { ApiError, loginAdmin } from '../api/client'

const emit = defineEmits<{
  (e: 'authenticated'): void
}>()

const password = ref('')
const submitting = ref(false)
const errorMessage = ref('')

async function submit() {
  if (!password.value || submitting.value) return
  submitting.value = true
  errorMessage.value = ''
  try {
    await loginAdmin(password.value)
    emit('authenticated')
  } catch (err) {
    if (err instanceof ApiError) {
      errorMessage.value = err.message
    } else {
      errorMessage.value = '连接服务失败，请稍后重试'
    }
  } finally {
    submitting.value = false
  }
}
</script>
