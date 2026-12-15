#!/usr/bin/env bash
# Every non-local "uses:" must be pinned to a full commit SHA with a version
# comment. Usage: check-action-pins.sh [WORKFLOWS_DIR]
set -euo pipefail

dir=${1:-.github/workflows}
good='^[[:space:]]*-?[[:space:]]*uses:[[:space:]]+[^[:space:]@]+@[0-9a-f]{40}[[:space:]]+#[[:space:]]*v[0-9]'
bad=0
files=0
for f in "$dir"/*.yml "$dir"/*.yaml; do
  [ -f "$f" ] || continue
  files=$((files + 1))
  n=0
  while IFS= read -r line || [ -n "$line" ]; do
    n=$((n + 1))
    trimmed=${line#"${line%%[![:space:]]*}"}
    case "$trimmed" in
      "#"*) continue ;;
      *uses:*) ;;
      *) continue ;;
    esac
    if printf '%s\n' "$line" | grep -Eq '^[[:space:]]*-?[[:space:]]*uses:[[:space:]]+\./'; then
      continue
    fi
    if ! printf '%s\n' "$line" | grep -Eq "$good"; then
      echo "$f:$n: $line"
      bad=1
    fi
  done < "$f"
done
if [ "$files" -eq 0 ]; then
  echo "check-action-pins: no workflow files in $dir" >&2
  exit 1
fi
exit "$bad"
