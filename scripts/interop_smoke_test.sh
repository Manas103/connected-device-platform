#!/bin/bash
# End-to-end interop check: the Rails backend issues a real signed envelope
# for a real enrolled device, and the independently-built Go device agent
# (which never talks to Rails) verifies it using only the device's key. This
# is the whole point of the design, so it is worth checking outside of either
# side's own unit tests, in the same language-crossing way an attacker or a
# real vehicle would.
set -e
cd ~/build/connected-device-platform

RAILS_ENV=development bin/rails server -p 0 -b 127.0.0.1 -d --pid=/tmp/cdp_rails.pid > /tmp/rails_boot.log 2>&1
sleep 3
RAILS_PID=$(cat /tmp/cdp_rails.pid)
RAILS_PORT=$(ss -ltnp 2>/dev/null | grep "pid=$RAILS_PID" | grep -oP '127.0.0.1:\K[0-9]+')
echo "rails pid=$RAILS_PID port=$RAILS_PORT"
BASE="http://127.0.0.1:$RAILS_PORT"

curl -s -X POST $BASE/applications -d "name=Interop Test App" > /tmp/app.json
CID=$(jq -r .client_id /tmp/app.json)
CSEC=$(jq -r .client_secret /tmp/app.json)

curl -s -X POST $BASE/oauth/token -d "client_id=$CID" -d "client_secret=$CSEC" -d "scope=device:command" > /tmp/tok.json
TOK=$(jq -r .access_token /tmp/tok.json)

curl -s -X POST $BASE/devices -d "name=Interop Vehicle" > /tmp/dev.json
DEVID=$(jq -r .external_id /tmp/dev.json)
DEVKEY=$(jq -r .secret_key /tmp/dev.json)

curl -s -X POST $BASE/devices/$DEVID/commands -H "Authorization: Bearer $TOK" -d "command=unlock" > /tmp/envelope.json
echo "envelope from rails: $(cat /tmp/envelope.json)"

kill $RAILS_PID
wait $RAILS_PID 2>/dev/null || true

echo "{\"$DEVID\": \"$DEVKEY\"}" > /tmp/keys.json

(cd device-agent && go build -o /tmp/cdp_agent ./cmd/agent)
/tmp/cdp_agent -addr 127.0.0.1:0 -keys /tmp/keys.json > /tmp/agent_interop.log 2>&1 &
AGENT_PID=$!
sleep 0.5
AGENT_PORT=$(grep -oP 'listening on 127.0.0.1:\K[0-9]+' /tmp/agent_interop.log)
echo "agent pid=$AGENT_PID port=$AGENT_PORT"

echo "--- first delivery ---"
curl -s -X POST http://127.0.0.1:$AGENT_PORT/agent/envelope -H "Content-Type: application/json" -d @/tmp/envelope.json
echo
echo "--- exact replay ---"
curl -s -X POST http://127.0.0.1:$AGENT_PORT/agent/envelope -H "Content-Type: application/json" -d @/tmp/envelope.json
echo

kill $AGENT_PID
wait $AGENT_PID 2>/dev/null || true
echo "both processes stopped"
