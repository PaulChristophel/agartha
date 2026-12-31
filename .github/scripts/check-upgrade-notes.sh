#!/usr/bin/env bash
# Show the upgrade notes in the commits of a pull request, and fail if Release Please would lose one.
# Usage: check-upgrade-notes.sh BASE HEAD
#
# Release Please reads "upgrade: text" as a commit of its own only if the note is a single line and
# nothing but other footers follows it. Otherwise it drops the note, or a part of it, without a word.
set -euo pipefail

range="$1..$2"
footer='^(BREAKING[ -]CHANGE|[A-Za-z][A-Za-z-]*)(\([^()]*\))?!?: [^ ]'
bad=0
notes=""

while IFS= read -r commit; do
  message="$(git show --no-show-signature --no-patch --format=%B "$commit")"
  found="$(grep -iE '^upgrade(\([^()]*\))?!?:' <<< "$message" || true)"
  if [[ -z "$found" ]]; then continue; fi
  notes+="$(sed -E 's/^[^:]*: */- /' <<< "$found")"$'\n'
  rest="$(awk 'seen && NF { print } tolower($0) ~ /^upgrade(\([^()]*\))?!?:/ { seen = 1 }' <<< "$message" \
    | grep -vE "$footer" || true)"
  if [[ -n "$rest" ]]; then
    bad=1
    echo "::error title=Upgrade note::Commit ${commit:0:12} has text after an upgrade note. Write each note on one line, as the last thing before footers such as Co-Authored-By."
    echo "$rest"
  fi
done < <(git rev-list --no-merges --reverse "$range")

{
  echo "### Upgrade notes in this pull request"
  echo
  echo "${notes:-None. If administrators have to do something before or after the update, add a note (see CONTRIBUTING.md).}"
} | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
exit "$bad"
