# statistics Specification

## Purpose
TBD - created by archiving change sign-in-statistics. Update Purpose after archive.
## Requirements
### Requirement: Sign-in events counted per hour
The binary SHALL count, per UTC hour, step and outcome, every completed sign-in, every resume of a
remembered sign-in, as the step `resume` with the outcome `success`, after a signature that did not
verify `failure`, or after a device or network check that failed `mismatch`, every success and
failure of a password, passkey, second-factor and email verification check of an attempt the throttle
admitted, every self-service password-reset request the throttle admitted, and every refusal by the
throttle, whatever the audit trail records of it. The
counts SHALL be stored in the database, SHALL add up across all instances sharing it, and SHALL survive
a restart; a count MAY reach the database up to one minute after its event, and counts not yet stored
SHALL be stored at shutdown. A failure to store a count SHALL be logged and SHALL NOT fail or change the
operation that caused it. Counts SHALL hold no user, name or address. Every counted event SHALL, at the
moment it is counted and by the same call, also raise the process's running total of its step and outcome
that the metrics endpoint exposes; storing, failing to store and purging counts SHALL NOT change those
totals.

#### Scenario: Failed sign-in counted
- **WHEN** a wrong password is posted to `/login` at 14:20 UTC
- **THEN** the count of step `password`, outcome `failure`, for the hour 14:00 UTC rises by one

#### Scenario: Every refusal counted
- **WHEN** ten sign-ins for `alice` are refused with 429 within one hour
- **THEN** the hour's count of step `password`, outcome `throttled`, rises by ten

#### Scenario: Two instances
- **WHEN** two instances on one database each complete one sign-in in the same hour
- **THEN** that hour's count of completed sign-ins is two

#### Scenario: Restart
- **WHEN** an instance counts three failed sign-ins, one of them in a request still being answered when SIGTERM arrives, and is stopped
- **THEN** the three are in the database after it has exited

#### Scenario: Database unavailable
- **WHEN** the counts cannot be stored
- **THEN** sign-ins proceed as without statistics, and the counts are stored once the database answers

#### Scenario: Resume counted
- **WHEN** alice's remembered sign-in is resumed for wiki at 08:01 UTC, a copied cookie's resume fails its signature at 08:30 UTC, and a copied profile's resume fails the device check at 08:45 UTC
- **THEN** the hour 08:00 UTC counts one of step `resume` for each of the outcomes `success`, `failure` and `mismatch`, and the count of completed sign-ins does not rise

#### Scenario: Running total at once
- **WHEN** a wrong passkey assertion is posted and the minute's flush has not run yet
- **THEN** the metrics endpoint already shows `picoidp_signin_events_total{step="passkey",outcome="failure"}` one higher

#### Scenario: Two instances, running totals
- **WHEN** two instances on one database each complete one sign-in
- **THEN** each instance's metrics endpoint shows `picoidp_signin_events_total{step="signin",outcome="success"}` raised by one, and the hour's stored count by two

### Requirement: Statistics kept 13 months
The binary SHALL delete counts of hours that began more than 13 months ago, in its periodic purge.

#### Scenario: Old hour
- **WHEN** the purge runs on 2026-12-05 and a count of the hour 2025-11-04 10:00 UTC exists
- **THEN** that count is deleted

