package store

import (
	"context"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"

	"spool-analytics/internal/forecast"
)

type demoEntity struct {
	Key         string
	Name        string
	Meta        string
	Weight      float64
	AcctFactor  float64
	DiscFactor  float64
	CacheBias   float64
	AvgDuration float64
}

type demoUser struct {
	UserID      int64
	DisplayName string
	Email       string
	Notes       string
	Status      string
	Balance     float64
	Weight      float64
	DiscFactor  float64
	AcctFactor  float64
	CacheBias   float64
	AvgDuration float64
	TopModel    string
	BalancePct  float64
	MoMFactor   float64
}

// DemoRepository provides a deterministic 450-day synthetic dataset shaped like spool production data.
type DemoRepository struct {
	loc      *time.Location
	nowFn    func() time.Time
	daily    []forecast.DailyPoint
	models   []demoEntity
	groups   []demoEntity
	channels []demoEntity
	accounts []demoEntity
	users    []demoUser
}

// NewDemoRepository builds a deterministic demo repository ending at nowFn().
func NewDemoRepository(loc *time.Location, nowFn func() time.Time) *DemoRepository {
	if loc == nil {
		loc = time.UTC
	}
	if nowFn == nil {
		nowFn = time.Now
	}

	nowLocal := nowFn().In(loc)
	today := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	const historyDays = 450

	rng := rand.New(rand.NewSource(20261209))
	daily := make([]forecast.DailyPoint, 0, historyDays)

	for i := historyDays - 1; i >= 0; i-- {
		day := today.AddDate(0, 0, -i)
		progress := float64(historyDays-i) / float64(historyDays) // 0..1 growth curve
		growth := 0.55 + 0.95*progress

		weekdayFactor := 1.0
		switch day.Weekday() {
		case time.Saturday:
			weekdayFactor = 0.74
		case time.Sunday:
			weekdayFactor = 0.68
		case time.Tuesday, time.Wednesday, time.Thursday:
			weekdayFactor = 1.08
		}

		wave := 1.0 + 0.14*math.Sin(float64(i)/6.5) + (rng.Float64()-0.5)*0.16
		partialDay := 1.0
		if i == 0 {
			partialDay = math.Max(0.18, float64(nowLocal.Hour()*60+nowLocal.Minute())/1440.0)
		}

		scale := growth * weekdayFactor * wave * partialDay

		req := int64(math.Round(16500 * scale))
		inTok := int64(math.Round(92000000 * scale))
		outTok := int64(math.Round(18500000 * scale))
		cwTok := int64(math.Round(46000000 * scale))
		crTok := int64(math.Round(390000000 * scale))
		totalTok := inTok + outTok + cwTok + crTok

		totalCost := round4(540.0 * scale)
		actualCost := round4(totalCost * (0.78 + rng.Float64()*0.05))
		accountCost := round4(totalCost * (0.48 + rng.Float64()*0.06))
		users := int64(math.Round((62 + 44*progress) * weekdayFactor * (0.9 + rng.Float64()*0.2)))
		if i == 0 && users < 25 {
			users = 28
		}
		avgDur := 3150 + (rng.Float64()-0.5)*480

		daily = append(daily, forecast.DailyPoint{
			Date:                day.Format("2006-01-02"),
			Requests:            req,
			InputTokens:         inTok,
			OutputTokens:        outTok,
			CacheCreationTokens: cwTok,
			CacheReadTokens:     crTok,
			TotalTokens:         totalTok,
			TotalCost:           totalCost,
			ActualCost:          actualCost,
			AccountCost:         accountCost,
			ActiveUsers:         users,
			AvgDurationMs:       avgDur,
		})
	}

	return &DemoRepository{
		loc:   loc,
		nowFn: nowFn,
		daily: daily,
		models: []demoEntity{
			{Key: "claude-sonnet-4-6", Name: "claude-sonnet-4-6", Weight: 0.36, DiscFactor: 0.80, AcctFactor: 0.45, CacheBias: 0.78, AvgDuration: 3420},
			{Key: "claude-opus-4-6", Name: "claude-opus-4-6", Weight: 0.24, DiscFactor: 0.85, AcctFactor: 0.58, CacheBias: 0.82, AvgDuration: 4890},
			{Key: "gpt-5.4", Name: "gpt-5.4", Weight: 0.16, DiscFactor: 0.78, AcctFactor: 0.50, CacheBias: 0.64, AvgDuration: 2950},
			{Key: "deepseek-v4-pro", Name: "deepseek-v4-pro", Weight: 0.10, DiscFactor: 0.72, AcctFactor: 0.42, CacheBias: 0.58, AvgDuration: 2410},
			{Key: "gemini-2.5-pro", Name: "gemini-2.5-pro", Weight: 0.07, DiscFactor: 0.76, AcctFactor: 0.40, CacheBias: 0.61, AvgDuration: 2780},
			{Key: "gpt-5.4-mini", Name: "gpt-5.4-mini", Weight: 0.04, DiscFactor: 0.75, AcctFactor: 0.48, CacheBias: 0.52, AvgDuration: 1380},
			{Key: "claude-haiku-4-5", Name: "claude-haiku-4-5", Weight: 0.03, DiscFactor: 0.80, AcctFactor: 0.44, CacheBias: 0.71, AvgDuration: 1120},
		},
		groups: []demoEntity{
			{Key: "1", Name: "Claude Pro 通道", Meta: "anthropic", Weight: 0.48, DiscFactor: 0.82, AcctFactor: 0.48, CacheBias: 0.80, AvgDuration: 3780},
			{Key: "2", Name: "Codex 专线", Meta: "openai", Weight: 0.23, DiscFactor: 0.78, AcctFactor: 0.51, CacheBias: 0.63, AvgDuration: 2680},
			{Key: "3", Name: "DeepSeek 优惠组", Meta: "openai", Weight: 0.16, DiscFactor: 0.70, AcctFactor: 0.42, CacheBias: 0.56, AvgDuration: 2350},
			{Key: "4", Name: "Gemini 高速组", Meta: "gemini", Weight: 0.13, DiscFactor: 0.76, AcctFactor: 0.40, CacheBias: 0.62, AvgDuration: 2690},
		},
		channels: []demoEntity{
			{Key: "1", Name: "Claude OAuth 池", Meta: "active", Weight: 0.51, DiscFactor: 0.82, AcctFactor: 0.47, CacheBias: 0.79, AvgDuration: 3650},
			{Key: "2", Name: "OpenAI Codex 直连", Meta: "active", Weight: 0.25, DiscFactor: 0.78, AcctFactor: 0.52, CacheBias: 0.63, AvgDuration: 2710},
			{Key: "3", Name: "DeepSeek 官方渠道", Meta: "active", Weight: 0.14, DiscFactor: 0.71, AcctFactor: 0.43, CacheBias: 0.57, AvgDuration: 2390},
			{Key: "4", Name: "Gemini 企业池", Meta: "active", Weight: 0.10, DiscFactor: 0.76, AcctFactor: 0.41, CacheBias: 0.61, AvgDuration: 2660},
		},
		accounts: []demoEntity{
			{Key: "101", Name: "claude-max-pool-01", Meta: "anthropic · oauth", Weight: 0.22, DiscFactor: 0.82, AcctFactor: 0.44, CacheBias: 0.80, AvgDuration: 3610},
			{Key: "102", Name: "claude-max-pool-02", Meta: "anthropic · oauth", Weight: 0.19, DiscFactor: 0.82, AcctFactor: 0.45, CacheBias: 0.79, AvgDuration: 3740},
			{Key: "103", Name: "claude-api-backup", Meta: "anthropic · apikey", Weight: 0.11, DiscFactor: 0.85, AcctFactor: 0.72, CacheBias: 0.75, AvgDuration: 3420},
			{Key: "201", Name: "codex-team-01", Meta: "openai · oauth", Weight: 0.16, DiscFactor: 0.78, AcctFactor: 0.48, CacheBias: 0.65, AvgDuration: 2690},
			{Key: "202", Name: "codex-team-02", Meta: "openai · oauth", Weight: 0.11, DiscFactor: 0.78, AcctFactor: 0.50, CacheBias: 0.62, AvgDuration: 2780},
			{Key: "301", Name: "deepseek-main-01", Meta: "openai · apikey", Weight: 0.12, DiscFactor: 0.71, AcctFactor: 0.42, CacheBias: 0.57, AvgDuration: 2350},
			{Key: "401", Name: "gemini-antigravity-01", Meta: "gemini · oauth", Weight: 0.09, DiscFactor: 0.76, AcctFactor: 0.39, CacheBias: 0.61, AvgDuration: 2640},
		},
		users: []demoUser{
			{UserID: 1001, DisplayName: "陈宇轩", Email: "yuxuan.chen@spool.internal", Notes: "算法组", Status: "active", Balance: 412.80, Weight: 0.165, DiscFactor: 0.80, AcctFactor: 0.48, CacheBias: 0.83, AvgDuration: 3780, TopModel: "claude-opus-4-6", BalancePct: 0.78, MoMFactor: 1.18},
			{UserID: 1002, DisplayName: "林思远", Email: "siyuan.lin@spool.internal", Notes: "后端核心", Status: "active", Balance: 289.40, Weight: 0.142, DiscFactor: 0.79, AcctFactor: 0.46, CacheBias: 0.80, AvgDuration: 3450, TopModel: "claude-sonnet-4-6", BalancePct: 0.65, MoMFactor: 1.07},
			{UserID: 1003, DisplayName: "张若愚", Email: "ruoyu.zhang@spool.internal", Notes: "Infra", Status: "active", Balance: 9.85, Weight: 0.118, DiscFactor: 0.78, AcctFactor: 0.49, CacheBias: 0.76, AvgDuration: 3120, TopModel: "gpt-5.4", BalancePct: 0.90, MoMFactor: 1.26},
			{UserID: 1004, DisplayName: "苏沐晴", Email: "muqing.su@spool.internal", Notes: "前端架构", Status: "active", Balance: 164.20, Weight: 0.096, DiscFactor: 0.80, AcctFactor: 0.45, CacheBias: 0.81, AvgDuration: 3290, TopModel: "claude-sonnet-4-6", BalancePct: 0.45, MoMFactor: 0.94},
			{UserID: 1005, DisplayName: "陆知行", Email: "zhixing.lu@spool.internal", Notes: "Agent 研发", Status: "active", Balance: 528.00, Weight: 0.088, DiscFactor: 0.82, AcctFactor: 0.51, CacheBias: 0.79, AvgDuration: 4180, TopModel: "claude-opus-4-6", BalancePct: 0.82, MoMFactor: 1.32},
			{UserID: 1006, DisplayName: "周清扬", Email: "qingyang.zhou@spool.internal", Notes: "算法组", Status: "active", Balance: 12.40, Weight: 0.075, DiscFactor: 0.74, AcctFactor: 0.43, CacheBias: 0.72, AvgDuration: 2650, TopModel: "deepseek-v4-pro", BalancePct: 1.00, MoMFactor: 1.12},
			{UserID: 1007, DisplayName: "顾明哲", Email: "mingzhe.gu@spool.internal", Notes: "数据平台", Status: "active", Balance: 94.50, Weight: 0.064, DiscFactor: 0.77, AcctFactor: 0.47, CacheBias: 0.68, AvgDuration: 2890, TopModel: "gpt-5.4", BalancePct: 0.50, MoMFactor: 0.88},
			{UserID: 1008, DisplayName: "许诺", Email: "nuo.xu@spool.internal", Notes: "产品研发", Status: "active", Balance: 215.10, Weight: 0.055, DiscFactor: 0.79, AcctFactor: 0.46, CacheBias: 0.77, AvgDuration: 3180, TopModel: "claude-sonnet-4-6", BalancePct: 0.40, MoMFactor: 1.04},
			{UserID: 1009, DisplayName: "沈亦辰", Email: "yichen.shen@spool.internal", Notes: "后端核心", Status: "active", Balance: 73.60, Weight: 0.049, DiscFactor: 0.75, AcctFactor: 0.44, CacheBias: 0.65, AvgDuration: 2510, TopModel: "gemini-2.5-pro", BalancePct: 0.72, MoMFactor: 0.91},
			{UserID: 1010, DisplayName: "叶安然", Email: "anran.ye@spool.internal", Notes: "测试自动化", Status: "active", Balance: 138.90, Weight: 0.043, DiscFactor: 0.76, AcctFactor: 0.45, CacheBias: 0.61, AvgDuration: 1980, TopModel: "gpt-5.4-mini", BalancePct: 0.55, MoMFactor: 1.15},
			{UserID: 1011, DisplayName: "韩景初", Email: "jingchu.han@spool.internal", Notes: "安全工程", Status: "active", Balance: 61.30, Weight: 0.036, DiscFactor: 0.81, AcctFactor: 0.50, CacheBias: 0.74, AvgDuration: 3560, TopModel: "claude-sonnet-4-6", BalancePct: 0.85, MoMFactor: 0.83},
			{UserID: 1012, DisplayName: "唐婉清", Email: "wanqing.tang@spool.internal", Notes: "设计工程", Status: "active", Balance: 185.00, Weight: 0.029, DiscFactor: 0.77, AcctFactor: 0.44, CacheBias: 0.69, AvgDuration: 2740, TopModel: "gemini-2.5-pro", BalancePct: 0.30, MoMFactor: 1.09},
			{UserID: 1013, DisplayName: "宋子昂", Email: "ziang.song@spool.internal", Notes: "移动端", Status: "active", Balance: 47.20, Weight: 0.022, DiscFactor: 0.73, AcctFactor: 0.42, CacheBias: 0.59, AvgDuration: 2210, TopModel: "deepseek-v4-pro", BalancePct: 0.92, MoMFactor: 0.76},
			{UserID: 1014, DisplayName: "江晚舟", Email: "wanzhou.jiang@spool.internal", Notes: "实习研发", Status: "active", Balance: 26.80, Weight: 0.018, DiscFactor: 0.78, AcctFactor: 0.45, CacheBias: 0.67, AvgDuration: 1490, TopModel: "claude-haiku-4-5", BalancePct: 1.00, MoMFactor: 1.42},
		},
	}
}

func (r *DemoRepository) Close() error { return nil }
func (r *DemoRepository) Health(context.Context) error { return nil }

func (r *DemoRepository) GetMeta(_ context.Context, loc *time.Location) (*MetaInfo, error) {
	minDate, maxDate := "", ""
	if len(r.daily) > 0 {
		minDate = r.daily[0].Date
		maxDate = r.daily[len(r.daily)-1].Date
	}
	return &MetaInfo{
		Mode:             "demo",
		Timezone:         loc.String(),
		MinDate:          minDate,
		MaxDate:          maxDate,
		LastAggregatedAt: r.nowFn().In(loc).Add(-90 * time.Second),
		ActiveUsersCount: 118,
		AccountsCount:    int64(len(r.accounts)),
		GroupsCount:      int64(len(r.groups)),
		ChannelsCount:    int64(len(r.channels)),
	}, nil
}

func (r *DemoRepository) GetDailySeries(_ context.Context, startDate, endDateExclusive string) ([]forecast.DailyPoint, error) {
	out := make([]forecast.DailyPoint, 0)
	for _, d := range r.daily {
		if d.Date >= startDate && d.Date < endDateExclusive {
			out = append(out, d)
		}
	}
	return out, nil
}

func (r *DemoRepository) GetDistinctActiveUsers(_ context.Context, startDate, endDateExclusive string) (int64, error) {
	var maxU, days int64
	for _, d := range r.daily {
		if d.Date >= startDate && d.Date < endDateExclusive {
			days++
			if d.ActiveUsers > maxU {
				maxU = d.ActiveUsers
			}
		}
	}
	if maxU == 0 {
		return 0, nil
	}
	boost := 1.0 + math.Min(0.45, float64(days)*0.008)
	return int64(math.Round(float64(maxU) * boost)), nil
}

func (r *DemoRepository) GetRangeSummary(ctx context.Context, start, end time.Time, loc *time.Location) (*RangeSummary, error) {
	if !end.After(start) {
		return &RangeSummary{}, nil
	}
	sLoc := start.In(loc)
	eLoc := end.In(loc)
	startDate := sLoc.Format("2006-01-02")
	endDate := eLoc.Format("2006-01-02")

	// Include fractional fraction if end is non-midnight on the last day.
	endFrac := 0.0
	if !isMidnight(eLoc) {
		endFrac = float64(eLoc.Hour()*3600+eLoc.Minute()*60+eLoc.Second()) / 86400.0
	}
	startFrac := 0.0
	if !isMidnight(sLoc) {
		startFrac = float64(sLoc.Hour()*3600+sLoc.Minute()*60+sLoc.Second()) / 86400.0
	}

	var out RangeSummary
	var durWeighted float64
	var maxUsers, dayCount int64
	for _, d := range r.daily {
		if d.Date < startDate || d.Date > endDate {
			continue
		}
		if d.Date == endDate && endFrac == 0 {
			continue
		}
		factor := 1.0
		if d.Date == startDate && d.Date == endDate {
			factor = math.Max(0, endFrac-startFrac)
		} else if d.Date == startDate && startFrac > 0 {
			factor = math.Max(0, 1.0-startFrac)
		} else if d.Date == endDate {
			factor = endFrac
		}
		if factor <= 0 {
			continue
		}
		dayCount++
		req := int64(math.Round(float64(d.Requests) * factor))
		out.Requests += req
		out.InputTokens += int64(math.Round(float64(d.InputTokens) * factor))
		out.OutputTokens += int64(math.Round(float64(d.OutputTokens) * factor))
		out.CacheCreationTokens += int64(math.Round(float64(d.CacheCreationTokens) * factor))
		out.CacheReadTokens += int64(math.Round(float64(d.CacheReadTokens) * factor))
		out.TotalCost += d.TotalCost * factor
		out.ActualCost += d.ActualCost * factor
		out.AccountCost += d.AccountCost * factor
		durWeighted += d.AvgDurationMs * float64(req)
		if d.ActiveUsers > maxUsers {
			maxUsers = d.ActiveUsers
		}
	}
	out.TotalTokens = out.InputTokens + out.OutputTokens + out.CacheCreationTokens + out.CacheReadTokens
	if out.Requests > 0 {
		out.AvgDurationMs = durWeighted / float64(out.Requests)
	}
	if maxUsers > 0 {
		out.ActiveUsers = int64(math.Round(float64(maxUsers) * (1.0 + math.Min(0.45, float64(dayCount)*0.008))))
	}
	return &out, nil
}

func (r *DemoRepository) GetCostComponents(ctx context.Context, start, end time.Time) (*CostComponents, error) {
	sum, err := r.GetRangeSummary(ctx, start, end, r.loc)
	if err != nil {
		return nil, err
	}
	return &CostComponents{
		InputCost:         round4(sum.TotalCost * 0.24),
		OutputCost:        round4(sum.TotalCost * 0.43),
		CacheCreationCost: round4(sum.TotalCost * 0.14),
		CacheReadCost:     round4(sum.TotalCost * 0.19),
		TotalCost:         sum.TotalCost,
		ActualCost:        sum.ActualCost,
		AccountCost:       sum.AccountCost,
		BalanceActualCost: round4(sum.ActualCost * 0.67),
		BalanceRequests:   int64(math.Round(float64(sum.Requests) * 0.63)),
		SubActualCost:     round4(sum.ActualCost * 0.33),
		SubRequests:       sum.Requests - int64(math.Round(float64(sum.Requests)*0.63)),
	}, nil
}

func (r *DemoRepository) GetDimensionBreakdown(ctx context.Context, req BreakdownQuery) (*BreakdownResult, error) {
	sum, err := r.GetRangeSummary(ctx, req.Start, req.End, r.loc)
	if err != nil {
		return nil, err
	}
	dim := req.Dimension
	if dim == "" {
		dim = DimModel
	}
	var entities []demoEntity
	switch dim {
	case DimModel:
		entities = r.models
	case DimGroup:
		entities = r.groups
	case DimChannel:
		entities = r.channels
	case DimAccount:
		entities = r.accounts
	case DimUser:
		for _, u := range r.users {
			meta := u.Notes
			if u.Email != "" {
				if meta != "" {
					meta += " · "
				}
				meta += u.Email
			}
			entities = append(entities, demoEntity{
				Key:         strconv.FormatInt(u.UserID, 10),
				Name:        u.DisplayName,
				Meta:        meta,
				Weight:      u.Weight,
				AcctFactor:  u.AcctFactor,
				DiscFactor:  u.DiscFactor,
				CacheBias:   u.CacheBias,
				AvgDuration: u.AvgDuration,
			})
		}
	default:
		entities = r.models
	}

	search := strings.ToLower(strings.TrimSpace(req.Search))
	rows := make([]BreakdownRow, 0, len(entities))
	for i, e := range entities {
		name := e.Name
		if dim == DimModel && req.ModelSource == "upstream" && i == 0 {
			name = "claude-sonnet-4-6-20260514"
		}
		if search != "" && !strings.Contains(strings.ToLower(name), search) && !strings.Contains(strings.ToLower(e.Meta), search) {
			continue
		}
		requests := int64(math.Round(float64(sum.Requests) * e.Weight))
		inTok := int64(math.Round(float64(sum.InputTokens) * e.Weight))
		outTok := int64(math.Round(float64(sum.OutputTokens) * e.Weight))
		cwTok := int64(math.Round(float64(sum.CacheCreationTokens) * e.Weight))
		crTok := int64(math.Round(float64(sum.CacheReadTokens) * e.Weight * (0.85 + e.CacheBias*0.25)))
		totTok := inTok + outTok + cwTok + crTok
		totCost := round4(sum.TotalCost * e.Weight)
		actCost := round4(totCost * e.DiscFactor)
		acctCost := round4(totCost * e.AcctFactor)

		denom := inTok + cwTok + crTok
		hitRate := 0.0
		if denom > 0 {
			hitRate = float64(crTok) / float64(denom)
		}

		rows = append(rows, BreakdownRow{
			Key:                 e.Key,
			Name:                name,
			Meta:                e.Meta,
			Requests:            requests,
			InputTokens:         inTok,
			OutputTokens:        outTok,
			CacheCreationTokens: cwTok,
			CacheReadTokens:     crTok,
			TotalTokens:         totTok,
			TotalCost:           totCost,
			ActualCost:          actCost,
			AccountCost:         acctCost,
			CacheHitRate:        hitRate,
			AvgDurationMs:       e.AvgDuration,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		switch req.SortBy {
		case "account_cost":
			return rows[i].AccountCost > rows[j].AccountCost
		case "total_cost":
			return rows[i].TotalCost > rows[j].TotalCost
		case "total_tokens":
			return rows[i].TotalTokens > rows[j].TotalTokens
		case "requests":
			return rows[i].Requests > rows[j].Requests
		default:
			return rows[i].ActualCost > rows[j].ActualCost
		}
	})

	var totals RangeSummary
	for _, row := range rows {
		totals.Requests += row.Requests
		totals.InputTokens += row.InputTokens
		totals.OutputTokens += row.OutputTokens
		totals.CacheCreationTokens += row.CacheCreationTokens
		totals.CacheReadTokens += row.CacheReadTokens
		totals.TotalTokens += row.TotalTokens
		totals.TotalCost += row.TotalCost
		totals.ActualCost += row.ActualCost
		totals.AccountCost += row.AccountCost
	}
	for i := range rows {
		if totals.ActualCost > 0 {
			rows[i].ShareActualCost = rows[i].ActualCost / totals.ActualCost
		}
	}

	totalCount := len(rows)
	if req.Limit > 0 && len(rows) > req.Limit {
		rows = rows[:req.Limit]
	}

	res := &BreakdownResult{
		Dimension:  dim,
		TotalCount: totalCount,
		Totals:     totals,
		Items:      rows,
	}
	if dim == DimModel {
		if req.ModelSource == "upstream" {
			res.ModelSource = "upstream"
		} else {
			res.ModelSource = "requested"
		}
	}
	return res, nil
}

func (r *DemoRepository) GetUserSpending(ctx context.Context, req UserSpendingQuery) (*UserSpendingResult, error) {
	sum, err := r.GetRangeSummary(ctx, req.Start, req.End, r.loc)
	if err != nil {
		return nil, err
	}
	var prevSum *RangeSummary
	if req.PrevEnd.After(req.PrevStart) {
		prevSum, err = r.GetRangeSummary(ctx, req.PrevStart, req.PrevEnd, r.loc)
		if err != nil {
			return nil, err
		}
	}

	sDate := req.Start.In(r.loc).Format("2006-01-02")
	eDate := req.End.In(r.loc).Format("2006-01-02")
	periodDays := 0
	for _, d := range r.daily {
		if d.Date >= sDate && d.Date <= eDate {
			periodDays++
		}
	}
	if periodDays < 1 {
		periodDays = 1
	}

	rows := make([]UserSpendingRow, 0, len(r.users))
	for idx, u := range r.users {
		totCost := round4(sum.TotalCost * u.Weight)
		actCost := round4(totCost * u.DiscFactor)
		acctCost := round4(totCost * u.AcctFactor)
		balCost := round4(actCost * u.BalancePct)
		subCost := round4(actCost - balCost)

		activeDays := periodDays - (idx % 3)
		if activeDays < 1 {
			activeDays = 1
		}
		if activeDays > periodDays {
			activeDays = periodDays
		}

		prevActual := 0.0
		if prevSum != nil && prevSum.ActualCost > 0 {
			prevActual = round4(prevSum.ActualCost * u.Weight * u.MoMFactor)
		}

		row := UserSpendingRow{
			UserID:              u.UserID,
			DisplayName:         u.DisplayName,
			Email:               u.Email,
			Notes:               u.Notes,
			Status:              u.Status,
			Balance:             u.Balance,
			Requests:            int64(math.Round(float64(sum.Requests) * u.Weight)),
			InputTokens:         int64(math.Round(float64(sum.InputTokens) * u.Weight)),
			OutputTokens:        int64(math.Round(float64(sum.OutputTokens) * u.Weight)),
			CacheCreationTokens: int64(math.Round(float64(sum.CacheCreationTokens) * u.Weight)),
			CacheReadTokens:     int64(math.Round(float64(sum.CacheReadTokens) * u.Weight * (0.85 + u.CacheBias*0.25))),
			TotalCost:           totCost,
			ActualCost:          actCost,
			AccountCost:         acctCost,
			BalanceActualCost:   balCost,
			SubActualCost:       subCost,
			ActiveDays:          activeDays,
			TopModel:            u.TopModel,
			AvgDurationMs:       u.AvgDuration,
		}
		enrichUserRowDerived(&row, prevActual, req)
		rows = append(rows, row)
	}
	return finalizeUserSpendingResult(rows, req), nil
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
