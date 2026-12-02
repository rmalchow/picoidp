#!/bin/sh
# The test suite, exactly as CI runs it. Locally: development/dev test.
#
# Store tests run once per dialect (internal/db/dbtest): SQLite always, PostgreSQL and MariaDB
# when IDP_TEST_POSTGRES_URL / IDP_TEST_MYSQL_URL are set. dev test and CI set
# IDP_TEST_REQUIRE=postgres,mysql, so a missing server fails instead of skipping. Without any of
# them, a plain run still covers SQLite. -race needs cgo, which the test image has; the release
# build is checked without it (check.sh).
set -eu
cd "$(dirname -- "$0")/.."
go test -race -count=1 ./... "$@"
