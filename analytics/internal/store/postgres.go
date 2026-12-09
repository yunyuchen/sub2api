package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"spool-analytics/internal/forecast"
)

// PostgresRepository executes read-only analytics queries against sub2api PostgreSQL.
type PostgresRepository struct {
	db *sql.DB
}

// NewPostgresRepository opens a small read-only-enforced connection pool to PostgreSQL.
func NewPostgresRepository(ctx context.Context, dsn string) (*PostgresRepository, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(6)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(15 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresRepository{db: db}, nil
}

func (r *PostgresRepository) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

func (r *PostgresRepository) withReadOnlyTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SET LOCAL statement_timeout = '15s'"); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *PostgresRepository) Health(ctx context.Context) error {
	return r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		var one int
		return tx.QueryRowContext(ctx, "SELECT 1").Scan(&one)
	})
}

func (r *PostgresRepository) GetMeta(ctx context.Context, loc *time.Location) (*MetaInfo, error) {
	meta := &MetaInfo{
		Mode:     "postgres",
		Timezone: loc.String(),
	}
	err := r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		var minD, maxD sql.NullTime
		if err := tx.QueryRowContext(ctx, `
			SELECT MIN(bucket_date), MAX(bucket_date)
			FROM usage_dashboard_daily
		`).Scan(&minD, &maxD); err != nil {
			return err
		}
		if minD.Valid {
			meta.MinDate = minD.Time.Format("2006-01-02")
		}
		if maxD.Valid {
			meta.MaxDate = maxD.Time.Format("2006-01-02")
		}

		var watermark sql.NullTime
		if err := tx.QueryRowContext(ctx, `
			SELECT last_aggregated_at FROM usage_dashboard_aggregation_watermark WHERE id = 1
		`).Scan(&watermark); err != nil && err != sql.ErrNoRows {
			return err
		}
		if watermark.Valid {
			meta.LastAggregatedAt = watermark.Time.In(loc)
		}

		if err := tx.QueryRowContext(ctx, `
			SELECT
				(SELECT COUNT(*) FROM users WHERE deleted_at IS NULL),
				(SELECT COUNT(*) FROM accounts WHERE deleted_at IS NULL),
				(SELECT COUNT(*) FROM groups WHERE deleted_at IS NULL),
				(SELECT COUNT(*) FROM channels)
		`).Scan(&meta.ActiveUsersCount, &meta.AccountsCount, &meta.GroupsCount, &meta.ChannelsCount); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return meta, nil
}

func (r *PostgresRepository) GetDailySeries(ctx context.Context, startDate, endDateExclusive string) ([]forecast.DailyPoint, error) {
	var rowsOut []forecast.DailyPoint
	err := r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT
				TO_CHAR(bucket_date, 'YYYY-MM-DD') AS bucket_date,
				total_requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				total_cost::float8,
				actual_cost::float8,
				account_cost::float8,
				active_users,
				CASE WHEN total_requests > 0 THEN (total_duration_ms::float8 / total_requests) ELSE 0 END AS avg_duration_ms
			FROM usage_dashboard_daily
			WHERE bucket_date >= $1::date AND bucket_date < $2::date
			ORDER BY bucket_date ASC
		`, startDate, endDateExclusive)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var p forecast.DailyPoint
			if err := rows.Scan(
				&p.Date,
				&p.Requests,
				&p.InputTokens,
				&p.OutputTokens,
				&p.CacheCreationTokens,
				&p.CacheReadTokens,
				&p.TotalCost,
				&p.ActualCost,
				&p.AccountCost,
				&p.ActiveUsers,
				&p.AvgDurationMs,
			); err != nil {
				return err
			}
			p.TotalTokens = p.InputTokens + p.OutputTokens + p.CacheCreationTokens + p.CacheReadTokens
			rowsOut = append(rowsOut, p)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return rowsOut, nil
}

func (r *PostgresRepository) GetDistinctActiveUsers(ctx context.Context, startDate, endDateExclusive string) (int64, error) {
	var count int64
	err := r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT user_id)
			FROM usage_dashboard_daily_users
			WHERE bucket_date >= $1::date AND bucket_date < $2::date
		`, startDate, endDateExclusive).Scan(&count)
	})
	return count, err
}

func (r *PostgresRepository) GetRangeSummary(ctx context.Context, start, end time.Time, loc *time.Location) (*RangeSummary, error) {
	if !end.After(start) {
		return &RangeSummary{}, nil
	}
	// Fast path 1: full-day aligned queries read from pre-aggregated daily rollups.
	sLoc := start.In(loc)
	eLoc := end.In(loc)
	if isMidnight(sLoc) && isMidnight(eLoc) {
		return r.getRangeSummaryFromDaily(ctx, sLoc.Format("2006-01-02"), eLoc.Format("2006-01-02"))
	}

	// Fast path 2: sub-day same-pace queries read from pre-aggregated hourly rollups (<10ms vs full usage_logs scan).
	var out RangeSummary
	err := r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		var totalDurMs int64
		if err := tx.QueryRowContext(ctx, `
			SELECT
				COALESCE(SUM(total_requests), 0),
				COALESCE(SUM(input_tokens), 0),
				COALESCE(SUM(output_tokens), 0),
				COALESCE(SUM(cache_creation_tokens), 0),
				COALESCE(SUM(cache_read_tokens), 0),
				COALESCE(SUM(total_cost), 0)::float8,
				COALESCE(SUM(actual_cost), 0)::float8,
				COALESCE(SUM(account_cost), 0)::float8,
				COALESCE(SUM(total_duration_ms), 0)
			FROM usage_dashboard_hourly
			WHERE bucket_start >= $1 AND bucket_start < $2
		`, start, end).Scan(
			&out.Requests,
			&out.InputTokens,
			&out.OutputTokens,
			&out.CacheCreationTokens,
			&out.CacheReadTokens,
			&out.TotalCost,
			&out.ActualCost,
			&out.AccountCost,
			&totalDurMs,
		); err != nil {
			return err
		}
		if out.Requests > 0 {
			out.AvgDurationMs = float64(totalDurMs) / float64(out.Requests)
		}
		return tx.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT user_id)
			FROM usage_dashboard_hourly_users
			WHERE bucket_start >= $1 AND bucket_start < $2
		`, start, end).Scan(&out.ActiveUsers)
	})
	if err != nil {
		return nil, err
	}
	out.TotalTokens = out.InputTokens + out.OutputTokens + out.CacheCreationTokens + out.CacheReadTokens
	return &out, nil
}

func (r *PostgresRepository) getRangeSummaryFromDaily(ctx context.Context, startDate, endDateExclusive string) (*RangeSummary, error) {
	var out RangeSummary
	err := r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		var totalDurMs int64
		if err := tx.QueryRowContext(ctx, `
			SELECT
				COALESCE(SUM(total_requests), 0),
				COALESCE(SUM(input_tokens), 0),
				COALESCE(SUM(output_tokens), 0),
				COALESCE(SUM(cache_creation_tokens), 0),
				COALESCE(SUM(cache_read_tokens), 0),
				COALESCE(SUM(total_cost), 0)::float8,
				COALESCE(SUM(actual_cost), 0)::float8,
				COALESCE(SUM(account_cost), 0)::float8,
				COALESCE(SUM(total_duration_ms), 0)
			FROM usage_dashboard_daily
			WHERE bucket_date >= $1::date AND bucket_date < $2::date
		`, startDate, endDateExclusive).Scan(
			&out.Requests,
			&out.InputTokens,
			&out.OutputTokens,
			&out.CacheCreationTokens,
			&out.CacheReadTokens,
			&out.TotalCost,
			&out.ActualCost,
			&out.AccountCost,
			&totalDurMs,
		); err != nil {
			return err
		}
		if out.Requests > 0 {
			out.AvgDurationMs = float64(totalDurMs) / float64(out.Requests)
		}
		return tx.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT user_id)
			FROM usage_dashboard_daily_users
			WHERE bucket_date >= $1::date AND bucket_date < $2::date
		`, startDate, endDateExclusive).Scan(&out.ActiveUsers)
	})
	if err != nil {
		return nil, err
	}
	out.TotalTokens = out.InputTokens + out.OutputTokens + out.CacheCreationTokens + out.CacheReadTokens
	return &out, nil
}

func (r *PostgresRepository) GetCostComponents(ctx context.Context, start, end time.Time) (*CostComponents, error) {
	var out CostComponents
	err := r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `
			SELECT
				COALESCE(SUM(input_cost), 0)::float8,
				COALESCE(SUM(output_cost), 0)::float8,
				COALESCE(SUM(cache_creation_cost), 0)::float8,
				COALESCE(SUM(cache_read_cost), 0)::float8,
				COALESCE(SUM(total_cost), 0)::float8,
				COALESCE(SUM(actual_cost), 0)::float8,
				COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1.0)), 0)::float8,
				COALESCE(SUM(CASE WHEN billing_type = 0 THEN actual_cost ELSE 0 END), 0)::float8,
				COUNT(*) FILTER (WHERE billing_type = 0),
				COALESCE(SUM(CASE WHEN billing_type = 1 THEN actual_cost ELSE 0 END), 0)::float8,
				COUNT(*) FILTER (WHERE billing_type = 1)
			FROM usage_logs
			WHERE created_at >= $1 AND created_at < $2
		`, start, end).Scan(
			&out.InputCost,
			&out.OutputCost,
			&out.CacheCreationCost,
			&out.CacheReadCost,
			&out.TotalCost,
			&out.ActualCost,
			&out.AccountCost,
			&out.BalanceActualCost,
			&out.BalanceRequests,
			&out.SubActualCost,
			&out.SubRequests,
		)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *PostgresRepository) GetDimensionBreakdown(ctx context.Context, req BreakdownQuery) (*BreakdownResult, error) {
	dim := req.Dimension
	if dim == "" {
		dim = DimModel
	}
	modelSource := strings.ToLower(strings.TrimSpace(req.ModelSource))
	if modelSource != "upstream" {
		modelSource = "requested"
	}

	var keyExpr, nameExpr, metaExpr, joinClause string
	switch dim {
	case DimModel:
		if modelSource == "upstream" {
			keyExpr = "COALESCE(NULLIF(TRIM(ul.upstream_model), ''), ul.model)"
		} else {
			keyExpr = "COALESCE(NULLIF(TRIM(ul.requested_model), ''), ul.model)"
		}
		nameExpr = keyExpr
		metaExpr = "''"
	case DimGroup:
		keyExpr = "COALESCE(ul.group_id, 0)::text"
		nameExpr = "COALESCE(NULLIF(TRIM(g.name), ''), CASE WHEN ul.group_id IS NULL THEN '未分组' ELSE '分组 #' || ul.group_id::text END)"
		metaExpr = "COALESCE(g.platform, '')"
		joinClause = "LEFT JOIN groups g ON g.id = ul.group_id"
	case DimChannel:
		keyExpr = "COALESCE(ul.channel_id, cg.channel_id, 0)::text"
		nameExpr = "COALESCE(NULLIF(TRIM(c.name), ''), '默认/未关联渠道')"
		metaExpr = "COALESCE(c.status, '')"
		joinClause = "LEFT JOIN channel_groups cg ON cg.group_id = ul.group_id LEFT JOIN channels c ON c.id = COALESCE(ul.channel_id, cg.channel_id)"
	case DimAccount:
		keyExpr = "ul.account_id::text"
		nameExpr = "COALESCE(NULLIF(TRIM(a.name), ''), '账号 #' || ul.account_id::text)"
		metaExpr = "TRIM(BOTH ' · ' FROM CONCAT_WS(' · ', NULLIF(a.platform, ''), NULLIF(a.type, '')))"
		joinClause = "LEFT JOIN accounts a ON a.id = ul.account_id"
	case DimUser:
		keyExpr = "ul.user_id::text"
		nameExpr = "COALESCE(NULLIF(TRIM(u.username), ''), NULLIF(TRIM(u.email), ''), '用户 #' || ul.user_id::text)"
		metaExpr = "TRIM(BOTH ' · ' FROM CONCAT_WS(' · ', NULLIF(TRIM(u.notes), ''), NULLIF(TRIM(u.email), '')))"
		joinClause = "LEFT JOIN users u ON u.id = ul.user_id"
	default:
		return nil, fmt.Errorf("unsupported breakdown dimension %q", dim)
	}

	orderBy := "actual_cost DESC, total_tokens DESC"
	switch strings.ToLower(strings.TrimSpace(req.SortBy)) {
	case "account_cost":
		orderBy = "account_cost DESC, actual_cost DESC"
	case "total_cost":
		orderBy = "total_cost DESC, actual_cost DESC"
	case "total_tokens":
		orderBy = "total_tokens DESC, actual_cost DESC"
	case "requests":
		orderBy = "requests DESC, actual_cost DESC"
	}

	search := strings.TrimSpace(req.Search)
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	whereExtra := ""
	args := []any{req.Start, req.End}
	if search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		whereExtra = fmt.Sprintf(" AND (LOWER(%s) LIKE $%d OR LOWER(%s) LIKE $%d)", nameExpr, len(args), metaExpr, len(args))
	}

	query := fmt.Sprintf(`
		WITH grouped AS (
			SELECT
				%s AS dim_key,
				%s AS dim_name,
				%s AS dim_meta,
				COUNT(*) AS requests,
				COALESCE(SUM(ul.input_tokens), 0) AS input_tokens,
				COALESCE(SUM(ul.output_tokens), 0) AS output_tokens,
				COALESCE(SUM(ul.cache_creation_tokens), 0) AS cache_creation_tokens,
				COALESCE(SUM(ul.cache_read_tokens), 0) AS cache_read_tokens,
				COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) AS total_tokens,
				COALESCE(SUM(ul.total_cost), 0)::float8 AS total_cost,
				COALESCE(SUM(ul.actual_cost), 0)::float8 AS actual_cost,
				COALESCE(SUM(COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1.0)), 0)::float8 AS account_cost,
				COALESCE(AVG(COALESCE(ul.duration_ms, 0)), 0)::float8 AS avg_duration_ms
			FROM usage_logs ul
			%s
			WHERE ul.created_at >= $1 AND ul.created_at < $2 %s
			GROUP BY 1, 2, 3
		)
		SELECT
			dim_key, dim_name, dim_meta,
			requests, input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, total_tokens,
			total_cost, actual_cost, account_cost, avg_duration_ms
		FROM grouped
		ORDER BY %s
	`, keyExpr, nameExpr, metaExpr, joinClause, whereExtra, orderBy)

	res := &BreakdownResult{
		Dimension: dim,
		Items:     make([]BreakdownRow, 0),
	}
	if dim == DimModel {
		res.ModelSource = modelSource
	}

	err := r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		var all []BreakdownRow
		for rows.Next() {
			var row BreakdownRow
			if err := rows.Scan(
				&row.Key,
				&row.Name,
				&row.Meta,
				&row.Requests,
				&row.InputTokens,
				&row.OutputTokens,
				&row.CacheCreationTokens,
				&row.CacheReadTokens,
				&row.TotalTokens,
				&row.TotalCost,
				&row.ActualCost,
				&row.AccountCost,
				&row.AvgDurationMs,
			); err != nil {
				return err
			}
			denom := row.InputTokens + row.CacheCreationTokens + row.CacheReadTokens
			if denom > 0 {
				row.CacheHitRate = float64(row.CacheReadTokens) / float64(denom)
			}
			res.Totals.Requests += row.Requests
			res.Totals.InputTokens += row.InputTokens
			res.Totals.OutputTokens += row.OutputTokens
			res.Totals.CacheCreationTokens += row.CacheCreationTokens
			res.Totals.CacheReadTokens += row.CacheReadTokens
			res.Totals.TotalTokens += row.TotalTokens
			res.Totals.TotalCost += row.TotalCost
			res.Totals.ActualCost += row.ActualCost
			res.Totals.AccountCost += row.AccountCost
			all = append(all, row)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		res.TotalCount = len(all)
		for i := range all {
			if res.Totals.ActualCost > 0 {
				all[i].ShareActualCost = all[i].ActualCost / res.Totals.ActualCost
			}
		}
		if len(all) > limit {
			all = all[:limit]
		}
		res.Items = all
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (r *PostgresRepository) GetUserSpending(ctx context.Context, req UserSpendingQuery) (*UserSpendingResult, error) {
	tzName := strings.TrimSpace(req.Timezone)
	if tzName == "" {
		tzName = "Asia/Shanghai"
	}

	var all []UserSpendingRow
	topModels := make(map[int64]string)
	prevCosts := make(map[int64]float64)

	err := r.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT
				ul.user_id,
				COALESCE(NULLIF(TRIM(u.username), ''), NULLIF(TRIM(u.email), ''), '用户 #' || ul.user_id::text) AS display_name,
				COALESCE(u.email, '') AS email,
				COALESCE(u.notes, '') AS notes,
				CASE WHEN u.deleted_at IS NOT NULL THEN 'deleted' ELSE COALESCE(u.status, 'unknown') END AS status,
				COALESCE(u.balance, 0)::float8 AS balance,
				COUNT(*) AS requests,
				COALESCE(SUM(ul.input_tokens), 0) AS input_tokens,
				COALESCE(SUM(ul.output_tokens), 0) AS output_tokens,
				COALESCE(SUM(ul.cache_creation_tokens), 0) AS cache_creation_tokens,
				COALESCE(SUM(ul.cache_read_tokens), 0) AS cache_read_tokens,
				COALESCE(SUM(ul.total_cost), 0)::float8 AS total_cost,
				COALESCE(SUM(ul.actual_cost), 0)::float8 AS actual_cost,
				COALESCE(SUM(COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1.0)), 0)::float8 AS account_cost,
				COALESCE(SUM(CASE WHEN ul.billing_type = 0 THEN ul.actual_cost ELSE 0 END), 0)::float8 AS balance_actual_cost,
				COALESCE(SUM(CASE WHEN ul.billing_type = 1 THEN ul.actual_cost ELSE 0 END), 0)::float8 AS sub_actual_cost,
				COUNT(DISTINCT (ul.created_at AT TIME ZONE $3)::date)::int AS active_days,
				COALESCE(AVG(COALESCE(ul.duration_ms, 0)), 0)::float8 AS avg_duration_ms
			FROM usage_logs ul
			LEFT JOIN users u ON u.id = ul.user_id
			WHERE ul.created_at >= $1 AND ul.created_at < $2
			GROUP BY ul.user_id, u.username, u.email, u.notes, u.deleted_at, u.status, u.balance
		`, req.Start, req.End, tzName)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var row UserSpendingRow
			if err := rows.Scan(
				&row.UserID,
				&row.DisplayName,
				&row.Email,
				&row.Notes,
				&row.Status,
				&row.Balance,
				&row.Requests,
				&row.InputTokens,
				&row.OutputTokens,
				&row.CacheCreationTokens,
				&row.CacheReadTokens,
				&row.TotalCost,
				&row.ActualCost,
				&row.AccountCost,
				&row.BalanceActualCost,
				&row.SubActualCost,
				&row.ActiveDays,
				&row.AvgDurationMs,
			); err != nil {
				return err
			}
			all = append(all, row)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		// Query per-user top model in the same [Start, End) range.
		tmRows, err := tx.QueryContext(ctx, `
			SELECT DISTINCT ON (user_id) user_id, model_name
			FROM (
				SELECT
					user_id,
					COALESCE(NULLIF(TRIM(requested_model), ''), model) AS model_name,
					COALESCE(SUM(actual_cost), 0) AS cost
				FROM usage_logs
				WHERE created_at >= $1 AND created_at < $2
				GROUP BY 1, 2
			) t
			ORDER BY user_id, cost DESC, model_name ASC
		`, req.Start, req.End)
		if err != nil {
			return err
		}
		defer tmRows.Close()
		for tmRows.Next() {
			var uid int64
			var modelName string
			if err := tmRows.Scan(&uid, &modelName); err != nil {
				return err
			}
			topModels[uid] = modelName
		}
		if err := tmRows.Err(); err != nil {
			return err
		}

		// Query previous same-pace actual cost for MoM per user.
		if req.PrevEnd.After(req.PrevStart) {
			prevRows, err := tx.QueryContext(ctx, `
				SELECT user_id, COALESCE(SUM(actual_cost), 0)::float8
				FROM usage_logs
				WHERE created_at >= $1 AND created_at < $2
				GROUP BY user_id
			`, req.PrevStart, req.PrevEnd)
			if err != nil {
				return err
			}
			defer prevRows.Close()
			for prevRows.Next() {
				var uid int64
				var prevCost float64
				if err := prevRows.Scan(&uid, &prevCost); err != nil {
					return err
				}
				prevCosts[uid] = prevCost
			}
			if err := prevRows.Err(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for i := range all {
		all[i].TopModel = topModels[all[i].UserID]
		enrichUserRowDerived(&all[i], prevCosts[all[i].UserID], req)
	}
	return finalizeUserSpendingResult(all, req), nil
}

func isMidnight(t time.Time) bool {
	return t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0
}
