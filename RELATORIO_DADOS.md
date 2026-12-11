# Relatório — Lacunas 2, 3, 4 e 5 do spec 0005 (tools de dados)

Branch: `feat/dados` · Worktree: `/tmp/rtc-dados`
Escopo executado: lacunas **2** (alíquotas por ente), **3** (fundamentação legal),
**4** (vigência e domínio) e **5** (base unificada e pedágio) de
`specs/0005-cobertura-completa.md`. As lacunas 1 (NFS-e) e 6 (comparação de regimes)
**não** foram tratadas, conforme a tarefa.

Todas as tools novas vivem em `internal/provider/rtc`, seguem o padrão existente
(envelope com `resultado` literal + `procedencia`), reaproveitam o cliente HTTP
(retry/cache/erros já mapeados) e não inventam dado: upstream fora do ar ou em
erro vira erro estruturado com o código estável do cliente.

## Tools entregues (7)

| Tool | Lacuna | Endpoint(s) oficial(is) | Parâmetros principais | Leitura |
|---|---|---|---|---|
| `rtc_aliquota_ente` | 2 | `GET /calculadora/dados-abertos/aliquota-uf`, `.../aliquota-municipio`, `.../aliquota-uniao` | `ente` (`uf`\|`municipio`\|`uniao`), `uf`, `codigoUf`, `codigoMunicipio`, `data` | cacheada |
| `rtc_fundamentacao_legal` | 3 | `GET /dados-abertos/fundamentacoes-legais` | `data` (default: hoje UTC) | cacheada |
| `rtc_ncm_vigente` | 4 | `GET /dados-abertos/ncm/vigentes` (sem `ncm`) ou `GET /dados-abertos/ncm` (código exato) | `data`, `ncm`, `termo`, `limite` | cacheada |
| `rtc_nbs_aplicavel` | 4 | `GET /dados-abertos/classificacoes-tributarias/nbs-aplicavel` | `cClassTrib`, `nbs`, `data` ou `dataOcorrenciaFatoGerador` | cacheada |
| `rtc_dominios` | 4 | ver mapa abaixo | `dominio` (enum), `siglaDfe`, `cClassTrib`, `data`, `papel`, `filtros`/`parametros` | cacheada |
| `rtc_base_unificada` | 5 | `POST /calculadora/base-calculo/base-calculo-unificada` | `payload` literal | POST |
| `rtc_pedagio` | 5 | `POST /calculadora/pedagio` | `payload` literal | POST |

Mapa de `rtc_dominios.dominio` → upstream (prefixo comum `/calculadora/dados-abertos/`):

- `atores` → `ator/grupos`
- `dfe` → `dfe/grupos`
- `transferencias-cbs` → `transferencias-cbs`
- `transferencias-ibs` → `transferencias-ibs`
- `redutores-compra-governamental` → `redutores-compra-governamental`
- `nomenclatura` → `nomenclatura/{siglaDfe}/{cClassTrib}`
- `class-trib-por-dfe` → `classificacoes-tributarias/cbs-ibs/{siglaDfe}/{cClassTrib}`

Parâmetros extras de `rtc_dominios` vão em `filtros` ou `parametros` (ambos
aceitos; `parametros` tem precedência) e são repassados como query string.
`siglaDfe`/`cClassTrib` podem vir como campos próprios ou dentro de
`filtros`/`parametros`; nesses dois domínios eles são extraídos da query e
montam o caminho (com `url.PathEscape`). `data` ganha default (hoje UTC) apenas
onde o upstream a exige (`atores`, `nomenclatura`, `class-trib-por-dfe`).

## Decisões e divergências constatadas (com prova no upstream real)

O motor oficial estava acessível neste ambiente em
`http://127.0.0.1:8080/api` (versão 1.7.3 / base V0074, modo offline) e cada
endpoint foi sondado antes/depois da implementação:

1. **`aliquota-uf` não aceita sigla.** `?uf=RS&data=...` → HTTP 400
   ("Required parameter 'codigoUf' is not present"). O parâmetro oficial é
   `codigoUf` (IBGE numérico). A tool aceita `uf` (sigla) e converte
   sigla → código IBGE (tabela fixa das 27 UFs em `codigoUfPorSigla`), aceita
   também `codigoUf` direto (com precedência) e `uf` numérica. Nenhuma regra
   tributária é calculada — é só tradução de código.
2. **`nbs-aplicavel` chama a data de `dataOcorrenciaFatoGerador`** (nome
   oficial). A tool aceita o alias `data` e envia sempre o nome oficial;
   `dataOcorrenciaFatoGerador` explícito tem precedência.
3. **`ncm/vigentes` só aceita `data`** e devolve a lista inteira (medido:
   10.516 itens, ~730 KB para 2027-03-15). Por isso: com `ncm` exato a tool usa
   o endpoint irmão `GET /dados-abertos/ncm?ncm=&data=` (filtro feito pelo
   upstream); `termo`/`limite`, quando informados, são repassados como query.
   Não há filtro local porque isso alteraria o `resultado` (regra dura do
   repositório). Atenção de uso: sem `ncm`, a resposta é grande.
4. **`pedagio.trechos[].municipio` é o código IBGE numérico**, não o nome
   (sonda com string → HTTP 400 de parse). O schema e os testes usam o código.
5. **`rtc_base_unificada` coincide com `rtc_base_calculo` (`documento='nfe'`)**
   no mesmo endpoint. As descrições das duas tools se referenciam para o agente
   escolher sem confusão.
6. **Códigos numéricos sem aspas são aceitos** (`codigoMunicipio: 4314902`,
   `limite: 10`, valores numéricos em `filtros`/`parametros`) via tipos
   `flexString`/`stringMap`, preservando o literal — sem passar por `float64`.
7. **Defaults de `data`**: onde o upstream exige `data` e o agente a omite,
   usa-se a data atual em UTC (mesmo comportamento de `rtc_referencia`).
   Argumentos obrigatórios ausentes/inválidos (`ente`, `cClassTrib`/`nbs`,
   `dominio`, `siglaDfe`/`cClassTrib` nos domínios por DFe, UF inválida)
   retornam `ENTRADA_INVALIDA` antes de qualquer chamada.

### Critério de aceite do spec que depende do upstream

`rtc_aliquota_ente` para `4314902` em `2027-03-15` está coberto por teste
`httptest` (caminho, query e envelope), mas **contra o motor offline atual o
upstream responde HTTP 404** ("Alíquota de referencia ou padrão não encontrada
... município 4314902 e data 2027-03-15") — a base atual só tem carga de
alíquota de referência para 2026 (sonda: `2026-06-01` → HTTP 200). A tool
propaga o 404 como `UPSTREAM_HTTP_404`, sem inventar valor. Quando o motor
carregar as alíquotas de 2027, o critério passa a ser atendido sem mudança de
código. O mesmo vale para `rtc_pedagio` com emissão em 2027 (404 do upstream
pela mesma causa; emissão em 2026 retorna HTTP 200 com totais).

## Contagens do catálogo

- Provider `rtc`: 7 → **14** tools.
- `internal/mcpserver` (rtc + simples): 13 → **20**
  (`TestCatalogoTemQuatorzeTools`, `TestCatalogoCompostoTemVinteTools`).
- Catálogo completo do binário: 18 → **25** (contadores em
  `cmd/rtc-mcp/http_test.go` e `cmd/rtc-mcp/main_test.go` ajustados na mesma
  medida, por necessidade de verde).

## Testes

Unitários com `httptest` (feliz + erro) em `internal/provider/rtc/dados_test.go`
(14 funções de teste), cobrindo por tool: caminho/método/query/body literal,
envelope `resultado`+`procedencia`, validações de entrada (`ENTRADA_INVALIDA`)
e erros do upstream (400/404/422/500/503 e upstream fora do ar), incluindo retry
comprometido em 503 e strings de valor preservadas.

Integração contra o motor real em `internal/provider/rtc/integration_dados_test.go`
(4 funções, sob a tag `integration`, pulando se o upstream não responder):

```sh
go test -count=1 -tags=integration -run 'TestDados' -v ./internal/provider/rtc/
# TestDadosAliquotasIntegracao            PASS
# TestDadosFundamentacaoENcmIntegracao    PASS
# TestDadosNbsAplicavelIntegracao         PASS  (par 000002 × 101061100 válido em 2027-03-15)
# TestDadosBaseUnificadaEPedagioIntegracao PASS
```

Verificação final executada:

```sh
task lint                                    # vet + gofmt limpos
go test -count=1 -race ./...                 # todos os pacotes ok
go test -count=1 -tags=integration -run 'TestDados' ./internal/provider/rtc/  # ok
```

## Commits (atômicos, em português)

| SHA | Commit |
|---|---|
| `872006a` | `feat(rtc): adiciona rtc_aliquota_ente e rtc_fundamentacao_legal` |
| `615e4b5` | `feat(rtc): adiciona rtc_ncm_vigente, rtc_nbs_aplicavel e rtc_dominios` |
| `5a1b7c9` | `feat(rtc): adiciona rtc_base_unificada e rtc_pedagio` |
| `26fa3bb` | `test(rtc): integração das tools de dados contra o motor oficial` |
| (este) | `docs: relatório das lacunas 2–5 do spec 0005` |

Cada commit de feature inclui schema, handler, testes `httptest` e o ajuste da
contagem do catálogo correspondente, compilando e passando sozinho.

## Arquivos tocados / preservados

Tocados: `internal/provider/rtc/{rtc.go,schemas.go,rtc_test.go,dados_test.go,integration_dados_test.go}`,
`internal/mcpserver/server_test.go` (só contagens/lista de tools),
`cmd/rtc-mcp/{http_test.go,main_test.go}` (só contagens/lista de tools) e este
relatório.

Não tocados (conforme a tarefa): `internal/catalog`, `internal/provider/catalogo`,
`internal/rtc`, `README`, `eval`. Nenhum cálculo foi reimplementado: todo valor
tributário vem literal do upstream, com procedência.
