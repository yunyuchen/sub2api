package period

import (
	"testing"
	"time"
)

func TestResolvePeriodsAndBoundaries(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load tz: %v", err)
	}
	now := time.Date(2026, time.December, 9, 13, 30, 0, 0, loc) // Wednesday

	wWeek, err := Resolve(GranularityWeek, "", now, loc)
	if err != nil {
		t.Fatalf("resolve current week: %v", err)
	}
	if wWeek.Key != "2026-W50" || wWeek.StartDate != "2026-12-07" || wWeek.EndDate != "2026-12-13" || wWeek.TotalDays != 7 || !wWeek.IsCurrent {
		t.Fatalf("unexpected week window: %+v", wWeek)
	}

	wMonth, err := Resolve(GranularityMonth, "2024-02", now, loc)
	if err != nil {
		t.Fatalf("resolve leap feb: %v", err)
	}
	if wMonth.TotalDays != 29 || wMonth.EndDate != "2024-02-29" || wMonth.IsCurrent {
		t.Fatalf("unexpected leap month window: %+v", wMonth)
	}

	wQuarter, err := Resolve(GranularityQuarter, "", now, loc)
	if err != nil {
		t.Fatalf("resolve quarter: %v", err)
	}
	if wQuarter.Key != "2026-Q4" || wQuarter.StartDate != "2026-10-01" || wQuarter.EndDate != "2026-12-31" || wQuarter.TotalDays != 92 {
		t.Fatalf("unexpected quarter window: %+v", wQuarter)
	}

	wYear, err := Resolve(GranularityYear, "", now, loc)
	if err != nil {
		t.Fatalf("resolve year: %v", err)
	}
	if wYear.Key != "2026" || wYear.StartDate != "2026-01-01" || wYear.EndDate != "2026-12-31" || wYear.TotalDays != 365 {
		t.Fatalf("unexpected year window: %+v", wYear)
	}

	// ISO week year wrap: 2026-01-01 (Thursday) is ISO 2026-W01 starting 2025-12-29
	wWrap, err := Resolve(GranularityWeek, "2026-W01", now, loc)
	if err != nil {
		t.Fatalf("resolve iso wrap week: %v", err)
	}
	if wWrap.StartDate != "2025-12-29" || wWrap.EndDate != "2026-01-04" {
		t.Fatalf("unexpected iso wrap week: %+v", wWrap)
	}

	// 2026 starts and ends on Thursday, so 2026-W53 exists (2026-12-28..2027-01-03)
	w53, err := Resolve(GranularityWeek, "2026-W53", now, loc)
	if err != nil || w53.StartDate != "2026-12-28" || w53.EndDate != "2027-01-03" {
		t.Fatalf("unexpected 2026-W53: err=%v win=%+v", err, w53)
	}

	// Invalid ISO week 53 for 2025 (2025 has only 52 ISO weeks)
	if _, err := Resolve(GranularityWeek, "2025-W53", now, loc); err == nil {
		t.Fatalf("expected error for non-existent 2025-W53")
	}
}

func TestSamePaceAndYearAgo(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, loc)
	cur, err := Resolve(GranularityMonth, "2026-12", now, loc)
	if err != nil {
		t.Fatal(err)
	}
	prev := Previous(cur, now)
	if prev.Key != "2026-11" {
		t.Fatalf("expected 2026-11, got %s", prev.Key)
	}
	cutoff := SamePaceEnd(prev, cur)
	if cutoff.Format("2006-01-02 15:04") != "2026-11-09 12:00" {
		t.Fatalf("unexpected same-pace cutoff: %s", cutoff.Format("2006-01-02 15:04"))
	}
	yoy := YearAgo(cur, now)
	if yoy.Key != "2025-12" {
		t.Fatalf("expected 2025-12, got %s", yoy.Key)
	}
}
