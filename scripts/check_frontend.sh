#!/usr/bin/env bash

set -uo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
webui="$root/cmd/webui"
fail=0

echo '── 1/2 JS syntax (node --check) ──'
while IFS= read -r -d '' f; do
  if ! node --check "$f" 2>&1; then
    echo "SYNTAX FAIL: ${f#"$root"/}"
    fail=1
  fi
done < <(find "$webui/static/js" -name '*.js' ! -path '*/vendor/*' -print0)

echo '── 2/2 runtime vendor assets ──'
vendor_count=0
if [ -d "$webui/static/vendor" ]; then
  while IFS= read -r -d '' f; do
    vendor_count=$((vendor_count + 1))
    if [ ! -s "$f" ]; then
      echo "MISSING/EMPTY vendor: ${f#"$webui"/}"
      fail=1
    fi
  done < <(find "$webui/static/vendor" -type f -print0)
fi
if [ "$vendor_count" -eq 0 ]; then
  echo "MISSING/EMPTY vendor: static/vendor has no runtime assets"
  fail=1
fi

if [ "$fail" -ne 0 ]; then
  echo 'fe-check FAILED'
  exit 1
fi
echo 'fe-check OK'
