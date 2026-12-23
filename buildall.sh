#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
bash ./modtidy.sh

while IFS= read -r -d '' script; do
    (
        cd -- "$(dirname -- "$script")"
        printf '%s\n' "$PWD"
        bash ./build.sh
    )
done < <(find . -type d \( -name .git -o -name .faktorial -o -name vendor \) -prune -o -type f -name build.sh -print0)
