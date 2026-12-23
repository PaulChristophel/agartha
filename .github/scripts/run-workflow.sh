#!/usr/bin/env bash
# Start a workflow with workflow_dispatch and wait until it succeeds.
# Usage: run-workflow.sh WORKFLOW_FILE BRANCH COMMIT
#
# Pushes and merges made with GITHUB_TOKEN do not start workflows; workflow_dispatch does.
set -euo pipefail

workflow="$1" branch="$2" commit="$3"
runs="repos/$GITHUB_REPOSITORY/actions/workflows/$workflow/runs?event=workflow_dispatch&branch=$branch&head_sha=$commit"

newest() { gh api "$runs" --jq '[.workflow_runs[].id] | max // 0'; }

before="$(newest)"
gh workflow run "$workflow" --repo "$GITHUB_REPOSITORY" --ref "$branch"

run=0
for _ in {1..30}; do
  sleep 5
  run="$(newest)"
  if ((run > before)); then break; fi
done
if ((run <= before)); then
  echo "::error::$workflow did not start on $branch at $commit"
  exit 1
fi
echo "Waiting for $GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$run"

# The timeout of the calling job limits this loop. A failed request is tried again.
while true; do
  state="$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$run" --jq '.status + " " + (.conclusion // "")' || true)"
  case "$state" in
    "completed success") exit 0 ;;
    completed*) echo "::error::$workflow finished with: ${state#completed }"; exit 1 ;;
  esac
  sleep 20
done
