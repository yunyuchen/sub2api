package forecast

import (
	"fmt"
	"math"
	"sort"
	"time"

	"spool-analytics/internal/period"
)

// DailyPoint represents aggregated metrics for a single calendar date (YYYY-MM-DD).
type DailyPoint struct {
	Date                string  `json:"date"`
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

// PeriodForecast captures end-of-period projected usage and cost with range bounds.
type PeriodForecast struct {
	Method                  string  `json:"method"`
	Note                    string  `json:"note"`
	RemainingDays           float64 `json:"remaining_days"`
	Recent7dDailyActualCost float64 `json:"recent_7d_daily_actual_cost"`
	PeriodDailyActualCost   float64 `json:"period_daily_actual_cost"`
	BlendedDailyActualCost  float64 `json:"blended_daily_actual_cost"`
	ProjectedTotalCost      float64 `json:"projected_total_cost"`
	ProjectedActualCost     float64 `json:"projected_actual_cost"`
	ProjectedActualLow      float64 `json:"projected_actual_low"`
	ProjectedActualHigh     float64 `json:"projected_actual_high"`
	ProjectedAccountCost    float64 `json:"projected_account_cost"`
	ProjectedAccountLow     float64 `json:"projected_account_low"`
	ProjectedAccountHigh    float64 `json:"projected_account_high"`
	ProjectedRequests       int64   `json:"projected_requests"`
	ProjectedTokens         int64   `json:"projected_tokens"`
}

// ChartPoint represents one bucket in the trend chart (daily for week/month/quarter, monthly for year).
type ChartPoint struct {
	Bucket              string  `json:"bucket"`
	Label               string  `json:"label"`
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
	IsForecast          bool    `json:"is_forecast"`
	ForecastActual      float64 `json:"forecast_actual,omitempty"`
	ForecastActualLow   float64 `json:"forecast_actual_low,omitempty"`
	ForecastActualHigh  float64 `json:"forecast_actual_high,omitempty"`
	ForecastAccount     float64 `json:"forecast_account,omitempty"`
}

// HorizonCard summarizes one standard forecast horizon (week, month, quarter, year).
type HorizonCard struct {
	Granularity          period.Granularity `json:"granularity"`
	Key                  string             `json:"key"`
	Label                string             `json:"label"`
	TotalDays            int                `json:"total_days"`
	ElapsedDays          float64            `json:"elapsed_days"`
	ProgressRatio        float64            `json:"progress_ratio"`
	ActualCostToDate     float64            `json:"actual_cost_to_date"`
	AccountCostToDate    float64            `json:"account_cost_to_date"`
	ProjectedActualCost  float64            `json:"projected_actual_cost"`
	ProjectedActualLow   float64            `json:"projected_actual_low"`
	ProjectedActualHigh  float64            `json:"projected_actual_high"`
	ProjectedAccountCost float64            `json:"projected_account_cost"`
	ProjectedTotalCost   float64            `json:"projected_total_cost"`
}

// HorizonEstimates contains independent estimates for the current week, month, quarter, year, and annualized run rate.
type HorizonEstimates struct {
	Week                   HorizonCard `json:"week"`
	Month                  HorizonCard `json:"month"`
	Quarter                HorizonCard `json:"quarter"`
	Year                   HorizonCard `json:"year"`
	Annualized7dActual     float64     `json:"annualized_7d_actual"`
	Annualized30dActual    float64     `json:"annualized_30d_actual"`
	Annualized7dAccount    float64     `json:"annualized_7d_account"`
	Annualized30dAccount   float64     `json:"annualized_30d_account"`
}

// ProjectPeriod calculates projected end-of-period cost & usage for window w.
func ProjectPeriod(w period.Window, periodDaily []DailyPoint, recentDaily []DailyPoint, now time.Time) PeriodForecast {
	var sumTotal, sumActual, sumAccount float64
	var sumReq, sumTok int64
	for _, d := range periodDaily {
		sumTotal += d.TotalCost
		sumActual += d.ActualCost
		sumAccount += d.AccountCost
		sumReq += d.Requests
		sumTok += totalTokens(d)
	}

	if !w.IsCurrent {
		note := "历史已完结周期，展示实际结算数据"
		if w.IsFuture {
			note = "尚未开始的未来周期"
		}
		return PeriodForecast{
			Method:                 "completed",
			Note:                   note,
			RemainingDays:          0,
			ProjectedTotalCost:     sumTotal,
			ProjectedActualCost:    sumActual,
			ProjectedActualLow:     sumActual,
			ProjectedActualHigh:    sumActual,
			ProjectedAccountCost:   sumAccount,
			ProjectedAccountLow:    sumAccount,
			ProjectedAccountHigh:   sumAccount,
			ProjectedRequests:      sumReq,
			ProjectedTokens:        sumTok,
		}
	}

	effElapsed := activeElapsedDays(w, periodDaily, now)
	remainingDays := math.Max(0, float64(w.TotalDays)-w.ElapsedDays)

	ptdRateTotal := sumTotal / effElapsed
	ptdRateActual := sumActual / effElapsed
	ptdRateAccount := sumAccount / effElapsed
	ptdRateReq := float64(sumReq) / effElapsed
	ptdRateTok := float64(sumTok) / effElapsed

	todayStr := now.In(w.Start.Location()).Format("2006-01-02")
	completed := completedDaysBefore(recentDaily, todayStr)

	rateTotal := ptdRateTotal
	rateActual := ptdRateActual
	rateAccount := ptdRateAccount
	rateReq := ptdRateReq
	rateTok := ptdRateTok

	var recent7dActual, sigmaActual, sigmaAccount float64
	method := "ptd_run_rate"
	note := "基于本周期已发生日均速率线性外推"

	if len(completed) >= 3 {
		win7 := tailPoints(completed, 7)
		recent7dTotal, recent7dActualVal, recent7dAccount, recent7dReq, recent7dTok := meanRates(win7)
		recent7dActual = recent7dActualVal

		// Blend 65% recent 7-day pace + 35% current period-to-date pace.
		rateTotal = 0.65*recent7dTotal + 0.35*ptdRateTotal
		rateActual = 0.65*recent7dActualVal + 0.35*ptdRateActual
		rateAccount = 0.65*recent7dAccount + 0.35*ptdRateAccount
		rateReq = 0.65*recent7dReq + 0.35*ptdRateReq
		rateTok = 0.65*recent7dTok + 0.35*ptdRateTok

		win14 := tailPoints(completed, 14)
		sigmaActual = stdDev(win14, func(d DailyPoint) float64 { return d.ActualCost })
		sigmaAccount = stdDev(win14, func(d DailyPoint) float64 { return d.AccountCost })
		method = "blended_7d_ptd"
		note = fmt.Sprintf("近 7 日均值 (65%%) + 本期均值 (35%%)，剩余 %.1f 天", remainingDays)
	} else {
		recent7dActual = ptdRateActual
		sigmaActual = rateActual * 0.12
		sigmaAccount = rateAccount * 0.12
	}

	projTotal := sumTotal + rateTotal*remainingDays
	projActual := sumActual + rateActual*remainingDays
	projAccount := sumAccount + rateAccount*remainingDays
	projReq := sumReq + int64(math.Round(rateReq*remainingDays))
	projTok := sumTok + int64(math.Round(rateTok*remainingDays))

	actLow, actHigh := confidenceBounds(sumActual, rateActual, sigmaActual, remainingDays)
	acctLow, acctHigh := confidenceBounds(sumAccount, rateAccount, sigmaAccount, remainingDays)

	return PeriodForecast{
		Method:                  method,
		Note:                    note,
		RemainingDays:           round2(remainingDays),
		Recent7dDailyActualCost: recent7dActual,
		PeriodDailyActualCost:   ptdRateActual,
		BlendedDailyActualCost:  rateActual,
		ProjectedTotalCost:      projTotal,
		ProjectedActualCost:     projActual,
		ProjectedActualLow:      actLow,
		ProjectedActualHigh:     actHigh,
		ProjectedAccountCost:    projAccount,
		ProjectedAccountLow:     acctLow,
		ProjectedAccountHigh:    acctHigh,
		ProjectedRequests:       projReq,
		ProjectedTokens:         projTok,
	}
}

// BuildChartSeries builds the timeline chart series for w, appending forecast points when w.IsCurrent.
func BuildChartSeries(w period.Window, periodDaily []DailyPoint, fc PeriodForecast, now time.Time) []ChartPoint {
	byDate := make(map[string]DailyPoint, len(periodDaily))
	for _, d := range periodDaily {
		byDate[d.Date] = d
	}

	loc := w.Start.Location()
	todayStr := now.In(loc).Format("2006-01-02")

	if w.Granularity == period.GranularityYear {
		return buildYearlyMonthlySeries(w, byDate, fc, now)
	}

	points := make([]ChartPoint, 0, w.TotalDays)
	remainingFullDays := 0
	for i := 0; i < w.TotalDays; i++ {
		day := w.Start.AddDate(0, 0, i)
		dateStr := day.Format("2006-01-02")
		if w.IsCurrent && dateStr > todayStr {
			remainingFullDays++
		}
	}

	// Daily forecast rate uses the remaining projected delta spread across future days (plus remainder of today).
	var sumActualToDate, sumAccountToDate float64
	for _, d := range periodDaily {
		sumActualToDate += d.ActualCost
		sumAccountToDate += d.AccountCost
	}
	remActualTotal := math.Max(0, fc.ProjectedActualCost-sumActualToDate)
	remAccountTotal := math.Max(0, fc.ProjectedAccountCost-sumAccountToDate)
	remLowTotal := math.Max(0, fc.ProjectedActualLow-sumActualToDate)
	remHighTotal := math.Max(0, fc.ProjectedActualHigh-sumActualToDate)

	futureDenominator := float64(remainingFullDays)
	if w.IsCurrent {
		// Today may be partial; distribute across remainingDays so sum aligns closely.
		futureDenominator = math.Max(1, fc.RemainingDays)
	}
	dailyForecastActual := remActualTotal / futureDenominator
	dailyForecastAccount := remAccountTotal / futureDenominator
	dailyForecastLow := remLowTotal / futureDenominator
	dailyForecastHigh := remHighTotal / futureDenominator

	for i := 0; i < w.TotalDays; i++ {
		day := w.Start.AddDate(0, 0, i)
		dateStr := day.Format("2006-01-02")
		label := day.Format("01/02")
		if w.Granularity == period.GranularityWeek {
			label = fmt.Sprintf("%s %s", day.Format("01/02"), weekdayZH(day.Weekday()))
		}

		d, hasData := byDate[dateStr]
		isFutureDay := w.IsCurrent && dateStr > todayStr

		pt := ChartPoint{
			Bucket:              dateStr,
			Label:               label,
			Requests:            d.Requests,
			InputTokens:         d.InputTokens,
			OutputTokens:        d.OutputTokens,
			CacheCreationTokens: d.CacheCreationTokens,
			CacheReadTokens:     d.CacheReadTokens,
			TotalTokens:         totalTokens(d),
			TotalCost:           d.TotalCost,
			ActualCost:          d.ActualCost,
			AccountCost:         d.AccountCost,
			ActiveUsers:         d.ActiveUsers,
			IsForecast:          isFutureDay,
		}

		if w.IsCurrent && dateStr == todayStr {
			// Bridge forecast line cleanly from today's actuals.
			pt.ForecastActual = d.ActualCost
			pt.ForecastActualLow = d.ActualCost
			pt.ForecastActualHigh = d.ActualCost
			pt.ForecastAccount = d.AccountCost
		} else if isFutureDay && !hasData {
			pt.ForecastActual = dailyForecastActual
			pt.ForecastActualLow = dailyForecastLow
			pt.ForecastActualHigh = dailyForecastHigh
			pt.ForecastAccount = dailyForecastAccount
		} else if isFutureDay && hasData {
			pt.ForecastActual = math.Max(d.ActualCost, dailyForecastActual)
			pt.ForecastActualLow = dailyForecastLow
			pt.ForecastActualHigh = dailyForecastHigh
			pt.ForecastAccount = math.Max(d.AccountCost, dailyForecastAccount)
		}

		points = append(points, pt)
	}
	return points
}

func buildYearlyMonthlySeries(w period.Window, byDate map[string]DailyPoint, fc PeriodForecast, now time.Time) []ChartPoint {
	loc := w.Start.Location()
	nowLocal := now.In(loc)
	currentMonthKey := nowLocal.Format("2006-01")

	type monthAgg struct {
		req, inTok, outTok, cwTok, crTok int64
		total, actual, account           float64
		maxUsers                         int64
	}
	aggs := make(map[string]*monthAgg, 12)
	for dateStr, d := range byDate {
		if len(dateStr) < 7 {
			continue
		}
		mk := dateStr[:7]
		a := aggs[mk]
		if a == nil {
			a = &monthAgg{}
			aggs[mk] = a
		}
		a.req += d.Requests
		a.inTok += d.InputTokens
		a.outTok += d.OutputTokens
		a.cwTok += d.CacheCreationTokens
		a.crTok += d.CacheReadTokens
		a.total += d.TotalCost
		a.actual += d.ActualCost
		a.account += d.AccountCost
		if d.ActiveUsers > a.maxUsers {
			a.maxUsers = d.ActiveUsers
		}
	}

	var sumActualToDate, sumAccountToDate float64
	for _, d := range byDate {
		sumActualToDate += d.ActualCost
		sumAccountToDate += d.AccountCost
	}
	remDays := math.Max(1, fc.RemainingDays)
	dailyRateActual := math.Max(0, fc.ProjectedActualCost-sumActualToDate) / remDays
	dailyRateAccount := math.Max(0, fc.ProjectedAccountCost-sumAccountToDate) / remDays
	dailyRateLow := math.Max(0, fc.ProjectedActualLow-sumActualToDate) / remDays
	dailyRateHigh := math.Max(0, fc.ProjectedActualHigh-sumActualToDate) / remDays

	points := make([]ChartPoint, 0, 12)
	for m := 1; m <= 12; m++ {
		mStart := time.Date(w.Start.Year(), time.Month(m), 1, 0, 0, 0, 0, loc)
		mEnd := mStart.AddDate(0, 1, 0)
		mk := mStart.Format("2006-01")
		a := aggs[mk]
		if a == nil {
			a = &monthAgg{}
		}

		isFutureMonth := w.IsCurrent && mk > currentMonthKey
		isCurrentMonth := w.IsCurrent && mk == currentMonthKey

		pt := ChartPoint{
			Bucket:              mk,
			Label:               fmt.Sprintf("%d月", m),
			Requests:            a.req,
			InputTokens:         a.inTok,
			OutputTokens:        a.outTok,
			CacheCreationTokens: a.cwTok,
			CacheReadTokens:     a.crTok,
			TotalTokens:         a.inTok + a.outTok + a.cwTok + a.crTok,
			TotalCost:           a.total,
			ActualCost:          a.actual,
			AccountCost:         a.account,
			ActiveUsers:         a.maxUsers,
			IsForecast:          isFutureMonth,
		}

		if isCurrentMonth {
			mDays := float64(mEnd.Sub(mStart).Hours() / 24.0)
			elapsedM := math.Max(0, nowLocal.Sub(mStart).Hours()/24.0)
			remM := math.Max(0, mDays-elapsedM)
			pt.ForecastActual = a.actual + dailyRateActual*remM
			pt.ForecastActualLow = a.actual + dailyRateLow*remM
			pt.ForecastActualHigh = a.actual + dailyRateHigh*remM
			pt.ForecastAccount = a.account + dailyRateAccount*remM
		} else if isFutureMonth {
			mDays := float64(mEnd.Sub(mStart).Hours() / 24.0)
			pt.ForecastActual = dailyRateActual * mDays
			pt.ForecastActualLow = dailyRateLow * mDays
			pt.ForecastActualHigh = dailyRateHigh * mDays
			pt.ForecastAccount = dailyRateAccount * mDays
		}

		points = append(points, pt)
	}
	return points
}

// BuildHorizons computes independent projections for current week, month, quarter, and year.
func BuildHorizons(now time.Time, loc *time.Location, allDaily []DailyPoint) HorizonEstimates {
	sortCopy := make([]DailyPoint, len(allDaily))
	copy(sortCopy, allDaily)
	sort.Slice(sortCopy, func(i, j int) bool { return sortCopy[i].Date < sortCopy[j].Date })

	makeCard := func(g period.Granularity) HorizonCard {
		w, _ := period.Resolve(g, "", now, loc)
		pDaily := filterDateRange(sortCopy, w.StartDate, w.EndDate)
		fc := ProjectPeriod(w, pDaily, sortCopy, now)

		var actualToDate, accountToDate float64
		for _, d := range pDaily {
			actualToDate += d.ActualCost
			accountToDate += d.AccountCost
		}
		return HorizonCard{
			Granularity:          g,
			Key:                  w.Key,
			Label:                w.Label,
			TotalDays:            w.TotalDays,
			ElapsedDays:          round2(w.ElapsedDays),
			ProgressRatio:        w.ProgressRatio,
			ActualCostToDate:     actualToDate,
			AccountCostToDate:    accountToDate,
			ProjectedActualCost:  fc.ProjectedActualCost,
			ProjectedActualLow:   fc.ProjectedActualLow,
			ProjectedActualHigh:  fc.ProjectedActualHigh,
			ProjectedAccountCost: fc.ProjectedAccountCost,
			ProjectedTotalCost:   fc.ProjectedTotalCost,
		}
	}

	todayStr := now.In(loc).Format("2006-01-02")
	completed := completedDaysBefore(sortCopy, todayStr)
	win7 := tailPoints(completed, 7)
	win30 := tailPoints(completed, 30)
	_, avg7Act, avg7Acct, _, _ := meanRates(win7)
	_, avg30Act, avg30Acct, _, _ := meanRates(win30)

	return HorizonEstimates{
		Week:                 makeCard(period.GranularityWeek),
		Month:                makeCard(period.GranularityMonth),
		Quarter:              makeCard(period.GranularityQuarter),
		Year:                 makeCard(period.GranularityYear),
		Annualized7dActual:   avg7Act * 365.0,
		Annualized30dActual:  avg30Act * 365.0,
		Annualized7dAccount:  avg7Acct * 365.0,
		Annualized30dAccount: avg30Acct * 365.0,
	}
}

func completedDaysBefore(daily []DailyPoint, todayStr string) []DailyPoint {
	out := make([]DailyPoint, 0, len(daily))
	for _, d := range daily {
		if d.Date < todayStr {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

func filterDateRange(daily []DailyPoint, startDate, endDate string) []DailyPoint {
	var out []DailyPoint
	for _, d := range daily {
		if d.Date >= startDate && d.Date <= endDate {
			out = append(out, d)
		}
	}
	return out
}

func tailPoints(pts []DailyPoint, n int) []DailyPoint {
	if len(pts) <= n {
		return pts
	}
	return pts[len(pts)-n:]
}

func meanRates(pts []DailyPoint) (total, actual, account, req, tok float64) {
	if len(pts) == 0 {
		return 0, 0, 0, 0, 0
	}
	for _, d := range pts {
		total += d.TotalCost
		actual += d.ActualCost
		account += d.AccountCost
		req += float64(d.Requests)
		tok += float64(totalTokens(d))
	}
	n := float64(len(pts))
	return total / n, actual / n, account / n, req / n, tok / n
}

func stdDev(pts []DailyPoint, getter func(DailyPoint) float64) float64 {
	if len(pts) < 2 {
		return 0
	}
	var sum float64
	for _, p := range pts {
		sum += getter(p)
	}
	mean := sum / float64(len(pts))
	var sq float64
	for _, p := range pts {
		diff := getter(p) - mean
		sq += diff * diff
	}
	return math.Sqrt(sq / float64(len(pts)-1))
}

func confidenceBounds(actualToDate, rate, sigma, remainingDays float64) (low, high float64) {
	if remainingDays <= 0 {
		return actualToDate, actualToDate
	}
	spread := math.Max(0.8*sigma, rate*0.08)
	lowRate := math.Max(0, rate-spread)
	highRate := rate + spread
	return actualToDate + lowRate*remainingDays, actualToDate + highRate*remainingDays
}

func totalTokens(d DailyPoint) int64 {
	if d.TotalTokens > 0 {
		return d.TotalTokens
	}
	return d.InputTokens + d.OutputTokens + d.CacheCreationTokens + d.CacheReadTokens
}

// activeElapsedDays calculates elapsed days within w starting from the first date that actually
// has usage data, avoiding diluting daily run-rate across pre-launch empty months (e.g. yearly view).
func activeElapsedDays(w period.Window, periodDaily []DailyPoint, now time.Time) float64 {
	eff := w.ElapsedDays
	loc := w.Start.Location()
	firstActive := ""
	for _, d := range periodDaily {
		if d.Requests > 0 || d.ActualCost > 0 || d.TotalCost > 0 {
			if firstActive == "" || d.Date < firstActive {
				firstActive = d.Date
			}
		}
	}
	if firstActive != "" && firstActive > w.StartDate {
		if firstDay, err := time.ParseInLocation("2006-01-02", firstActive, loc); err == nil {
			sinceFirst := now.In(loc).Sub(firstDay).Hours() / 24.0
			if sinceFirst > 0 && sinceFirst < eff {
				eff = sinceFirst
			}
		}
	}
	return math.Max(eff, 0.25)
}

func weekdayZH(wd time.Weekday) string {
	switch wd {
	case time.Monday:
		return "周一"
	case time.Tuesday:
		return "周二"
	case time.Wednesday:
		return "周三"
	case time.Thursday:
		return "周四"
	case time.Friday:
		return "周五"
	case time.Saturday:
		return "周六"
	default:
		return "周日"
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
