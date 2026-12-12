#!/usr/bin/env bash
# One unattended run of the OpenID conformance suite against a throwaway PicoIDP. See README.md.
#
#   compliance/run.sh                 build REF (default HEAD), run the plans, summarise, tear down
#   KEEP=1 compliance/run.sh          leave the stack up: https://localhost.emobix.co.uk:8443
#   PKCE_SHIM=1 compliance/run.sh     diagnostic: add PKCE where the suite sends none (pkce_shim.py)
#   REF=v0.6.1 compliance/run.sh      build another commit
#
# Results: out/<date>-<time>/ (run log, JSON and HTML exports, summary.txt, summary.json).
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
cd "$here"

REF=${REF:-HEAD}
SUITE_TAG=release-v5.3.5
PLANS=(
	"oidcc-basic-certification-test-plan[server_metadata=discovery][client_registration=static_client]"
	"oidcc-config-certification-test-plan"
	"oidcc-rp-initiated-logout-certification-test-plan[response_type=code][client_registration=static_client]"
)

stamp=$(date +%Y-%m-%d-%H%M%S)
results=out/$stamp
[[ ${PKCE_SHIM:-} == 1 ]] && results+=-pkce-shim
mkdir -p "$results"
dc() { docker compose "$@"; }
RUNNER_USER="$(id -u):$(id -g)"
export RUNNER_USER

if [[ ${PKCE_SHIM:-} == 1 ]]; then
	export COMPOSE_PROFILES=shim OP_UPSTREAM=pkce-shim:8080
fi

teardown() {
	if [[ ${KEEP:-} == 1 ]]; then
		echo "KEEP=1: stack left up; suite at https://localhost.emobix.co.uk:8443/plans.html"
		echo "        tear down with: docker compose -f $here/compose.yml --profile shim down -v"
	else
		dc --profile shim --profile tools down -v --remove-orphans >/dev/null 2>&1 || true
	fi
}

# A clean start: nothing from a previous run (volumes included).
dc --profile shim --profile tools down -v --remove-orphans >/dev/null 2>&1 || true
trap teardown EXIT

# The idp from a commit, never from the working tree (other work in progress may not build).
echo "== source: $(git -C .. rev-parse --short "$REF") ($REF)"
rm -rf "$here/out/src"
mkdir -p "$here/out/src"
git -C .. archive "$REF" | tar -x -C "$here/out/src"

# Fresh secrets for this instance only.
(umask 077 && printf 'IDP_PASSWORD_PEPPER=%s\nIDP_KEY_ENCRYPTION_KEY=%s\n' \
	"$(openssl rand -base64 32)" "$(openssl rand -base64 32)" >out/idp.env)

# The suite's images are public; pull them anonymously (a stale registry login makes the
# registry refuse even public pulls).
anon=$(mktemp -d)
echo '{}' >"$anon/config.json"
for img in conformance-suite conformance-suite/nginx; do
	DOCKER_CONFIG=$anon docker pull -q "registry.gitlab.com/openid/$img:$SUITE_TAG" >/dev/null
done
rm -rf "$anon"

echo "== build"
dc --profile tools build idp runner
echo "== up"
dc up -d --wait --quiet-pull

echo "== waiting for the suite"
for _ in $(seq 120); do
	dc run --rm -T runner python -c "import ssl,urllib.request as u; c=ssl._create_unverified_context(); u.urlopen('https://localhost.emobix.co.uk:8443/api/plan?length=1', context=c, timeout=5)" >/dev/null 2>&1 && break
	sleep 2
done

echo "== provision"
dc run --rm -T runner python provision.py

echo "== run plans (log: $results/run.log)"
# One plan at a time with a pause between: PicoIDP accepts at most 30 sign-in starts per minute
# from one client address (auth.NameRate), and every module signs in from the suite's one address.
: >"$results/run.log"
first=1
for p in "${PLANS[@]}"; do
	[[ $first == 1 ]] || sleep 61
	first=0
	echo "   $p"
	set +e
	dc run --rm -T -e CONFORMANCE_MAX_CONSECUTIVE_FAILURES=1000 runner \
		python /suite/run-test-plan.py --export-dir "$results" "$p" out/run/plans/picoidp.json >>"$results/run.log" 2>&1
	echo "     run-test-plan.py exited $?"
	set -e
done

echo "== summary"
dc run --rm -T runner python summary.py "$results"
dc logs --no-color idp >"$results/idp.log" 2>&1 || true
echo "results: $here/$results"
