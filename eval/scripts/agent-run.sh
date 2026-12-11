#!/usr/bin/env bash
# Provider "exec" do promptfoo: roda o agente (opencode) num projeto temporário
# com o MCP rtc-mcp configurado e imprime só a resposta final.
# Requer: opencode no PATH e as variáveis RTC_API_URL / SIMPLES_API_URL.
set -euo pipefail

BIN="${RTC_MCP_BIN:-$(cd "$(dirname "$0")/../.." && pwd)/bin/rtc-mcp}"
MODEL="${EVAL_MODEL:-opencode-go/deepseek-v4.1-flash}"
PROMPT="$1"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

cat > "$tmp/opencode.json" <<JSON
{
  "\$schema": "https://opencode.ai/config.json",
  "mcp": {
    "calculadora": {
      "type": "local",
      "command": ["$BIN"],
      "environment": {
        "RTC_API_URL": "${RTC_API_URL:-http://127.0.0.1:8080/api}",
        "SIMPLES_API_URL": "${SIMPLES_API_URL:-http://127.0.0.1:8082/api}"
      },
      "enabled": true
    }
  }
}
JSON

cd "$tmp"
opencode run -m "$MODEL" "$PROMPT" 2>&1
