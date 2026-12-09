package period

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Granularity represents a supported reporting period granularity.
type Granularity string

const (
	GranularityWeek    Granularity = "week"
	GranularityMonth   Granularity = "month"
	GranularityQuarter Granularity = "quarter"
	GranularityYear    Granularity = "year"
)

// ParseGranularity validates and normalizes a granularity string.
func ParseGranularity(raw string) (Granularity, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "month":
		return GranularityMonth, nil
	case "week":
		return GranularityWeek, nil
	case "quarter":
		return GranularityQuarter, nil
	case "year":
		return GranularityYear, nil
	default:
		return "", fmt.Errorf("invalid period %q: must be week, month, quarter, or year", raw)
	}
}

// Window describes a resolved reporting period with localized boundaries.
type Window struct {
	Granularity     Granularity `json:"granularity"`
	Key             string      `json:"key"`
	Label           string      `json:"label"`
	Start           time.Time   `json:"start"`
	End             time.Time   `json:"end"`
	StartDate       string      `json:"start_date"`
	EndDate         string      `json:"end_date"`
	TotalDays       int         `json:"total_days"`
	ElapsedDays     float64     `json:"elapsed_days"`
	ElapsedFullDays int         `json:"elapsed_full_days"`
	IsCurrent       bool        `json:"is_current"`
	IsFuture        bool        `json:"is_future"`
	ProgressRatio   float64     `json:"progress_ratio"`
}

// Option is a selectable period item for UI navigation.
type Option struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	IsCurrent bool   `json:"is_current"`
}

// Resolve resolves a granularity and optional period key into a localized Window.
// An empty key resolves to the period containing now.
func Resolve(granularity Granularity, key string, now time.Time, loc *time.Location) (Window, error) {
	if loc == nil {
		loc = time.UTC
	}
	nowLocal := now.In(loc)
	key = strings.TrimSpace(key)

	var start, end time.Time
	var resolvedKey, label string

	switch granularity {
	case GranularityWeek:
		if key == "" {
			start = startOfISOWeek(nowLocal, loc)
		} else {
			y, w, err := parseWeekKey(key)
			if err != nil {
				return Window{}, err
			}
			start, err = isoWeekStart(y, w, loc)
			if err != nil {
				return Window{}, err
			}
		}
		end = start.AddDate(0, 0, 7)
		isoYear, isoWeek := start.ISOWeek()
		resolvedKey = fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
		endDisplay := end.AddDate(0, 0, -1)
		label = fmt.Sprintf("%04d年 第%02d周 (%s–%s)", isoYear, isoWeek, start.Format("01/02"), endDisplay.Format("01/02"))

	case GranularityMonth:
		var y int
		var m time.Month
		if key == "" {
			y, m, _ = nowLocal.Date()
		} else {
			var err error
			y, m, err = parseMonthKey(key)
			if err != nil {
				return Window{}, err
			}
		}
		start = time.Date(y, m, 1, 0, 0, 0, 0, loc)
		end = start.AddDate(0, 1, 0)
		resolvedKey = fmt.Sprintf("%04d-%02d", y, int(m))
		label = fmt.Sprintf("%04d年%02d月", y, int(m))

	case GranularityQuarter:
		var y, q int
		if key == "" {
			var m time.Month
			y, m, _ = nowLocal.Date()
			q = (int(m)-1)/3 + 1
		} else {
			var err error
			y, q, err = parseQuarterKey(key)
			if err != nil {
				return Window{}, err
			}
		}
		startMonth := time.Month((q-1)*3 + 1)
		start = time.Date(y, startMonth, 1, 0, 0, 0, 0, loc)
		end = start.AddDate(0, 3, 0)
		resolvedKey = fmt.Sprintf("%04d-Q%d", y, q)
		label = fmt.Sprintf("%04d年 Q%d", y, q)

	case GranularityYear:
		var y int
		if key == "" {
			y = nowLocal.Year()
		} else {
			var err error
			y, err = parseYearKey(key)
			if err != nil {
				return Window{}, err
			}
		}
		start = time.Date(y, time.January, 1, 0, 0, 0, 0, loc)
		end = time.Date(y+1, time.January, 1, 0, 0, 0, 0, loc)
		resolvedKey = fmt.Sprintf("%04d", y)
		label = fmt.Sprintf("%04d年", y)

	default:
		return Window{}, fmt.Errorf("unsupported granularity %q", granularity)
	}

	return buildWindow(granularity, resolvedKey, label, start, end, nowLocal), nil
}

func buildWindow(g Granularity, key, label string, start, end, nowLocal time.Time) Window {
	totalDays := calendarDaysBetween(start, end)
	endDisplay := end.AddDate(0, 0, -1)

	var elapsedDays float64
	var elapsedFullDays int
	var isCurrent, isFuture bool

	switch {
	case nowLocal.Before(start):
		isFuture = true
		elapsedDays = 0
		elapsedFullDays = 0
	case !nowLocal.Before(end):
		elapsedDays = float64(totalDays)
		elapsedFullDays = totalDays
	default:
		isCurrent = true
		elapsedDays = nowLocal.Sub(start).Hours() / 24.0
		if elapsedDays < 0 {
			elapsedDays = 0
		}
		if elapsedDays > float64(totalDays) {
			elapsedDays = float64(totalDays)
		}
		todayStart := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, start.Location())
		elapsedFullDays = calendarDaysBetween(start, todayStart) + 1
		if elapsedFullDays < 0 {
			elapsedFullDays = 0
		}
		if elapsedFullDays > totalDays {
			elapsedFullDays = totalDays
		}
	}

	progress := 0.0
	if totalDays > 0 {
		progress = math.Min(1.0, math.Max(0.0, elapsedDays/float64(totalDays)))
	}

	return Window{
		Granularity:     g,
		Key:             key,
		Label:           label,
		Start:           start,
		End:             end,
		StartDate:       start.Format("2006-01-02"),
		EndDate:         endDisplay.Format("2006-01-02"),
		TotalDays:       totalDays,
		ElapsedDays:     elapsedDays,
		ElapsedFullDays: elapsedFullDays,
		IsCurrent:       isCurrent,
		IsFuture:        isFuture,
		ProgressRatio:   progress,
	}
}

// Previous returns the immediately preceding period of the same granularity.
func Previous(w Window, now time.Time) Window {
	loc := w.Start.Location()
	nowLocal := now.In(loc)
	var prevStart time.Time
	switch w.Granularity {
	case GranularityWeek:
		prevStart = w.Start.AddDate(0, 0, -7)
	case GranularityMonth:
		prevStart = w.Start.AddDate(0, -1, 0)
	case GranularityQuarter:
		prevStart = w.Start.AddDate(0, -3, 0)
	case GranularityYear:
		prevStart = w.Start.AddDate(-1, 0, 0)
	}
	prev, _ := Resolve(w.Granularity, keyForStart(w.Granularity, prevStart), nowLocal, loc)
	return prev
}

// Next returns the immediately following period of the same granularity.
func Next(w Window, now time.Time) Window {
	loc := w.Start.Location()
	nowLocal := now.In(loc)
	nextStart := w.End
	next, _ := Resolve(w.Granularity, keyForStart(w.Granularity, nextStart), nowLocal, loc)
	return next
}

// YearAgo returns the aligned period from one year earlier.
func YearAgo(w Window, now time.Time) Window {
	loc := w.Start.Location()
	nowLocal := now.In(loc)
	var agoStart time.Time
	switch w.Granularity {
	case GranularityWeek:
		// 52 weeks = 364 days preserves Monday-to-Sunday alignment and handles W53 safely.
		agoStart = w.Start.AddDate(0, 0, -364)
	case GranularityMonth, GranularityQuarter, GranularityYear:
		agoStart = w.Start.AddDate(-1, 0, 0)
	}
	ago, _ := Resolve(w.Granularity, keyForStart(w.Granularity, agoStart), nowLocal, loc)
	return ago
}

// SamePaceEnd returns the comparison cutoff timestamp in ref when comparing against current.
// When current is completed (not IsCurrent), ref.End is returned.
func SamePaceEnd(ref Window, current Window) time.Time {
	if !current.IsCurrent {
		return ref.End
	}
	elapsed := time.Duration(current.ElapsedDays * float64(24*time.Hour))
	cutoff := ref.Start.Add(elapsed)
	if cutoff.After(ref.End) {
		return ref.End
	}
	if cutoff.Before(ref.Start) {
		return ref.Start
	}
	return cutoff
}

// RecentHistory returns up to count chronological windows ending at w (inclusive).
func RecentHistory(w Window, count int, now time.Time) []Window {
	if count <= 0 {
		return nil
	}
	list := make([]Window, count)
	cur := w
	for i := count - 1; i >= 0; i-- {
		list[i] = cur
		if i > 0 {
			cur = Previous(cur, now)
		}
	}
	return list
}

// ListKeys generates selectable period options covering [minDate, maxDate] (newest first).
func ListKeys(g Granularity, minDate, maxDate, now time.Time, loc *time.Location) []Option {
	if loc == nil {
		loc = time.UTC
	}
	nowLocal := now.In(loc)
	if minDate.IsZero() {
		minDate = nowLocal
	}
	if maxDate.IsZero() || maxDate.Before(nowLocal) {
		maxDate = nowLocal
	}
	minLocal := minDate.In(loc)
	maxLocal := maxDate.In(loc)

	firstWin, err := Resolve(g, keyForStart(g, startForTime(g, minLocal, loc)), nowLocal, loc)
	if err != nil {
		return nil
	}
	lastWin, err := Resolve(g, keyForStart(g, startForTime(g, maxLocal, loc)), nowLocal, loc)
	if err != nil {
		return nil
	}

	var opts []Option
	cur := lastWin
	for guard := 0; guard < 500; guard++ {
		opts = append(opts, Option{
			Key:       cur.Key,
			Label:     cur.Label,
			StartDate: cur.StartDate,
			EndDate:   cur.EndDate,
			IsCurrent: cur.IsCurrent,
		})
		if cur.Start.Equal(firstWin.Start) || cur.Start.Before(firstWin.Start) {
			break
		}
		cur = Previous(cur, nowLocal)
	}
	return opts
}

func startForTime(g Granularity, t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	switch g {
	case GranularityWeek:
		return startOfISOWeek(t, loc)
	case GranularityMonth:
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	case GranularityQuarter:
		qMonth := time.Month(((int(t.Month())-1)/3)*3 + 1)
		return time.Date(t.Year(), qMonth, 1, 0, 0, 0, 0, loc)
	case GranularityYear:
		return time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, loc)
	default:
		return t
	}
}

func keyForStart(g Granularity, start time.Time) string {
	switch g {
	case GranularityWeek:
		y, w := start.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	case GranularityMonth:
		return fmt.Sprintf("%04d-%02d", start.Year(), int(start.Month()))
	case GranularityQuarter:
		q := (int(start.Month())-1)/3 + 1
		return fmt.Sprintf("%04d-Q%d", start.Year(), q)
	case GranularityYear:
		return fmt.Sprintf("%04d", start.Year())
	default:
		return ""
	}
}

func startOfISOWeek(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	return d.AddDate(0, 0, -(wd - 1))
}

func isoWeekStart(year, week int, loc *time.Location) (time.Time, error) {
	if year < 1970 || year > 2100 || week < 1 || week > 53 {
		return time.Time{}, fmt.Errorf("invalid ISO week %04d-W%02d", year, week)
	}
	// Jan 4 is guaranteed to be in ISO week 1 of year.
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, loc)
	week1Mon := startOfISOWeek(jan4, loc)
	target := week1Mon.AddDate(0, 0, (week-1)*7)
	gotY, gotW := target.ISOWeek()
	if gotY != year || gotW != week {
		return time.Time{}, fmt.Errorf("ISO week %04d-W%02d does not exist", year, week)
	}
	return target, nil
}

func parseWeekKey(key string) (int, int, error) {
	parts := strings.Split(strings.ToUpper(key), "-W")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid week key %q (expected YYYY-Www)", key)
	}
	y, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid week year in %q: %w", key, err)
	}
	w, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid week number in %q: %w", key, err)
	}
	return y, w, nil
}

func parseMonthKey(key string) (int, time.Month, error) {
	parts := strings.Split(key, "-")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid month key %q (expected YYYY-MM)", key)
	}
	y, err := strconv.Atoi(parts[0])
	if err != nil || y < 1970 || y > 2100 {
		return 0, 0, fmt.Errorf("invalid year in month key %q", key)
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 1 || m > 12 {
		return 0, 0, fmt.Errorf("invalid month in key %q", key)
	}
	return y, time.Month(m), nil
}

func parseQuarterKey(key string) (int, int, error) {
	parts := strings.Split(strings.ToUpper(key), "-Q")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid quarter key %q (expected YYYY-Q[1-4])", key)
	}
	y, err := strconv.Atoi(parts[0])
	if err != nil || y < 1970 || y > 2100 {
		return 0, 0, fmt.Errorf("invalid year in quarter key %q", key)
	}
	q, err := strconv.Atoi(parts[1])
	if err != nil || q < 1 || q > 4 {
		return 0, 0, fmt.Errorf("invalid quarter in key %q", key)
	}
	return y, q, nil
}

func parseYearKey(key string) (int, error) {
	y, err := strconv.Atoi(key)
	if err != nil || y < 1970 || y > 2100 {
		return 0, fmt.Errorf("invalid year key %q (expected YYYY)", key)
	}
	return y, nil
}

func calendarDaysBetween(start, end time.Time) int {
	s := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	e := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	return int(math.Round(e.Sub(s).Hours() / 24.0))
}
