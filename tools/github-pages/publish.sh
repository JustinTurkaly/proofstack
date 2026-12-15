#!/usr/bin/env bash
# publish.sh puts one pull request's Proofstack pages on the repo's GitHub
# Pages site, each PR in a folder of its own, and removes the folders of PRs
# that are closed (HONEY-243). It is what actions/github-pages runs.
#
#   publish.sh enabled VALUE   prints "on" or "off" for the switch's value
#   publish.sh publish SITE    puts SITE (a `proofstack publish` folder) at pr-N/
#   publish.sh prune           only removes old folders, for a closed PR
#   publish.sh comment FILE    adds FILE as the PR's comment, or updates it
#
# Settings, from the environment:
#   REPO        owner/name (default: $GITHUB_REPOSITORY)
#   PR          the pull request's number
#   BRANCH      the branch the Pages site is served from (default: gh-pages)
#   PAGES_PATH  a folder on that branch for the PR folders (default: its root)
#   KEEP        most PR folders kept, newest first (default: 20; 0: no cap)
#   PAGES_URL   the site's address; read from the GitHub API when empty
#   REMOTE      the git remote (default: the repo on GitHub, with GH_TOKEN)
#   OPEN_PRS    the open PRs' numbers; read from the GitHub API when unset
#   COMMIT      the commit the pages describe, kept in the PR folder's record
#   GH_TOKEN    the token for the API and the push
#   COMMENT_AUTHOR  the login whose comment is updated (default: github-actions[bot])
#   NOW         the publish time, in UTC (for tests; default: now)
#
# A branch this script made carries a .proofstack-pages file and holds one
# commit: each publish replaces it, so old pages don't pile up in the repo's
# history. A branch that was there before (a docs site, say) gets ordinary
# commits on top and is never force-pushed; only the PR folders change.
set -euo pipefail

MARK='<!-- proofstack-github-pages -->'
INDEX_MARK='<!-- proofstack-pages-index -->'

die() { echo "::error::$*" >&2; exit 1; }

# enabled VALUE: on, true, yes and 1 (any case) mean on; anything else is off.
enabled() {
  case "$(printf '%s' "${1-}" | tr '[:upper:]' '[:lower:]' | tr -d '[:space:]')" in
    on | true | yes | 1) echo on ;;
    *) echo off ;;
  esac
}

REPO=${REPO:-${GITHUB_REPOSITORY:-}}
BRANCH=${BRANCH:-gh-pages}
KEEP=${KEEP:-20}
PAGES_PATH=${PAGES_PATH:-}
PAGES_PATH=${PAGES_PATH#/}
PAGES_PATH=${PAGES_PATH%/}

check_settings() {
  [ -n "$REPO" ] || die "REPO is not set (owner/name)."
  [[ $KEEP =~ ^[0-9]+$ ]] || die "keep must be a whole number, not \"$KEEP\"."
  [[ $BRANCH =~ ^[A-Za-z0-9._/-]+$ && $BRANCH != *..* ]] || die "branch \"$BRANCH\" isn't a plain branch name."
  [[ -z $PAGES_PATH || ($PAGES_PATH =~ ^[A-Za-z0-9._/-]+$ && /$PAGES_PATH != */.*) ]] ||
    die "path \"$PAGES_PATH\" must be a plain folder inside the branch."
}

need_pr() { [[ ${PR:-} =~ ^[1-9][0-9]*$ ]] || die "PR must be the pull request's number, not \"${PR:-}\"."; }

# git with the token as a header, never in a URL or on disk.
git_auth() {
  if [ -n "${GH_TOKEN:-}" ] && [ -z "${REMOTE_SET:-}" ]; then
    git -c http.extraheader="AUTHORIZATION: basic $(printf 'x-access-token:%s' "$GH_TOKEN" | base64 | tr -d '\n')" "$@"
  else
    git "$@"
  fi
}
REMOTE_SET=${REMOTE:+1}
REMOTE=${REMOTE:-https://github.com/$REPO.git}

# open_prs: the open PRs' numbers, one a line; fails when they can't be read.
open_prs() {
  if [ -n "${OPEN_PRS+x}" ]; then tr ' ,' '\n\n' <<<"$OPEN_PRS" | grep -E '^[0-9]+$' || true; return 0; fi
  local page=1 got
  while :; do
    got=$(gh api "repos/$REPO/pulls?state=open&per_page=100&page=$page" --jq '.[].number') || return 1
    [ -n "$got" ] || return 0
    printf '%s\n' "$got"
    [ "$(wc -l <<<"$got")" -lt 100 ] && return 0
    page=$((page + 1))
  done
}

# prune DIR CURRENT OPEN_FILE: drops PR folders that aren't open (when the
# list is known) and the oldest beyond KEEP. CURRENT, when set, stays.
prune_dir() {
  local dir=$1 current=$2 open=$3 d n at removed=()
  shopt -s nullglob
  for d in "$dir"/pr-*/; do
    d=${d%/} n=${d##*/pr-}
    [[ $n =~ ^[0-9]+$ ]] || continue
    [ "$n" = "$current" ] && continue
    if [ -n "$open" ] && ! grep -qxF "$n" "$open"; then rm -rf "$d"; removed+=("$n"); fi
  done
  if [ "$KEEP" -gt 0 ]; then
    local list=() i=0
    for d in "$dir"/pr-*/; do
      d=${d%/} n=${d##*/pr-}
      [[ $n =~ ^[0-9]+$ ]] || continue
      at=$(jq -r '.published_at // ""' "$d/.proofstack-pr.json" 2>/dev/null || true)
      list+=("${at:-0000} $n")
    done
    while read -r _ n; do
      [ -n "$n" ] || continue
      i=$((i + 1))
      if [ "$i" -gt "$KEEP" ] && [ "$n" != "$current" ]; then rm -rf "$dir/pr-$n"; removed+=("$n"); fi
    done < <(printf '%s\n' "${list[@]}" | sort -r)
    # the current PR always stays, so it may make KEEP+1 until the next run
  fi
  shopt -u nullglob
  [ ${#removed[@]} -eq 0 ] || echo "Removed the pages of PR $(printf '%s\n' "${removed[@]}" | sort -n | paste -sd' ' | sed 's/ /, /g')."
}

# index DIR: a page listing the PR folders, newest first. A page someone else
# put there is left alone.
write_index() {
  local dir=$1 f=$1/index.html d n
  if [ -f "$f" ] && ! grep -qF "$INDEX_MARK" "$f"; then return 0; fi
  {
    echo '<!doctype html>'
    echo "$INDEX_MARK"
    echo '<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">'
    echo '<title>Proofstack pages by pull request</title>'
    echo '<style>body{font:15px/1.5 system-ui,sans-serif;max-width:760px;margin:40px auto;padding:0 16px;color:#1f2328}a{color:#0969da}li{margin:4px 0}code{font-size:13px;color:#57606a}</style>'
    echo '</head><body><h1>Proofstack pages by pull request</h1><ul>'
    shopt -s nullglob
    for d in "$dir"/pr-*/; do
      d=${d%/} n=${d##*/pr-}
      [[ $n =~ ^[0-9]+$ ]] || continue
      jq -r --arg n "$n" '"\(.published_at // "") <li><a href=\"pr-\($n)/\">PR #\($n)</a> <code>\((.commit // "")[0:7] | gsub("[^0-9a-f]"; ""))</code> \(.published_at // "" | gsub("[^0-9TZ:-]"; ""))</li>"' "$d/.proofstack-pr.json" 2>/dev/null ||
        echo " <li><a href=\"pr-$n/\">PR #$n</a></li>"
    done | sort -r | cut -d' ' -f2-
    shopt -u nullglob
    echo '</ul></body></html>'
  } >"$f"
}

# update MODE [SITE]: fetches the branch, changes it and pushes, trying again
# when another job pushed first.
update() {
  local mode=$1 site=${2-} try work base owned dir open="" msg
  local tmp=$TMP_DIR
  local heads
  for try in 1 2 3 4 5; do
    # read each try, so a PR opened meanwhile isn't taken for closed
    open=""
    if open_prs >"$tmp/open"; then open=$tmp/open; else echo "::warning::Couldn't list the open PRs, so only the keep limit removes old folders."; fi
    work=$tmp/work-$try
    git init -q "$work"
    base=""
    heads=$(git_auth -C "$work" ls-remote --heads "$REMOTE" "refs/heads/$BRANCH") || die "Couldn't read $BRANCH from the remote."
    if [ -n "$heads" ]; then
      git_auth -C "$work" fetch -q --depth=1 "$REMOTE" "refs/heads/$BRANCH"
      base=$(git -C "$work" rev-parse FETCH_HEAD)
      git -C "$work" checkout -q --detach FETCH_HEAD
    fi
    owned=""
    if [ -z "$base" ] || [ -f "$work/.proofstack-pages" ]; then owned=1; fi
    dir=$work${PAGES_PATH:+/$PAGES_PATH}
    mkdir -p "$dir"
    if [ "$mode" = publish ]; then
      rm -rf "$dir/pr-$PR"
      mkdir -p "$dir/pr-$PR"
      cp -R "$site/." "$dir/pr-$PR/"
      jq -n --argjson pr "$PR" --arg commit "${COMMIT:-}" --arg at "${NOW:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}" \
        '{pr: $pr, commit: $commit, published_at: $at}' >"$dir/pr-$PR/.proofstack-pr.json"
      prune_dir "$dir" "$PR" "$open"
      msg="Proofstack pages for PR #$PR"
    else
      [ -z "${PR:-}" ] || rm -rf "$dir/pr-$PR"
      prune_dir "$dir" "" "$open"
      msg="Remove Proofstack pages of closed PRs"
    fi
    write_index "$dir"
    if [ -n "$owned" ]; then
      echo "This branch holds Proofstack's pages for each pull request (HONEY-243)." >"$work/.proofstack-pages"
      : >"$work/.nojekyll"
    fi
    git -C "$work" add -A
    if [ -n "$base" ] && git -C "$work" diff --cached --quiet "$base"; then echo "Nothing changed on $BRANCH."; return 0; fi
    local tree commit
    tree=$(git -C "$work" write-tree)
    local who=(-c user.name="github-actions[bot]" -c user.email="41898282+github-actions[bot]@users.noreply.github.com")
    if [ -n "$owned" ]; then
      commit=$(git "${who[@]}" -C "$work" commit-tree "$tree" -m "$msg")
      git_auth -C "$work" push -q --force-with-lease="refs/heads/$BRANCH:$base" "$REMOTE" "$commit:refs/heads/$BRANCH" 2>"$tmp/push.err" && return 0
    else
      commit=$(git "${who[@]}" -C "$work" commit-tree "$tree" -p "$base" -m "$msg")
      git_auth -C "$work" push -q "$REMOTE" "$commit:refs/heads/$BRANCH" 2>"$tmp/push.err" && return 0
    fi
    if ! grep -qE 'stale info|fetch first|non-fast-forward|cannot lock ref|failed to update ref' "$tmp/push.err"; then
      sed 's/^/  /' "$tmp/push.err" >&2
      die "Couldn't push to $BRANCH. The job needs contents: write, and the branch must allow pushes from Actions."
    fi
    echo "Another job changed $BRANCH first; trying again ($try)."
    sed 's/^/  /' "$tmp/push.err" >&2
    sleep "${PUBLISH_PAUSE:-$((try * 2))}"
  done
  die "Couldn't push to $BRANCH after 5 tries."
}

# pages_url: the PR folders' parent address, only when the Pages site serves
# BRANCH and the folder holding them; fails otherwise.
pages_url() {
  if [ -n "${PAGES_URL:-}" ]; then printf '%s' "${PAGES_URL%/}${PAGES_PATH:+/$PAGES_PATH}"; return 0; fi
  local u kind src sp rel
  gh api "repos/$REPO/pages" >"$TMP_DIR/pages.json" 2>/dev/null || return 1
  u=$(jq -r '.html_url // ""' "$TMP_DIR/pages.json")
  kind=$(jq -r '.build_type // "legacy"' "$TMP_DIR/pages.json")
  src=$(jq -r '.source.branch // ""' "$TMP_DIR/pages.json")
  sp=$(jq -r '.source.path // "/"' "$TMP_DIR/pages.json")
  [[ $u == https://* ]] || return 1
  if [ "$kind" != legacy ] || [ "$src" != "$BRANCH" ]; then
    local what="a workflow's site"
    [ "$kind" != legacy ] || what=$src
    echo "::warning::GitHub Pages serves $what ($kind), not the branch $BRANCH." >&2
    return 1
  fi
  sp=${sp#/} sp=${sp%/}
  if [ -z "$sp" ]; then rel=$PAGES_PATH
  elif [ "$PAGES_PATH" = "$sp" ]; then rel=""
  elif [[ $PAGES_PATH == "$sp"/* ]]; then rel=${PAGES_PATH#"$sp"/}
  else
    echo "::warning::GitHub Pages serves the /$sp folder of $BRANCH, and the pages are in /${PAGES_PATH}." >&2
    return 1
  fi
  printf '%s' "${u%/}${rel:+/$rel}"
}

TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

out() { [ -z "${GITHUB_OUTPUT:-}" ] || echo "$1" >>"$GITHUB_OUTPUT"; }

cmd=${1-}
case $cmd in
  enabled) enabled "${2-}" ;;
  publish)
    site=${2-}
    [ -n "$site" ] && [ -d "$site" ] || die "publish needs the site folder that \`proofstack publish --site\` wrote."
    check_settings; need_pr
    update publish "$site"
    if base=$(pages_url); then
      url="$base/pr-$PR"
      echo "Published PR #$PR's pages to $url/"
      out "url=$url"
    else
      echo "::warning::The pages are on $BRANCH, but GitHub Pages isn't serving them yet. In the repo's settings, under Pages, set the source to \"Deploy from a branch\" and pick $BRANCH${PAGES_PATH:+ (folder / or the one holding $PAGES_PATH)}, or give the url input."
      out "url="
    fi ;;
  prune)
    check_settings
    [[ -z ${PR:-} || ${PR:-} =~ ^[1-9][0-9]*$ ]] || die "PR must be a number."
    update prune ;;
  comment)
    file=${2-}
    [ -s "$file" ] || die "comment needs a file with the comment."
    check_settings; need_pr
    COMMENT_AUTHOR=${COMMENT_AUTHOR:-github-actions[bot]}
    body=$(cat "$file")
    grep -qxF "$MARK" <<<"$body" || body="$MARK"$'\n'"$body"
    id="" page=1
    while :; do
      gh api "repos/$REPO/issues/$PR/comments?per_page=100&page=$page" >"$TMP_DIR/comments.json" ||
        die "Couldn't read the PR's comments."
      id=$(jq -r --arg m "$MARK" --arg who "$COMMENT_AUTHOR" \
        '[.[] | select(.user.login == $who and (.body | startswith($m))) | .id] | first // empty' "$TMP_DIR/comments.json")
      [ -z "$id" ] || break
      [ "$(jq length "$TMP_DIR/comments.json")" -lt 100 ] && break
      page=$((page + 1))
    done
    if [ -n "$id" ]; then
      gh api -X PATCH "repos/$REPO/issues/comments/$id" -f body="$body" >/dev/null
      echo "Updated the PR comment."
    else
      gh api -X POST "repos/$REPO/issues/$PR/comments" -f body="$body" >/dev/null
      echo "Added the PR comment."
    fi ;;
  *) sed -n '2,25p' "$0" >&2; exit 2 ;;
esac
