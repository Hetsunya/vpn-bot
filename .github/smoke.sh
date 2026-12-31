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
      PANEL_KEY: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
      MASTER_SUB_URL: https://master.invalid/sub
      MASTER_TOPOLOGY: remote-only
      MASTER_TARGETS: 1=example.org:443
      PANEL_PREVIOUS_KEY: ""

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
  client_max_body_size 10m;
  log_format receipt "fixture receipt";
  server {
    listen 443 ssl;
    ssl_certificate /fixture/cert.pem;
    ssl_certificate_key /fixture/key.pem;
    location = /botsmoke/getMe { return 200 '{"ok":true,"result":{"id":1,"is_bot":true,"username":"fixture_bot","first_name":"Fixture"}}'; }
    location = /botsmoke/sendPhoto {
      access_log /dev/stdout receipt;
      return 200 '{"ok":true,"result":{"message_id":37}}';
    }
    location = /botsmoke/editMessageCaption { return 200 '{"ok":true,"result":{"message_id":37}}'; }
    location = /botsmoke/getUpdates { limit_rate 60; return 200 '{"ok":true,"result":[]}'; }
  }
}
NGINX
sql() { "${compose[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -At -U smoke -d smoke -c "$1" | tr -d '\r'; }
build=--no-build
if [[ ${SMOKE_REBUILD:-0} == 1 ]]; then build=--build; fi
up() { "${compose[@]}" up -d "$build" --wait --wait-timeout 100; }
"${compose[@]}" config --quiet
if [[ $build == --build ]]; then "${compose[@]}" build bot; build=--no-build; fi
echo '{"Name":"test","PanelURL":"https://master.invalid/manage","PanelUsername":"mock","PanelPassword":"fake"}' | "${compose[@]}" run --rm -T bot -init-controller
up
count=$(find migrations -name '*.up.sql' | wc -l)
[[ $(sql 'select count(*) from schema_migrations') -eq $count ]]
sql 'insert into users(tg_id) values(42); create table snapshot as table schema_migrations'
# Model a crash after a successful purchase, before the first send. A second
# payment was in-flight at shutdown and must not be sent again automatically.
"${compose[@]}" stop bot
[[ $(docker inspect -f '{{.State.ExitCode}}' "$("${compose[@]}" ps -aq bot)") == 0 ]]
"${compose[@]}" logs bot | grep -q 'shutdown complete'
sql "insert into subscriptions(user_tg_id,client_email,expires_at) values(42,'fixture',now()+interval '1 day');
insert into payments(user_tg_id,provider,invoice_id,amount,asset,status)
select 42,'fixture',invoice,1,'USD','applied' from (values('queued'),('interrupted')) v(invoice);
insert into payment_applications(payment_id,subscription_id)
select p.id,s.id from payments p join subscriptions s on p.user_tg_id=s.user_tg_id;
insert into payment_receipts(payment_id,state,updated_at)
select id,case when invoice_id='queued' then 'pending' else 'sending' end,now()-interval '10 minutes' from payments;"
"${compose[@]}" up -d --no-build --wait --wait-timeout 100
for n in {1..20}; do
  [[ $(sql "select count(*) from payment_receipts where state='sent'") == 1 ]] && break
  sleep 1
done
verify() {
  [[ $(sql "select count(*) from payment_receipts where state='sent' and attempts=1") == 1 ]]
  [[ $(sql "select count(*) from payment_receipts where state='uncertain'") == 1 ]]
  [[ $(sql 'select count(*) from users where tg_id=42') == 1 ]]
  [[ $(sql 'select count(*) from (table snapshot except table schema_migrations) as diff') == 0 ]]
  [[ $(sql 'select count(*) from schema_migrations') -eq $count ]]
}
verify
"${compose[@]}" restart bot
"${compose[@]}" up -d --no-build --wait --wait-timeout 100
verify
[[ $("${compose[@]}" logs telegram | grep -c 'fixture receipt') == 1 ]]
"${compose[@]}" down
up
verify
if "${compose[@]}" logs telegram | grep -q 'fixture receipt'; then exit 1; fi
echo 'Bot ready. Verified clean shutdown, queued and ambiguous receipts, migrations and data across restart and recreation.'
