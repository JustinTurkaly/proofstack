#!/usr/bin/env bash
# Checks publish.sh against a local git remote and a stand-in for gh, one
# case per argument, or every case. Nothing here touches GitHub.
#
#   test.sh [switch|first|again|closed|keep|existing|together|no-site|other-source|comment|bad-input|no-list]...
set -euo pipefail
cd "$(dirname "$0")"
here=$PWD
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export PATH="$here/testdata/bin:$PATH" FAKE_GH_LOG="$tmp/gh.log"
export REPO=acme/shop FAKE_PAGES_URL=https://acme.github.io/shop PUBLISH_PAUSE=0.1
unset GH_TOKEN GITHUB_OUTPUT OPEN_PRS PAGES_PATH KEEP BRANCH NOW 2>/dev/null || true

n=0
# remote: a new bare repo; sets $REMOTE.
remote() { n=$((n + 1)); export REMOTE=$tmp/remote-$n.git; git init -q --bare "$REMOTE"; }
# site NAME TEXT: a site folder like `proofstack publish` writes.
site() {
  local d=$tmp/site-$1
  rm -rf "$d"; mkdir -p "$d/SHOP-12"
  echo "<p>$2</p>" >"$d/SHOP-12/evidence.html"
  echo "<p>index</p>" >"$d/index.html"
  echo "$d"
}
pub() { PR=$1 NOW=${NOW:-2026-12-15T10:00:0$1Z} ./publish.sh publish "$2"; }
# show PATH: a file on the remote's branch
show() { git --git-dir="$REMOTE" show "${BRANCH:-gh-pages}:$1"; }
ls_tree() { git --git-dir="$REMOTE" ls-tree --name-only "${BRANCH:-gh-pages}"; }
commits() { git --git-dir="$REMOTE" rev-list --count "${BRANCH:-gh-pages}"; }
fail() { echo "github-pages $case: $1"; echo "$out"; exit 1; }

run_case() {
  case=$1 out=""
  : >"$FAKE_GH_LOG"
  case $case in
    switch)
      for v in on ON true Yes 1 " on "; do [ "$(./publish.sh enabled "$v")" = on ] || fail "\"$v\" should be on"; done
      for v in off "" false no 0 maybe; do [ "$(./publish.sh enabled "$v")" = off ] || fail "\"$v\" should be off"; done ;;
    first)
      remote
      export GITHUB_OUTPUT=$tmp/out-first
      out=$(OPEN_PRS="7" COMMIT=abc1234def pub 7 "$(site a 'first run')" 2>&1) || fail "failed"
      unset GITHUB_OUTPUT
      grep -q "Published PR #7's pages to https://acme.github.io/shop/pr-7/" <<<"$out" || fail "no link line"
      grep -qx 'url=https://acme.github.io/shop/pr-7' "$tmp/out-first" || fail "no url output"
      show pr-7/SHOP-12/evidence.html | grep -q 'first run' || fail "the page isn't in pr-7/"
      show .nojekyll >/dev/null || fail "no .nojekyll"
      show .proofstack-pages >/dev/null || fail "no branch marker"
      [ "$(show pr-7/.proofstack-pr.json | jq -r .commit)" = abc1234def ] || fail "no record of the commit"
      show index.html | grep -q 'href="pr-7/"' || fail "the index doesn't list PR 7"
      [ "$(commits)" = 1 ] || fail "expected one commit" ;;
    again)
      remote
      OPEN_PRS="7 8" pub 7 "$(site a 'first run')" >/dev/null
      echo old >"$tmp/site-a/old.html"
      OPEN_PRS="7 8" pub 7 "$(site a 'first run')" >/dev/null
      out=$(OPEN_PRS="7 8" pub 7 "$(site b 'second run')" 2>&1) || fail "failed"
      OPEN_PRS="7 8" pub 8 "$(site c 'other PR')" >/dev/null
      show pr-7/SHOP-12/evidence.html | grep -q 'second run' || fail "pr-7 wasn't replaced"
      ! show pr-7/old.html >/dev/null 2>&1 || fail "a file from the old pages stayed"
      show pr-8/SHOP-12/evidence.html | grep -q 'other PR' || fail "pr-8 missing"
      [ "$(commits)" = 1 ] || fail "the branch should stay one commit, has $(commits)"
      before=$(git --git-dir="$REMOTE" rev-parse gh-pages)
      out=$(OPEN_PRS="7 8" ./publish.sh prune 2>&1) || fail "prune failed"
      grep -q 'Nothing changed on gh-pages.' <<<"$out" || fail "a prune with nothing to do said nothing"
      [ "$(git --git-dir="$REMOTE" rev-parse gh-pages)" = "$before" ] || fail "a prune with nothing to do pushed" ;;
    closed)
      remote
      OPEN_PRS="7 8" pub 7 "$(site a one)" >/dev/null
      OPEN_PRS="7 8" pub 8 "$(site b two)" >/dev/null
      out=$(OPEN_PRS="8 9" pub 9 "$(site c three)" 2>&1) || fail "failed"
      grep -q 'Removed the pages of PR 7.' <<<"$out" || fail "didn't say it removed PR 7"
      [ "$(ls_tree | grep -c '^pr-')" = 2 ] || fail "expected pr-8 and pr-9: $(ls_tree | paste -sd' ')"
      out=$(PR=8 OPEN_PRS="9" ./publish.sh prune 2>&1) || fail "prune failed"
      ! ls_tree | grep -qx pr-8 || fail "the closed PR's folder stayed"
      ls_tree | grep -qx pr-9 || fail "an open PR's folder went"
      ! show index.html | grep -q 'pr-8/' || fail "the index still lists PR 8" ;;
    keep)
      remote
      for p in 1 2 3 4; do OPEN_PRS="1 2 3 4 5" KEEP=2 pub $p "$(site k$p "pr $p")" >/dev/null; done
      [ "$(ls_tree | grep '^pr-' | paste -sd' ')" = "pr-3 pr-4" ] || fail "expected the two newest, got $(ls_tree | grep '^pr-' | paste -sd' ')"
      # the PR being published always stays, even when it is the oldest
      out=$(OPEN_PRS="1 2 3 4 5" KEEP=1 NOW=2026-12-15T09:00:00Z PR=5 ./publish.sh publish "$(site k5 'pr 5')" 2>&1) || fail "failed"
      ls_tree | grep -qx pr-5 || fail "the current PR's folder was removed" ;;
    existing)
      # a branch that was there before: a docs site, with its own index
      remote
      w=$tmp/docs; git init -q "$w"; mkdir -p "$w/guide"
      echo '<h1>Docs</h1>' >"$w/index.html"; echo guide >"$w/guide/index.html"
      git -C "$w" add -A; git -C "$w" -c user.name=t -c user.email=t@example.com commit -qm docs
      git -C "$w" push -q "$REMOTE" HEAD:refs/heads/gh-pages
      export GITHUB_OUTPUT=$tmp/out-existing
      out=$(OPEN_PRS="5" PAGES_PATH=proofstack pub 5 "$(site e 'in a folder')" 2>&1) || fail "failed"
      unset GITHUB_OUTPUT
      grep -qx 'url=https://acme.github.io/shop/proofstack/pr-5' "$tmp/out-existing" || fail "the link doesn't name the folder"
      show proofstack/pr-5/SHOP-12/evidence.html | grep -q 'in a folder' || fail "page not under proofstack/"
      show index.html | grep -q '<h1>Docs</h1>' || fail "the docs index was changed"
      show guide/index.html >/dev/null || fail "the docs were changed"
      ! show .nojekyll >/dev/null 2>&1 || fail "added .nojekyll to someone else's branch"
      ! show .proofstack-pages >/dev/null 2>&1 || fail "claimed someone else's branch"
      [ "$(commits)" = 2 ] || fail "the docs history was rewritten" ;;
    together)
      remote
      OPEN_PRS="1 2 3" pub 3 "$(site t3 three)" >/dev/null
      for p in 1 2; do (OPEN_PRS="1 2 3" pub $p "$(site t$p "pr $p")" >"$tmp/together-$p.log" 2>&1 || echo JOB-FAILED >>"$tmp/together-$p.log") & done
      wait
      out=$(cat "$tmp"/together-*.log)
      ! grep -q JOB-FAILED <<<"$out" || fail "a job failed"
      [ "$(ls_tree | grep '^pr-' | paste -sd' ')" = "pr-1 pr-2 pr-3" ] || fail "lost a PR's pages: $(ls_tree | paste -sd' ')" ;;
    no-site)
      remote
      export GITHUB_OUTPUT=$tmp/out-nosite
      out=$(OPEN_PRS="4" FAKE_PAGES_URL="" pub 4 "$(site n none)" 2>&1) || fail "failed when Pages is off"
      unset GITHUB_OUTPUT
      grep -q 'GitHub Pages isn.t serving them yet' <<<"$out" || fail "didn't say Pages is off"
      grep -qx 'url=' "$tmp/out-nosite" || fail "url output should be empty"
      ls_tree | grep -qx pr-4 || fail "the pages weren't pushed" ;;
    other-source)
      # Pages serves another branch, or a folder without the pages: no link
      remote
      export GITHUB_OUTPUT=$tmp/out-other
      out=$(OPEN_PRS="4" FAKE_PAGES_BRANCH=main pub 4 "$(site o other)" 2>&1) || fail "failed"
      grep -q 'serves main (legacy), not the branch gh-pages' <<<"$out" || fail "didn't name the branch Pages serves"
      out=$(OPEN_PRS="4" FAKE_PAGES_KIND=workflow FAKE_PAGES_BRANCH="" pub 4 "$(site o other2)" 2>&1) || fail "failed"
      grep -q "serves a workflow's site" <<<"$out" || fail "didn't say a workflow serves the site"
      out=$(OPEN_PRS="4" FAKE_PAGES_SOURCE_PATH=/docs pub 4 "$(site o other3)" 2>&1) || fail "failed"
      grep -q 'serves the /docs folder' <<<"$out" || fail "didn't say the folder is wrong"
      # a docs folder holding the pages is fine: the link is relative to it
      : >"$GITHUB_OUTPUT"
      out=$(OPEN_PRS="4" FAKE_PAGES_SOURCE_PATH=/docs PAGES_PATH=docs/proofstack pub 4 "$(site o other4)" 2>&1) || fail "failed"
      unset GITHUB_OUTPUT
      [ "$(grep -c '^url=$' "$tmp/out-other")" = 0 ] || fail "gave an empty link for a folder Pages serves"
      grep -qx 'url=https://acme.github.io/shop/proofstack/pr-4' "$tmp/out-other" || fail "wrong link for a docs folder: $(cat "$tmp/out-other")" ;;
    comment)
      printf '### Proofstack\n\nhello\n' >"$tmp/c.md"
      out=$(PR=3 ./publish.sh comment "$tmp/c.md" 2>&1) || fail "failed"
      grep -q 'Added the PR comment.' <<<"$out" || fail "didn't add one"
      grep -q '^api -X POST repos/acme/shop/issues/3/comments -f body=<!-- proofstack-github-pages -->' "$FAKE_GH_LOG" || fail "the comment has no marker"
      : >"$FAKE_GH_LOG"
      out=$(PR=3 FAKE_COMMENTS='[{"id":11,"user":{"login":"github-actions[bot]"},"body":"<!-- proofstack-pages -->"},{"id":12,"user":{"login":"someone"},"body":"<!-- proofstack-github-pages -->\nquoted"},{"id":42,"user":{"login":"github-actions[bot]"},"body":"<!-- proofstack-github-pages -->\nold"}]' ./publish.sh comment "$tmp/c.md" 2>&1) || fail "failed"
      grep -q '^api -X PATCH repos/acme/shop/issues/comments/42 ' "$FAKE_GH_LOG" || fail "didn't update comment 42"
      ! grep -q 'comments/12 ' "$FAKE_GH_LOG" || fail "edited someone else's comment"
      ! grep -q 'POST' "$FAKE_GH_LOG" || fail "added a second comment" ;;
    bad-input)
      remote
      ! out=$(PR=abc ./publish.sh publish "$(site x x)" 2>&1) || fail "took a PR that isn't a number"
      ! out=$(PR=1 PAGES_PATH=../up ./publish.sh publish "$(site x x)" 2>&1) || fail "took a path outside the branch"
      ! out=$(PR=1 PAGES_PATH=x/.git ./publish.sh publish "$(site x x)" 2>&1) || fail "took a path into .git"
      ! out=$(PR=1 KEEP=lots ./publish.sh publish "$(site x x)" 2>&1) || fail "took a keep that isn't a number"
      ! out=$(PR=1 ./publish.sh publish "$tmp/nowhere" 2>&1) || fail "took a missing site folder"
      ! out=$(PR=1 REMOTE=$tmp/missing.git ./publish.sh publish "$(site x x)" 2>&1) || fail "went on when the remote can't be read"
      grep -q "Couldn't read gh-pages from the remote." <<<"$out" || fail "didn't say the remote can't be read"
      [ -z "$(git --git-dir="$REMOTE" for-each-ref)" ] || fail "pushed on bad input" ;;
    no-list)
      remote
      OPEN_PRS="1 2" pub 1 "$(site l1 one)" >/dev/null
      out=$(FAKE_PULLS_FAIL=1 pub 2 "$(site l2 two)" 2>&1) || fail "failed when the PR list failed"
      grep -q "Couldn't list the open PRs" <<<"$out" || fail "no warning"
      ls_tree | grep -qx pr-1 || fail "removed a folder without knowing the PR is closed" ;;
    *) echo "unknown case $case"; exit 2 ;;
  esac
  echo "github-pages $case: ok"
}

cases=("$@")
[ ${#cases[@]} -gt 0 ] || cases=(switch first again closed keep existing together no-site other-source comment bad-input no-list)
for c in "${cases[@]}"; do run_case "$c"; done
