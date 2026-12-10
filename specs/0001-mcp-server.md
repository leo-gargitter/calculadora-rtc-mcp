# SPEC 0001 — `rtc-mcp`: servidor MCP para a Calculadora de Tributos da RFB

**Status:** aprovada para implementação (10/12/2026)
**Origem do requisito:** Leo — "criar um MCP para https://github.com/ReceitaFederal/calculadora-rtc-regime-regular nos mesmos padrões"
**Dono da entrega:** `agentd` (OpenCode) implementa; revisão e merge humanos.

## 1. Problema

A Receita Federal publicou a Calculadora de Tributos da Reforma Tributária do Consumo (LC 214/2025) como **API REST Java/Spring** (`br.gov.serpro.rtc`, MIT). Ela calcula CBS, IBS e Imposto Seletivo, consulta tabelas oficiais (NCM, NBS, cClassTrib, CST, alíquotas) e valida/gera XML de NF-e/NFC-e/NFS-e.

Agentes de IA que precisam responder sobre tributação hoje têm duas opções ruins: alucinar alíquota, ou ser escritos à mão contra uma API com 27 endpoints e contrato grande. Um servidor MCP resolve isso — **desde que não reinvente a regra**.

Três implementações Python já existem (todas com 1–2 estrelas, todas clientes finos da API): `marlon-agents/receita-federal-calculadora-rtc-copiloto-mcp`, `Izaiaspertrelly/mcp-calculadora-rtc`, `tmoreiradev/rtc-calculadora-mcp`. O que nenhuma entrega:

- binário único (todas exigem Python + venv);
- diagnóstico do upstream (Java 25, banco Flyway, health) — a falha mais comum de quem tenta subir a calculadora;
- procedência por resposta (versão do motor, hash do request, horário) — sem isso o número não é auditável;
- testes de referências contra os exemplos oficiais do repositório da RFB.

## 2. Escopo

**Dentro**: cliente MCP em Go sobre a API oficial; tools de cálculo, observabilidade, base de cálculo, XML, dados abertos; diagnóstico; procedência; cache de dados de referência.

**Fora**: reimplementar cálculo; emitir documento fiscal real; hospedar a calculadora para terceiros. **Gerador de DANFSe fica de fora por decisão do Leo (10/12): não é calculadora** — é geração de PDF e pertence a outro repositório (`calculadora-rtc-gerador-danfse`, Go).

## 3. Arquitetura

```
agente (Claude/Codex/Hermes) ──stdio ou HTTP──▶ rtc-mcp (Go) ──HTTP──▶ calculadora oficial :8080/api
```

- **Linguagem**: Go 1.26, binário único, sem cgo.
- **SDK**: `github.com/modelcontextprotocol/go-sdk` (oficial). Se a versão disponível não sustentar tools + stdio + streamable HTTP, usar `github.com/mark3labs/mcp-go` e registrar o motivo no ADR.
- **Transporte**: stdio por padrão; `--http :8089` habilita streamable HTTP.
- **Upstream**: `RTC_API_URL` (default `http://127.0.0.1:8080/api`), `RTC_TIMEOUT` (default `30s`), `RTC_CACHE_TTL` (default `10m`).
- **Log**: `slog` em **stderr** exclusivamente. `stdout` é o canal do protocolo — qualquer `fmt.Print` corrompe a sessão.

### 3.1 Tools

| Tool | Endpoint upstream | Observação |
|---|---|---|
| `rtc_calcular` | `POST /calculadora/regime-geral` | falha tudo-ou-nada |
| `rtc_calcular_observabilidade` | `POST /calculadora/observabilidade/regime-geral` | erros por item, HTTP 200 |
| `rtc_explicar_erro` | `GET /calculadora/observabilidade/erros?codigo=` | ex. `REG-011` |
| `rtc_base_calculo` | `POST /calculadora/base-calculo/base-calculo-unificada[-nfse]` | `documento`: `nfe`/`nfse` |
| `rtc_xml_gerar` | `POST /calculadora/xml/generate?tipo=` | devolve XML |
| `rtc_xml_validar` | `POST /calculadora/xml/validate?tipo=&subtipo=` | contra XSD oficial |
| `rtc_referencia` | `GET /calculadora/dados-abertos/...` | `conjunto`: `ncm`, `nbs`, `cst-cclasstrib`, `fundamentacoes`, `aliquota-uniao`, `aliquota-uf`, `aliquota-municipio`; filtro e paginação |
| ~~`rtc_doctor`~~ | — | **removido** por decisão do Leo (10/12): agente não precisa de assistência, basta apontar o endereço |

Cada tool aceita `payload` como **objeto JSON** (repasse literal, sem reinterpretação de campo) e devolve:

```json
{
  "resultado": { ...resposta oficial, sem alteração... },
  "procedencia": {
    "engine": "calculadora-rtc 1.7.3",
    "upstream": "http://127.0.0.1:8080/api",
    "endpoint": "/calculadora/observabilidade/regime-geral",
    "requestSha256": "…",
    "executadoEm": "2026-12-10T12:00:00Z",
    "duracaoMs": 42,
    "cache": false
  }
}
```

Regra dura: **o campo `resultado` é a resposta da RFB, byte a byte no que importa**. O MCP não arredonda, não converte string→número, não reordena totais.

### 3.2 Erros

Formato único: `{"erro":{"codigo":"UPSTREAM_UNAVAILABLE","detalhe":"...","acao":"..."}}`.

Códigos: `UPSTREAM_UNAVAILABLE`, `UPSTREAM_TIMEOUT`, `UPSTREAM_HTTP_<status>`, `ENTRADA_INVALIDA`, `NAO_IMPLEMENTADO`. Nunca panic, nunca derrubar o processo por erro de upstream.

## 4. Critérios de aceite (executáveis)

Todos os comandos rodam na raiz do repositório.

**A1 — build e testes estáticos**

```sh
go build ./... && go vet ./... && gofmt -l . | tee /dev/stderr | wc -l
```
Esperado: sem erro; `gofmt` vazio.

**A2 — handshake stdio**

```sh
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}' | ./rtc-mcp
```
Esperado: uma linha JSON com `"result"`, `serverInfo.name = "rtc-mcp"`, e `capabilities.tools`.

**A3 — catálogo**

`tools/list` devolve exatamente 8 tools, cada uma com `inputSchema.type = "object"`, `name` conforme a tabela 3.1, e `description` citando o endpoint oficial.

**A4 — stdout limpo**

```sh
./rtc-mcp < /dev/null | wc -c
```
Esperado: `0` — nada além do protocolo no stdout.

**A5 — teste de referência contra os exemplos oficiais**

Com o upstream no ar (`RTC_API_URL` respondendo), `go test -count=1 -tags=integration ./...` executa o caso de `docs/exemplos.md` do repositório da RFB (4 itens: arroz, cerveja com IS, educação, NCM inconsistente) e exige:

| Verificação | Valor esperado |
|---|---|
| item 3 `vBC` | `"1200.00"` |
| item 3 `gIBSUF.vIBSUF` / `gIBSMun.vIBSMun` | `"0.24"` / `"0.24"` |
| item 3 `vIBS` | `"0.48"` |
| item 3 `gCBS.vCBS` | `"42.24"` |
| item 4 `estadoItem` | `INCONSISTENCIA_ENTRADA` |
| item 4 `erros[0].code` | `REG-011` |
| total `vBCIBSCBS` / `vIBS` / `vCBS` / `vIS` | `1465.00` / `0.64` / `56.76` / `15.00` |

Sem upstream, o teste é **skipped** (não falha) e o motivo aparece no `-v`.

**A6 — upstream fora do ar**

`RTC_API_URL=http://127.0.0.1:1 ./rtc-mcp` + `tools/call` de `rtc_calcular` → resposta `isError` com `codigo=UPSTREAM_UNAVAILABLE`; processo segue vivo e aceita a chamada seguinte.

**A7 — cache de referência**

Duas chamadas seguidas de `rtc_referencia{conjunto:"ncm"}` → a segunda não faz HTTP (contador no `http.RoundTripper` do teste) e marca `procedencia.cache=true`.

**A8 — contexto**

Timeout de upstream respeitado (`RTC_TIMEOUT=1ms` → `UPSTREAM_TIMEOUT`, sem vazar goroutine: `goleak` no teste).

## 5. Padrões do projeto (herdados do psi-clinica)

- `Taskfile.yml` (`task build`, `task test`, `task test:integration`, `task lint`, `task run`, `task doctor`) — **não** Makefile.
- `AGENTS.md` com regras de trabalho (dono da entidade, commits em PT com prefixo convencional, sem segredo no diff, stdout limpo).
- `docs/adr/` com ADR por decisão estrutural (SDK, transporte, procedência, cache).
- `specs/` com esta spec e as futuras; `specs/done/` ao concluir.
- CI: build, vet, `gofmt`, testes unitários e `go test -race`. Integração com upstream roda em job separado, opcional, com `continue-on-error: false` mas dependente de serviço.
- Commits em português (`feat:`, `fix:`, `docs:`), PR com `Closes #n`.

## 6. Riscos

| Risco | Mitigação |
|---|---|
| API oficial muda contrato entre versões (1.7.3 → 1.8) | `rtc_doctor` publica versão; teste de referência falha cedo |
| Java 25 + banco Flyway é barreira de entrada | `rtc_doctor` explica exatamente o que falta; runbook com o passo a passo |
| Número tributário vira "verdade" sem contexto | `procedencia` obrigatória + tool de fundamentação legal |
| Divergência silenciosa de arredondamento | repasse literal da resposta, sem tipagem que converta |
| Escopo crescendo para "todas as APIs da Receita" | cada provedor entra por ADR próprio; fonte de PDF/DANFSe está fora deste escopo |

**Atualização (10/12)**: `rtc_doctor` (tool e CLI) removido junto com o pacote `internal/doctor`. O diagnóstico virou runbook (`docs/runbooks/upstream.md`) e `task upstream:diff`. Catálogo final da v1: 7 tools.

## 7. Histórico

- 10/12/2026 — spec escrita após pesquisa: 3 MCPs Python existentes, nenhum com diagnóstico/procedência/teste de referência; upstream é API Java 25 com OpenAPI 3.1 e exemplos com valores esperados em `docs/exemplos.md`.
