#!/usr/bin/env bash
# Deploy a committed source revision to the new-api server.
#
# The local git repository is the source of truth: this script never ships the
# working tree, only files from the given commit, and records the commit hash in
# the image tag so every deployment can be traced back to a revision.
#
# Usage:
#   ./deploy/deploy.sh [git-ref]        # default: HEAD
#
# Environment overrides:
#   SERVER        root@47.108.223.89
#   SSH_KEY       ~/.ssh/id_ed25519_server
#   SOURCE_DIR    /opt/new-api/source/new-api-source
#   COMPOSE_FILE  /opt/new-api/compose.amd64.yml
#   GOLANG_IMAGE  golang:1.26.12-alpine
#   BASE_PATH     /new-api
set -euo pipefail

REF="${1:-HEAD}"
SERVER="${SERVER:-root@47.108.223.89}"
SSH_KEY="${SSH_KEY:-$HOME/.ssh/id_ed25519_server}"
SOURCE_DIR="${SOURCE_DIR:-/opt/new-api/source/new-api-source}"
COMPOSE_FILE="${COMPOSE_FILE:-/opt/new-api/compose.amd64.yml}"
GOLANG_IMAGE="${GOLANG_IMAGE:-golang:1.26.12-alpine}"
BASE_PATH="${BASE_PATH:-/new-api}"

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

if ! git diff --quiet || ! git diff --cached --quiet; then
  echo "error: working tree has uncommitted changes; commit them first" >&2
  exit 1
fi

COMMIT="$(git rev-parse --short "$REF")"
SUBJECT="$(git log -1 --format=%s "$REF")"
STAMP="$(date +%Y%m%d-%H%M%S)"
IMAGE="new-api-demo:amd64-codex-$COMMIT"
ROLLBACK_TAG="amd64-prev-$STAMP"

SSH=(ssh -i "$SSH_KEY" -o BatchMode=yes -o ConnectTimeout=20 "$SERVER")
run() { "${SSH[@]}" "$@"; }

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "==> deploy $REF ($COMMIT): $SUBJECT"
git archive --format=tar "$REF" | tar -xf - -C "$TMP_DIR"

STAGING="$SOURCE_DIR.deploy-$STAMP"
echo "==> uploading source to $STAGING"
tar -czf - -C "$TMP_DIR" . | run "rm -rf '$STAGING' && mkdir -p '$STAGING' && tar -xzf - -C '$STAGING'"

echo "==> swapping source dir"
run "mv '$SOURCE_DIR' '$SOURCE_DIR.prev-$STAMP' && mv '$STAGING' '$SOURCE_DIR'"

echo "==> regenerating vendor and building $IMAGE"
run "mkdir -p /tmp/gomodcache && cd '$SOURCE_DIR' && \
  docker run --rm -v '$SOURCE_DIR':/src -v /tmp/gomodcache:/go/pkg/mod -w /src \
    -e GOPROXY=https://goproxy.cn,direct -e GOFLAGS=-mod=mod '$GOLANG_IMAGE' go mod vendor && \
  docker build --platform linux/amd64 --build-arg NEW_API_BASE_PATH='$BASE_PATH' -t '$IMAGE' ."

echo "==> switching the running image"
run "docker tag new-api-demo:amd64 'new-api-demo:$ROLLBACK_TAG' 2>/dev/null || true; \
  docker tag '$IMAGE' new-api-demo:amd64; \
  cd /opt/new-api && docker compose -f '$COMPOSE_FILE' up -d --force-recreate --no-deps new-api"

echo "==> waiting for health"
HEALTH=""
for _ in $(seq 1 30); do
  HEALTH="$(run "docker inspect -f '{{.State.Health.Status}}' new-api-demo 2>/dev/null || echo starting")"
  [ "$HEALTH" = "healthy" ] && break
  sleep 2
done
if [ "$HEALTH" != "healthy" ]; then
  echo "error: new-api did not become healthy (status=$HEALTH)" >&2
  echo "rollback: docker tag new-api-demo:$ROLLBACK_TAG new-api-demo:amd64 && docker compose -f $COMPOSE_FILE up -d --force-recreate --no-deps new-api" >&2
  exit 1
fi

echo "==> reloading nginx (re-resolve upstream) and checking endpoints"
run "docker exec nginx nginx -s reload; sleep 1; \
  curl -sSk -m 8 -o /dev/null -w 'tls8443=%{http_code}\\n' https://127.0.0.1:8443'$BASE_PATH'/api/status; \
  curl -sS  -m 8 -o /dev/null -w 'ip443=%{http_code}\\n' http://127.0.0.1:443'$BASE_PATH'/v1/models"

cat <<EOF

deployed commit : $COMMIT ($SUBJECT)
image           : $IMAGE
rollback image  : new-api-demo:$ROLLBACK_TAG
source backup   : $SOURCE_DIR.prev-$STAMP

rollback command:
  ssh -i $SSH_KEY $SERVER "docker tag new-api-demo:$ROLLBACK_TAG new-api-demo:amd64 && cd /opt/new-api && docker compose -f $COMPOSE_FILE up -d --force-recreate --no-deps new-api && docker exec nginx nginx -s reload"
EOF
