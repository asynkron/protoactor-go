#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

# Tidy existing modules without implicitly upgrading dependencies with go get.
# NUL-delimited paths preserve worktrees and module directories with spaces.
while IFS= read -r -d '' module; do
    (
        cd -- "$(dirname -- "$module")"
        go mod tidy
    )
done < <(find . -type d \( -name .git -o -name .faktorial -o -name vendor \) -prune -o -type f -name go.mod -print0)
