-- Sign-in statistics (openspec/specs/statistics, directory; sign-in-statistics design.md Decisions 3, 5).
-- audit_events: target_id and target_kind become nullable (a failed sign-in for a name that matches
-- no user has no target); client_addr is the request's client address in the form
-- IDP_AUDIT_CLIENT_ADDRESS chose (NULL for the system's events and for rows from before this
-- migration). event_counts: hourly counts per step (metric) and outcome (action), added to by every
-- instance, kept 13 months.

-- +goose Up
ALTER TABLE audit_events ALTER COLUMN target_id DROP NOT NULL;
ALTER TABLE audit_events ALTER COLUMN target_kind DROP NOT NULL;
ALTER TABLE audit_events ADD COLUMN client_addr TEXT;

CREATE TABLE event_counts (
  hour    TIMESTAMPTZ NOT NULL,                      -- start of the UTC hour
  metric  TEXT        NOT NULL,                      -- the step, e.g. password
  action  TEXT        NOT NULL,                      -- the outcome, e.g. failure
  count   BIGINT      NOT NULL,
  PRIMARY KEY (hour, metric, action)
);
