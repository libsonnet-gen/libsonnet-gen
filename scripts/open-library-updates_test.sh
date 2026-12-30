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

# Verify missing libsonnet-gen.lock does not crash git add or leave an error.
work="${tmp}/repo"
mkdir -p "${work}/scripts" "${work}/libs/nolock"
cp "${root}/scripts/open-library-updates.sh" "${work}/scripts/open-library-updates.sh"
chmod +x "${work}/scripts/open-library-updates.sh"
printf '{"description":"x"}\n' >"${work}/libs/nolock/nolock.libsonnet-gen.json"
printf '[{"name":"nolock","status":"outdated"}]\n' >"${tmp}/nolock-report.json"
cat >"${tmp}/stub-bin" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
chmod +x "${tmp}/stub-bin"
git -C "${work}" init -q -b main
git -C "${work}" config user.name test
git -C "${work}" config user.email test@example.com
git -C "${work}" add .
git -C "${work}" commit -qm init
got=$("${work}/scripts/open-library-updates.sh" --max 1 --report "${tmp}/nolock-report.json" --open /dev/null --binary "${tmp}/stub-bin")
test "${got}" = "no file changes: nolock"

# Verify --packages scopes outdated to only requested configs.
cat >"${tmp}/args-bin" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" >"${ARGS_FILE}"
printf '[{"name":"nolock","status":"outdated"}]\n'
EOF
chmod +x "${tmp}/args-bin"
got=$(ARGS_FILE="${tmp}/args.txt" "${work}/scripts/open-library-updates.sh" --dry-run --max 1 --packages "nolock" --open /dev/null --binary "${tmp}/args-bin")
test "${got}" = "nolock"
grep -qx 'libs/nolock/nolock.libsonnet-gen.json' "${tmp}/args.txt"
! grep -q '\*' "${tmp}/args.txt"
echo "library update selection passed"
