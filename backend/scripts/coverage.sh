#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname -- "${BASH_SOURCE[0]}")/.."

minimum="${COVERAGE_MIN:-70}"
profile="${COVERAGE_PROFILE:-coverage.out}"

if [[ -z "${TEST_DATABASE_URL:-}" ]]; then
    echo "TEST_DATABASE_URL is not set: database integration tests will be skipped and coverage will be lower." >&2
fi

go test -count=1 -p 1 -coverpkg=./... -coverprofile="$profile" ./...

total="$(go tool cover -func="$profile" | awk '/^total:/ { sub("%", "", $NF); print $NF }')"
summary="Backend statement coverage: ${total}% (minimum ${minimum}%)"
echo "$summary"
if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    echo "### $summary" >> "$GITHUB_STEP_SUMMARY"
fi

if ! awk -v total="$total" -v minimum="$minimum" 'BEGIN { exit !(total + 0 >= minimum + 0) }'; then
    echo "Coverage ${total}% is below the ${minimum}% minimum." >&2
    exit 1
fi
