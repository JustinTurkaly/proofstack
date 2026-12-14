#!/usr/bin/env bash
# pr-comment.sh writes the Proofstack comment for a pull request, in
# Markdown, to standard output. It reports only the plans for the PR's own
# tickets: their pages, step counts, failed steps and recordings. Every
# other plan still ran; they get one line, or a line each when they failed.
#
#   pr-comment.sh SITE "TEXT NAMING THE PR'S TICKETS" PUBLISHED.json[:RUN.json]...
#
# SITE is the published site's address. The tickets are read from the text,
# such as the branch name and the PR title, as KEY-123 in any case.
# Each PUBLISHED.json is what `proofstack --json publish` printed; RUN.json,
# when given, is that plan's run, for its status and step counts. A plan
# without one counts as passed.
set -euo pipefail

site=${1:?site address}
text=${2-}
shift 2

# The tickets the PR names, upper-cased: honey-179-cursor names HONEY-179.
mine=$(printf '%s\n' "$text" | tr '[:lower:]' '[:upper:]' | grep -oE '[A-Z][A-Z0-9]*-[0-9]+' | sort -u || true)
is_mine() { [ -n "$1" ] && grep -qxF -- "$1" <<<"$mine"; }

own=() others=0 failed=()
for pair in "$@"; do
  pub=${pair%%:*}
  run=
  [ "$pair" = "$pub" ] || run=${pair#*:}
  [ -s "$pub" ] || continue
  ticket=$(jq -r '.ticket // "" | ascii_upcase' "$pub")
  status=passed
  if [ -n "$run" ] && [ -s "$run" ]; then status=$(jq -r '.status // "passed"' "$run"); fi
  if is_mine "$ticket"; then
    own+=("$pub:$run")
  else
    others=$((others + 1))
    if [ "$status" != passed ]; then
      failed+=("$(jq -r --arg site "$site" --arg st "$status" '"- **\(.ticket)** \($st): " + ([.pages[]? | select(.kind == "evidence") | "[evidence](\($site)/\(.url))"] | first // "no evidence page")' "$pub")")
    fi
  fi
done

echo "<!-- proofstack-pages -->"
echo "### Proofstack"
echo
if [ ${#own[@]} -eq 0 ]; then
  if [ -n "$mine" ]; then
    echo "No plan here is for $(paste -sd, <<<"$mine" | sed 's/,/, /g')."
  else
    echo "This PR names no ticket, so no plan is shown in full. Put its ticket, such as HONEY-123, in the branch name or title."
  fi
  echo
fi
for pair in "${own[@]}"; do
  pub=${pair%%:*} run=${pair#*:}
  links=$(jq -r --arg site "$site" '[(.pages[]? | select(.kind == "plan" or .kind == "evidence") | "[\(.kind)](\($site)/\(.url))"), (if .index then "[all runs](\($site)/\(.index))" else empty end)] | join(" · ")' "$pub")
  ticket=$(jq -r .ticket "$pub")
  if [ -n "$run" ] && [ -s "$run" ]; then
    jq -r --arg t "$ticket" --arg links "$links" '
      (if .status == "passed" then "✅" else "❌" end) as $mark
      | "#### \($mark) \($t) · \(.plan.title // "" | @html)\n\n\($links)\n\n" +
        "\(.summary.passed) passed, \(.summary.failed) failed, \(.summary.errored) errored, \(.summary.skipped) skipped\n" +
        ([.scenarios[]? | "- \(if .status == "passed" then "✓" elif .status == "skipped" then "–" else "✗" end) **\(.id)** \(.title | @html)"] | join("\n")) +
        ([.scenarios[]?.steps[]? | select(.status == "failed" or .status == "errored")
          | "\n  - \(.id) \(.name | @html): \(.status)" +
            ([.expects[]? | select(.status == "failed") | ", expected \(if .expected == null then "" else .expected end | tostring | @html), got \(.actual // .message // "" | tostring | @html)"] | join(""))
            + (if .error and ([.expects[]? | select(.status == "failed")] | length) == 0 then ", \(.error | gsub("\n"; " ") | .[0:200] | @html)" else "" end)
        ] | join(""))' "$run"
  else
    echo "#### $ticket"
    echo
    echo "$links"
  fi
  echo
  jq -r --arg site "$site" '.pages[]? | select(.kind == "recording") | "**\(.title | @html)**\n\n<img src=\"\($site)/\(.url)\" alt=\"\(.title | @html)\" width=\"720\">\n"' "$pub"
done
if [ "$others" -gt 0 ]; then
  plural() { [ "$1" = 1 ] && echo "$1 other plan" || echo "$1 other plans"; }
  if [ ${#failed[@]} -eq 0 ]; then
    echo "All $(plural "$others") passed too."
  else
    echo "$(plural "$others") ran as a check; ${#failed[@]} failed:"
    printf '%s\n' "${failed[@]}"
  fi
fi
