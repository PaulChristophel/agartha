#!/usr/bin/env bash
# Update the tool versions at the top of both podmanfiles; quality.yaml reads them from there.
#
# Go stays on its minor version, and Node.js and pnpm on their major version. To move to a new line,
# change the version in both podmanfiles by hand once; this script follows from there.
set -euo pipefail

cd "$(dirname "$0")/../.."
files=(glibc.podmanfile musl.podmanfile)

fetch() { curl --fail --silent --show-error --location --retry 5 "$1"; }

current() { sed -nE "s/^ARG $1_VERSION=(.+)$/\1/p" glibc.podmanfile; }

image_exists() {
  local status
  status="$(curl --silent --location --retry 5 --output /dev/null --write-out '%{http_code}' \
    "https://hub.docker.com/v2/repositories/$1/tags/$2")"
  case "$status" in
    200) return 0 ;;
    404) return 1 ;;
    *) echo "Docker Hub answered $status for $1:$2" >&2; exit 1 ;;
  esac
}

# The tag suffix of a base image, such as -trixie or -alpine3.25, for each podmanfile.
suffixes() { sed -nE "s|^FROM docker.io/$1:v?\\$\{[A-Z_]+\}([^ ]*) AS .*|\1|p" "${files[@]}"; }

# update NAME VERSION [IMAGE [TAG_PREFIX]]
update() {
  local name="$1" new="$2" image="${3:-}" prefix="${4:-}" old suffix file
  old="$(current "$name")"
  if [[ ! "$old" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ || ! "$new" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "Unexpected version for $name: '$old' -> '$new'" >&2
    exit 1
  fi
  if [[ "$(printf '%s\n' "$old" "$new" | sort -V | tail -n 1)" == "$old" ]]; then
    echo "$name $old is current"
    return
  fi
  if [[ -n "$image" ]]; then
    while IFS= read -r suffix; do
      if ! image_exists "$image" "${prefix}${new}${suffix}"; then
        echo "::notice::$name $new has no image $image:${prefix}${new}${suffix} yet; staying on $old"
        return
      fi
    done < <(suffixes "$image")
  fi
  for file in "${files[@]}"; do
    sed -E "s/^ARG ${name}_VERSION=.*/ARG ${name}_VERSION=${new}/" "$file" > "$file.tmp"
    cat "$file.tmp" > "$file"
    rm "$file.tmp"
  done
  echo "$name $old -> $new"
}

# newer_line NAME CURRENT_LINE LATEST_LINE
newer_line() {
  if [[ "$(printf '%s\n' "$2" "$3" | sort -V | tail -n 1)" != "$2" ]]; then
    echo "::notice::$1 $3 is available; the project is on $2. Move to it by hand in both podmanfiles."
  fi
}

go_line="$(current GO | cut -d. -f1,2)"
go_releases="$(fetch 'https://go.dev/dl/?mode=json&include=all' | jq -r '.[] | select(.stable) | .version | ltrimstr("go")' | sort -V)"
update GO "$(awk -v line="$go_line." 'index($0, line) == 1' <<< "$go_releases" | tail -n 1)" library/golang
newer_line Go "$go_line" "$(tail -n 1 <<< "$go_releases" | cut -d. -f1,2)"

node_line="$(current NODE | cut -d. -f1)"
node_releases="$(fetch https://nodejs.org/dist/index.json | jq -r '.[].version | ltrimstr("v")' | grep -E '^[0-9]+\.[0-9]+\.[0-9]+$' | sort -V)"
update NODE "$(awk -v line="$node_line." 'index($0, line) == 1' <<< "$node_releases" | tail -n 1)" library/node
newer_line Node.js "$node_line" "$(tail -n 1 <<< "$node_releases" | cut -d. -f1)"

pnpm_line="$(current PNPM | cut -d. -f1)"
pnpm_tags="$(fetch https://registry.npmjs.org/-/package/pnpm/dist-tags)"
update PNPM "$(jq -er --arg tag "latest-$pnpm_line" '.[$tag]' <<< "$pnpm_tags")"
newer_line pnpm "$pnpm_line" "$(jq -er '.latest' <<< "$pnpm_tags" | cut -d. -f1)"

# The Go module proxy prefers stable versions, unlike GitHub's "latest release" for swag.
update GOLANGCI_LINT "$(fetch https://proxy.golang.org/github.com/golangci/golangci-lint/v2/@latest | jq -er '.Version | ltrimstr("v")')" \
  golangci/golangci-lint v
update SWAG "$(fetch https://proxy.golang.org/github.com/swaggo/swag/@latest | jq -er '.Version | ltrimstr("v")')"
