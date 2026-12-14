#!/usr/bin/env bash
# Checks linear-links.sh against fake_api.py, one case per argument, or
# every case.
#
#   test.sh [links|rerun|several|others|no-key|down]...
set -euo pipefail
cd "$(dirname "$0")"
d=testdata s=https://pr-7.demo.pages.dev
tmp=$(mktemp -d)
pids=()
trap 'kill "${pids[@]}" 2>/dev/null || true; rm -rf "$tmp"' EXIT

n=0
start() {
  n=$((n + 1))
  log=$tmp/$n-$1.log port=$tmp/$n-$1.port
  : >"$log"
  python3 -I fake_api.py "$1" "$port" "$log" &
  pids+=($!)
  for _ in $(seq 50); do [ -s "$port" ] && break; sleep 0.1; done
  api=http://127.0.0.1:$(cat "$port")
}
links() { LINEAR_API_KEY=${KEY-lin_test} LINEAR_API_URL=$api ./linear-links.sh "$s" "$@"; }
fail() { echo "linear-links $case: $1"; echo "$out"; echo "calls:"; cat "${log:-/dev/null}"; exit 1; }
count() { jq -s --arg op "$1" '[.[] | select(.op == $op)] | length' "$log"; }

run_case() {
  case=$1
  log=
  case $case in
    links)
      start ok
      out=$(links 7 "honey-185-linear-links CI posts links" $d/mine-published.json $d/other-published.json 2>&1) || fail "exited non-zero"
      grep -q 'linked the plan and evidence pages on HONEY-185' <<<"$out" || fail "no linked line"
      [ "$(count create)" = 2 ] || fail "expected two links"
      jq -se 'map(select(.op == "create") | .vars.input) | (map(.url) == ["https://pr-7.demo.pages.dev/HONEY-185/plan-1.html", "https://pr-7.demo.pages.dev/HONEY-185/evidence-1.html"]) and all(.issueId == "uuid-185" and .metadata.pr == 7)' "$log" >/dev/null || fail "wrong links"
      jq -se 'all(.auth)' "$log" >/dev/null || fail "a call went without the key" ;;
    rerun)
      start ok
      out=$(links 7 "HONEY-185" $d/mine-published.json 2>&1) || fail "exited non-zero"
      jq -se '[.[] | select(.op == "delete") | .vars.id] == ["a-pr7"]' "$log" >/dev/null || fail "didn't replace just this PR's earlier link"
      [ "$(count create)" = 2 ] || fail "expected two new links" ;;
    several)
      start ok
      out=$(links 7 "HONEY-185" $d/mine-published.json $d/mine-published-2.json 2>&1) || fail "exited non-zero"
      [ "$(count issue)" = 1 ] || fail "read the ticket more than once"
      [ "$(count delete)" = 1 ] || fail "removed links more than once"
      jq -se 'map(select(.op == "create") | .vars.input.url | sub(".*/HONEY-185/"; "")) == ["plan-1.html", "evidence-1.html", "plan-2.html", "evidence-2.html"]' "$log" >/dev/null || fail "lost a file's links" ;;
    others)
      start ok
      out=$(links 7 "HONEY-185" $d/other-published.json 2>&1) || fail "exited non-zero"
      [ "$(count issue)" = 0 ] || fail "touched another ticket"
      grep -q 'no plan here is for HONEY-185' <<<"$out" || fail "no line saying nothing matched" ;;
    no-key)
      api=http://127.0.0.1:9
      out=$(KEY= links 7 "HONEY-185" $d/mine-published.json 2>&1) || fail "exited non-zero"
      [ "$(grep -c 'no LINEAR_API_KEY secret' <<<"$out")" = 1 ] || fail "should say once that it skipped"
      [ "$(wc -l <<<"$out")" = 1 ] || fail "printed more than the skip line" ;;
    down)
      start down
      out=$(links 7 "HONEY-185" $d/mine-published.json 2>&1) || fail "failed the build when Linear was down"
      grep -q "^::warning::Linear: couldn't read HONEY-185 (HTTP 503: Service unavailable)" <<<"$out" || fail "no warning"
      ! grep -q lin_test <<<"$out" || fail "key in the output" ;;
    *) echo "linear-links: no case $case"; exit 2 ;;
  esac
  echo "linear-links $case: ok"
}

[ $# -gt 0 ] || set -- links rerun several others no-key down
for c in "$@"; do run_case "$c"; done
