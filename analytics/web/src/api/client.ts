import type {
  AuthMeResponse,
  BreakdownDimension,
  BreakdownResponse,
  BreakdownSortBy,
  Granularity,
  MetaResponse,
  ModelSource,
  OverviewResponse,
  UserSortBy,
  UserSpendingResponse
} from '../types/stats'

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function requestJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: 'same-origin',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {})
    },
    ...init
  })
  const text = await res.text()
  let parsed: any = null
  try {
    parsed = text ? JSON.parse(text) : null
  } catch {
    parsed = null
  }
  if (!res.ok) {
    throw new ApiError(res.status, parsed?.error || `HTTP ${res.status}`)
  }
  return parsed as T
}

export function fetchAuthMe(): Promise<AuthMeResponse> {
  return requestJSON<AuthMeResponse>('/api/auth/me')
}

export function loginAdmin(password: string): Promise<AuthMeResponse> {
  return requestJSON<AuthMeResponse>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ password })
  })
}

export function logoutAdmin(): Promise<{ ok: boolean }> {
  return requestJSON<{ ok: boolean }>('/api/auth/logout', { method: 'POST' })
}

export function fetchMeta(refresh = false): Promise<MetaResponse> {
  const qs = refresh ? '?refresh=1' : ''
  return requestJSON<MetaResponse>(`/api/stats/meta${qs}`)
}

export function fetchOverview(
  period: Granularity,
  key: string,
  refresh = false,
  signal?: AbortSignal
): Promise<OverviewResponse> {
  const params = new URLSearchParams({ period })
  if (key) params.set('key', key)
  if (refresh) params.set('refresh', '1')
  return requestJSON<OverviewResponse>(`/api/stats/overview?${params.toString()}`, { signal })
}

export function fetchBreakdown(
  opts: {
    period: Granularity
    key: string
    dimension: BreakdownDimension
    modelSource?: ModelSource
    sortBy?: BreakdownSortBy
    search?: string
    limit?: number
    refresh?: boolean
  },
  signal?: AbortSignal
): Promise<BreakdownResponse> {
  const params = new URLSearchParams({
    period: opts.period,
    dimension: opts.dimension
  })
  if (opts.key) params.set('key', opts.key)
  if (opts.modelSource) params.set('model_source', opts.modelSource)
  if (opts.sortBy) params.set('sort_by', opts.sortBy)
  if (opts.search) params.set('search', opts.search)
  if (opts.limit) params.set('limit', String(opts.limit))
  if (opts.refresh) params.set('refresh', '1')
  return requestJSON<BreakdownResponse>(`/api/stats/breakdown?${params.toString()}`, { signal })
}

export function fetchUserSpending(
  opts: {
    period: Granularity
    key: string
    sortBy?: UserSortBy
    search?: string
    limit?: number
    refresh?: boolean
  },
  signal?: AbortSignal
): Promise<UserSpendingResponse> {
  const params = new URLSearchParams({ period: opts.period })
  if (opts.key) params.set('key', opts.key)
  if (opts.sortBy) params.set('sort_by', opts.sortBy)
  if (opts.search) params.set('search', opts.search)
  if (opts.limit) params.set('limit', String(opts.limit))
  if (opts.refresh) params.set('refresh', '1')
  return requestJSON<UserSpendingResponse>(`/api/stats/users?${params.toString()}`, { signal })
}

export function buildExportCSVUrl(opts: {
  period: Granularity
  key: string
  dimension: BreakdownDimension
  modelSource?: ModelSource
  sortBy?: BreakdownSortBy | UserSortBy
  search?: string
}): string {
  const params = new URLSearchParams({
    period: opts.period,
    dimension: opts.dimension
  })
  if (opts.key) params.set('key', opts.key)
  if (opts.modelSource) params.set('model_source', opts.modelSource)
  if (opts.sortBy) params.set('sort_by', opts.sortBy)
  if (opts.search) params.set('search', opts.search)
  return `/api/stats/export.csv?${params.toString()}`
}
