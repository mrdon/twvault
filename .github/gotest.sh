#!/usr/bin/env bash
# Runs go test with the given arguments, printing each package's result,
# the full output of any failing test, and the slowest tests, so CI
# logs show where the time goes without -v's noise.
set -uo pipefail
json=$(mktemp)
go test -json "$@" >"$json"
status=$?

# Package results, as plain go test prints them.
jq -r 'select(.Test == null and (.Action == "pass" or .Action == "fail" or .Action == "skip"))
  | "\(.Action)\t\(.Package)\t\(.Elapsed // 0)s"' "$json"

# Build errors and failing tests' output.
jq -r 'select(.Action == "fail") | [.Package, (.Test // "")] | @tsv' "$json" |
	while IFS=$'\t' read -r pkg test; do
		echo "--- FAIL output: $pkg $test"
		jq -j --arg p "$pkg" --arg t "$test" \
			'select(.Action == "output" and .Package == $p and (.Test // "") == $t) | .Output' "$json"
	done

echo "--- slowest tests"
jq -r 'select(.Test != null and (.Test | contains("/") | not) and (.Action == "pass" or .Action == "fail"))
  | "\(.Elapsed)\t\(.Action)\t\(.Package | sub(".*/twvault/"; ""))\t\(.Test)"' "$json" |
	sort -rn | head -40
rm -f "$json"
exit $status
