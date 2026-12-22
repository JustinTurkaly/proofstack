#!/usr/bin/env bash
# Written by `proofstack emit --to xcuitest`. Run it on the Mac that ran the
# tests: it takes the results out of the result bundle as plain files, which
# `proofstack run` reads on any machine.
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
find "$out/attachments" -type f -iname '*.png' -exec sips -Z 1600 {} \; >/dev/null 2>&1 || true
find "$out/attachments" -type f -iname '*.heic' -exec sips -s format jpeg -Z 1600 {} --out {} \; >/dev/null 2>&1 || true
printf '{"commit":"%s","xcode":"%s"}\n' \
  "$(git -C "$here" rev-parse HEAD 2>/dev/null || true)" \
  "$(xcodebuild -version 2>/dev/null | head -1 || true)" > "$out/export.json"
echo "Saved the results to $out"
