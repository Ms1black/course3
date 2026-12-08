#!/bin/bash
set -eu
umask 077
config_dir=$(cd "$(dirname "$0")" && pwd)
state_dir="$config_dir/../../data/monitoring"
mkdir -p "$state_dir"/{prometheus,grafana,plugins,logs}
grafana_home="$(brew --prefix grafana)/share/grafana"
export GF_SERVER_HTTP_ADDR=127.0.0.1 GF_SERVER_HTTP_PORT=3000
export GF_PATHS_DATA="$state_dir/grafana" GF_PATHS_PLUGINS="$state_dir/plugins" GF_PATHS_LOGS="$state_dir/logs"
export GF_PATHS_PROVISIONING="$config_dir/provisioning" Y_DASHBOARDS="$config_dir/dashboards"
export GF_AUTH_ANONYMOUS_ENABLED=true GF_AUTH_ANONYMOUS_ORG_ROLE=Viewer
export GF_ANALYTICS_REPORTING_ENABLED=false
if [[ ! -f "$state_dir/admin-password" ]]; then openssl rand -hex 32 > "$state_dir/admin-password"; fi
export GF_SECURITY_ADMIN_PASSWORD="$(cat "$state_dir/admin-password")"
export GF_DASHBOARDS_DEFAULT_HOME_DASHBOARD_PATH="$Y_DASHBOARDS/api.json"
prometheus --config.file="$config_dir/prometheus.yml" --storage.tsdb.path="$state_dir/prometheus" --web.listen-address=127.0.0.1:9090 >>"$state_dir/logs/prometheus.log" 2>&1 &
prom_pid=$!
grafana server --homepath="$grafana_home" >>"$state_dir/logs/grafana.log" 2>&1 &
graf_pid=$!
trap 'kill "$prom_pid" "$graf_pid" 2>/dev/null || true; wait || true' EXIT
trap 'exit 0' INT TERM
while kill -0 "$prom_pid" 2>/dev/null && kill -0 "$graf_pid" 2>/dev/null; do sleep 2; done
