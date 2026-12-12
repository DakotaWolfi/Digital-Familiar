#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
df_php_port="${DF_PHP_PORT:-48047}"
df_mysql_port="${DF_MYSQL_PORT:-43306}"
df_mysql_bin="${DF_MYSQL_BIN:-mysql}"
df_php_bin="${DF_PHP_BIN:-php}"
df_temp="$(mktemp -d)"
df_child=''
cleanup() {
    if [ -n "$df_child" ]; then kill "$df_child" 2>/dev/null || true; wait "$df_child" 2>/dev/null || true; fi
    rm -f "$df_temp"/fixture.{json,php,sql,php.hold} "$df_temp/php.log" "$df_temp/owners.json"
    rmdir "$df_temp"
}
trap cleanup EXIT
mysql=("$df_mysql_bin" --no-defaults -h127.0.0.1 -P"$df_mysql_port" -uroot)
python3 - "$df_temp" "$df_php_port" "$df_mysql_port" <<'PY'
from pathlib import Path
from secrets import token_hex
import json
import sys
temp = Path(sys.argv[1])
user = 'df_' + token_hex(8)
password = token_hex(24)
config = dict(base_url=f'http://127.0.0.1:{int(sys.argv[2])}', db_host='127.0.0.1',
              db_port=int(sys.argv[3]), db_name='travel_v047', db_user=user, db_password=password,
              encryption_key=token_hex(32), admin_bootstrap_secret=token_hex(32), local_test=True)
(temp / 'fixture.json').write_text(json.dumps(config))
(temp / 'fixture.php').write_text("<?php return json_decode('" + json.dumps(config) + "', true);\n")
(temp / 'fixture.sql').write_text("CREATE DATABASE travel_v047 CHARACTER SET utf8mb4;\n"
    f"CREATE USER '{user}'@'%' IDENTIFIED BY '{password}';\n"
    f"GRANT SELECT,INSERT,UPDATE,DELETE ON travel_v047.* TO '{user}'@'%';\n")
PY
# The fixed test schema name deliberately makes this fail on a reused database.
"${mysql[@]}" < "$df_temp/fixture.sql"
"${mysql[@]}" travel_v047 < database/001-travel.sql
export DF_TRAVEL_CONFIG="$df_temp/fixture.php"
PHP_CLI_SERVER_WORKERS=3 "$df_php_bin" -S "127.0.0.1:$df_php_port" -t public >"$df_temp/php.log" 2>&1 &
df_child=$!
url="http://127.0.0.1:$df_php_port"
for attempt in {1..40}; do
    if curl --noproxy '*' --fail --silent "$url/health.php" >/dev/null; then break; fi
    sleep .2
done
if ! curl --noproxy '*' --fail --silent "$url/health.php" >/dev/null; then
    "$df_php_bin" -m | grep -E '^(PDO|pdo_mysql|sodium|ctype|session)$' || true
    tail -12 "$df_temp/php.log"
    exit 1
fi
curl --noproxy '*' --fail --silent "$url/health.php" | python3 -c 'import json,sys; v=json.load(sys.stdin); assert v["travel_ready"] and not v["visitor_experiences"]'
"${mysql[@]}" travel_v047 < database/002-visitor-experiences.sql
"${mysql[@]}" travel_v047 < database/002-visitor-experiences.sql
curl --noproxy '*' --fail --silent "$url/health.php" | python3 -c 'import json,sys; v=json.load(sys.stdin); assert v["travel_ready"] and v["visitor_experiences"]'
"${mysql[@]}" travel_v047 < database/003-connections.sql
"${mysql[@]}" travel_v047 < database/003-connections.sql
python3 tests/test-portal.py "$url" "$df_temp/fixture.json" --mysql "$df_mysql_bin"
if [ "$#" -gt 0 ]; then
    python3 tests/test-portal.py "$url" "$df_temp/fixture.json" --prepare-only "$df_temp/owners.json"
    "$@" --keys "$df_temp/owners.json" --mysql "$df_mysql_bin" --mysql-port "$df_mysql_port" --php-port "$df_php_port"
    rm -f "$df_temp/owners.json"
fi
