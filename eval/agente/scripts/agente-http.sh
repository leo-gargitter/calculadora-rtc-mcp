#!/usr/bin/env bash
# Provider exec do nivel agente: roda o agente (opencode) num diretorio
# temporario cujo unico MCP e o servidor remoto em streamable HTTP
# (100.121.193.42:8095), e imprime a resposta do agente.
# Requer: opencode no PATH e a credencial do modelo (OPENCODE_API_KEY).
# Sobrescreva com RTC_MCP_URL / RTC_MCP_PROTOCOL_VERSION / EVAL_MODEL.
set -euo pipefail

MODEL="${EVAL_MODEL:-opencode-go/deepseek-v4.1-flash}"
MCP_URL="${RTC_MCP_URL:-http://100.121.193.42:8095}"
MCP_PROTO="${RTC_MCP_PROTOCOL_VERSION:-2025-06-18}"
PROMPT="$1"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

cat > "$tmp/opencode.json" <<JSON
{
  "\$schema": "https://opencode.ai/config.json",
  "mcp": {
    "calculadora": {
      "type": "remote",
      "url": "$MCP_URL",
      "headers": {
        "mcp-protocol-version": "$MCP_PROTO"
      },
      "enabled": true
    }
  }
}
JSON

cd "$tmp"
opencode run -m "$MODEL" "$PROMPT" 2>&1
