#!/bin/sh
# Collect the three example branches' usage into the folder $1.
set -e
f=examples/token-tracker/fixtures
for b in claude/honey-901-price-rounding claude/honey-901-rounding-docs claude/honey-902-tax-label; do
  ci=""
  [ "$b" = claude/honey-901-price-rounding ] && ci="--ci $f/ci-41.json --pr 41"
  proofstack usage collect --logs "$f/logs" --branch "$b" --project shop --cwd /work/shop,/work/shop-review $ci \
    -o "$1/$(echo "$b" | tr / -).json" > /dev/null
done
