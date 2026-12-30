#!/usr/bin/env bash
# Open one pull request per outdated library, up to a cap.
# usage: open-library-updates.sh [--max N] [--packages "a b"] [--report FILE] [--open FILE] [--dry-run]
set -euo pipefail

max=10
packages=""
report=""
open_file=""
dry_run=0
root=$(cd "$(dirname "$0")/.." && pwd)
binary="${root}/libsonnet-gen"

while [ $# -gt 0 ]; do
  case "$1" in
    --max) max=$2; shift 2 ;;
    --packages) packages=$2; shift 2 ;;
    --report) report=$2; shift 2 ;;
    --open) open_file=$2; shift 2 ;;
    --binary) binary=$2; shift 2 ;;
    --dry-run) dry_run=1; shift ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

cd "${root}"
if [ -n "${report}" ]; then
  rows=$(cat "${report}")
elif [ -n "${packages}" ]; then
  cfg_args=()
  for pkg in ${packages}; do
    cfg_args+=(--config "libs/${pkg}/${pkg}.libsonnet-gen.json")
  done
  rows=$("${binary}" outdated "${cfg_args[@]}" --json)
else
  rows=$("${binary}" outdated --config 'libs/*/*.libsonnet-gen.json' --json)
fi

if [ -n "${open_file}" ]; then
  open_branches=$(cat "${open_file}")
else
  open_branches=$(gh pr list --repo "${GITHUB_REPOSITORY}" --state open --limit 100 --json headRefName --jq '.[].headRefName')
fi

selected=$(jq -r --arg packages "${packages}" --argjson max "${max}" --arg open "${open_branches}" '
  ($open | split("\n") | map(select(startswith("update/"))) | unique) as $open
  | ($packages | split(" ") | map(select(length > 0))) as $wanted
  | [ .[] | select(.status == "outdated" or .status == "missing") | .name ] | unique | sort as $names
  | [ $names[]
      | select($wanted == [] or (. as $name | $wanted | index($name)))
      | select(("update/" + .) as $branch | $open | index($branch) | not)
    ] as $ready
  | [$max - ($open | length), 0] | max as $room
  | $ready[:$room][]
' <<<"${rows}")

if [ -z "${selected}" ]; then
  echo "no library updates to open"
  exit 0
fi

if [ "${dry_run}" -eq 1 ]; then
  printf '%s\n' "${selected}"
  exit 0
fi

git config user.name "libsonnet-gen"
git config user.email "noreply@github.com"
base=$(git branch --show-current)
if [ -z "${base}" ]; then
  base=main
  git switch "${base}"
fi

while IFS= read -r name; do
  [ -n "${name}" ] || continue
  config="libs/${name}/${name}.libsonnet-gen.json"
  lock="libs/${name}/libsonnet-gen.lock"
  if ! "${binary}" update --config "${config}"; then
    echo "update failed: ${name}" >&2
    git checkout -- "${config}" || true
    if [ -f "${lock}" ]; then
      git checkout -- "${lock}" || true
    fi
    continue
  fi
  git add -- "${config}"
  if [ -f "${lock}" ]; then
    git add -- "${lock}"
  fi
  if git diff --cached --quiet; then
    echo "no file changes: ${name}"
    continue
  fi
  git switch -C "update/${name}"
  git commit -m "update(${name}): refresh upstream versions"
  git fetch --quiet origin "update/${name}" 2>/dev/null || true
  git push --force-with-lease -u origin "HEAD:update/${name}"
  gh pr create --repo "${GITHUB_REPOSITORY}" --base main --head "update/${name}" \
    --title "update(${name}): refresh upstream versions" \
    --body "Updates \`${name}\` from its upstream releases. Publishing waits until this pull request is merged."
  git switch "${base}"
done <<<"${selected}"
