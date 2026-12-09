#!/usr/bin/env bash
# Writes the Markdown summary of the boot test reports in the directory $1 (one <short>.json per game, written by the
# test job) to stdout. Exits with 1 when a game failed that is not a known failure, or failed in another phase than
# its known failure (the first phase that failed counts; the phases after it are skipped).
set -euo pipefail
dir=$1
config="$(dirname "$0")/config.json"
shopt -s nullglob
reports=("$dir"/*.json)

echo "| Game | Result | Phases | Duration |"
echo "|---|---|---|---|"
failed=0
for report in "${reports[@]}"; do
  short=$(jq -r .short "$report")
  ok=$(jq -r .ok "$report")
  known=$(jq -r --arg s "$short" '.knownFailures[$s].reason // ""' "$config")
  known_phase=$(jq -r --arg s "$short" '.knownFailures[$s].phase // ""' "$config")
  failed_phase=$(jq -r '[.phases[] | select(.status == "fail")][0].name // ""' "$report")
  skipped=$(jq -r '.skipped // ""' "$report")
  if [[ -n $skipped ]]; then
    result="⏭️ skipped: $skipped"
  elif [[ $ok == true ]]; then
    result="✅ ok"
  elif [[ -n $known && $failed_phase == "$known_phase" ]]; then
    result="⚠️ known failure ($known_phase): $known"
  else
    result="❌ failed"
    failed=$((failed + 1))
  fi
  phases=$(jq -r '[.phases[] | "\(.name) \(.status)" + (if .error then " (\(.error | gsub("[|\n]"; " ") | .[0:120]))" else "" end)] | join("<br>")' "$report")
  duration=$(jq -r '[.phases[].durationMs] | add // 0 | . / 1000 | floor | "\(. / 60 | floor) min \(. % 60) s"' "$report")
  echo "| $short | $result | $phases | $duration |"
done
if [[ ${#reports[@]} -eq 0 ]]; then
  echo "| – | no game changed | | |"
fi
for short in $(jq -r '.skip | keys[]' "$config"); do
  echo "| $short | ⏭️ skipped: $(jq -r --arg s "$short" '.skip[$s]' "$config") | | |"
done
[[ $failed -eq 0 ]]
