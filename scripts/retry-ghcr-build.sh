#!/usr/bin/env bash
# Retry only transient GHCR rate limits; preserve every other build failure.
set -euo pipefail

log=$(mktemp)
trap 'rm -f -- "$log"' EXIT

for attempt in 1 2 3; do
    if "$@" 2>&1 | tee "$log"; then
        exit 0
    else
        status=$?
    fi
    if (( attempt == 3 )) || ! grep -Eq 'https://ghcr\.io/.*429 Too Many Requests' "$log"; then
        exit "$status"
    fi
    if (( attempt == 1 )); then delay=10; else delay=30; fi
    printf 'GHCR returned HTTP 429; retrying the build in %s seconds (attempt %s/3).\n' "$delay" "$((attempt + 1))" >&2
    sleep "$delay"
done
