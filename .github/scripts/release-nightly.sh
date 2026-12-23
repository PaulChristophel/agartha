#!/usr/bin/env bash
# Release the nightly dependency updates on master as the next patch version.
#
# The release is left for a person if master also holds other unreleased commits, or if Release Please
# proposes anything other than the next patch version.
set -euo pipefail

: "${COMMIT_EMAIL:?}" "${COMMIT_SUBJECT:?}"
scripts="$(cd "$(dirname "$0")" && pwd)"
export GH_REPO="$GITHUB_REPOSITORY"

summary() { echo "$1" | tee -a "$GITHUB_STEP_SUMMARY"; }

git fetch --quiet --tags origin master
master="$(git rev-parse origin/master)"
version="$(git show "$master:.release-please-manifest.json" | jq -er '.["."]')"
if ! git rev-parse --quiet --verify "refs/tags/v$version" > /dev/null; then
  echo "::error::v$version is in the manifest but has no tag; finish that release first"
  exit 1
fi

commits="$(git log --no-show-signature --format='%ae %s' "v$version..$master")"
if [[ -z "$commits" ]]; then
  summary "Nothing to release since v$version."
  exit 0
fi
others="$(grep -vFx "$COMMIT_EMAIL $COMMIT_SUBJECT" <<< "$commits" || true)"
if [[ -n "$others" ]]; then
  echo "::notice::master has other unreleased commits, so the release pull request is left for you to merge"
  summary "Not released: master has unreleased commits besides the nightly updates."
  # The update was pushed with GITHUB_TOKEN, so refresh the release pull request here.
  "$scripts/run-workflow.sh" release.yml master "$master"
  exit 0
fi

next="${version%.*}.$((${version##*.} + 1))"

# The first run opens or updates the release pull request.
"$scripts/run-workflow.sh" release.yml master "$master"

pr="$(gh pr list --head release-please--branches--master --base master --state open \
  --json number,headRefOid --jq '.[0] | select(.) | "\(.number) \(.headRefOid)"')"
if [[ -z "$pr" ]]; then
  echo "::error::Release Please did not open a release pull request"
  exit 1
fi
read -r number head <<< "$pr"

proposed="$(gh api -H 'Accept: application/vnd.github.raw+json' \
  "repos/$GITHUB_REPOSITORY/contents/.release-please-manifest.json?ref=$head" | jq -er '.["."]')"
if [[ "$proposed" != "$next" ]]; then
  echo "::error::Release Please proposes $proposed instead of $next; pull request $number is left open"
  exit 1
fi
if [[ "$(git ls-remote origin refs/heads/master | cut -f1)" != "$master" ]]; then
  echo "::error::master changed during the release; pull request $number is left open"
  exit 1
fi

# GitHub needs a moment to work out whether a new pull request can be merged.
merged=false
for _ in {1..6}; do
  if gh pr merge "$number" --merge --match-head-commit "$head"; then
    merged=true
    break
  fi
  sleep 10
done
if [[ "$merged" != true ]]; then
  echo "::error::Pull request $number could not be merged"
  exit 1
fi

# The second run tags the release, tests it again and publishes the images.
merge="$(gh pr view "$number" --json mergeCommit --jq .mergeCommit.oid)"
"$scripts/run-workflow.sh" release.yml master "$merge"
gh release view "v$next" --json url --jq .url
summary "Released v$next."
