#!/bin/sh
set -eu

MIN="${COVERAGE_MIN:-40}"
PROFILE="$(mktemp "${TMPDIR:-/tmp}/rtc-mcp-coverage.XXXXXX.out")"
trap 'rm -f "$PROFILE"' EXIT

if ! SAIDA="$(go test -count=1 -cover -coverprofile="$PROFILE" ./... 2>&1)"; then
  printf '%s\n' "$SAIDA"
  exit 1
fi
printf '%s\n' "$SAIDA"

printf '%s\n' "$SAIDA" | awk -v min="$MIN" '
  /coverage: [0-9.]+% of statements/ {
    pct = $0
    sub(/.*coverage: /, "", pct)
    sub(/%.*/, "", pct)
    printf "cobertura %-70s %6s%% (mínimo %s%%)\n", $2, pct, min
    vistos++
    if (pct + 0 < min + 0) {
      printf "FALHA: %s abaixo do mínimo de %s%% (%.1f%%)\n", $2, min, pct
      falhou = 1
    }
    next
  }
  /\[no test files\]/ {
    printf "FALHA: %s sem testes (0%%)\n", $2
    falhou = 1
    next
  }
  END {
    if (vistos == 0) {
      print "FALHA: nenhum pacote com cobertura coletada"
      exit 1
    }
    if (falhou) exit 1
  }
'
