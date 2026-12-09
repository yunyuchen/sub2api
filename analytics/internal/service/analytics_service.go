package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"time"

	"golang.org/x/sync/errgroup"
	"spool-analytics/internal/cache"
	"spool-analytics/internal/forecast"
	"spool-analytics/internal/period"
	"spool-analytics/internal/store"
)

const (
	activePeriodTTL     = 2 * time.Minute
	historicalPeriodTTL = 6 * time.Hour
	metaTTL             = 2 * time.Minute
)

// AnalyticsService orchestrates period resolution, forecasting, caching, and CSV export.
type AnalyticsService struct {
	repo  store.Repository
	cache *cache.Cache
	loc   *time.Location
	nowFn func() time.Time
}

// NewAnalyticsService creates an AnalyticsService.
func NewAnalyticsService(repo store.Repository, c *cache.Cache, loc *time.Location, nowFn func() time.Time) *AnalyticsService {
	if loc == nil {
		loc = time.UTC
	}
	if nowFn == nil {
		nowFn = time.Now
	}
	return &AnalyticsService{
		repo:  repo,
		cache: c,
		loc:   loc,
		nowFn: nowFn,
	}
}

// MetaResponse returns dataset range and available period selectors per granularity.
type MetaResponse struct {
	Meta    *store.MetaInfo                       `json:"meta"`
	Periods map[period.Granularity][]period.Option `json:"periods"`
	Current map[period.Granularity]string          `json:"current"`
}

// SummaryMetrics adds derived financial & efficiency ratios on top of store.RangeSummary.
type SummaryMetrics struct {
	store.RangeSummary
	CacheHitRate          float64 `json:"cache_hit_rate"`
	GrossMargin           float64 `json:"gross_margin"`
	GrossMarginRate       float64 `json:"gross_margin_rate"`
	EffectiveDiscountRate float64 `json:"effective_discount_rate"`
}

// MetricDelta captures absolute and percentage change vs a comparison baseline.
type MetricDelta struct {
	Current  float64 `json:"current"`
	Previous float64 `json:"previous"`
	Delta    float64 `json:"delta"`
	Pct      float64 `json:"pct"`
	HasBase  bool    `json:"has_base"`
}

// ComparisonBlock holds same-pace MoM, full MoM, and same-pace YoY comparisons.
type ComparisonBlock struct {
	PrevLabel        string       `json:"prev_label"`
	PrevSamePaceEnd  string       `json:"prev_same_pace_end"`
	YearAgoLabel     string       `json:"year_ago_label"`
	YearAgoPaceEnd   string       `json:"year_ago_pace_end"`
	ActualCostMoM    MetricDelta  `json:"actual_cost_mom"`
	TotalCostMoM     MetricDelta  `json:"total_cost_mom"`
	AccountCostMoM   MetricDelta  `json:"account_cost_mom"`
	RequestsMoM      MetricDelta  `json:"requests_mom"`
	TokensMoM        MetricDelta  `json:"tokens_mom"`
	ActiveUsersMoM   MetricDelta  `json:"active_users_mom"`
	ActualCostMoMFull MetricDelta `json:"actual_cost_mom_full"`
	ActualCostYoY    MetricDelta  `json:"actual_cost_yoy"`
	AccountCostYoY   MetricDelta  `json:"account_cost_yoy"`
	RequestsYoY      MetricDelta  `json:"requests_yoy"`
	TokensYoY        MetricDelta  `json:"tokens_yoy"`
}

// HistoryPoint represents one historical period bar in the multi-period comparison strip.
type HistoryPoint struct {
	Key         string  `json:"key"`
	Label       string  `json:"label"`
	StartDate   string  `json:"start_date"`
	EndDate     string  `json:"end_date"`
	Requests    int64   `json:"requests"`
	TotalTokens int64   `json:"total_tokens"`
	TotalCost   float64 `json:"total_cost"`
	ActualCost  float64 `json:"actual_cost"`
	AccountCost float64 `json:"account_cost"`
	ActiveUsers int64   `json:"active_users"`
	IsCurrent   bool    `json:"is_current"`
	IsSelected  bool    `json:"is_selected"`
}

// OverviewResponse is the primary payload powering the analytics dashboard.
type OverviewResponse struct {
	Window      period.Window             `json:"window"`
	Meta        *store.MetaInfo           `json:"meta"`
	Summary     SummaryMetrics            `json:"summary"`
	Comparison  ComparisonBlock           `json:"comparison"`
	Forecast    forecast.PeriodForecast   `json:"forecast"`
	Horizons    forecast.HorizonEstimates `json:"horizons"`
	Series      []forecast.ChartPoint     `json:"series"`
	History     []HistoryPoint            `json:"history"`
	Components  *store.CostComponents     `json:"components"`
	GeneratedAt time.Time                 `json:"generated_at"`
	Cached      bool                      `json:"cached"`
}

func (s *AnalyticsService) GetMeta(ctx context.Context, refresh bool) (*MetaResponse, error) {
	res, _, err := cache.GetOrLoad(s.cache, "meta", metaTTL, refresh, func() (*MetaResponse, error) {
		meta, err := s.repo.GetMeta(ctx, s.loc)
		if err != nil {
			return nil, err
		}
		now := s.nowFn().In(s.loc)
		minDate := now
		if meta.MinDate != "" {
			if parsed, err := time.ParseInLocation("2006-01-02", meta.MinDate, s.loc); err == nil {
				minDate = parsed
			}
		}
		maxDate := now
		if meta.MaxDate != "" {
			if parsed, err := time.ParseInLocation("2006-01-02", meta.MaxDate, s.loc); err == nil && parsed.After(maxDate) {
				maxDate = parsed
			}
		}

		granularities := []period.Granularity{
			period.GranularityWeek,
			period.GranularityMonth,
			period.GranularityQuarter,
			period.GranularityYear,
		}
		periods := make(map[period.Granularity][]period.Option, 4)
		current := make(map[period.Granularity]string, 4)
		for _, g := range granularities {
			periods[g] = period.ListKeys(g, minDate, maxDate, now, s.loc)
			w, _ := period.Resolve(g, "", now, s.loc)
			current[g] = w.Key
		}

		return &MetaResponse{
			Meta:    meta,
			Periods: periods,
			Current: current,
		}, nil
	})
	return res, err
}

func (s *AnalyticsService) GetOverview(ctx context.Context, g period.Granularity, key string, refresh bool) (*OverviewResponse, error) {
	now := s.nowFn().In(s.loc)
	w, err := period.Resolve(g, key, now, s.loc)
	if err != nil {
		return nil, err
	}

	ttl := historicalPeriodTTL
	if w.IsCurrent {
		ttl = activePeriodTTL
	}
	cacheKey := fmt.Sprintf("overview:%s:%s", w.Granularity, w.Key)
	res, fromCache, err := cache.GetOrLoad(s.cache, cacheKey, ttl, refresh, func() (*OverviewResponse, error) {
		return s.computeOverview(ctx, w, now)
	})
	if err != nil {
		return nil, err
	}
	// Shallow copy to safely reflect live cached status for this response.
	copyRes := *res
	copyRes.Cached = fromCache
	return &copyRes, nil
}

func (s *AnalyticsService) computeOverview(ctx context.Context, w period.Window, now time.Time) (*OverviewResponse, error) {
	endExclusiveDate := w.End.In(s.loc).Format("2006-01-02")
	yearWin, _ := period.Resolve(period.GranularityYear, "", now, s.loc)
	recentStart := now.AddDate(0, 0, -45)
	if yearWin.Start.Before(recentStart) {
		recentStart = yearWin.Start
	}
	horizonEnd := now.AddDate(0, 0, 1).Format("2006-01-02")

	prevWin := period.Previous(w, now)
	prevPaceEnd := period.SamePaceEnd(prevWin, w)
	yoyWin := period.YearAgo(w, now)
	yoyPaceEnd := period.SamePaceEnd(yoyWin, w)

	var (
		meta           *store.MetaInfo
		periodDaily    []forecast.DailyPoint
		curSummary     *store.RangeSummary
		allRecentDaily []forecast.DailyPoint
		prevPaceSum    *store.RangeSummary
		prevFullSum    *store.RangeSummary
		yoyPaceSum     *store.RangeSummary
		components     *store.CostComponents
		history        []HistoryPoint
	)

	eg, gctx := errgroup.WithContext(ctx)
	eg.SetLimit(4)

	eg.Go(func() error {
		var err error
		meta, err = s.repo.GetMeta(gctx, s.loc)
		return err
	})
	eg.Go(func() error {
		var err error
		periodDaily, err = s.repo.GetDailySeries(gctx, w.StartDate, endExclusiveDate)
		return err
	})
	eg.Go(func() error {
		var err error
		curSummary, err = s.repo.GetRangeSummary(gctx, w.Start, w.End, s.loc)
		return err
	})
	eg.Go(func() error {
		var err error
		allRecentDaily, err = s.repo.GetDailySeries(gctx, recentStart.Format("2006-01-02"), horizonEnd)
		return err
	})
	eg.Go(func() error {
		var err error
		prevPaceSum, err = s.repo.GetRangeSummary(gctx, prevWin.Start, prevPaceEnd, s.loc)
		return err
	})
	if w.IsCurrent && !prevPaceEnd.Equal(prevWin.End) {
		eg.Go(func() error {
			var err error
			prevFullSum, err = s.repo.GetRangeSummary(gctx, prevWin.Start, prevWin.End, s.loc)
			return err
		})
	}
	eg.Go(func() error {
		var err error
		yoyPaceSum, err = s.repo.GetRangeSummary(gctx, yoyWin.Start, yoyPaceEnd, s.loc)
		return err
	})
	eg.Go(func() error {
		var err error
		components, err = s.repo.GetCostComponents(gctx, w.Start, w.End)
		return err
	})
	eg.Go(func() error {
		var err error
		history, err = s.buildHistory(gctx, w, now)
		return err
	})

	if err := eg.Wait(); err != nil {
		return nil, err
	}
	if prevFullSum == nil {
		prevFullSum = prevPaceSum
	}

	fc := forecast.ProjectPeriod(w, periodDaily, allRecentDaily, now)
	series := forecast.BuildChartSeries(w, periodDaily, fc, now)
	horizons := forecast.BuildHorizons(now, s.loc, allRecentDaily)

	summary := enrichSummary(*curSummary)
	comp := ComparisonBlock{
		PrevLabel:         prevWin.Label,
		PrevSamePaceEnd:   prevPaceEnd.In(s.loc).Format("2006-01-02 15:04"),
		YearAgoLabel:      yoyWin.Label,
		YearAgoPaceEnd:    yoyPaceEnd.In(s.loc).Format("2006-01-02 15:04"),
		ActualCostMoM:     makeDelta(summary.ActualCost, prevPaceSum.ActualCost),
		TotalCostMoM:      makeDelta(summary.TotalCost, prevPaceSum.TotalCost),
		AccountCostMoM:    makeDelta(summary.AccountCost, prevPaceSum.AccountCost),
		RequestsMoM:       makeDelta(float64(summary.Requests), float64(prevPaceSum.Requests)),
		TokensMoM:         makeDelta(float64(summary.TotalTokens), float64(prevPaceSum.TotalTokens)),
		ActiveUsersMoM:    makeDelta(float64(summary.ActiveUsers), float64(prevPaceSum.ActiveUsers)),
		ActualCostMoMFull: makeDelta(summary.ActualCost, prevFullSum.ActualCost),
		ActualCostYoY:     makeDelta(summary.ActualCost, yoyPaceSum.ActualCost),
		AccountCostYoY:    makeDelta(summary.AccountCost, yoyPaceSum.AccountCost),
		RequestsYoY:       makeDelta(float64(summary.Requests), float64(yoyPaceSum.Requests)),
		TokensYoY:         makeDelta(float64(summary.TotalTokens), float64(yoyPaceSum.TotalTokens)),
	}

	return &OverviewResponse{
		Window:      w,
		Meta:        meta,
		Summary:     summary,
		Comparison:  comp,
		Forecast:    fc,
		Horizons:    horizons,
		Series:      series,
		History:     history,
		Components:  components,
		GeneratedAt: now,
	}, nil
}

func (s *AnalyticsService) buildHistory(ctx context.Context, selected period.Window, now time.Time) ([]HistoryPoint, error) {
	count := 12
	switch selected.Granularity {
	case period.GranularityQuarter:
		count = 8
	case period.GranularityYear:
		count = 5
	}

	currentWin, _ := period.Resolve(selected.Granularity, "", now, s.loc)
	anchor := currentWin
	if selected.End.Before(period.RecentHistory(currentWin, count, now)[0].Start) {
		anchor = selected
	}
	windows := period.RecentHistory(anchor, count, now)
	if len(windows) == 0 {
		return nil, nil
	}

	rangeStart := windows[0].StartDate
	rangeEnd := windows[len(windows)-1].End.In(s.loc).Format("2006-01-02")
	dailyRows, err := s.repo.GetDailySeries(ctx, rangeStart, rangeEnd)
	if err != nil {
		return nil, err
	}

	out := make([]HistoryPoint, 0, len(windows))
	for _, hw := range windows {
		var hp HistoryPoint
		hp.Key = hw.Key
		hp.Label = shortHistoryLabel(hw)
		hp.StartDate = hw.StartDate
		hp.EndDate = hw.EndDate
		hp.IsCurrent = hw.IsCurrent
		hp.IsSelected = hw.Key == selected.Key

		for _, d := range dailyRows {
			if d.Date >= hw.StartDate && d.Date <= hw.EndDate {
				hp.Requests += d.Requests
				hp.TotalTokens += d.TotalTokens
				hp.TotalCost += d.TotalCost
				hp.ActualCost += d.ActualCost
				hp.AccountCost += d.AccountCost
				if d.ActiveUsers > hp.ActiveUsers {
					hp.ActiveUsers = d.ActiveUsers
				}
			}
		}
		out = append(out, hp)
	}
	return out, nil
}

func (s *AnalyticsService) GetBreakdown(ctx context.Context, g period.Granularity, key string, req store.BreakdownQuery, refresh bool) (*store.BreakdownResult, period.Window, error) {
	now := s.nowFn().In(s.loc)
	w, err := period.Resolve(g, key, now, s.loc)
	if err != nil {
		return nil, period.Window{}, err
	}
	req.Start = w.Start
	req.End = w.End

	ttl := historicalPeriodTTL
	if w.IsCurrent {
		ttl = activePeriodTTL
	}
	cacheKey := fmt.Sprintf("breakdown:%s:%s:%s:%s:%s:%s:%d",
		w.Granularity, w.Key, req.Dimension, req.ModelSource, req.SortBy, req.Search, req.Limit)

	res, _, err := cache.GetOrLoad(s.cache, cacheKey, ttl, refresh, func() (*store.BreakdownResult, error) {
		return s.repo.GetDimensionBreakdown(ctx, req)
	})
	return res, w, err
}

func (s *AnalyticsService) GetUserSpending(ctx context.Context, g period.Granularity, key string, req store.UserSpendingQuery, refresh bool) (*store.UserSpendingResult, period.Window, error) {
	now := s.nowFn().In(s.loc)
	w, err := period.Resolve(g, key, now, s.loc)
	if err != nil {
		return nil, period.Window{}, err
	}
	prevWin := period.Previous(w, now)
	prevPaceEnd := period.SamePaceEnd(prevWin, w)

	req.Start = w.Start
	req.End = w.End
	req.PrevStart = prevWin.Start
	req.PrevEnd = prevPaceEnd
	req.Timezone = s.loc.String()
	req.ProgressRatio = w.ProgressRatio
	req.IsCurrent = w.IsCurrent

	ttl := historicalPeriodTTL
	if w.IsCurrent {
		ttl = activePeriodTTL
	}
	cacheKey := fmt.Sprintf("users:%s:%s:%s:%s:%d", w.Granularity, w.Key, req.SortBy, req.Search, req.Limit)

	res, _, err := cache.GetOrLoad(s.cache, cacheKey, ttl, refresh, func() (*store.UserSpendingResult, error) {
		return s.repo.GetUserSpending(ctx, req)
	})
	return res, w, err
}

// ExportBreakdownCSV generates a UTF-8 BOM CSV export for the requested period & dimension.
func (s *AnalyticsService) ExportBreakdownCSV(ctx context.Context, g period.Granularity, key string, req store.BreakdownQuery) ([]byte, string, error) {
	if req.Dimension == store.DimUser {
		return s.exportUserSpendingCSV(ctx, g, key, store.UserSpendingQuery{
			SortBy: req.SortBy,
			Search: req.Search,
			Limit:  1000,
		})
	}
	req.Limit = 500
	res, w, err := s.GetBreakdown(ctx, g, key, req, false)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	// UTF-8 BOM so Excel opens Chinese headers cleanly without mojibake.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{
		"周期",
		"维度",
		"名称",
		"附加信息",
		"请求数",
		"输入Tokens",
		"输出Tokens",
		"缓存写入Tokens",
		"缓存读取Tokens",
		"总Tokens",
		"缓存命中率",
		"标准计费(USD)",
		"实际扣费(USD)",
		"账号估算成本(USD)",
		"估算净差额(USD)",
		"实际扣费占比",
		"平均耗时(ms)",
	})

	for _, item := range res.Items {
		margin := item.ActualCost - item.AccountCost
		_ = cw.Write([]string{
			w.Key,
			string(res.Dimension),
			item.Name,
			item.Meta,
			strconv.FormatInt(item.Requests, 10),
			strconv.FormatInt(item.InputTokens, 10),
			strconv.FormatInt(item.OutputTokens, 10),
			strconv.FormatInt(item.CacheCreationTokens, 10),
			strconv.FormatInt(item.CacheReadTokens, 10),
			strconv.FormatInt(item.TotalTokens, 10),
			fmt.Sprintf("%.2f%%", item.CacheHitRate*100),
			fmt.Sprintf("%.6f", item.TotalCost),
			fmt.Sprintf("%.6f", item.ActualCost),
			fmt.Sprintf("%.6f", item.AccountCost),
			fmt.Sprintf("%.6f", margin),
			fmt.Sprintf("%.2f%%", item.ShareActualCost*100),
			fmt.Sprintf("%.1f", item.AvgDurationMs),
		})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, "", err
	}

	filename := fmt.Sprintf("spool-%s-%s-%s.csv", w.Granularity, w.Key, res.Dimension)
	return buf.Bytes(), filename, nil
}

func (s *AnalyticsService) exportUserSpendingCSV(ctx context.Context, g period.Granularity, key string, req store.UserSpendingQuery) ([]byte, string, error) {
	res, w, err := s.GetUserSpending(ctx, g, key, req, false)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{
		"周期",
		"人员名称",
		"邮箱",
		"备注",
		"状态",
		"当前余额(USD)",
		"活跃天数",
		"常用模型",
		"请求数",
		"总Tokens",
		"缓存命中率",
		"标准计费(USD)",
		"实际扣费(USD)",
		"预计本周期(USD)",
		"账号估算成本(USD)",
		"估算净差额(USD)",
		"余额扣费(USD)",
		"订阅扣费(USD)",
		"上期同期扣费(USD)",
		"环比变化",
		"消费占比",
		"平均耗时(ms)",
	})

	for _, item := range res.Items {
		momStr := ""
		if item.HasPrev {
			momStr = fmt.Sprintf("%+.2f%%", item.MoMPct*100)
		}
		_ = cw.Write([]string{
			w.Key,
			item.DisplayName,
			item.Email,
			item.Notes,
			item.Status,
			fmt.Sprintf("%.4f", item.Balance),
			strconv.Itoa(item.ActiveDays),
			item.TopModel,
			strconv.FormatInt(item.Requests, 10),
			strconv.FormatInt(item.TotalTokens, 10),
			fmt.Sprintf("%.2f%%", item.CacheHitRate*100),
			fmt.Sprintf("%.6f", item.TotalCost),
			fmt.Sprintf("%.6f", item.ActualCost),
			fmt.Sprintf("%.6f", item.ProjectedActualCost),
			fmt.Sprintf("%.6f", item.AccountCost),
			fmt.Sprintf("%.6f", item.GrossMargin),
			fmt.Sprintf("%.6f", item.BalanceActualCost),
			fmt.Sprintf("%.6f", item.SubActualCost),
			fmt.Sprintf("%.6f", item.PrevActualCost),
			momStr,
			fmt.Sprintf("%.2f%%", item.ShareActualCost*100),
			fmt.Sprintf("%.1f", item.AvgDurationMs),
		})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, "", err
	}

	filename := fmt.Sprintf("spool-%s-%s-users.csv", w.Granularity, w.Key)
	return buf.Bytes(), filename, nil
}

func enrichSummary(r store.RangeSummary) SummaryMetrics {
	m := SummaryMetrics{RangeSummary: r}
	denom := r.InputTokens + r.CacheCreationTokens + r.CacheReadTokens
	if denom > 0 {
		m.CacheHitRate = float64(r.CacheReadTokens) / float64(denom)
	}
	m.GrossMargin = r.ActualCost - r.AccountCost
	if r.ActualCost > 0 {
		m.GrossMarginRate = m.GrossMargin / r.ActualCost
	}
	if r.TotalCost > 0 {
		m.EffectiveDiscountRate = r.ActualCost / r.TotalCost
	}
	return m
}

func makeDelta(cur, prev float64) MetricDelta {
	d := MetricDelta{
		Current:  cur,
		Previous: prev,
		Delta:    cur - prev,
		HasBase:  prev > 0,
	}
	if prev > 0 {
		pct := (cur - prev) / prev
		if !math.IsNaN(pct) && !math.IsInf(pct, 0) {
			d.Pct = pct
		}
	}
	return d
}

func shortHistoryLabel(w period.Window) string {
	switch w.Granularity {
	case period.GranularityWeek:
		return w.Key[5:] // W50
	case period.GranularityMonth:
		return w.Key // 2026-12
	case period.GranularityQuarter:
		return w.Key // 2026-Q4
	case period.GranularityYear:
		return w.Key // 2026
	default:
		return w.Key
	}
}
