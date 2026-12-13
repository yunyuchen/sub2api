<template>
  <section aria-labelledby="prompt-policy-title" class="py-6">
    <div>
      <h2 id="prompt-policy-title" class="text-base font-semibold text-gray-950 dark:text-white">{{ t('admin.promptAudit.policy.title') }}</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-dark-300">{{ t('admin.promptAudit.policy.description') }}</p>
    </div>

    <div class="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(260px,0.45fr)]">
      <div class="rounded-xl border border-gray-200 p-4 dark:border-dark-700/60 dark:bg-dark-900/20 sm:p-5">
        <fieldset>
          <legend class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.promptAudit.policy.scope') }}</legend>
          <div class="mt-3 flex flex-wrap gap-5 text-sm text-gray-700 dark:text-dark-200">
            <label class="flex items-center gap-2">
              <input type="radio" name="prompt-audit-scope" :checked="draft.all_groups" @change="patch({ all_groups: true, group_ids: [], user_ids: [] })" />
              {{ t('admin.promptAudit.policy.allGroups') }}
            </label>
            <label class="flex items-center gap-2">
              <input type="radio" name="prompt-audit-scope" :checked="!draft.all_groups" @change="patch({ all_groups: false })" />
              {{ t('admin.promptAudit.policy.selectedGroups') }}
            </label>
          </div>
        </fieldset>

        <div v-if="!draft.all_groups" class="mt-4">
          <p class="mb-3 text-xs text-gray-500 dark:text-dark-400">{{ t('admin.promptAudit.policy.scopeHint') }}</p>
          <p class="mb-2 text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.promptAudit.policy.groups') }}</p>
          <label class="block text-sm text-gray-700 dark:text-dark-200">
            <span>{{ t('admin.promptAudit.policy.searchGroups') }}</span>
            <input v-model="groupSearch" type="search" class="input mt-1.5 w-full" :aria-label="t('admin.promptAudit.policy.searchGroups')" />
          </label>
          <div class="mt-3 max-h-52 overflow-y-auto rounded-lg border border-gray-200 p-2 dark:border-dark-700">
            <label v-for="group in filteredGroups" :key="group.id" class="flex cursor-pointer items-center justify-between gap-3 rounded-md px-2 py-2 text-sm hover:bg-gray-50 dark:hover:bg-dark-800">
              <span class="flex items-center gap-2 text-gray-800 dark:text-dark-100">
                <input type="checkbox" :checked="draft.group_ids.includes(group.id)" @change="toggleGroup(group.id)" />
                {{ group.name }}
              </span>
              <span class="text-xs text-gray-500 dark:text-dark-400">{{ group.platform }} · {{ group.status }}</span>
            </label>
            <p v-if="filteredGroups.length === 0" class="px-2 py-4 text-center text-sm text-gray-500">{{ t('admin.promptAudit.policy.noGroups') }}</p>
          </div>
          <div v-if="missingGroupIds.length" class="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">
            {{ t('admin.promptAudit.policy.missingGroups') }}: {{ missingGroupIds.join(', ') }}
          </div>
          <p class="mt-2 text-xs text-gray-500 dark:text-dark-400">{{ t('admin.promptAudit.policy.selectedCount', { count: draft.group_ids.length }) }}</p>

          <div class="mt-5 border-t border-gray-100 pt-5 dark:border-dark-800" data-test="prompt-audit-user-scope">
            <p class="mb-2 text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.promptAudit.policy.users') }}</p>
            <label class="block text-sm text-gray-700 dark:text-dark-200">
              <span>{{ t('admin.promptAudit.policy.searchUsers') }}</span>
              <input v-model="userSearch" type="search" class="input mt-1.5 w-full" :aria-label="t('admin.promptAudit.policy.searchUsers')" />
            </label>
            <div v-if="userSearch.trim()" class="mt-3 max-h-52 overflow-y-auto rounded-lg border border-gray-200 p-2 dark:border-dark-700">
              <p v-if="searchingUsers" class="px-2 py-4 text-center text-sm text-gray-500">{{ t('admin.promptAudit.policy.searchingUsers') }}</p>
              <p v-else-if="userSearchError" class="px-2 py-4 text-center text-sm text-red-600 dark:text-red-400">{{ t('admin.promptAudit.policy.searchUsersFailed') }}</p>
              <template v-else>
                <label v-for="user in userResults" :key="user.id" class="flex cursor-pointer items-center justify-between gap-3 rounded-md px-2 py-2 text-sm hover:bg-gray-50 dark:hover:bg-dark-800">
                  <span class="flex min-w-0 items-center gap-2 text-gray-800 dark:text-dark-100">
                    <input type="checkbox" :checked="selectedUserIds.includes(user.id)" :aria-label="t('admin.promptAudit.policy.selectUser', { name: user.email || user.username || `#${user.id}` })" @change="toggleUser(user)" />
                    <span class="truncate">{{ user.email || user.username }}</span>
                    <span v-if="user.username && user.email" class="truncate text-gray-500 dark:text-dark-400">{{ user.username }}</span>
                  </span>
                  <span class="shrink-0 text-xs text-gray-500 dark:text-dark-400">#{{ user.id }} · {{ user.status }}</span>
                </label>
                <p v-if="userResults.length === 0" class="px-2 py-4 text-center text-sm text-gray-500">{{ t('admin.promptAudit.policy.noUsers') }}</p>
              </template>
            </div>
            <div v-if="selectedUserIds.length" class="mt-3 flex flex-wrap gap-2">
              <span v-for="id in selectedUserIds" :key="id" class="inline-flex max-w-full items-center gap-1.5 rounded-full bg-primary-50 px-3 py-1 text-xs text-primary-800 dark:bg-primary-900/30 dark:text-primary-200" data-test="prompt-audit-selected-user">
                <span class="truncate">{{ userLabel(id) }}</span>
                <button type="button" class="shrink-0 rounded-full px-1 leading-none hover:bg-primary-100 dark:hover:bg-primary-800/50" :aria-label="t('admin.promptAudit.policy.removeUser', { name: userLabel(id) })" @click="removeUser(id)">×</button>
              </span>
            </div>
            <div v-if="missingUserIds.length" class="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">
              {{ t('admin.promptAudit.policy.missingUsers') }}: {{ missingUserIds.join(', ') }}
            </div>
            <p class="mt-2 text-xs text-gray-500 dark:text-dark-400">{{ t('admin.promptAudit.policy.selectedUserCount', { count: selectedUserIds.length }) }}</p>
          </div>
        </div>

        <fieldset class="mt-5 border-t border-gray-100 pt-5 dark:border-dark-800">
          <legend class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.promptAudit.policy.scanners') }}</legend>
          <div class="mt-3 grid gap-2 sm:grid-cols-2">
            <label v-for="scanner in SCANNER_CATALOG" :key="scanner.id" class="flex items-center gap-2 rounded-md px-2 py-1.5 text-sm text-gray-700 hover:bg-gray-50 dark:text-dark-200 dark:hover:bg-dark-800">
              <input type="checkbox" :checked="draft.scanners.includes(scanner.id)" :aria-label="scannerLabel(scanner.id)" @change="toggleScanner(scanner.id)" />
              <span>{{ scannerLabel(scanner.id) }}</span>
            </label>
          </div>
        </fieldset>
      </div>

      <div class="space-y-4 rounded-xl border border-gray-200 p-4 dark:border-dark-700/60 dark:bg-dark-900/20 sm:p-5">
        <label class="block text-sm text-gray-700 dark:text-dark-200">
          <span>{{ t('admin.promptAudit.policy.workerCount') }}</span>
          <input :value="draft.worker_count" type="number" min="1" max="32" class="input mt-1.5 w-full" :aria-label="t('admin.promptAudit.policy.workerCount')" @input="patch({ worker_count: Number(($event.target as HTMLInputElement).value) })" />
        </label>
        <label class="block text-sm text-gray-700 dark:text-dark-200">
          <span>{{ t('admin.promptAudit.policy.queueCapacity') }}</span>
          <input :value="draft.queue_capacity" type="number" min="1" max="100000" class="input mt-1.5 w-full" :aria-label="t('admin.promptAudit.policy.queueCapacity')" @input="patch({ queue_capacity: Number(($event.target as HTMLInputElement).value) })" />
        </label>
        <div class="rounded-lg bg-gray-50 px-4 py-3 text-sm text-gray-600 dark:bg-dark-900/50 dark:text-dark-300">
          <p class="font-medium text-gray-800 dark:text-dark-100">{{ t('admin.promptAudit.policy.strategy') }}</p>
          <p class="mt-1">priority · {{ t('admin.promptAudit.policy.strategyHint') }}</p>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { promptAuditAPI } from '../api'
import type { PromptAuditDraft, PromptAuditGroup, PromptAuditUser } from '../types'
import { cloneData, SCANNER_CATALOG } from '../viewModel'

const USER_SEARCH_DEBOUNCE_MS = 300

const props = defineProps<{ draft: PromptAuditDraft; groups: PromptAuditGroup[] }>()
const emit = defineEmits<{ (event: 'update:draft', value: PromptAuditDraft): void }>()
const { t } = useI18n()
const groupSearch = ref('')
const userSearch = ref('')
const userResults = ref<PromptAuditUser[]>([])
const searchingUsers = ref(false)
const userSearchError = ref(false)
// Selected users are stored as IDs in the config; this cache only resolves
// IDs to email/username for display.
const knownUsers = ref<Record<number, PromptAuditUser>>({})
const missingUsers = ref<Record<number, true>>({})
const pendingUserLookups = new Set<number>()
let searchTimer: ReturnType<typeof setTimeout> | null = null
let searchController: AbortController | null = null
let disposed = false

const filteredGroups = computed(() => {
  const query = groupSearch.value.trim().toLowerCase()
  if (!query) return props.groups
  return props.groups.filter((group) => `${group.name} ${group.id} ${group.platform}`.toLowerCase().includes(query))
})
const knownGroupIds = computed(() => new Set(props.groups.map((group) => group.id)))
const missingGroupIds = computed(() => props.draft.group_ids.filter((id) => !knownGroupIds.value.has(id)))
const selectedUserIds = computed(() => props.draft.user_ids ?? [])
const missingUserIds = computed(() => selectedUserIds.value.filter((id) => missingUsers.value[id]))

function rememberUsers(users: PromptAuditUser[]) {
  if (!users.length) return
  const next = { ...knownUsers.value }
  for (const user of users) next[user.id] = user
  knownUsers.value = next
}

async function runUserSearch(query: string) {
  searchController?.abort()
  const controller = new AbortController()
  searchController = controller
  searchingUsers.value = true
  userSearchError.value = false
  try {
    const users = await promptAuditAPI.searchUsers(query, controller.signal)
    if (disposed || controller !== searchController) return
    userResults.value = users
    rememberUsers(users)
  } catch (error) {
    if (disposed || controller !== searchController) return
    const canceled = (error as { code?: string; name?: string })?.code === 'ERR_CANCELED' || (error as { name?: string })?.name === 'CanceledError'
    if (canceled) return
    userResults.value = []
    userSearchError.value = true
  } finally {
    if (!disposed && controller === searchController) searchingUsers.value = false
  }
}

watch(userSearch, (value) => {
  if (searchTimer) clearTimeout(searchTimer)
  const query = value.trim()
  if (!query) {
    searchController?.abort()
    searchController = null
    userResults.value = []
    searchingUsers.value = false
    userSearchError.value = false
    return
  }
  searchTimer = setTimeout(() => { void runUserSearch(query) }, USER_SEARCH_DEBOUNCE_MS)
})

async function resolveUser(id: number) {
  pendingUserLookups.add(id)
  try {
    const user = await promptAuditAPI.getUser(id)
    if (disposed) return
    if (user) rememberUsers([user])
    else missingUsers.value = { ...missingUsers.value, [id]: true }
  } catch {
    // Keep showing the bare ID; a transient lookup failure must not mark the
    // user as deleted.
  } finally {
    pendingUserLookups.delete(id)
  }
}

watch(selectedUserIds, (ids) => {
  for (const id of ids) {
    if (knownUsers.value[id] || missingUsers.value[id] || pendingUserLookups.has(id)) continue
    void resolveUser(id)
  }
}, { immediate: true })

onBeforeUnmount(() => {
  disposed = true
  if (searchTimer) clearTimeout(searchTimer)
  searchController?.abort()
})

function userLabel(id: number): string {
  const user = knownUsers.value[id]
  if (!user) return `#${id}`
  const name = user.email || user.username || `#${id}`
  return user.username && user.email ? `${name} (${user.username})` : name
}

function patch(value: Partial<PromptAuditDraft>) {
  emit('update:draft', { ...cloneData(props.draft), ...value })
}
function toggleGroup(id: number) {
  const selected = new Set(props.draft.group_ids)
  if (selected.has(id)) selected.delete(id)
  else selected.add(id)
  patch({ group_ids: [...selected].sort((a, b) => a - b) })
}
function toggleUser(user: PromptAuditUser) {
  rememberUsers([user])
  const selected = new Set(selectedUserIds.value)
  if (selected.has(user.id)) selected.delete(user.id)
  else selected.add(user.id)
  patch({ user_ids: [...selected].sort((a, b) => a - b) })
}
function removeUser(id: number) {
  patch({ user_ids: selectedUserIds.value.filter((item) => item !== id) })
}
function toggleScanner(id: string) {
  const selected = new Set(props.draft.scanners)
  if (selected.has(id)) selected.delete(id)
  else selected.add(id)
  patch({ scanners: SCANNER_CATALOG.map((item) => item.id).filter((item) => selected.has(item)) })
}
function scannerLabel(id: string): string {
  return t(`admin.promptAudit.scanners.${id}`)
}
</script>
