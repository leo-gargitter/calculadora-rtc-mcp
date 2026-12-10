# SPEC 0002 — múltiplos provedores: Simples Nacional e extensibilidade

**Status:** aprovada (10/12/2026)
**Depende de:** SPEC 0001 (cliente MCP do regime regular) mergeada.

## 1. Contexto

A Receita Federal publicou **duas** calculadoras oficiais da RTC, com o mesmo desenho (Java 25 + Spring + Flyway/SQLite + OpenAPI 3.1):

| Provedor | Repositório | Porta | Base |
|---|---|---|---|
| regime regular | `calculadora-rtc-regime-regular` | 8080 | `/api` |
| Simples Nacional | `calculadora-rtc-simples-nacional` | 8082 | `/api` |

Leo pediu que o servidor aceite agregar outras APIs da Receita sem reescrita. O gerador de DANFSe ficou **fora** — não é calculadora.

Verificado nesta VM (10/12): os dois motores rodam e respondem.

## 2. Decisão de arquitetura

O servidor deixa de ser "o MCP da calculadora" e passa a ser **um host de provedores**. Cada provedor é um pacote que declara:

```go
// internal/provider/provider.go
type Tool struct {
    Name        string            // "simples_calcular"
    Description string             // cita o endpoint oficial
    InputSchema json.RawMessage    // JSON Schema explícito
    Handler     func(ctx context.Context, args json.RawMessage) (any, error)
}

type Provider interface {
    ID() string        // "rtc" | "simples"
    Title() string     // "Calculadora RTC — regime regular"
    BaseURL() string   // de env, com default
    Configured() bool  // env presente ou default aplicável
    Tools() []Tool
    Check(ctx context.Context) []Check   // doctor: item, ok, detalhe, como resolver
}
```

Regras:

1. **Prefixo no nome da tool** = `ID()` do provedor. `rtc_*` e `simples_*` vivem no mesmo catálogo sem colisão.
2. **Provedor não configurado não some do catálogo**: a tool existe e responde `UPSTREAM_NAO_CONFIGURADO` com a env que falta. Catálogo estável é o que permite ao agente planejar.
3. **`doctor` é por provedor**: cada um reporta base URL, alcançável ou não, versão do motor, versão do banco e o passo que falta (ex.: "pasta `flyway/` não copiada — o repo do Simples exige copiar de `calculadora-rtc-regime-regular`").
4. **Nada de cálculo no nosso código.** Vale para o Simples também: `pIBSSN`/`pCBSSN` vêm da entrada; a conta é do motor.
5. **Procedência por provedor**: `procedencia.engine` passa a ser `"calculadora-rtc-simples-nacional 1.x"` etc.

## 3. Tools do provedor `simples`

Endpoints reais (OpenAPI conferido em 10/12, `GET /api/api-docs`):

| Tool | Endpoint | Observação |
|---|---|---|
| `simples_calcular_observabilidade` | `POST /calculadora/observabilidade/simples-nacional` | HTTP 200 com `estadoItem` por item |
| `simples_calcular_nao_assistido` | `POST /calculadora/observabilidade/simples-nacional/nao-assistido` | sem assistência de alíquota |
| `simples_explicar_erro` | `GET /calculadora/observabilidade/simples-nacional/erros?codigo=` | códigos `VSN-0xx` |
| `simples_atividades` | `GET /calculadora/simples-nacional/atividades?data=` | vigência por data; exige `data` |
| `simples_atividade` | `GET /calculadora/simples-nacional/atividades/{codigo}?data=` | |
| `simples_versao` | `GET /versao` | versão do motor e da base |

Campos obrigatórios da entrada (conferidos no schema `OperacaoSimplesInput`): `data` (YYYY-MM-DD), `tpDoc` (`55` NF-e / `65` NFC-e), `CRT` (`1`, `2`, `3` com `tpRegimeIBSCBS=2`, ou `4`); por item: `baseCalculo` (string decimal), `cClassTrib`, `cAtivSN`, e `pIBSSN`/`pCBSSN` quando o cálculo é assistido.

## 4. Critérios de aceite (executáveis)

**A1 — catálogo composto**

`tools/list` devolve as tools da SPEC 0001 mais as 6 do Simples, todas com `inputSchema.type="object"` e nome prefixado pelo provedor. Nenhuma tool sem prefixo.

**A2 — teste de referência do Simples** (`-tags=integration`)

Payload (validado contra o motor em 10/12):

```json
{"id":"6194602ea71cbf9431c236de4409d920","versao":"2.0.0","data":"2027-03-15","tpDoc":"55","CRT":"1",
 "itens":[{"numero":1,"cAtivSN":"01","cClassTrib":"200003","ncm":"10063021","baseCalculo":"100.00",
           "valorImpostoSeletivo":"0.00","pIBSSN":"0.10","pCBSSN":"0.90"}]}
```

Esperado no item 1: `estadoItem="CALCULADO"`, `vBC="100.00"`, `vIBSSN="0.10"`, `vCBSSN="0.90"`, `totalItem="1.00"`. Total: `vIBSSNtot="0.10"`, `vCBSSNtot="0.90"`, `totalTributos="1.00"`.
Sem `SIMPLES_API_URL` respondendo → `Skip`, não falha.

**A3 — proveniência por provedor**

A resposta de `simples_*` traz `procedencia.engine` do Simples e `procedencia.endpoint` com o caminho dele; nenhuma resposta mistura procedência do `rtc`.

**A4 — provedor desligado**

`SIMPLES_API_URL` apontando para porta morta: `simples_calcular_observabilidade` devolve `isError` com `codigo="UPSTREAM_UNAVAILABLE"`, e `rtc_calcular` continua funcionando na mesma sessão. `doctor` lista o Simples como indisponível **sem** reprovar o processo (exit 1 só quando todos estão fora).

**A5 — extensibilidade provada por teste**

Um provedor de mentira (`internal/provider/provider_test.go`) registrado no registry aparece em `tools/list` e responde; remover do registry o remove do catálogo. É o teste que garante que adicionar a terceira API da Receita não exige tocar no núcleo.

**A6 — regressão da v1**

Os critérios A1–A8 da SPEC 0001 continuam valendo sem alteração de contrato (`rtc_*` mantém nome, schema e semântica).

## 5. Runbook do upstream (entra em `docs/runbooks/upstream.md`)

- Regime regular: `./mvnw flyway:migrate -Dflyway.configFiles=./flyway/flyway-pro.conf` → `./mvnw package -DskipTests` → `java -Dspring.profiles.active=offline -jar target/api-regime-geral.jar`.
- Simples: **copiar a pasta `flyway/` do repositório do regime regular** para a raiz do repo do Simples antes do `flyway:migrate` (o README deles exige isso; sem a pasta o migrate falha e a app sobe e morre com `SQLITE_CANTOPEN`). Depois `jar` na porta 8082.
- Java 25: `~/.local/jdk25`, exportar `JAVA_HOME` no comando.
- Verificação rápida de cada motor: `GET /api/api-docs` → 200 e `GET /api/calculadora/dados-abertos/versao`.

**Atualização (10/12)**: interface `Provider` perdeu `Check` e o `doctor` foi removido a pedido do Leo — apontar `RTC_API_URL`/`SIMPLES_API_URL` basta. Catálogo: 7 `rtc_*` + 6 `simples_*`.

## 6. Histórico

- 10/12/2026 — motor do Simples validado nesta VM (payload próprio, pois `docs/exemplos.md` do repo do Simples é cópia do exemplo do regime regular e não serve como caso de teste). DANFSe excluído por decisão do Leo.
