#!/usr/bin/env bash
# Checks ensure.sh against fake_api.py, one case per argument, or every case.
#
#   test.sh [exists|other-branch|missing|race|slow|together|broken]...
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
pids=()
trap 'kill "${pids[@]}" 2>/dev/null || true; rm -rf "$tmp"' EXIT

# start MODE: runs a fake API in that mode; sets $base and $log.
n=0
start() {
  n=$((n + 1))
  log=$tmp/$n-$1.log port=$tmp/$n-$1.port
  : >"$log"
  python3 -I fake_api.py "$1" "$port" "$log" &
  pids+=($!)
  for _ in $(seq 50); do [ -s "$port" ] && break; sleep 0.1; done
  base=http://127.0.0.1:$(cat "$port")
}
ensure() {
  CLOUDFLARE_API_TOKEN=test-token CLOUDFLARE_ACCOUNT_ID=acct CLOUDFLARE_API_BASE=$base \
    PAGES_ENSURE_PAUSE=0.2 ./ensure.sh demo main
}
fail() { echo "pages-project $case: $1"; echo "$out"; echo "requests:"; cat "$log"; exit 1; }
posts() { grep -c '^POST ' "$log" || true; }

run_case() {
  case=$1
  case $case in
    exists)
      start exists
      out=$(ensure 2>&1) || fail "failed"
      grep -q 'Pages project demo exists.' <<<"$out" || fail "no exists line"
      [ "$(posts)" = 0 ] || fail "made a create call for a project that exists"
      ! grep -q '::warning::' <<<"$out" || fail "warned about matching settings" ;;
    other-branch)
      start other-branch
      out=$(ensure 2>&1) || fail "failed"
      grep -q 'production branch "release", not "main"' <<<"$out" || fail "didn't say which setting differs"
      [ "$(posts)" = 0 ] || fail "tried to change or create the project" ;;
    missing)
      start missing
      out=$(ensure 2>&1) || fail "failed"
      grep -q 'Pages project demo created.' <<<"$out" || fail "no created line"
      [ "$(posts)" = 1 ] || fail "expected one create call" ;;
    race)
      start race
      out=$(ensure 2>&1) || fail "failed when another job made the project first"
      grep -q 'was made by another job; going on' <<<"$out" || fail "no going-on line" ;;
    slow)
      start slow
      out=$(ensure 2>&1) || fail "failed while another job's project was still showing up"
      grep -q 'was made by another job; going on' <<<"$out" || fail "no going-on line" ;;
    together)
      # Two jobs at once against a new project: both go on.
      start missing
      ensure >"$tmp/a.out" 2>&1 & a=$!
      ensure >"$tmp/b.out" 2>&1 & b=$!
      wait $a || fail "first job failed: $(cat "$tmp/a.out")"
      wait $b || fail "second job failed: $(cat "$tmp/b.out")"
      out=$(cat "$tmp/a.out" "$tmp/b.out")
      [ "$(grep -c 'Pages project demo created.' <<<"$out")" = 1 ] || fail "expected exactly one job to create the project" ;;
    broken)
      start broken
      if out=$(ensure 2>&1); then fail "passed though the create failed"; fi
      grep -q 'Creating Pages project demo failed (HTTP 500)' <<<"$out" || fail "error doesn't say what failed"
      ! grep -q 'test-token' <<<"$out" || fail "token in the output" ;;
    *) echo "pages-project: no case $case"; exit 2 ;;
  esac
  echo "pages-project $case: ok"
}

[ $# -gt 0 ] || set -- exists other-branch missing race slow together broken
for c in "$@"; do run_case "$c"; done
