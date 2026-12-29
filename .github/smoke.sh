#!/usr/bin/env bash
# Run from the repository root with a locally built image. Never read project secrets.
set -euo pipefail
project="vpnsmoke$(openssl rand -hex 6)"
export SMOKE_IMAGE=${1:-vpn-audit:check}
export DB_PASSWORD=$(openssl rand -hex 24)
unset COMPOSE_FILE COMPOSE_PROJECT_NAME BOT_ENV_FILE
dir=$(mktemp -d)
export FIXTURE_DIR=$(cd "$dir" && (pwd -W 2>/dev/null || pwd))
compose=(docker compose --env-file .env.example -p "$project" -f docker-compose.yml -f "$dir/fixture.yml")

cat > "$dir/fixture.yml" <<'YAML'
services:
  telegram:
    image: nginx:alpine
    volumes:
      - ${FIXTURE_DIR}:/fixture:ro
    command: ["nginx","-c","/fixture/nginx.conf","-g","daemon off;"]
    networks:
      default:
        aliases: [api.telegram.org]
    healthcheck:
      test: ["CMD", "nginx", "-t", "-c", "/fixture/nginx.conf"]
      interval: 2s
      timeout: 3s
      retries: 10
  postgres:
    environment:
      POSTGRES_USER: smoke
      POSTGRES_DB: smoke
  bot:
    image: ${SMOKE_IMAGE}
    ports: !reset []
    volumes: !override
      - ${FIXTURE_DIR}/cert.pem:/fixture/cert.pem:ro
    depends_on:
      telegram:
        condition: service_healthy
    environment:
      SSL_CERT_FILE: /fixture/cert.pem
      BOT_TOKEN: smoke
      BOT_USERNAME: fixture_bot
      ADMIN_IDS: ""
      SUPPORT_URL: ""
      CRYPTO_ENABLED: "false"
      CRYPTO_API_URL: ""
      CRYPTO_API_TOKEN: ""
      PANEL_KEY: ""
      PANEL_PREVIOUS_KEY: ""
      PANEL_PROFILES_FILE: ""
      DEFAULT_SUB_PRICE: "1.00"
      DEFAULT_SUB_DURATION_DAYS: "30"
      DEFAULT_SUB_TRAFFIC_GB: "0"
      PUBLIC_BASE_URL: http://localhost:8080
      DB_USER: smoke
      DB_NAME: smoke
    healthcheck:
      interval: 3s
networks:
  default:
    internal: true
YAML
cleanup() {
  if [[ $1 != 0 ]]; then "${compose[@]}" logs --tail=30 bot || true; fi
  "${compose[@]}" down || true
  # Only remove the uniquely named fixture volume created by this invocation.
  if [[ $(docker volume inspect -f '{{index .Labels "com.docker.compose.project"}}' "${project}_postgres_data" 2>/dev/null) == "$project" ]]; then
    docker volume rm "${project}_postgres_data"
  fi
  rm -f "$dir"/{fixture.yml,cert.pem,key.pem,nginx.conf}
  rmdir "$dir"
}
trap 'cleanup $?' EXIT
MSYS_NO_PATHCONV=1 openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=api.telegram.org' \
  -addext 'subjectAltName=DNS:api.telegram.org' -keyout "$FIXTURE_DIR/key.pem" -out "$FIXTURE_DIR/cert.pem" 2>/dev/null
cat > "$dir/nginx.conf" <<'NGINX'
events {}
http {
  access_log off;
  server {
    listen 443 ssl;
    ssl_certificate /fixture/cert.pem;
    ssl_certificate_key /fixture/key.pem;
    location = /botsmoke/getMe { return 200 '{"ok":true,"result":{"id":1,"is_bot":true,"username":"fixture_bot","first_name":"Fixture"}}'; }
    location = /botsmoke/getUpdates { limit_rate 60; return 200 '{"ok":true,"result":[]}'; }
  }
}
NGINX
sql() { "${compose[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -At -U smoke -d smoke -c "$1" | tr -d '\r'; }
build=--no-build
if [[ ${SMOKE_REBUILD:-0} == 1 ]]; then build=--build; fi
up() { "${compose[@]}" up -d "$build" --wait --wait-timeout 100; }
"${compose[@]}" config --quiet
up
count=$(find migrations -name '*.up.sql' | wc -l)
[[ $(sql 'select count(*) from schema_migrations') -eq $count ]]
sql 'insert into users(tg_id) values(42); create table snapshot as table schema_migrations'
verify() {
  [[ $(sql 'select count(*) from users where tg_id=42') == 1 ]]
  [[ $(sql 'select count(*) from (table snapshot except table schema_migrations) as diff') == 0 ]]
  [[ $(sql 'select count(*) from schema_migrations') -eq $count ]]
}
"${compose[@]}" restart bot
"${compose[@]}" up -d --no-build --wait --wait-timeout 100
verify
"${compose[@]}" down
up
verify
echo 'Bot ready. Migration history and data survived restart and recreation.'
