package store

import (
	"math"
	"sort"
	"strings"
)

// finalizeUserSpendingResult computes population-level distribution metrics (avg, median, Top 1/5/10 share),
// filters by search query, sorts by req.SortBy, and truncates to req.Limit.
func finalizeUserSpendingResult(all []UserSpendingRow, req UserSpendingQuery) *UserSpendingResult {
	var summary UserSpendingSummary
	summary.ActiveUsers = len(all)

	// Sort copy by ActualCost DESC for population share & median calculations.
	byActual := make([]UserSpendingRow, len(all))
	copy(byActual, all)
	sort.Slice(byActual, func(i, j int) bool {
		if byActual[i].ActualCost != byActual[j].ActualCost {
			return byActual[i].ActualCost > byActual[j].ActualCost
		}
		return byActual[i].UserID < byActual[j].UserID
	})

	for _, row := range byActual {
		summary.Totals.Requests += row.Requests
		summary.Totals.InputTokens += row.InputTokens
		summary.Totals.OutputTokens += row.OutputTokens
		summary.Totals.CacheCreationTokens += row.CacheCreationTokens
		summary.Totals.CacheReadTokens += row.CacheReadTokens
		summary.Totals.TotalTokens += row.TotalTokens
		summary.Totals.TotalCost += row.TotalCost
		summary.Totals.ActualCost += row.ActualCost
		summary.Totals.AccountCost += row.AccountCost
	}

	if n := len(byActual); n > 0 {
		summary.AvgActualCost = summary.Totals.ActualCost / float64(n)
		if n%2 == 1 {
			summary.MedianActualCost = byActual[n/2].ActualCost
		} else {
			summary.MedianActualCost = (byActual[n/2-1].ActualCost + byActual[n/2].ActualCost) / 2.0
		}
		if summary.Totals.ActualCost > 0 {
			summary.Top1Share = byActual[0].ActualCost / summary.Totals.ActualCost
			var top5, top10 float64
			for i := 0; i < n && i < 10; i++ {
				if i < 5 {
					top5 += byActual[i].ActualCost
				}
				top10 += byActual[i].ActualCost
			}
			summary.Top5Share = top5 / summary.Totals.ActualCost
			summary.Top10Share = top10 / summary.Totals.ActualCost
		}
	}

	// Enrich share_actual_cost across the full active population before filtering/sorting.
	for i := range all {
		if summary.Totals.ActualCost > 0 {
			all[i].ShareActualCost = all[i].ActualCost / summary.Totals.ActualCost
		}
	}

	search := strings.ToLower(strings.TrimSpace(req.Search))
	filtered := make([]UserSpendingRow, 0, len(all))
	for _, row := range all {
		if search != "" {
			haystack := strings.ToLower(row.DisplayName + " " + row.Email + " " + row.Notes + " " + row.TopModel)
			if !strings.Contains(haystack, search) {
				continue
			}
		}
		filtered = append(filtered, row)
	}

	sort.Slice(filtered, func(i, j int) bool {
		switch strings.ToLower(strings.TrimSpace(req.SortBy)) {
		case "projected_actual_cost":
			if filtered[i].ProjectedActualCost != filtered[j].ProjectedActualCost {
				return filtered[i].ProjectedActualCost > filtered[j].ProjectedActualCost
			}
		case "account_cost":
			if filtered[i].AccountCost != filtered[j].AccountCost {
				return filtered[i].AccountCost > filtered[j].AccountCost
			}
		case "total_cost":
			if filtered[i].TotalCost != filtered[j].TotalCost {
				return filtered[i].TotalCost > filtered[j].TotalCost
			}
		case "total_tokens":
			if filtered[i].TotalTokens != filtered[j].TotalTokens {
				return filtered[i].TotalTokens > filtered[j].TotalTokens
			}
		case "requests":
			if filtered[i].Requests != filtered[j].Requests {
				return filtered[i].Requests > filtered[j].Requests
			}
		case "active_days":
			if filtered[i].ActiveDays != filtered[j].ActiveDays {
				return filtered[i].ActiveDays > filtered[j].ActiveDays
			}
		case "balance":
			if filtered[i].Balance != filtered[j].Balance {
				return filtered[i].Balance > filtered[j].Balance
			}
		}
		if filtered[i].ActualCost != filtered[j].ActualCost {
			return filtered[i].ActualCost > filtered[j].ActualCost
		}
		return filtered[i].UserID < filtered[j].UserID
	})

	totalCount := len(filtered)
	limit := req.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}

	return &UserSpendingResult{
		Summary:    summary,
		TotalCount: totalCount,
		Items:      filtered,
	}
}

func enrichUserRowDerived(row *UserSpendingRow, prevActual float64, req UserSpendingQuery) {
	row.TotalTokens = row.InputTokens + row.OutputTokens + row.CacheCreationTokens + row.CacheReadTokens
	denom := row.InputTokens + row.CacheCreationTokens + row.CacheReadTokens
	if denom > 0 {
		row.CacheHitRate = float64(row.CacheReadTokens) / float64(denom)
	}
	row.GrossMargin = row.ActualCost - row.AccountCost
	row.PrevActualCost = prevActual
	if prevActual > 0 {
		row.HasPrev = true
		pct := (row.ActualCost - prevActual) / prevActual
		if !math.IsNaN(pct) && !math.IsInf(pct, 0) {
			row.MoMPct = pct
		}
	}
	if req.IsCurrent {
		ratio := math.Max(req.ProgressRatio, 0.05)
		row.ProjectedActualCost = row.ActualCost / ratio
	} else {
		row.ProjectedActualCost = row.ActualCost
	}
}
