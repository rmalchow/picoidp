#!/bin/sh
# The test suite, exactly as CI runs it. Locally: development/dev test [--race].
#
# Store tests run once per dialect (internal/db/dbtest): SQLite always, PostgreSQL and MariaDB
# when IDP_TEST_POSTGRES_URL / IDP_TEST_MYSQL_URL are set; IDP_TEST_DIALECTS (e.g. postgres)
# narrows them, as CI's one job per database does. dev test and CI set
# IDP_TEST_REQUIRE=postgres,mysql, so a missing server fails instead of skipping. Without any of
# them, a plain run still covers SQLite.
#
# --race (first argument) adds the race detector, as the release pipeline's backend:race does:
# several times slower, because the pure-Go SQLite runs instrumented too. It needs cgo, which the
# test image has; the release build is checked without it (check.sh). Any further arguments go to
# go test.
set -eu
cd "$(dirname -- "$0")/.."
race=
if [ "${1:-}" = --race ]; then
	race=-race
	shift
fi
go test $race -count=1 ./... "$@"
