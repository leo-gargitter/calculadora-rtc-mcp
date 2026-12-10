# Contratos do upstream (snapshot)

Cópias de `GET /api/api-docs` de cada calculadora oficial, capturadas em 10/12/2026.

| Arquivo | Motor | Versão |
|---|---|---|
| `openapi-regime-regular-1.7.3.json` | calculadora-rtc-regime-regular | 1.7.3 |
| `openapi-simples-nacional.json` | calculadora-rtc-simples-nacional | 1.x |

Servem para duas coisas: escrever o cliente sem adivinhar, e detectar deriva de contrato — `task upstream:diff` baixa o contrato corrente e compara com o snapshot.
