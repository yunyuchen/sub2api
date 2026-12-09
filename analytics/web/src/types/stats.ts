export type Granularity = 'week' | 'month' | 'quarter' | 'year'

export type BreakdownDimension = 'model' | 'group' | 'channel' | 'account' | 'user'
export type BreakdownSortBy = 'actual_cost' | 'account_cost' | 'total_cost' | 'total_tokens' | 'requests'
export type UserSortBy =
  | 'actual_cost'
  | 'projected_actual_cost'
  | 'account_cost'
  | 'total_cost'
  | 'total_tokens'
  | 'requests'
  | 'active_days'
  | 'balance'
export type ModelSource = 'requested' | 'upstream'

export interface AuthMeResponse {
  authenticated: boolean
  no_auth: boolean
}

export interface MetaInfo {
  mode: string
  timezone: string
  min_date: string
  max_date: string
  last_aggregated_at: string
  active_users_count: number
  accounts_count: number
  groups_count: number
  channels_count: number
}

export interface PeriodOption {
  key: string
  label: string
  start_date: string
  end_date: string
  is_current: boolean
}

export interface MetaResponse {
  meta: MetaInfo
  periods: Record<Granularity, PeriodOption[]>
  current: Record<Granularity, string>
}

export interface WindowInfo {
  granularity: Granularity
  key: string
  label: string
  start: string
  end: string
  start_date: string
  end_date: string
  total_days: number
  elapsed_days: number
  elapsed_full_days: number
  is_current: boolean
  is_future: boolean
  progress_ratio: number
}

export interface SummaryMetrics {
  requests: number
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  total_tokens: number
  total_cost: number
  actual_cost: number
  account_cost: number
  active_users: number
  avg_duration_ms: number
  cache_hit_rate: number
  gross_margin: number
  gross_margin_rate: number
  effective_discount_rate: number
}

export interface MetricDelta {
  current: number
  previous: number
  delta: number
  pct: number
  has_base: boolean
}

export interface ComparisonBlock {
  prev_label: string
  prev_same_pace_end: string
  year_ago_label: string
  year_ago_pace_end: string
  actual_cost_mom: MetricDelta
  total_cost_mom: MetricDelta
  account_cost_mom: MetricDelta
  requests_mom: MetricDelta
  tokens_mom: MetricDelta
  active_users_mom: MetricDelta
  actual_cost_mom_full: MetricDelta
  actual_cost_yoy: MetricDelta
  account_cost_yoy: MetricDelta
  requests_yoy: MetricDelta
  tokens_yoy: MetricDelta
}

export interface PeriodForecast {
  method: string
  note: string
  remaining_days: number
  recent_7d_daily_actual_cost: number
  period_daily_actual_cost: number
  blended_daily_actual_cost: number
  projected_total_cost: number
  projected_actual_cost: number
  projected_actual_low: number
  projected_actual_high: number
  projected_account_cost: number
  projected_account_low: number
  projected_account_high: number
  projected_requests: number
  projected_tokens: number
}

export interface HorizonCard {
  granularity: Granularity
  key: string
  label: string
  total_days: number
  elapsed_days: number
  progress_ratio: number
  actual_cost_to_date: number
  account_cost_to_date: number
  projected_actual_cost: number
  projected_actual_low: number
  projected_actual_high: number
  projected_account_cost: number
  projected_total_cost: number
}

export interface HorizonEstimates {
  week: HorizonCard
  month: HorizonCard
  quarter: HorizonCard
  year: HorizonCard
  annualized_7d_actual: number
  annualized_30d_actual: number
  annualized_7d_account: number
  annualized_30d_account: number
}

export interface ChartPoint {
  bucket: string
  label: string
  requests: number
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  total_tokens: number
  total_cost: number
  actual_cost: number
  account_cost: number
  active_users: number
  is_forecast: boolean
  forecast_actual?: number
  forecast_actual_low?: number
  forecast_actual_high?: number
  forecast_account?: number
}

export interface HistoryPoint {
  key: string
  label: string
  start_date: string
  end_date: string
  requests: number
  total_tokens: number
  total_cost: number
  actual_cost: number
  account_cost: number
  active_users: number
  is_current: boolean
  is_selected: boolean
}

export interface CostComponents {
  input_cost: number
  output_cost: number
  cache_creation_cost: number
  cache_read_cost: number
  total_cost: number
  actual_cost: number
  account_cost: number
  balance_actual_cost: number
  balance_requests: number
  sub_actual_cost: number
  sub_requests: number
}

export interface OverviewResponse {
  window: WindowInfo
  meta: MetaInfo
  summary: SummaryMetrics
  comparison: ComparisonBlock
  forecast: PeriodForecast
  horizons: HorizonEstimates
  series: ChartPoint[]
  history: HistoryPoint[]
  components: CostComponents
  generated_at: string
  cached: boolean
}

export interface BreakdownRow {
  key: string
  name: string
  meta?: string
  requests: number
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  total_tokens: number
  total_cost: number
  actual_cost: number
  account_cost: number
  cache_hit_rate: number
  avg_duration_ms: number
  share_actual_cost: number
}

export interface BreakdownResponse {
  window: WindowInfo
  dimension: BreakdownDimension
  model_source?: ModelSource
  total_count: number
  totals: {
    requests: number
    input_tokens: number
    output_tokens: number
    cache_creation_tokens: number
    cache_read_tokens: number
    total_tokens: number
    total_cost: number
    actual_cost: number
    account_cost: number
  }
  items: BreakdownRow[]
}

export interface UserSpendingRow {
  user_id: number
  display_name: string
  email: string
  notes: string
  status: string
  balance: number
  requests: number
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  total_tokens: number
  cache_hit_rate: number
  avg_duration_ms: number
  total_cost: number
  actual_cost: number
  account_cost: number
  gross_margin: number
  balance_actual_cost: number
  sub_actual_cost: number
  active_days: number
  top_model: string
  prev_actual_cost: number
  mom_pct: number
  has_prev: boolean
  projected_actual_cost: number
  share_actual_cost: number
}

export interface UserSpendingSummary {
  active_users: number
  avg_actual_cost: number
  median_actual_cost: number
  top1_share: number
  top5_share: number
  top10_share: number
  totals: {
    requests: number
    input_tokens: number
    output_tokens: number
    cache_creation_tokens: number
    cache_read_tokens: number
    total_tokens: number
    total_cost: number
    actual_cost: number
    account_cost: number
  }
}

export interface UserSpendingResponse {
  window: WindowInfo
  summary: UserSpendingSummary
  total_count: number
  items: UserSpendingRow[]
}
