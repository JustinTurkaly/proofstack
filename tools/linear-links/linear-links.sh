#!/usr/bin/env bash
# linear-links.sh adds a PR's published plan and evidence pages to its
# Linear tickets as links (HONEY-185).
#
#   linear-links.sh SITE PR "TEXT NAMING THE PR'S TICKETS" PUBLISHED.json...
#
# SITE is the published site's address and PR the pull request's number.
# Only plans for the PR's own tickets get links: the tickets are read from
# the text (branch name and title, as KEY-123 in any case) and matched with
# each plan's ticket field, which `proofstack --json publish` printed. On a
# rerun, the links this PR added before are replaced, not added to.
#
# Needs LINEAR_API_KEY; without it, it says so once and stops. It never
# fails the build: a Linear error is printed as a ::warning:: line, which the
# workflow also puts in the PR comment. LINEAR_API_URL points it at another
# API, for tests.
set -uo pipefail

site=${1:?site address}
pr=${2:?pull request number}
text=${3-}
shift 3

if [ -z "${LINEAR_API_KEY:-}" ]; then
  echo "Linear: no LINEAR_API_KEY secret is set, so the pages aren't linked on Linear."
  exit 0
fi
api=${LINEAR_API_URL:-https://api.linear.app/graphql}
mine=$(printf '%s\n' "$text" | tr '[:lower:]' '[:upper:]' | grep -oE '[A-Z][A-Z0-9]*-[0-9]+' | sort -u || true)
out=$(mktemp)
trap 'rm -f "$out"' EXIT
warn() { echo "::warning::Linear: $1"; }

# gql QUERY VARS: runs one GraphQL call, leaves the reply in $out, and fails
# with a short reason. The key goes to curl on standard input, so it is never
# in a process list or a log.
gql() {
  local code
  : >"$out"
  code=$(printf 'header = "Authorization: %s"\n' "$LINEAR_API_KEY" |
    curl -sS -K - --max-time 30 -o "$out" -w '%{http_code}' -H 'Content-Type: application/json' \
      --data "$(jq -nc --arg q "$1" --argjson v "$2" '{query: $q, variables: $v}')" "$api" 2>/dev/null) || code=000
  if [ "$code" != 200 ] || jq -e '.errors | length > 0' "$out" >/dev/null 2>&1; then
    reason=$(jq -r '[.errors[]?.message] | join("; ") | select(. != "")' "$out" 2>/dev/null)
    reason="HTTP $code${reason:+: $reason}"
    return 1
  fi
}

# One entry per ticket, with the plan and evidence pages of all its files,
# so a ticket published more than once is read and cleaned up only once.
files=()
for pub in "$@"; do [ -s "$pub" ] && files+=("$pub"); done
[ ${#files[@]} -gt 0 ] || files=(/dev/null)
tickets=$(jq -sc '[.[] | select(.ticket) | {ticket: (.ticket | ascii_upcase), pages: [.pages[]? | select(.kind == "plan" or .kind == "evidence")]}]
  | group_by(.ticket) | map({ticket: .[0].ticket, pages: (reduce ([.[].pages[]][]) as $p ([]; if any(.[]; .url == $p.url) then . else . + [$p] end))}) | .[]' "${files[@]}" 2>/dev/null)

matched=0
while IFS= read -r entry; do
  [ -n "$entry" ] || continue
  ticket=$(jq -r .ticket <<<"$entry")
  grep -qxF -- "$ticket" <<<"$mine" || continue
  matched=$((matched + 1))
  if ! gql 'query($id: String!) { issue(id: $id) { id attachments(first: 100) { nodes { id metadata } } } }' \
    "$(jq -nc --arg id "$ticket" '{id: $id}')"; then
    warn "couldn't read $ticket ($reason), so its links weren't added."
    continue
  fi
  issue=$(jq -r '.data.issue.id // ""' "$out")
  [ -n "$issue" ] || { warn "$ticket wasn't found, so its links weren't added."; continue; }
  # This PR's earlier links go, so a rerun replaces them.
  ok=1
  for old in $(jq -r --arg pr "$pr" '.data.issue.attachments.nodes[] | select(.metadata.source == "proofstack" and (.metadata.pr | tostring) == $pr) | .id' "$out"); do
    gql 'mutation($id: String!) { attachmentDelete(id: $id) { success } }' "$(jq -nc --arg id "$old" '{id: $id}')" ||
      { warn "couldn't remove an earlier link on $ticket ($reason)."; ok=0; }
  done
  while IFS= read -r page; do
    [ -n "$page" ] || continue
    kind=$(jq -r .kind <<<"$page")
    vars=$(jq -nc --argjson p "$page" --arg issue "$issue" --arg site "$site" --argjson pr "$pr" \
      '{input: {issueId: $issue, url: "\($site)/\($p.url)", title: "Proofstack \($p.kind) page · PR #\($pr)", subtitle: "Published by CI", metadata: {source: "proofstack", pr: $pr, kind: $p.kind}}}')
    gql 'mutation($input: AttachmentCreateInput!) { attachmentCreate(input: $input) { success } }' "$vars" ||
      { warn "couldn't add a $kind page to $ticket ($reason)."; ok=0; }
  done < <(jq -c '.pages[]' <<<"$entry")
  if [ $ok = 1 ]; then echo "Linear: linked the plan and evidence pages on $ticket."; fi
done <<<"$tickets"
[ $matched -gt 0 ] || [ -z "$mine" ] || echo "Linear: no plan here is for $(paste -sd' ' <<<"$mine"), so nothing was linked."
exit 0
