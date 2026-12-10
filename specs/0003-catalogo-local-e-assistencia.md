# SPEC 0003 — Catálogo local (SQLite oficial) e assistência ampla ao agente

**Status:** aprovada (10/12/2026)
**Depende de:** SPEC 0001 e 0002 (mergeadas)
**Decisão de arquitetura:** Leo — "uma cópia do banco SQLite lá da Receita?" e "não dá pra ser só NCM, temos que dar uma ajuda ampla".

## 1. Problema

As tools atuais são um repasse fiel da API — correto, mas não **ajudam** o agente a decidir. Medido em 10/12 contra os motores reais:

| Necessidade do agente | O que a API dá | Custo |
|---|---|---|
| achar NCM por descrição | lista completa `/ncm/vigentes` | 721 KB / 10.516 itens, sem busca textual |
| saber quais cClassTrib valem para um NCM | nada (só valida o par informado) | 46 cClassTrib × N chamadas |
| saber o CST do cClassTrib | campo implícito na classificação | precisa correlacionar duas listas |
| achar NBS, município (código IBGE), atividade do Simples | endpoints separados, um por vez | 3+ chamadas, nomes de parâmetro divergentes |
| saber alíquota de referência | `/aliquota-*` | 404 em 2027 sem explicação |
| saber os campos obrigatórios | OpenAPI de 170 KB | fora do MCP |

O motor oficial já resolve tudo isso **dentro do próprio banco** (SQLite de 5,5 MB, 59 tabelas). O que falta é o MCP ler esse banco.

## 2. Decisão

O banco SQLite que acompanha a calculadora oficial vira o **catálogo local** do MCP:

- `RTC_DB_PATH`, default `./calculadora/db/calculadora-pro.db` (mesmo caminho que o motor usa), aberto em modo **somente leitura** (`file:...?mode=ro&immutable=1`).
- Driver **puro Go** (`modernc.org/sqlite`), para as releases continuarem `CGO_ENABLED=0` e multiplataforma.
- **Não redistribuímos o banco**: ele é gerado pelo Flyway do repositório oficial e já existe em qualquer máquina que roda o motor. O binário continua pequeno e a base acompanha a versão do motor.
- Banco ausente ⇒ o MCP continua funcionando com as tools de cálculo, e as tools de catálogo respondem erro claro (`CATALOGO_INDISPONIVEL`) dizendo qual caminho configurar. Sem fallback silencioso para HTTP (ver §6).

### 2.1 Por que não buscar por HTTP com cache

Medido no banco oficial: busca textual `%cerveja%` sobre 15.162 NCMs em **1,0 ms**; o mapa NCM→cClassTrib (`NCM_APLICAVEL`, 1.372 pares por prefixo de NCM) já existe pronto. Fazer isso por HTTP significa baixar 721 KB ou disparar dezenas de chamadas de validação. Índice em memória resolveria a busca, mas não o mapa nem as vigências — o banco resolve os três.

## 3. Escopo: ajuda ampla, não só NCM

Domínios cobertos pelo catálogo (todos com busca textual e filtro de vigência):

| Domínio | Tabela base | Linhas |
|---|---|---|
| `ncm` | `NCM` | 15.162 |
| `nbs` | `NBS` | 1.237 |
| `municipio` | `MUNICIPIO` | 5.573 |
| `uf` | `UF` | 28 |
| `atividade-simples` | `ATIVIDADE_SIMPLES_NACIONAL` | 15 |
| `cst` | `SITUACAO_TRIBUTARIA` | 25 |
| `cclasstrib` | `CLASSIFICACAO_TRIBUTARIA` + `TRATAMENTO_TRIBUTARIO` | 202 |
| `fundamentacao` | `FUNDAMENTACAO_LEGAL` | 202 |
| `aliquota` | `ALIQUOTA_REFERENCIA`, `ALIQUOTA_AD_VALOREM`, `ALIQUOTA_AD_REM` | 51 |
| `reducao` | `PERCENTUAL_REDUCAO` | 519 |
| `versao-base` | `VERSAO_BASE_DADO` | 74 |

## 4. Tools novas

Todas devolvem envelope com `procedencia` (`fonte: "catalogo-local"`, `dbVersion`, `executadoEm`) e respeitam `limite` (default 8, máximo 50).

1. **`rtc_buscar`** — `{dominio, termo, limite?}`. Busca textual no domínio; ranking: código exato > prefixo de código > início da descrição > contém. Retorna `[{codigo, descricao, extras}]`, com `vigencia` quando aplicável. Inclui `dica` no rodapé quando o termo não casa (ex.: sugerir `dominio:"nbs"` para serviço).
2. **`rtc_classificar_operacao`** — `{ncm?|nbs?, descricao?, data?}`. Devolve as classificações **completas**: `cst`, `cstDescricao`, `cclassTrib`, `descricao`, `tratamento`, `tipoAliquota`, `exigeGrupoDesoneracao`, `incompativelComSuspensao`, `possuiReducao` e as `reducoes` vigentes (percentual por tributo). Ordena por aderência à `descricao` informada.
3. **`rtc_aliquotas`** — `{uf?, municipio?, data?}`. Alíquota de referência da União e, quando `uf`/`municipio` informados, a do ente — com `vigencia` explícita. Nunca devolve 404 mudo: fora de vigência, diz qual período existe.
4. **`rtc_schema_operacao`** — `{perfil}` onde perfil ∈ `regime-geral`, `simples-assistido`, `simples-nao-assistido`, `nfse`. JSON Schema compacto (só o necessário: obrigatórios, enums, formato), acompanhado de um exemplo mínimo válido.
5. **`rtc_validar_operacao`** — `{perfil, payload}`. Pré-validação **local**: campos obrigatórios, enums, formato decimal `13v2`, coerência `tpDoc`/`CRT`/`tpRegimeIBSCBS`, item com NCM **ou** NBS. Devolve **todos** os erros de uma vez, no mesmo formato do upstream (`code`, `pointer`, `detail`), com códigos estáveis (`LOCAL-001`…). Não altera nem envia nada.

As 13 tools existentes permanecem com nome, schema e semântica intactos.

## 5. Critérios de aceite (executáveis)

Com os motores no ar e o banco em `~/src/calculadora-rtc/calculadora/db/calculadora-pro.db`:

**A1** `go build ./... && go vet ./... && gofmt -l .` limpos; `go test -count=1 -race ./...` verde.

**A2** `rtc_buscar{dominio:"ncm",termo:"cerveja"}` devolve `22030000` e `22029100` entre os primeiros, em < 20 ms, com payload ≤ 8 KB.

**A3** `rtc_classificar_operacao{ncm:"22030000", descricao:"venda de cerveja", data:"2027-03-15"}` devolve ao menos um par com `cst` **e** `cclassTrib` (não só o código de classificação), `tratamento` legível e `tipoAliquota`; para este NCM, `cst` deve ser `000` (tributado com Imposto Seletivo).

**A4** `rtc_buscar{dominio:"municipio",termo:"Porto Alegre"}` devolve `4314902` — fecha o atrito do `codigoUf`.

**A5** `rtc_buscar{dominio:"atividade-simples",termo:"revenda",data:"2027-03-15"}` devolve a atividade `01` com anexos.

**A6** `rtc_aliquotas{data:"2026-12-10"}` devolve a referência da União com `vigencia`; `data:"2027-03-15"` devolve resposta explicando que não há referência para a data (sem 404 do upstream, sem inventar número).

**A7** `rtc_schema_operacao{perfil:"regime-geral"}` devolve schema com `required` não vazio e um `exemplo` que passa em `rtc_validar_operacao` do mesmo perfil.

**A8** `rtc_validar_operacao{perfil:"simples-assistido", payload:{}}` devolve **todos** os campos obrigatórios ausentes de uma vez (≥ 4 erros), não apenas o primeiro.

**A9** `RTC_DB_PATH=/caminho/inexistente`: tools de catálogo devolvem `CATALOGO_INDISPONIVEL` com o caminho esperado e como gerar o banco; tools de cálculo continuam funcionando na mesma sessão.

**A10** Nenhuma resposta de catálogo passa de ~50 KB com `limite` default. Teste que mede o corpo.

## 6. Fora de escopo (e por quê)

- **Redistribuir o `.db`** na release: 5,5 MB que expiram a cada atualização da RFB; quem roda o motor já tem o arquivo.
- **Fallback HTTP para as tools de catálogo**: manter dois caminhos de verdade duplica teste e esconde divergência. Se o banco não existe, o correto é dizer isso.
- **Busca vetorial/semântica**: com 15 mil linhas e descrição oficial, busca lexical resolve; semântica entra quando houver evidência de que não resolve.

## 7. Riscos

| Risco | Mitigação |
|---|---|
| Schema interno do banco muda entre versões | ler `VERSAO_BASE_DADO`, validar presença das tabelas usadas no start, falhar com mensagem clara |
| `modernc.org/sqlite` engorda o binário (~+8 MB) | aceitável; medir antes/depois e registrar no PR |
| NCM no mapa é **prefixo** (`2203`), não código completo | casamento por prefixo decrescente, documentado e testado |
| Vigência: pegar classificação expirada | toda query filtra por data (`INICIO_VIGENCIA <= data <= FIM_VIGENCIA`) |

## 8. Histórico

- 10/12/2026 — decisão pelo banco local após medir: busca `%cerveja%` em 1,0 ms sobre 15.162 NCMs; `NCM_APLICAVEL` com 1.372 pares prefixo→cClassTrib; escopo ampliado a 11 domínios por pedido do Leo.
