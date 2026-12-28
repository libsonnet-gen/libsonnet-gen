#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cat >"${tmp}/report.json" <<'EOF'
[
  {"name": "beta", "status": "outdated"},
  {"name": "alpha", "status": "outdated"},
  {"name": "broken", "status": "error"},
  {"name": "current", "status": "up-to-date"}
]
EOF
printf 'update/beta\nupdate/other\n' >"${tmp}/open.txt"

got=$("${root}/scripts/open-library-updates.sh" --dry-run --max 10 --report "${tmp}/report.json" --open "${tmp}/open.txt")
test "${got}" = "alpha"

got=$("${root}/scripts/open-library-updates.sh" --dry-run --max 1 --report "${tmp}/report.json" --open "${tmp}/open.txt")
test "${got}" = "no library updates to open"

got=$("${root}/scripts/open-library-updates.sh" --dry-run --max 10 --packages "beta current" --report "${tmp}/report.json" --open /dev/null)
test "${got}" = "beta"
echo "library update selection passed"
