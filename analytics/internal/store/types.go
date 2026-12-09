package store

import (
	"context"
	"time"

	"spool-analytics/internal/forecast"
)

// MetaInfo describes dataset coverage, freshness, and active entity counts.
type MetaInfo struct {
	Mode              string    `json:"mode"` // "postgres" or "demo"
	Timezone          string    `json:"timezone"`
	MinDate           string    `json:"min_date"`
	MaxDate           string    `json:"max_date"`
	LastAggregatedAt  time.Time `json:"last_aggregated_at"`
	ActiveUsersCount  int64     `json:"active_users_count"`
	AccountsCount     int64     `json:"accounts_count"`
	GroupsCount       int64     `json:"groups_count"`
	ChannelsCount     int64     `json:"channels_count"`
}

// RangeSummary holds aggregated metrics across an arbitrary [start, end) time interval.
type RangeSummary struct {
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	TotalCost           float64 `json:"total_cost"`
	ActualCost          float64 `json:"actual_cost"`
	AccountCost         float64 `json:"account_cost"`
	ActiveUsers         int64   `json:"active_users"`
	AvgDurationMs       float64 `json:"avg_duration_ms"`
}

// CostComponents breaks down costs by token component and billing type.
type CostComponents struct {
	InputCost         float64 `json:"input_cost"`
	OutputCost        float64 `json:"output_cost"`
	CacheCreationCost float64 `json:"cache_creation_cost"`
	CacheReadCost     float64 `json:"cache_read_cost"`
	TotalCost         float64 `json:"total_cost"`
	ActualCost        float64 `json:"actual_cost"`
	AccountCost       float64 `json:"account_cost"`
	BalanceActualCost float64 `json:"balance_actual_cost"`
	BalanceRequests   int64   `json:"balance_requests"`
	SubActualCost     float64 `json:"sub_actual_cost"`
	SubRequests       int64   `json:"sub_requests"`
}

// BreakdownDimension enumerates supported breakdown dimensions.
type BreakdownDimension string

const (
	DimModel   BreakdownDimension = "model"
	DimGroup   BreakdownDimension = "group"
	DimChannel BreakdownDimension = "channel"
	DimAccount BreakdownDimension = "account"
	DimUser    BreakdownDimension = "user"
)

// UserSpendingQuery defines parameters for GetUserSpending.
type UserSpendingQuery struct {
	Start         time.Time
	End           time.Time
	PrevStart     time.Time
	PrevEnd       time.Time
	Timezone      string
	ProgressRatio float64
	IsCurrent     bool
	SortBy        string
	Search        string
	Limit         int
}

// UserSpendingRow captures per-person usage, cost, balance, and forecast metrics.
type UserSpendingRow struct {
	UserID              int64   `json:"user_id"`
	DisplayName         string  `json:"display_name"`
	Email               string  `json:"email"`
	Notes               string  `json:"notes"`
	Status              string  `json:"status"`
	Balance             float64 `json:"balance"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	CacheHitRate        float64 `json:"cache_hit_rate"`
	AvgDurationMs       float64 `json:"avg_duration_ms"`
	TotalCost           float64 `json:"total_cost"`
	ActualCost          float64 `json:"actual_cost"`
	AccountCost         float64 `json:"account_cost"`
	GrossMargin         float64 `json:"gross_margin"`
	BalanceActualCost   float64 `json:"balance_actual_cost"`
	SubActualCost       float64 `json:"sub_actual_cost"`
	ActiveDays          int     `json:"active_days"`
	TopModel            string  `json:"top_model"`
	PrevActualCost      float64 `json:"prev_actual_cost"`
	MoMPct              float64 `json:"mom_pct"`
	HasPrev             bool    `json:"has_prev"`
	ProjectedActualCost float64 `json:"projected_actual_cost"`
	ShareActualCost     float64 `json:"share_actual_cost"`
}

// UserSpendingSummary summarizes full-population personnel spending distribution.
type UserSpendingSummary struct {
	ActiveUsers      int          `json:"active_users"`
	AvgActualCost    float64      `json:"avg_actual_cost"`
	MedianActualCost float64      `json:"median_actual_cost"`
	Top1Share        float64      `json:"top1_share"`
	Top5Share        float64      `json:"top5_share"`
	Top10Share       float64      `json:"top10_share"`
	Totals           RangeSummary `json:"totals"`
}

// UserSpendingResult returns personnel spending summary and ranked rows.
type UserSpendingResult struct {
	Summary    UserSpendingSummary `json:"summary"`
	TotalCount int                 `json:"total_count"`
	Items      []UserSpendingRow   `json:"items"`
}

// BreakdownQuery defines parameters for GetDimensionBreakdown.
type BreakdownQuery struct {
	Start       time.Time
	End         time.Time
	Dimension   BreakdownDimension
	ModelSource string // "requested" (default) or "upstream"
	SortBy      string // "actual_cost", "account_cost", "total_cost", "total_tokens", "requests"
	Search      string
	Limit       int
}

// BreakdownRow represents one row in a dimensional breakdown.
type BreakdownRow struct {
	Key                 string  `json:"key"`
	Name                string  `json:"name"`
	Meta                string  `json:"meta,omitempty"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	TotalCost           float64 `json:"total_cost"`
	ActualCost          float64 `json:"actual_cost"`
	AccountCost         float64 `json:"account_cost"`
	CacheHitRate        float64 `json:"cache_hit_rate"`
	AvgDurationMs       float64 `json:"avg_duration_ms"`
	ShareActualCost     float64 `json:"share_actual_cost"`
}

// BreakdownResult holds breakdown rows and totals across the full period.
type BreakdownResult struct {
	Dimension   BreakdownDimension `json:"dimension"`
	ModelSource string             `json:"model_source,omitempty"`
	TotalCount  int                `json:"total_count"`
	Totals      RangeSummary       `json:"totals"`
	Items       []BreakdownRow     `json:"items"`
}

// Repository defines read-only analytics queries.
type Repository interface {
	Health(ctx context.Context) error
	GetMeta(ctx context.Context, loc *time.Location) (*MetaInfo, error)
	GetDailySeries(ctx context.Context, startDate, endDateExclusive string) ([]forecast.DailyPoint, error)
	GetDistinctActiveUsers(ctx context.Context, startDate, endDateExclusive string) (int64, error)
	GetRangeSummary(ctx context.Context, start, end time.Time, loc *time.Location) (*RangeSummary, error)
	GetCostComponents(ctx context.Context, start, end time.Time) (*CostComponents, error)
	GetDimensionBreakdown(ctx context.Context, req BreakdownQuery) (*BreakdownResult, error)
	GetUserSpending(ctx context.Context, req UserSpendingQuery) (*UserSpendingResult, error)
	Close() error
}
