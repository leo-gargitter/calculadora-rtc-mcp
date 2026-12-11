#!/usr/bin/env bash
# Provider "exec" para testes determinísticos: envia um JSON-RPC ao MCP por
# stdio e imprime a resposta. O prompt é o corpo da chamada tools/call.
set -euo pipefail
BIN="${RTC_MCP_BIN:-$(cd "$(dirname "$0")/../.." && pwd)/bin/rtc-mcp}"
BODY="$1"

init='{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"eval","version":"0"}}}'
printf '%s\n%s\n' "$init" "$BODY" | "$BIN" 2>/dev/null | tail -1
