-- Idempotent read-only PostgreSQL role for spool-analytics.
-- Run as postgres superuser:
--   su - postgres -c "/www/server/pgsql/bin/psql -d sub2api -f readonly_role.sql"
-- Replace 'CHANGE_ME_STRONG_PASSWORD' before executing in production.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'spool_analytics_ro') THEN
        CREATE ROLE spool_analytics_ro WITH LOGIN PASSWORD 'CHANGE_ME_STRONG_PASSWORD';
    END IF;
END
$$;

ALTER ROLE spool_analytics_ro SET default_transaction_read_only = on;
ALTER ROLE spool_analytics_ro SET statement_timeout = '15s';

GRANT CONNECT ON DATABASE sub2api TO spool_analytics_ro;
GRANT USAGE ON SCHEMA public TO spool_analytics_ro;

GRANT SELECT ON TABLE
    usage_dashboard_daily,
    usage_dashboard_daily_users,
    usage_dashboard_hourly,
    usage_dashboard_hourly_users,
    usage_dashboard_aggregation_watermark,
    usage_logs,
    groups,
    channels,
    channel_groups,
    accounts,
    users
TO spool_analytics_ro;
