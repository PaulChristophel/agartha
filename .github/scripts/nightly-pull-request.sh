#!/usr/bin/env bash
# Commit the updated files in the working tree and open or update the nightly pull request.
# Without changes, close a pull request that master has caught up with.
set -euo pipefail

: "${BRANCH:?}" "${COMMIT_EMAIL:?}" "${COMMIT_SUBJECT:?}" "${GH_TOKEN:?}"
export GH_REPO="$GITHUB_REPOSITORY"

summary() { echo "$1" | tee -a "$GITHUB_STEP_SUMMARY"; }

number="$(gh pr list --head "$BRANCH" --base master --state open --json number --jq '.[0].number // empty')"

if [[ -z "$(git status --porcelain --untracked-files=no)" ]]; then
  if [[ -n "$number" ]]; then
    gh pr close "$number" --comment "master has all of these updates now."
  fi
  summary "Everything is up to date."
  exit 0
fi

remote="refs/remotes/origin/$BRANCH"
if git fetch --quiet origin "+refs/heads/$BRANCH:$remote" 2> /dev/null; then
  # Someone may have fixed the update on its branch. A forced push would throw that away.
  others="$(git log --no-show-signature --format='%h %ae %s' "HEAD..$remote" | awk -v bot="$COMMIT_EMAIL" '$2 != bot')"
  if [[ -n "$others" ]]; then
    echo "::warning::$BRANCH has commits by other people, so it stays as it is. Merge the pull request or delete the branch."
    summary "Not updated: $BRANCH has commits by other people."
    exit 0
  fi
fi

git config user.name "github-actions[bot]"
git config user.email "$COMMIT_EMAIL"
git commit --quiet --all --message "$COMMIT_SUBJECT"

# Keep the checks of the last night if nothing is new.
if git rev-parse --quiet --verify "$remote" > /dev/null \
  && [[ "$(git rev-parse "$remote^{tree}" "$remote^")" == "$(git rev-parse 'HEAD^{tree}' HEAD^)" ]]; then
  echo "The branch has the same updates already."
else
  git push --quiet --force origin "HEAD:refs/heads/$BRANCH"
fi

body="$RUNNER_TEMP/body.md"
{
  echo "Updates within the version ranges of the project, from \`nightly.yaml\`. Merging it makes Release Please propose a patch release."
  echo
  if [[ "${STARTS_CHECKS:-false}" != true ]]; then
    echo "**The checks wait for you:** choose **Approve workflows to run** below."
    echo
  fi
  echo '```'
  git show --no-show-signature --stat --format= HEAD
  echo '```'
} > "$body"

if [[ -n "$number" ]]; then
  gh pr edit "$number" --title "$COMMIT_SUBJECT" --body-file "$body"
  summary "Updated pull request $number."
else
  summary "Opened $(gh pr create --base master --head "$BRANCH" --title "$COMMIT_SUBJECT" --body-file "$body")"
fi
