//go:build unit

package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestParseLeaderboardExclusionRules(t *testing.T) {
	require.Nil(t, parseLeaderboardExclusionRules(""))
	require.Nil(t, parseLeaderboardExclusionRules("   "))
	require.Nil(t, parseLeaderboardExclusionRules("not-json"))
	require.Nil(t, parseLeaderboardExclusionRules(`[]`))
	// Missing matchers or invalid user_id must be ignored so a broken rule never wipes a user.
	require.Nil(t, parseLeaderboardExclusionRules(`[{"user_id":0,"platforms":["anthropic"]},{"user_id":1},{"user_id":2,"platforms":["  "],"model_prefixes":[""],"group_ids":[0,-1]}]`))

	got := parseLeaderboardExclusionRules(`[
		{"user_id": 1, "platforms": ["Anthropic", " anthropic "], "model_prefixes": ["Claude", "claude", " "], "group_ids": [28, 28, 0]},
		{"user_id": 7, "model_prefixes": ["GPT-"]}
	]`)
	require.Equal(t, []leaderboardExclusionRule{
		{
			UserID:        1,
			Platforms:     []string{"anthropic"},
			ModelPrefixes: []string{"claude"},
			GroupIDs:      []int64{28},
		},
		{
			UserID:        7,
			ModelPrefixes: []string{"gpt-"},
		},
	}, got)
}

func TestBuildLeaderboardExclusionSQL(t *testing.T) {
	t.Run("empty rules keep query and args unchanged", func(t *testing.T) {
		orig := []any{"a", "b"}
		clause, args := buildLeaderboardExclusionSQL(nil, orig, "")
		require.Empty(t, clause)
		require.Equal(t, orig, args)
	})

	t.Run("without accounts alias uses EXISTS and null-safe COALESCE", func(t *testing.T) {
		rules := []leaderboardExclusionRule{
			{
				UserID:        1,
				Platforms:     []string{"anthropic"},
				ModelPrefixes: []string{"claude"},
				GroupIDs:      []int64{28},
			},
		}
		clause, args := buildLeaderboardExclusionSQL(rules, []any{"p1", "p2"}, "")
		require.Contains(t, clause, "NOT (ul.user_id = $3 AND COALESCE((")
		require.Contains(t, clause, "EXISTS (SELECT 1 FROM unnest($4::text[]) AS pref WHERE strpos(LOWER(ul.model), pref) = 1 OR strpos(LOWER(COALESCE(ul.upstream_model, '')), pref) = 1)")
		require.Contains(t, clause, "EXISTS (SELECT 1 FROM accounts excl_a WHERE excl_a.id = ul.account_id AND LOWER(excl_a.platform) = ANY($5::text[]))")
		require.Contains(t, clause, "COALESCE(ul.group_id = ANY($6::bigint[]), FALSE)")
		require.Len(t, args, 6)
		require.Equal(t, int64(1), args[2])
	})

	t.Run("with accounts alias reuses joined table", func(t *testing.T) {
		rules := []leaderboardExclusionRule{
			{
				UserID:        1,
				Platforms:     []string{"anthropic"},
				ModelPrefixes: []string{"claude"},
			},
		}
		clause, args := buildLeaderboardExclusionSQL(rules, []any{"t1", "t2"}, "a")
		require.Contains(t, clause, "NOT (ul.user_id = $3 AND COALESCE((")
		require.Contains(t, clause, "COALESCE(LOWER(a.platform) = ANY($5::text[]), FALSE)")
		require.NotContains(t, clause, "accounts excl_a")
		require.Len(t, args, 5)
	})
}

func TestUsageLogRepository_LeaderboardExclusionAllQueries(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	ruleJSON := `[{"user_id":1,"platforms":["anthropic"],"model_prefixes":["claude"]}]`

	t.Run("injects exclusion clause across all 6 usage_logs leaderboard queries and caches rule", func(t *testing.T) {
		var captured []string
		db, mock := newSQLCapturingMock(t, &captured)
		repo := newUsageLogRepositoryWithSQL(nil, db)

		// Settings query should be executed only ONCE across all 6 calls thanks to TTL cache.
		mock.ExpectQuery("SELECT value FROM settings").
			WithArgs(service.SettingKeyLeaderboardExclusionRules).
			WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(ruleJSON))

		// 1. AggregateLeaderboardWindows
		mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"user_id"}))
		_, err := repo.AggregateLeaderboardWindows(ctx, now, now.AddDate(0, 0, -5), now.AddDate(0, 0, -18))
		require.NoError(t, err)

		// 2. LeaderboardTopModelsToday
		mock.ExpectQuery("WITH per_model").WillReturnRows(sqlmock.NewRows([]string{"model", "successful_requests", "total_requests"}))
		_, _, err = repo.LeaderboardTopModelsToday(ctx, now, now.AddDate(0, 0, 1), 8)
		require.NoError(t, err)

		// 3. LeaderboardDominantModel
		mock.ExpectQuery("SELECT ul.model").WillReturnRows(sqlmock.NewRows([]string{"model"}))
		_, err = repo.LeaderboardDominantModel(ctx, 1, now, now.AddDate(0, 0, 1))
		require.NoError(t, err)

		// 4. LeaderboardUserModelBreakdown
		mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"user_id", "model", "successful_requests"}))
		_, err = repo.LeaderboardUserModelBreakdown(ctx, []int64{1, 2}, now, now.AddDate(0, 0, 1))
		require.NoError(t, err)

		// 5. LeaderboardPlatformsToday
		mock.ExpectQuery("WITH per_platform").WillReturnRows(sqlmock.NewRows([]string{"platform", "successful_requests", "total_requests"}))
		_, _, err = repo.LeaderboardPlatformsToday(ctx, now, now.AddDate(0, 0, 1))
		require.NoError(t, err)

		// 6. LeaderboardViewerModels
		mock.ExpectQuery("WITH per_model").WillReturnRows(sqlmock.NewRows([]string{"model", "successful_requests", "total_requests"}))
		_, _, err = repo.LeaderboardViewerModels(ctx, 1, now, now.AddDate(0, 0, 1), 5)
		require.NoError(t, err)

		require.NoError(t, mock.ExpectationsWereMet())
		require.Len(t, captured, 7, "1 settings lookup + 6 leaderboard queries")

		// Queries 1..4 and 6 use EXISTS against accounts; query 5 reuses joined alias `a`.
		for _, idx := range []int{1, 2, 3, 4, 6} {
			require.Contains(t, captured[idx], "NOT (ul.user_id =", "query index %d missing exclusion", idx)
			require.Contains(t, captured[idx], "accounts excl_a", "query index %d missing platform EXISTS", idx)
		}
		require.Contains(t, captured[5], "NOT (ul.user_id = $3")
		require.Contains(t, captured[5], "COALESCE(LOWER(a.platform) = ANY($5::text[]), FALSE)")
		require.NotContains(t, captured[5], "accounts excl_a")
	})

	t.Run("no setting row caches empty and leaves SQL untouched", func(t *testing.T) {
		var captured []string
		db, mock := newSQLCapturingMock(t, &captured)
		repo := newUsageLogRepositoryWithSQL(nil, db)

		mock.ExpectQuery("SELECT value FROM settings").
			WithArgs(service.SettingKeyLeaderboardExclusionRules).
			WillReturnError(sql.ErrNoRows)
		mock.ExpectQuery("WITH per_model").WillReturnRows(sqlmock.NewRows([]string{"model", "successful_requests", "total_requests"}))
		mock.ExpectQuery("WITH per_platform").WillReturnRows(sqlmock.NewRows([]string{"platform", "successful_requests", "total_requests"}))

		_, _, err := repo.LeaderboardTopModelsToday(ctx, now, now.AddDate(0, 0, 1), 8)
		require.NoError(t, err)
		_, _, err = repo.LeaderboardPlatformsToday(ctx, now, now.AddDate(0, 0, 1))
		require.NoError(t, err)

		require.NoError(t, mock.ExpectationsWereMet())
		require.Len(t, captured, 3)
		require.NotContains(t, captured[1], "NOT (ul.user_id")
		require.NotContains(t, captured[2], "NOT (ul.user_id")
	})

	t.Run("transient DB error is not cached", func(t *testing.T) {
		var captured []string
		db, mock := newSQLCapturingMock(t, &captured)
		repo := newUsageLogRepositoryWithSQL(nil, db)

		mock.ExpectQuery("SELECT value FROM settings").
			WithArgs(service.SettingKeyLeaderboardExclusionRules).
			WillReturnError(errors.New("temporary connection blip"))
		mock.ExpectQuery("SELECT value FROM settings").
			WithArgs(service.SettingKeyLeaderboardExclusionRules).
			WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(ruleJSON))

		require.Nil(t, repo.loadLeaderboardExclusionRules(ctx))
		got := repo.loadLeaderboardExclusionRules(ctx)
		require.Len(t, got, 1)
		require.Equal(t, int64(1), got[0].UserID)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
