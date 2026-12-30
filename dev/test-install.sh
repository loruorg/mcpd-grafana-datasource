#!/bin/bash
# Installs the packed plugin in a plain Grafana in the two ways that the README
# gives, and asks it whether it reaches a running mcpd.
#
#   dev/test-install.sh <Grafana version> <plugin zip>
set -euo pipefail
image=grafana/grafana:$1
zip=$(basename "$2")
id=mcpd-mcpd-datasource
version=${zip#"$id-"}
version=${version%.zip}
url=http://127.0.0.1:8099/$zip

python3 -m http.server 8099 --bind 127.0.0.1 --directory "$(dirname "$2")" >/dev/null 2>&1 &
server=$!
docker run -d --name install-mcpd --network host ghcr.io/loruorg/mcpd demo >/dev/null
trap 'kill $server; docker rm -f install-mcpd install-grafana >/dev/null 2>&1' EXIT

check() {
  for _ in $(seq 60); do
    curl -sf localhost:3000/api/health >/dev/null && break
    sleep 1
  done
  curl -sf -u admin:admin -H 'content-type: application/json' localhost:3000/api/datasources \
    -d "{\"name\":\"mcpd\",\"uid\":\"mcpd\",\"type\":\"$id\",\"access\":\"proxy\",\"url\":\"http://localhost:4317\"}" >/dev/null
  curl -s -u admin:admin localhost:3000/api/datasources/uid/mcpd/health | tee /dev/stderr | grep -q 'Connected to mcpd'
  echo
}

echo "== $image, preinstalled by a variable"
docker run -d --name install-grafana --network host \
  -e GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=$id \
  -e "GF_PLUGINS_PREINSTALL_SYNC=$id@$version@$url" "$image" >/dev/null
check || { docker logs install-grafana 2>&1 | grep -iE "plugin|error" | tail -20; exit 1; }
docker rm -f install-grafana >/dev/null

echo "== $image, installed with grafana cli"
docker run -d --name install-grafana --network host --entrypoint sh \
  -e GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=$id "$image" \
  -c "grafana cli --pluginUrl $url plugins install $id && exec /run.sh" >/dev/null
check || { docker logs install-grafana 2>&1 | grep -iE "plugin|error" | tail -20; exit 1; }
