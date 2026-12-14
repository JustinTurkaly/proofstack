#!/usr/bin/env bash
# ensure.sh makes sure a Cloudflare Pages project exists before a deploy, and
# is safe to run from several jobs at once (HONEY-183).
#
#   ensure.sh PROJECT [PRODUCTION_BRANCH]
#
# It reads the project first. When it is missing, it creates it; when the
# create fails because another job made it in the meantime, it reads the
# project again until it shows up. A project that exists with another
# production branch is reported, never changed.
#
# Needs CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID. CLOUDFLARE_API_BASE
# points it at another API, for tests.
set -euo pipefail

project=${1:?Pages project name}
branch=${2:-main}
: "${CLOUDFLARE_API_TOKEN:?CLOUDFLARE_API_TOKEN is not set}"
: "${CLOUDFLARE_ACCOUNT_ID:?CLOUDFLARE_ACCOUNT_ID is not set}"
api=${CLOUDFLARE_API_BASE:-https://api.cloudflare.com/client/v4}
url="$api/accounts/$CLOUDFLARE_ACCOUNT_ID/pages/projects"
tries=${PAGES_ENSURE_TRIES:-10}
pause=${PAGES_ENSURE_PAUSE:-3}
body=$(mktemp)
trap 'rm -f "$body"' EXIT

# call METHOD URL [DATA]: prints the HTTP status; the body goes to $body.
# The token goes to curl on standard input, so it is never in a process
# list or a log.
call() {
  local data=() code
  [ $# -lt 3 ] || data=(-H 'Content-Type: application/json' --data "$3")
  : >"$body"
  code=$(printf 'header = "Authorization: Bearer %s"\n' "$CLOUDFLARE_API_TOKEN" |
    curl -sS -K - --max-time 30 -o "$body" -w '%{http_code}' -X "$1" "${data[@]}" "$2") || true
  echo "${code:-000}"
}

# ready: the project exists; check its settings and stop.
ready() {
  local have
  have=$(jq -r '.result.production_branch // ""' "$body")
  if [ -n "$have" ] && [ "$have" != "$branch" ]; then
    echo "::warning::Pages project $project has production branch \"$have\", not \"$branch\". Proofstack left it as it is; change it in Cloudflare if that's not what you want."
  fi
  echo "Pages project $project $1."
  exit 0
}

status=$(call GET "$url/$project")
case $status in
  200) ready "exists" ;;
  404) ;;
  *) echo "::error::Reading Pages project $project failed (HTTP $status): $(jq -c '.errors // .' "$body" 2>/dev/null || cat "$body")"; exit 1 ;;
esac

status=$(call POST "$url" "$(jq -nc --arg n "$project" --arg b "$branch" '{name: $n, production_branch: $b}')")
[ "$status" = 200 ] && ready "created"
errors=$(jq -c '.errors // .' "$body" 2>/dev/null || cat "$body")
# Another job may have made it a moment ago (HTTP 409, or a message that it
# already exists), or may still be making it: read it again until it shows.
if [ "$status" = 409 ] || grep -qi 'already exist' <<<"$errors"; then
  for ((i = 1; i <= tries; i++)); do
    [ "$(call GET "$url/$project")" = 200 ] && ready "was made by another job; going on"
    sleep "$pause"
  done
  echo "::error::Pages project $project is said to exist but couldn't be read after $tries tries: $errors"
  exit 1
fi
echo "::error::Creating Pages project $project failed (HTTP $status): $errors"
exit 1
