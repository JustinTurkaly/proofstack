#!/usr/bin/env bash
# Written by `proofstack emit --to xcuitest`. Run it on the Mac that ran the
# tests: it takes the results out of the result bundle as plain files, which
# `proofstack run` reads on any machine. Run it at the commit you tested:
# the results are saved as proof of the commit that is checked out.
#
#   xcodebuild test -scheme App -destination 'platform=macOS' -resultBundlePath App.xcresult
#   ./export-results.sh App.xcresult
set -euo pipefail
[ $# -eq 1 ] || { echo "usage: export-results.sh RESULT.xcresult" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
out=$here/results
[ ! -e "$out" ] || [ -e "$out/tests.json" ] || { echo "$out holds something else; move it away first" >&2; exit 2; }
rm -rf -- "${here:?}/results"
mkdir -p "$out"
xcrun xcresulttool get test-results tests --path "$1" --compact > "$out/tests.json"
xcrun xcresulttool export attachments --path "$1" --output-path "$out/attachments"
# Pictures as a page can show them: no wider than it needs, and never HEIC.
find "$out/attachments" -type f -iname '*.png' | while read -r f; do
  size=$(sips -g pixelWidth -g pixelHeight "$f" | awk '/pixel/ && $2 > m { m = $2 } END { print m + 0 }') || continue
  [ "$size" -le 1600 ] || sips -Z 1600 "$f" >/dev/null || true
done
find "$out/attachments" -type f -iname '*.heic' -exec sips -s format jpeg {} --out {} \; >/dev/null 2>&1 || true
dirty=false
[ -z "$(git -C "$here" status --porcelain --untracked-files=no 2>/dev/null || true)" ] || dirty=true
printf '{"commit":"%s","dirty":%s,"xcode":"%s"}\n' \
  "$(git -C "$here" rev-parse HEAD 2>/dev/null || true)" "$dirty" \
  "$(xcodebuild -version 2>/dev/null | head -1 || true)" > "$out/export.json"
echo "Saved the results to $out"
