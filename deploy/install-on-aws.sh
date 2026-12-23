#!/usr/bin/env bash
set -euo pipefail

BIN_SRC="${1:-/tmp/relay-server-linux-amd64}"
LISTEN_ADDR="${LISTEN_ADDR:-:9443}"
PUBLIC_IP="${PUBLIC_IP:-}"
SERVER_KEY="${AGENTRELAY_SERVER_KEY:-}"

if [ -z "$PUBLIC_IP" ]; then
  echo "Usage: PUBLIC_IP=<your-server-ip-or-domain> bash $0 [binary-path]" >&2
  exit 1
fi

if [ ! -f "$BIN_SRC" ]; then
  echo "binary not found: $BIN_SRC" >&2
  exit 1
fi

if sudo ss -tlnp | grep -qE '[:.]9443\b'; then
  echo "WARNING: port 9443 is already listening:"
  sudo ss -tlnp | grep -E '[:.]9443\b'
  echo "Aborting so existing service is not disrupted."
  exit 1
fi

sudo mkdir -p /opt/agentrelay
sudo install -m 0755 "$BIN_SRC" /opt/agentrelay/relay-server

EXEC_ARGS="-addr ${LISTEN_ADDR} -self-signed-ip ${PUBLIC_IP}"
ENV_LINE=""
if [ -n "$SERVER_KEY" ]; then
  ENV_LINE="Environment=AGENTRELAY_SERVER_KEY=${SERVER_KEY}"
fi

sudo tee /etc/systemd/system/agentrelay.service >/dev/null <<EOF
[Unit]
Description=AgentRelay WebSocket Relay Server
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
${ENV_LINE}
ExecStart=/opt/agentrelay/relay-server ${EXEC_ARGS}
Restart=always
RestartSec=3
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable --now agentrelay
sleep 1
sudo systemctl status agentrelay --no-pager -l
echo "--- Health check ---"
curl -sk "https://127.0.0.1:9443/healthz" && echo
