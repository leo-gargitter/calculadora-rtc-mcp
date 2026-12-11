# RELATÓRIO — LACUNA 6: `rtc_comparar_regimes`

## O que foi entregue

Tool composta `rtc_comparar_regimes` no provedor `rtc`, que roda a mesma
operação no regime regular e no Simples Nacional e devolve:

```json
{
  "status": "COMPLETO | PARCIAL",
  "regular": {"vCBS": "...", "vIBS": "...", "vIS": "...", "total": "...", "procedencia": {...}},
  "simples": {"vCBS": "...", "vIBS": "...", "vIS": "...", "total": "...", "procedencia": {...}},
  "diferenca": {"vCBS": "...", "vIBS": "...", "total": "..."},
  "premissas": ["..."]
}
```

Valores são strings; a soma/diferença usa decimal exato (`math/big.Int` com
escala), sem `float64` e sem arredondamento.

## Comportamento

- **Regime regular**: monta `OperacaoInput` (`id`, `versao`, `dhFatoGerador`,
  `municipio`, `uf`, `tpDoc`, `itens`) e chama
  `POST /calculadora/observabilidade/regime-geral`.
- **Alíquotas nominais**: campos faltantes são resolvidos no upstream —
  IBS estadual em `/dados-abertos/aliquota-uf` (`codigoUf` derivado da UF/IBGE),
  IBS municipal em `/dados-abertos/aliquota-municipio` (`codigoMunicipio`) e CBS
  em `/dados-abertos/aliquota-uniao`. Se CBS não for informada nem resolvida, o
  campo é omitido com premissa explícita (nada é inventado); falha nas buscas de
  UF/município vira erro explícito.
- **Simples**: `POST /calculadora/observabilidade/simples-nacional/nao-assistido`
  com `tpDoc` `91` (serviço/NFS-e, `cAtivSN` `09`) ou `55` (bem/NF-e, `cAtivSN`
  `01`), `aliquotasEfetivas` no anexo informado e `fatorR` quando presente.
- **Sem `aliquotasEfetivasSimples`**: responde `status: "PARCIAL"` com o lado
  regular, sem chamar o Simples, e premissa pedindo anexo/pCBSSN/pIBSSN.
- **Falha do regular**: devolve erro estruturado com `procedencia` (upstream,
  endpoint, `requestSha256`, horário, duração) e **não** chama o Simples.
- **Cache**: resultado composto guardado por hash do payload regular + payload
  do Simples, com TTL e teto próprios do provedor. No hit, as duas procedências
  saem com `cache: true`. O cache de GET de dados abertos do cliente
  `internal/rtc` continua sendo usado para as alíquotas dos entes.

## Testes

`internal/provider/rtc/compare_test.go` simula os dois upstreams com `httptest`:

- completo (base 250, NBS `101061100`, serviço, anexo III `2.3874`/`0.0263`) →
  `COMPLETO`, totais e diferença calculados, payloads conferidos;
- sem alíquotas efetivas → `PARCIAL`, regular presente, sem chamada ao Simples;
- regular HTTP 500 → erro com procedência e zero chamadas ao Simples;
- cache por par de payloads (uma chamada a cada motor na repetição);
- resolução de alíquotas nominais nos endpoints de ente;
- bem/NF-e com `tpDoc 55`, `CRT 1`, `cAtivSN 01`.

`internal/mcpserver/server_test.go` cobre a procedência no envelope de erro MCP.
Os testes de contagem do catálogo foram ajustados (rtc 8 tools, rtc+simples 14,
catálogo completo 19).

## Verificação executada

```sh
gofmt -l .            # vazio
go vet ./...          # ok
go test -count=1 -race ./...   # ok
```

## Commits

- `feat(rtc): adiciona tool composta rtc_comparar_regimes`
- `feat(mcpserver): inclui procedência na resposta de erro`
- `test(rtc): cobre comparação de regimes com dois upstreams`

## Observações

- `internal/catalog`, `internal/provider/catalogo` e `internal/rtc` não foram
  alterados.
- A premissa de NFS-e usa `opSimpNac=3`, `regApIBSCBSSN=1`, `regApTribSN=1`,
  `tribISSQN=1` e `tpRetISSQN=1`; ela fica explícita em `premissas`.
- `specs/0005-cobertura-completa.md` já estava não rastreado antes deste
  trabalho e foi mantido fora dos commits.
