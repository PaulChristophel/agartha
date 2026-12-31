#!/usr/bin/env bash
# Look for known vulnerabilities, report all of them and fail only for those that someone can fix.
# Usage: scan-vulnerabilities.sh go | web | image OCI_ARCHIVE
#
# These fail:
#   go     Agartha calls the vulnerable function, and a fixed version exists (Go has no severities)
#   web    high or critical, in a package that ships to browsers, and a fixed version exists
#   image  high or critical, in a package of the distribution, and a fixed version exists. The Go
#          modules in the binary are only reported here, because "go" also knows what is called.
#
# IDs in .github/vulnerability-exceptions.txt never fail. With REPORT_ONLY=true nothing does.
# Needs govulncheck, pnpm or grype in PATH, and jq.
set -euo pipefail

kind="${1:?}"
exceptions="$(dirname "$0")/../vulnerability-exceptions.txt"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Each filter returns a list of {id, package, version, fix, severity, title, fails}.
case "$kind" in
  go)
    title="Go code"
    govulncheck -format json ./... > "$work/scan.json"
    jq -s '
      (map(select(.osv).osv | {(.id): .summary}) | add // {}) as $titles
      | map(select(.finding).finding)
      | group_by([.osv, .trace[0].module])
      | map(
          any(.[]; .trace[0].function) as $called
          | (map(.fixed_version // empty) | first // "") as $fix
          | {id: .[0].osv, package: .[0].trace[0].module, version: .[0].trace[0].version, fix: $fix,
             severity: (if $called then "called" else "not called" end), title: $titles[.[0].osv],
             fails: ($called and $fix != "")})
    ' "$work/scan.json" > "$work/findings.json"
    ;;
  web)
    title="Frontend packages"
    # It also exits with 1 if it finds something, so look at the output instead.
    pnpm --dir web audit --json > "$work/scan.json" || true
    if ! jq -e '.advisories | type == "object"' "$work/scan.json" > /dev/null; then
      echo "::error::pnpm audit failed"
      cat "$work/scan.json"
      exit 1
    fi
    jq '
      [.advisories[]
        | all(.findings[]; .dev) as $dev
        | (.patched_versions // "" | if . == "<0.0.0" then "" else . end) as $fix
        | {id: .github_advisory_id, package: .module_name, version: ([.findings[].version] | unique | join(", ")),
           fix: $fix, severity: (.severity + (if $dev then ", development only" else "" end)), title,
           fails: (($dev | not) and $fix != "" and (.severity | IN("high", "critical")))}]
    ' "$work/scan.json" > "$work/findings.json"
    ;;
  image)
    title="Image ${IMAGE_TITLE:-}"
    grype "oci-archive:${2:?}" --quiet --output json --file "$work/scan.json"
    jq '
      [.matches[]
        | (.vulnerability.fix | if .state == "fixed" then .versions | join(", ") else "" end) as $fix
        | {id: .vulnerability.id, package: .artifact.name, version: .artifact.version, fix: $fix,
           severity: (.vulnerability.severity | ascii_downcase), title: "",
           fails: (.artifact.type != "go-module" and $fix != ""
                   and (.vulnerability.severity | IN("High", "Critical")))}]
      | unique
    ' "$work/scan.json" > "$work/findings.json"
    ;;
  *)
    echo "Unknown scan: $kind" >&2
    exit 2
    ;;
esac

sed -E 's/#.*//' "$exceptions" | awk 'NF { print $1 }' | jq -R . | jq -s . > "$work/exceptions.json"
jq --slurpfile exceptions "$work/exceptions.json" '
  map(.id as $id | .excepted = ($exceptions[0] | index($id) != null) | .fails = (.fails and (.excepted | not)))
  | sort_by(.package, .id)
' "$work/findings.json" > "$work/result.json"

table() {
  echo "| ID | Package | Version | Fixed in | Severity | |"
  echo "| --- | --- | --- | --- | --- | --- |"
  jq -r "$1"' | "| " + ([.id, .package, .version, (if .fix == "" then "no fix" else .fix end), .severity,
    .title + (if .excepted then " (exception)" else "" end)] | map(tostring | gsub("\\|"; "\\|")) | join(" | ")) + " |"' \
    "$work/result.json"
}

failing="$(jq 'map(select(.fails)) | length' "$work/result.json")"
others="$(jq 'map(select(.fails | not)) | length' "$work/result.json")"
{
  echo "### $title: $failing to fix, $others for information"
  if ((failing > 0)); then
    echo
    table '.[] | select(.fails)'
  fi
  if ((others > 0)); then
    echo
    echo "<details><summary>For information</summary>"
    echo
    table '.[] | select(.fails | not)'
    echo
    echo "</details>"
  fi
  echo
} | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"

if ((failing > 0)); then
  level=error
  if [[ "${REPORT_ONLY:-false}" == true ]]; then level=warning; fi
  jq -r --arg level "$level" '.[] | select(.fails)
    | "::\($level) title=Vulnerability::\(.id) in \(.package) \(.version), fixed in \(.fix)"' "$work/result.json"
  if [[ "$level" == error ]]; then exit 1; fi
fi
