package forecast

import (
	"math"
	"testing"
	"time"

	"spool-analytics/internal/period"
)

func TestProjectPeriodCurrentAndCompleted(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, time.December, 11, 0, 0, 0, 0, loc) // exactly 10 elapsed days in Dec

	wCur, err := period.Resolve(period.GranularityMonth, "2026-12", now, loc)
	if err != nil {
		t.Fatal(err)
	}

	var recent []DailyPoint
	for i := 1; i <= 10; i++ {
		day := time.Date(2026, time.December, i, 0, 0, 0, 0, loc).Format("2006-01-02")
		recent = append(recent, DailyPoint{
			Date:        day,
			Requests:    1000,
			InputTokens: 100000,
			TotalCost:   120,
			ActualCost:  100,
			AccountCost: 60,
		})
	}

	fc := ProjectPeriod(wCur, recent, recent, now)
	if fc.Method != "blended_7d_ptd" {
		t.Fatalf("expected blended_7d_ptd, got %s", fc.Method)
	}
	// Constant 100/day over 31 days => projected_actual_cost == 3100
	if math.Abs(fc.ProjectedActualCost-3100) > 1.0 {
		t.Fatalf("expected projected actual ~3100, got %.2f", fc.ProjectedActualCost)
	}
	if fc.ProjectedActualLow >= fc.ProjectedActualCost || fc.ProjectedActualHigh <= fc.ProjectedActualCost {
		t.Fatalf("expected bounds around projected cost, got low=%.2f proj=%.2f high=%.2f",
			fc.ProjectedActualLow, fc.ProjectedActualCost, fc.ProjectedActualHigh)
	}

	// Completed historical period should return exact actuals
	wHist, _ := period.Resolve(period.GranularityMonth, "2026-11", now, loc)
	histFc := ProjectPeriod(wHist, recent[:5], recent, now)
	if histFc.Method != "completed" || math.Abs(histFc.ProjectedActualCost-500) > 1e-6 {
		t.Fatalf("expected completed exact 500, got %+v", histFc)
	}
}

func TestBuildHorizons(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, loc)
	var all []DailyPoint
	for i := 35; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		all = append(all, DailyPoint{
			Date:        d,
			Requests:    1000,
			TotalCost:   150,
			ActualCost:  100,
			AccountCost: 50,
		})
	}
	h := BuildHorizons(now, loc, all)
	if h.Week.Key != "2026-W50" || h.Month.Key != "2026-12" || h.Quarter.Key != "2026-Q4" || h.Year.Key != "2026" {
		t.Fatalf("unexpected horizon keys: %+v", h)
	}
	if math.Abs(h.Annualized30dActual-36500) > 1.0 {
		t.Fatalf("expected 30d annualized 36500, got %.2f", h.Annualized30dActual)
	}
}

func TestProjectPeriodMidYearLaunchUsesActiveOperatingDays(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, time.December, 10, 0, 0, 0, 0, loc) // 22 days remaining in 2026
	wYear, err := period.Resolve(period.GranularityYear, "2026", now, loc)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate launch on 2026-09-10 (91 days of constant $1000/day, empty Jan-Aug)
	var pts []DailyPoint
	start := time.Date(2026, time.September, 10, 0, 0, 0, 0, loc)
	for d := start; d.Before(now); d = d.AddDate(0, 0, 1) {
		pts = append(pts, DailyPoint{
			Date:        d.Format("2006-01-02"),
			Requests:    10000,
			TotalCost:   1000,
			ActualCost:  1000,
			AccountCost: 900,
		})
	}
	fc := ProjectPeriod(wYear, pts, pts, now)
	// Actual so far = 91 * 1000 = 91000, remaining = 22 days * 1000/day => ~113000 (not diluted by Jan-Aug)
	expected := 91000.0 + 22.0*1000.0
	if math.Abs(fc.ProjectedActualCost-expected) > 10.0 {
		t.Fatalf("expected active-day year projection ~%.2f, got %.2f", expected, fc.ProjectedActualCost)
	}
}
