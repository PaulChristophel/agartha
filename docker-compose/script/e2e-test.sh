#!/usr/bin/env bash
# Test Agartha with a real Salt master, salt-api, a minion with Ansible and PostgreSQL.
#
# Everything runs in containers with a project name, network, volume and passwords of its own, which
# are removed at the end. It starts with the last release, which then gets updated to this version; set
# AGARTHA_E2E_RELEASE to the tag of another image to update from that one. Needs Podman with a compose provider, Go, Node.js, pnpm, curl and OpenSSL.
set -euo pipefail

cd "$(dirname "$0")/../.."

work="$(mktemp -d "${TMPDIR:-/tmp}/agartha-e2e.XXXXXX")"
project="agartha-e2e-$(openssl rand -hex 4)"
started=false

release="docker.io/pcm0/agartha:${AGARTHA_E2E_RELEASE:-latest}"
# The container runs this file. First it is the last release.
export E2E_BINARY="$work/agartha"
E2E_DB_PASSWORD="$(openssl rand -hex 16)"
E2E_HTTP_SECRET="$(openssl rand -hex 32)"
E2E_CREDENTIALS_KEY="$(openssl rand -base64 32)"
E2E_DELIVERY_KEY="$(openssl rand -base64 32)"
AGARTHA_E2E_USER=e2e
AGARTHA_E2E_PASSWORD="$(openssl rand -hex 16)"
AGARTHA_E2E_SECRET="$(openssl rand -hex 16)"
export E2E_DB_PASSWORD E2E_HTTP_SECRET E2E_CREDENTIALS_KEY E2E_DELIVERY_KEY
# What the test before the update leaves for the one after it.
AGARTHA_E2E_STATE="$work/state.json"
export AGARTHA_E2E_USER AGARTHA_E2E_PASSWORD AGARTHA_E2E_SECRET AGARTHA_E2E_STATE

# Forgejo needs a certificate. Both the names for Agartha and the test are in it.
export E2E_GIT_CERTIFICATES="$work/certificates"
mkdir "$E2E_GIT_CERTIFICATES"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=forgejo -addext "subjectAltName=DNS:forgejo,IP:127.0.0.1" \
  -keyout "$E2E_GIT_CERTIFICATES/git.key" -out "$E2E_GIT_CERTIFICATES/git.crt" 2> /dev/null
# Forgejo runs as another user. The key is gone after the test.
chmod 755 "$E2E_GIT_CERTIFICATES"
chmod 644 "$E2E_GIT_CERTIFICATES/git.key"
AGARTHA_E2E_GIT_CERTIFICATE="$E2E_GIT_CERTIFICATES/git.crt"
export AGARTHA_E2E_GIT_CERTIFICATE

compose() { PODMAN_COMPOSE_WARNING_LOGS=false podman compose --file docker-compose-e2e.yaml --project-name "$project" "$@"; }

# redact removes the passwords of this run, and anything that looks like a session or Salt token.
redact() {
  sed -e "s|$E2E_DB_PASSWORD|[redacted]|g" -e "s|$E2E_HTTP_SECRET|[redacted]|g" \
    -e "s|$E2E_CREDENTIALS_KEY|[redacted]|g" -e "s|$E2E_DELIVERY_KEY|[redacted]|g" \
    -e "s|$AGARTHA_E2E_PASSWORD|[redacted]|g" -e "s|$AGARTHA_E2E_SECRET|[redacted]|g" |
    sed -E -e 's/eyJ[A-Za-z0-9_.-]+/[token]/g' -e 's/[0-9a-f]{64,}/[token]/g' \
      -e "s/session_id = '[^']*'/session_id = '[token]'/g"
}

finish() {
  local status=$? service
  trap - EXIT INT TERM
  if [[ "$started" == true ]]; then
    if [[ $status -ne 0 ]]; then
      for service in db salt-master salt-api salt-minion forgejo agartha; do
        echo "==> The last lines of $service"
        compose logs --tail 200 "$service" 2>&1 | redact || true
      done
    fi
    echo "==> Remove the containers"
    compose down --volumes --timeout 2 > "$work/down.log" 2>&1 || {
      cat "$work/down.log"
      echo "Not everything of the project $project could be removed" >&2
    }
  fi
  rm -rf "$work"
  exit "$status"
}
trap finish EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# wait_for SECONDS WHAT COMMAND...
wait_for() {
  local limit=$((SECONDS + $1)) what="$2"
  shift 2
  until "$@" > /dev/null 2>&1; do
    if ((SECONDS >= limit)); then
      echo "$what didn't get ready in time" >&2
      return 1
    fi
    sleep 1
  done
}

toolchain() { sed -nE "s/^ARG $1_VERSION=(.+)$/\1/p" glibc.podmanfile; }

# overlay lists the web pages of this run for Go, and other files given as pairs of paths.
overlay() {
  local file separator=""
  printf '{"Replace": {'
  while IFS= read -r -d '' file; do
    printf '%s"%s": "%s"' "$separator" "$PWD/web/dist/${file#"$work/dist/"}" "$file"
    separator=", "
  done < <(find "$work/dist" -type f -print0)
  while (($# > 1)); do
    printf '%s"%s": "%s"' "$separator" "$1" "$2"
    separator=", "
    shift 2
  done
  printf '}}'
}

echo "==> Build the web pages"
pnpm --dir web install --frozen-lockfile
pnpm --dir web exec vite build --outDir "$work/dist" --logLevel warn
# Does nothing if the browser is there already.
pnpm --dir web exec playwright install --only-shell chromium

echo "==> Build Agartha"
# The overlay holds the web pages and the generated API docs, so that this changes nothing in the
# working tree.
mkdir -p "$work/docs/v1"
overlay > "$work/pages.json"
GOFLAGS="-overlay=$work/pages.json" go run "github.com/swaggo/swag/cmd/swag@v$(toolchain SWAG)" init --quiet \
  -p snakecase --pd --pdl 3 \
  --exclude bin,web,.pnpm-store,node_modules,.github,docker-compose,.git,.vscode,.cache,.claude,extras,tmp \
  --output "$work/docs/v1"
overlay "$PWD/server/docs/v1/docs.go" "$work/docs/v1/docs.go" > "$work/overlay.json"
# With a release version, Agartha doesn't log the bodies of requests.
CGO_ENABLED=0 GOOS=linux GOARCH="$(podman info --format '{{.Host.Arch}}')" go build -overlay "$work/overlay.json" \
  -ldflags "-X github.com/PaulChristophel/agartha/server/routes.Version=v0.0.0" -o "$work/agartha-new" .

echo "==> Get the last release"
podman pull --quiet --policy newer "$release"
container="$(podman create "$release" version)"
podman cp "$container:/usr/local/bin/agartha" "$E2E_BINARY"
podman rm "$container" > /dev/null

echo "==> Build the image with Salt and Ansible"
podman build --quiet --file docker-compose/e2e/podmanfile --build-context extras=extras \
  --tag localhost/agartha-e2e-salt docker-compose/e2e

echo "==> Start the containers of $project"
started=true
compose up --detach db
# Over TCP, because the server that initializes the database only listens on a socket.
wait_for 60 PostgreSQL compose exec -T db pg_isready --host 127.0.0.1 --username agartha --dbname agartha
compose run --rm -T agartha agartha migrate
compose run --rm -T agartha agartha version
# Without LDAP, the agartha eauth module only lets superusers in.
compose exec -T db psql --quiet --username agartha --dbname agartha --set ON_ERROR_STOP=1 <<END
INSERT INTO auth_user (username, password, first_name, last_name, email, is_superuser, is_staff, is_active)
VALUES ('$AGARTHA_E2E_USER', crypt('$AGARTHA_E2E_PASSWORD', gen_salt('bf', 8)), 'End-to-end', 'Test', '', true, false, true);
END
compose up --detach salt-master salt-api salt-minion forgejo agartha
# The providers print ports in different ways.
container_of() { podman ps --quiet --filter "label=com.docker.compose.project=$project" --filter "label=com.docker.compose.service=$1"; }
AGARTHA_E2E_CONTAINER="$(container_of agartha)"
AGARTHA_E2E_URL="http://$(podman port "$AGARTHA_E2E_CONTAINER" 8080)"
AGARTHA_E2E_DB_CONTAINER="$(container_of db)"
AGARTHA_E2E_SALT_API_CONTAINER="$(container_of salt-api)"
AGARTHA_E2E_SALT_MASTER_CONTAINER="$(container_of salt-master)"
export AGARTHA_E2E_CONTAINER AGARTHA_E2E_DB_CONTAINER AGARTHA_E2E_SALT_API_CONTAINER AGARTHA_E2E_SALT_MASTER_CONTAINER AGARTHA_E2E_URL
ready() { wait_for 60 Agartha curl --fail --silent --max-time 5 "$AGARTHA_E2E_URL/ready"; }
ready

AGARTHA_E2E_GIT_URL="https://$(podman port "$(container_of forgejo)" 3000)"
export AGARTHA_E2E_GIT_URL
wait_for 120 Forgejo curl --fail --silent --max-time 5 --cacert "$AGARTHA_E2E_GIT_CERTIFICATE" "$AGARTHA_E2E_GIT_URL/api/healthz"
compose exec -T --user git forgejo forgejo admin user create --admin --username "$AGARTHA_E2E_USER" \
  --password "$AGARTHA_E2E_PASSWORD" --email e2e@example.com --must-change-password=false > /dev/null

echo "==> Save things with the last release"
go test -tags=e2e ./e2e -run '^TestBeforeUpdate$' -count=1 -v -timeout 5m 2>&1 | redact

echo "==> Update Agartha"
podman stop "$AGARTHA_E2E_CONTAINER" > /dev/null
mv "$work/agartha-new" "$E2E_BINARY"
# The server doesn't do this when it starts.
compose run --rm -T agartha agartha migrate
podman start "$AGARTHA_E2E_CONTAINER" > /dev/null
ready
podman exec "$AGARTHA_E2E_CONTAINER" agartha version 2> /dev/null > "$work/version"
# Otherwise this would test the release.
grep --quiet --fixed-strings v0.0.0 "$work/version"

echo "==> Set up an empty database"
compose exec -T db createdb --username agartha empty
compose run --rm -T -e AGARTHA_DB_DB_NAME=empty agartha agartha migrate

echo "==> Test the API"
go test -tags=e2e ./e2e -skip '^TestBeforeUpdate$' -count=1 -v -timeout 15m 2>&1 | redact

# After the API, whose test waits until the minion answers.
echo "==> Test the web pages in a browser"
pnpm --dir web test:e2e 2>&1 | redact
