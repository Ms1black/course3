#!/bin/bash
set -eu
umask 077
cd "$(dirname "$0")/../.."
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
api=http://127.0.0.1:8080
grafana=http://127.0.0.1:3000
prom=http://127.0.0.1:9090
check() { curl --noproxy '*' -fsS --max-time 2 "$1" >/dev/null 2>&1; }
wait_for() {
  for ((i=0;i<30;i++)); do
    if check "$1"; then return; fi
    sleep 1
  done
  echo "Не отвечает $1. Журнал: $2" >&2
  exit 1
}
if ! check "$api/readyz"; then
  if ! lsof -nP -iTCP:8080 -sTCP:LISTEN >/dev/null; then
    launchctl submit -l ru.course3.yplanner.laptop.api -o "$PWD/data/local-preview/api.log" -e "$PWD/data/local-preview/api.log" -- /usr/bin/env PATH="$PATH" /usr/bin/python3 "$PWD/infrastructure/macos/phone.py" run-laptop-api
  fi
  wait_for "$api/readyz" data/local-preview/api.log
fi
wait_for "$api/openapi.yaml" data/local-preview/api.log
if ! check "$prom/-/ready" && ! check "$grafana/api/health"; then
  for tool in prometheus grafana; do
    command -v "$tool" >/dev/null || { echo "Для мониторинга выполните: brew install prometheus grafana" >&2; exit 1; }
  done
  mkdir -p data/monitoring/logs
  launchctl submit -l ru.course3.yplanner.laptop.monitoring -o "$PWD/data/monitoring/logs/start.log" -e "$PWD/data/monitoring/logs/start.log" -- /usr/bin/env PATH="$PATH" /bin/bash "$PWD/infrastructure/monitoring/run.sh"
fi
wait_for "$prom/-/ready" data/monitoring/logs/prometheus.log
wait_for "$grafana/api/health" data/monitoring/logs/grafana.log
for url in "$api/readyz" "$api/swagger/" "$api/metrics" "$grafana/d/y-api"; do
  open "$url"
done
