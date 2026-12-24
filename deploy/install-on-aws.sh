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

# Persist the self-signed leaf so a service restart does not invalidate clients' pins.
CERT=/opt/agentrelay/relay.crt
KEY=/opt/agentrelay/relay.key
if ! sudo test -e "$CERT" && ! sudo test -e "$KEY"; then
  SAN="DNS:$PUBLIC_IP"
  if [[ "$PUBLIC_IP" =~ ^[0-9.]+$ || "$PUBLIC_IP" == *:* ]]; then SAN="IP:$PUBLIC_IP"; fi
  sudo openssl req -new -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
    -days 365 -subj "/CN=agentrelay-relay" -addext "subjectAltName=$SAN" \
    -addext "extendedKeyUsage=serverAuth" -addext "basicConstraints=critical,CA:FALSE" \
    -keyout "$KEY" -out "$CERT"
elif ! sudo test -s "$CERT" || ! sudo test -s "$KEY"; then
  echo "Incomplete TLS certificate/key pair. Restore both files before installing." >&2
  exit 1
fi
sudo chmod 600 "$KEY"
sudo openssl x509 -in "$CERT" -noout -sha256 -fingerprint -enddate
EXEC_ARGS="-addr $LISTEN_ADDR -tls-cert $CERT -tls-key $KEY"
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
PORT="${LISTEN_ADDR##*:}"
curl --noproxy '*' --cacert "$CERT" --connect-to "$PUBLIC_IP:$PORT:127.0.0.1:$PORT" -fsS "https://$PUBLIC_IP:$PORT/healthz" && echo
