<template>
  <div
    v-if="booting"
    class="apple-glass-bg flex min-h-screen items-center justify-center text-sm text-hud-muted"
  >
    正在连接 spool 运营数据台...
  </div>

  <LoginView v-else-if="!authenticated" @authenticated="handleAuthenticated" />

  <div v-else class="apple-glass-bg print-reset-pad min-h-screen pb-24 pt-1 lg:pb-14 lg:pl-[96px]">
    <CommandRail
      :active-view="activeView"
      :no-auth="noAuth"
      @update:active-view="activeView = $event"
      @logout="handleLogout"
    />

    <div class="flex min-h-screen flex-col">
      <CommandHeader
        :active-view="activeView"
        :period="period"
        :selected-key="selectedKey"
        :period-options="currentPeriodOptions"
        :is-current-period="isCurrentPeriod"
        :meta="meta?.meta ?? overview?.meta ?? null"
        :loading="loadingOverview"
        :export-url="activeExportUrl"
        @update:period="switchPeriod"
        @update:selected-key="switchKey"
        @go-current="goCurrent"
        @refresh="loadAll(true)"
      />

      <main class="mx-auto w-full max-w-[1440px] flex-1 space-y-6 px-4 pt-6 sm:px-6">
        <div
          v-if="errorMsg"
          class="rounded-xl border border-hud-danger/40 bg-hud-danger/10 px-4 py-3 text-sm text-hud-danger"
        >
          {{ errorMsg }}
        </div>

        <template v-if="overview">
          <template v-if="activeView === 'cockpit'">
            <OrbitalHero :data="overview" />

            <ForecastHorizons
              :horizons="overview.horizons"
              :active-period="period"
              @select-period="switchPeriod"
            />

            <TrendChart
              :series="overview.series"
              :granularity="overview.window.granularity"
              :is-current="overview.window.is_current"
            />

            <PersonnelSpending
              :data="userSpending"
              :sort-by="userSortBy"
              :search="userSearch"
              :loading="loadingUsers"
              :is-current="overview.window.is_current"
              :export-url="userExportUrl"
              @update:sort-by="updateUserSortBy"
              @update:search="updateUserSearch"
              @select-user="inspectedUser = $event"
            />

            <HistoryAndComposition
              :history="overview.history"
              :components="overview.components"
              @select-key="switchKey"
            />

            <BreakdownExplorer
              :dimension="dimension"
              :model-source="modelSource"
              :sort-by="sortBy"
              :search="search"
              :breakdown="breakdown"
              :loading="loadingBreakdown"
              :export-url="exportUrl"
              @update:dimension="updateDimension"
              @update:model-source="updateModelSource"
              @update:sort-by="updateSortBy"
              @update:search="updateSearch"
            />
          </template>

          <template v-else-if="activeView === 'personnel'">
            <PersonnelSpending
              :data="userSpending"
              :sort-by="userSortBy"
              :search="userSearch"
              :loading="loadingUsers"
              :is-current="overview.window.is_current"
              :export-url="userExportUrl"
              @update:sort-by="updateUserSortBy"
              @update:search="updateUserSearch"
              @select-user="inspectedUser = $event"
            />
          </template>

          <template v-else-if="activeView === 'forecast'">
            <ForecastHorizons
              :horizons="overview.horizons"
              :active-period="period"
              @select-period="switchPeriod"
            />

            <TrendChart
              :series="overview.series"
              :granularity="overview.window.granularity"
              :is-current="overview.window.is_current"
              :tall="true"
            />

            <HistoryAndComposition
              :history="overview.history"
              :components="overview.components"
              @select-key="switchKey"
            />
          </template>

          <template v-else>
            <BreakdownExplorer
              :dimension="dimension"
              :model-source="modelSource"
              :sort-by="sortBy"
              :search="search"
              :breakdown="breakdown"
              :loading="loadingBreakdown"
              :export-url="exportUrl"
              @update:dimension="updateDimension"
              @update:model-source="updateModelSource"
              @update:sort-by="updateSortBy"
              @update:search="updateSearch"
            />
          </template>
        </template>
      </main>
    </div>

    <PersonnelDrawer
      :user="inspectedUser"
      :is-current="overview?.window.is_current ?? false"
      @close="inspectedUser = null"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  ApiError,
  buildExportCSVUrl,
  fetchAuthMe,
  fetchBreakdown,
  fetchMeta,
  fetchOverview,
  fetchUserSpending,
  logoutAdmin
} from './api/client'
import type {
  BreakdownDimension,
  BreakdownResponse,
  BreakdownSortBy,
  Granularity,
  MetaResponse,
  ModelSource,
  OverviewResponse,
  UserSortBy,
  UserSpendingResponse,
  UserSpendingRow
} from './types/stats'
import { useHudTheme } from './composables/useHudTheme'
import LoginView from './components/LoginView.vue'
import CommandRail, { type CockpitView } from './components/CommandRail.vue'
import CommandHeader from './components/CommandHeader.vue'
import OrbitalHero from './components/OrbitalHero.vue'
import ForecastHorizons from './components/ForecastHorizons.vue'
import TrendChart from './components/TrendChart.vue'
import PersonnelSpending from './components/PersonnelSpending.vue'
import PersonnelDrawer from './components/PersonnelDrawer.vue'
import HistoryAndComposition from './components/HistoryAndComposition.vue'
import BreakdownExplorer from './components/BreakdownExplorer.vue'

const { initPalette } = useHudTheme()

const booting = ref(true)
const authenticated = ref(false)
const noAuth = ref(false)
const activeView = ref<CockpitView>('cockpit')

const period = ref<Granularity>('month')
const selectedKey = ref('')
const meta = ref<MetaResponse | null>(null)
const overview = ref<OverviewResponse | null>(null)
const breakdown = ref<BreakdownResponse | null>(null)
const userSpending = ref<UserSpendingResponse | null>(null)
const inspectedUser = ref<UserSpendingRow | null>(null)
const loadingOverview = ref(false)
const loadingBreakdown = ref(false)
const loadingUsers = ref(false)
const errorMsg = ref('')

const dimension = ref<BreakdownDimension>('model')
const modelSource = ref<ModelSource>('requested')
const sortBy = ref<BreakdownSortBy>('actual_cost')
const search = ref('')

const userSortBy = ref<UserSortBy>('actual_cost')
const userSearch = ref('')

let overviewAbort: AbortController | null = null
let breakdownAbort: AbortController | null = null
let userAbort: AbortController | null = null
let searchTimer: number | undefined
let userSearchTimer: number | undefined

const currentPeriodOptions = computed(() => {
  if (!meta.value) return []
  return meta.value.periods[period.value] ?? []
})

const isCurrentPeriod = computed(() => {
  if (overview.value) return overview.value.window.is_current
  const cur = meta.value?.current[period.value]
  return !selectedKey.value || selectedKey.value === cur
})

const exportUrl = computed(() =>
  buildExportCSVUrl({
    period: period.value,
    key: selectedKey.value,
    dimension: dimension.value,
    modelSource: modelSource.value,
    sortBy: sortBy.value,
    search: search.value
  })
)

const userExportUrl = computed(() =>
  buildExportCSVUrl({
    period: period.value,
    key: selectedKey.value,
    dimension: 'user',
    sortBy: userSortBy.value,
    search: userSearch.value
  })
)

const activeExportUrl = computed(() =>
  activeView.value === 'personnel' ? userExportUrl.value : exportUrl.value
)

async function initSession() {
  booting.value = true
  try {
    const me = await fetchAuthMe()
    authenticated.value = me.authenticated
    noAuth.value = me.no_auth
    if (me.authenticated) {
      await bootstrapData()
    }
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '初始化失败'
  } finally {
    booting.value = false
  }
}

async function handleAuthenticated() {
  authenticated.value = true
  await bootstrapData()
}

async function handleLogout() {
  await logoutAdmin().catch(() => undefined)
  authenticated.value = false
  overview.value = null
  breakdown.value = null
  userSpending.value = null
  inspectedUser.value = null
}

async function bootstrapData() {
  errorMsg.value = ''
  try {
    meta.value = await fetchMeta()
    if (!selectedKey.value) {
      selectedKey.value = meta.value.current[period.value] ?? ''
    }
    await loadAll(false)
  } catch (err) {
    handleApiError(err)
  }
}

async function loadAll(refresh = false) {
  await Promise.all([loadOverview(refresh), loadUserSpending(refresh), loadBreakdown(refresh)])
}

async function loadOverview(refresh = false) {
  overviewAbort?.abort()
  overviewAbort = new AbortController()
  loadingOverview.value = true
  errorMsg.value = ''
  try {
    if (refresh) {
      meta.value = await fetchMeta(true)
    }
    const res = await fetchOverview(period.value, selectedKey.value, refresh, overviewAbort.signal)
    overview.value = res
    selectedKey.value = res.window.key
  } catch (err) {
    if ((err as Error)?.name === 'AbortError') return
    handleApiError(err)
  } finally {
    loadingOverview.value = false
  }
}

async function loadUserSpending(refresh = false) {
  userAbort?.abort()
  userAbort = new AbortController()
  loadingUsers.value = true
  try {
    userSpending.value = await fetchUserSpending(
      {
        period: period.value,
        key: selectedKey.value,
        sortBy: userSortBy.value,
        search: userSearch.value,
        limit: 200,
        refresh
      },
      userAbort.signal
    )
  } catch (err) {
    if ((err as Error)?.name === 'AbortError') return
    handleApiError(err)
  } finally {
    loadingUsers.value = false
  }
}

async function loadBreakdown(refresh = false) {
  breakdownAbort?.abort()
  breakdownAbort = new AbortController()
  loadingBreakdown.value = true
  try {
    breakdown.value = await fetchBreakdown(
      {
        period: period.value,
        key: selectedKey.value,
        dimension: dimension.value,
        modelSource: modelSource.value,
        sortBy: sortBy.value,
        search: search.value,
        limit: 100,
        refresh
      },
      breakdownAbort.signal
    )
  } catch (err) {
    if ((err as Error)?.name === 'AbortError') return
    handleApiError(err)
  } finally {
    loadingBreakdown.value = false
  }
}

function handleApiError(err: unknown) {
  if (err instanceof ApiError && err.status === 401) {
    authenticated.value = false
    return
  }
  errorMsg.value = err instanceof Error ? err.message : '加载数据失败'
}

function switchPeriod(next: Granularity) {
  if (period.value === next) return
  period.value = next
  selectedKey.value = meta.value?.current[next] ?? ''
  loadAll(false)
}

function switchKey(nextKey: string) {
  if (selectedKey.value === nextKey) return
  selectedKey.value = nextKey
  loadAll(false)
}

function goCurrent() {
  const cur = meta.value?.current[period.value] ?? ''
  selectedKey.value = cur
  loadAll(false)
}

function updateDimension(d: BreakdownDimension) {
  dimension.value = d
  loadBreakdown(false)
}

function updateModelSource(s: ModelSource) {
  modelSource.value = s
  loadBreakdown(false)
}

function updateSortBy(s: BreakdownSortBy) {
  sortBy.value = s
  loadBreakdown(false)
}

function updateSearch(val: string) {
  search.value = val
  window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => {
    loadBreakdown(false)
  }, 240)
}

function updateUserSortBy(s: UserSortBy) {
  userSortBy.value = s
  loadUserSpending(false)
}

function updateUserSearch(val: string) {
  userSearch.value = val
  window.clearTimeout(userSearchTimer)
  userSearchTimer = window.setTimeout(() => {
    loadUserSpending(false)
  }, 240)
}

onMounted(() => {
  initPalette()
  initSession()
})
</script>
