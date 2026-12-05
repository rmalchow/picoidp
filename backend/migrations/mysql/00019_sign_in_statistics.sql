-- Sign-in statistics (openspec/specs/statistics, directory; sign-in-statistics design.md Decisions 3, 5).
-- audit_events: target_id and target_kind become nullable (a failed sign-in for a name that matches
-- no user has no target); client_addr is the request's client address in the form
-- IDP_AUDIT_CLIENT_ADDRESS chose (NULL for the system's events and for rows from before this
-- migration; ffff:ffff:…/128 is 43 characters). event_counts: hourly counts per step (metric) and
-- outcome (action), added to by every instance, kept 13 months.
--
-- Re-runnable: MariaDB commits each DDL statement at once, so a rerun after a failure halfway must
-- pass the steps already done (MODIFY to the same definition is a no-op).

-- +goose Up
ALTER TABLE audit_events MODIFY target_id CHAR(36) NULL, MODIFY target_kind VARCHAR(16) NULL;
ALTER TABLE audit_events ADD COLUMN IF NOT EXISTS client_addr VARCHAR(50);

CREATE TABLE IF NOT EXISTS event_counts (
  hour    DATETIME(6) NOT NULL,                      -- start of the UTC hour
  metric  VARCHAR(32) NOT NULL,                      -- the step, e.g. password
  action  VARCHAR(16) NOT NULL,                      -- the outcome, e.g. failure
  count   BIGINT      NOT NULL,
  PRIMARY KEY (hour, metric, action)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
