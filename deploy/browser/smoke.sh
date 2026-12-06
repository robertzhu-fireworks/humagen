#!/usr/bin/env bash
set -euo pipefail

image=${1:?pass the browser image tag}
out=$(mktemp -d)
container="humagen-browser-smoke-$$"
trap 'docker rm -f "$container" >/dev/null 2>&1 || true; rm -rf "$out"' EXIT
chmod 777 "$out"
docker run -d --name "$container" --network host --read-only --cap-drop ALL \
  --security-opt no-new-privileges \
  --tmpfs /tmp --tmpfs /home/browser:uid=10001,gid=10001 \
  -e HUMAGEN_BROWSER_ALLOWED_HOSTS=127.0.0.1:8931 \
  -v "$out:/var/lib/humagen-browser" "$image"
for _ in $(seq 1 30); do
  if (exec 3<>/dev/tcp/127.0.0.1/8931) 2>/dev/null; then break; fi
  sleep 1
done
refused=$(curl -s -o /dev/null -w '%{http_code}' -H 'Host: localhost:8931' http://127.0.0.1:8931/mcp || true)
if [[ "$refused" != 403 ]]; then
  echo "A request for another host got $refused instead of 403."
  docker logs "$container"
  exit 1
fi
HUMAGEN_BROWSER_MCP_URL=http://127.0.0.1:8931/mcp HUMAGEN_BROWSER_OUTPUT_DIR="$out" \
  HUMAGEN_BROWSER_SHARED=1 go test -race ./internal/mcptools -run '^TestBrowser' -count=1 -v 2>&1 | tee "$out/test.log" \
  || { docker logs "$container"; exit 1; }
if grep -q -- '--- SKIP' "$out/test.log"; then
  echo "A browser test was skipped."
  exit 1
fi
[[ "$(grep -c -- '--- PASS: TestBrowser' "$out/test.log")" -ge 6 ]]
