# Relatório — LACUNA 1 (NFS-e) do spec 0005

Data: 2026-12-11 · Branch: `feat/nfse`

## Escopo entregue

Quatro tools de NFS-e no provider `rtc`, no mesmo padrão das existentes: resposta
`{resultado, procedencia}` com `resultado` literal do upstream e `procedencia`
(`engine`, `upstream`, `endpoint`, `requestSha256`, `executadoEm`, `duracaoMs`,
`cache`). POST usa o retry existente; GET usa o cache em memória existente.

| Tool | Endpoint oficial | Entrada |
|---|---|---|
| `rtc_nfse_base_calculo` | `POST /calculadora/nfse/base-calculo` | Campos de `NfseBaseCalculoInput` (`anoFatoGerador`, `valorServico`, `descontoIncondicional`, `vCalcReeRepRes`, `vCalcDedRedIBSCBS`, `iss`, `pis`, `cofins`). Também aceita o objeto em `payload`. |
| `rtc_nfse_local_operacao` | `GET /calculadora/nfse/local-operacao` | `cIndOp`, `dataOcorrenciaFatoGerador` (ambos obrigatórios). |
| `rtc_nfse_indicadores` | `GET /calculadora/nfse/indicador-operacao` e `POST /calculadora/nfse/indicador-operacao/validate` | Listagem: `dataOcorrenciaFatoGerador` e `nbs` opcional. Com `payload`, chama o `validate` com o objeto literal. |
| `rtc_nfse_situacoes_por_nbs` | `GET /calculadora/nfse/situacoes-classificacoes-tributarias` | `nbs` e `data` opcionais, repassados como query string. |

### Regra local para 2027

`rtc_nfse_base_calculo` valida o ano antes de chamar o upstream. Se
`anoFatoGerador >= 2027` e o payload trouxer `iss`, `pis` ou `cofins`, devolve
`ENTRADA_INVALIDA` com detalhe nomeando os campos e ação para removê-los. O
upstream **não** é chamado nesse caso (coberto por teste). Em 2026 os três
campos continuam aceitos e são repassados literalmente.

## Testes

Novo arquivo `internal/provider/rtc/nfse_test.go`, sem rede (`httptest`):

- feliz de cada tool: base de cálculo (campos diretos, `payload` e ano 2026 com
  PIS/COFINS/ISS), local da operação, indicadores (listagem e validação),
  situações por NBS (filtros diretos e via `filtros`);
- rejeição local em 2027/2028 para `iss`, `pis`, `cofins` e combinados, com
  asserção de que o upstream não foi chamado;
- erro HTTP 422 repassado para as quatro tools (incluindo o endpoint `validate`);
- validações de entrada (campos obrigatórios).

Contagem do catálogo ajustada:

- `internal/mcpserver`: provider `rtc` passou de 7 para 11 tools; composto
  `rtc + simples` passou de 13 para 17; host completo (`rtc + simples + catálogo`)
  passou de 18 para 22 (`cmd/rtc-mcp`).

## Saídas

`task lint`:

```
task: [lint] go vet ./...
task: [lint] test -z "$(gofmt -l .)" || (gofmt -l . && exit 1)
```

Sem saída de erro: `go vet` limpo e `gofmt -l` vazio.

`go test -count=1 -race ./...`:

```
ok   github.com/leo-gargitter/calculadora-rtc-mcp/cmd/rtc-mcp
ok   github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog
ok   github.com/leo-gargitter/calculadora-rtc-mcp/internal/contrato
ok   github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver
ok   github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider
ok   github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo
ok   github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc
ok   github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples
ok   github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc
```

Recorte dos testes novos:

```
--- PASS: TestNfseBaseCalculoSucesso (0.02s)
--- PASS: TestNfseBaseCalculoRejeitaCamposAPartirDe2027 (0.02s)
--- PASS: TestNfseLocalOperacaoSucesso (0.00s)
--- PASS: TestNfseIndicadoresListaSucesso (0.00s)
--- PASS: TestNfseIndicadoresValidaSucesso (0.00s)
--- PASS: TestNfseSituacoesNBSucesso (0.00s)
--- PASS: TestNfseSituacoesNBSFiltrosOpcionais (0.00s)
--- PASS: TestNfseErros422Repassados (0.01s)
--- PASS: TestNfseValidacoesDeEntrada (0.00s)
--- PASS: TestProviderRegistroNoCatalogo (0.01s)
```
