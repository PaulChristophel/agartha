#!/usr/bin/env bash
# Fail if a pull request has commits that users notice, but adds nothing to changelog/.
# Usage: check-changelog-entry.sh NUMBER, with GH_REPO and GH_TOKEN for the GitHub CLI.
set -euo pipefail

number="$1"
label="no changelog"

labels="$(gh api "repos/$GH_REPO/issues/$number/labels" --paginate --jq '.[].name')"
if grep --quiet --line-regexp --fixed-strings "$label" <<< "$labels"; then
  echo "The pull request has the label \"$label\"."
  exit 0
fi

# The subjects that lead to a release, and breaking changes of any type. Dependency updates need no entry.
subjects="$(gh api "repos/$GH_REPO/pulls/$number/commits" --paginate --jq '.[].commit.message | split("\n")[0]')"
noticed="$(grep -E '^((feat|fix|perf|revert|security)(\([^)]*\))?|[a-z]+(\([^)]*\))?!):' <<< "$subjects" | grep -vE '^[a-z]+\(deps(-dev)?\):' || true)"
if [[ -z "$noticed" ]]; then
  echo "No commit of this pull request needs a changelog entry."
  exit 0
fi

files="$(gh api "repos/$GH_REPO/pulls/$number/files" --paginate --jq '.[] | select(.status != "removed") | .filename')"
fragments="$(grep -E '^changelog/[^/]+\.[a-z]+\.md$' <<< "$files" || true)"
if [[ -n "$fragments" ]]; then
  echo "Changelog entries:"
  echo "$fragments"
  exit 0
fi

echo "::error title=No changelog entry::Add changelog/$number.fixed.md, or another type (see changelog/README.md), or the label \"$label\" if nobody outside the project notices this."
echo "These commits need an entry:"
echo "$noticed"
exit 1
