-- Sign-in statistics (openspec/specs/statistics, directory; sign-in-statistics design.md Decisions 3, 5).
-- audit_events: target_id and target_kind become nullable (a failed sign-in for a name that matches
-- no user has no target); client_addr is the request's client address in the form
-- IDP_AUDIT_CLIENT_ADDRESS chose (NULL for the system's events and for rows from before this
-- migration). event_counts: hourly counts per step (metric) and outcome (action), added to by every
-- instance, kept 13 months.

-- +goose Up
-- SQLite cannot drop a NOT NULL in place: rebuild, as 00011 rebuilt memberships.
DROP TABLE IF EXISTS audit_events_new;
CREATE TABLE audit_events_new (
  id           TEXT PRIMARY KEY,
  occurred_at  DATETIME    NOT NULL,
  actor_id     TEXT,                                 -- NULL: the system or anonymous; no foreign key
  actor_name   TEXT        NOT NULL,
  action       TEXT        NOT NULL,
  target_id    TEXT,                                 -- NULL: an event without a target
  target_kind  TEXT,
  related_id   TEXT,
  detail       TEXT        NOT NULL,                 -- JSON, never secrets
  client_addr  TEXT                                  -- recorded form of the client address
);
INSERT INTO audit_events_new (id, occurred_at, actor_id, actor_name, action, target_id, target_kind, related_id, detail)
SELECT id, occurred_at, actor_id, actor_name, action, target_id, target_kind, related_id, detail FROM audit_events;
DROP TABLE audit_events;
ALTER TABLE audit_events_new RENAME TO audit_events;
CREATE INDEX audit_events_target  ON audit_events (target_id, occurred_at);
CREATE INDEX audit_events_related ON audit_events (related_id, occurred_at);
CREATE INDEX audit_events_time    ON audit_events (occurred_at);

CREATE TABLE event_counts (
  hour    DATETIME NOT NULL,                         -- start of the UTC hour
  metric  TEXT     NOT NULL,                         -- the step, e.g. password
  action  TEXT     NOT NULL,                         -- the outcome, e.g. failure
  count   INTEGER  NOT NULL,
  PRIMARY KEY (hour, metric, action)
);
