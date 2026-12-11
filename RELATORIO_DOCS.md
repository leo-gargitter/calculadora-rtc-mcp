# Relatório — documentação de uso (somente `.md`)

Escopo cumprido: nenhum código Go, `eval/` ou `.github/` foi alterado (`git diff --name-only` desde a base `72f0e72` lista apenas os 4 arquivos abaixo + este relatório). Branch `feat/docs`, commits atômicos por arquivo (um marco lógico por commit, em português, conforme o `AGENTS.md`). As specs untracked `specs/0004-performance.md` e `specs/0005-cobertura-completa.md` **não** foram tocadas nem commitadas.

## O que foi escrito

| Arquivo | Commit | Conteúdo |
|---|---|---|
| `README.md` | `8b307ca` | Tabela completa das **18 tools** do `tools/list` atual (7 regime regular + 5 catálogo local + 6 Simples), conferida em `cmd/rtc-mcp/main.go` e `internal/provider/{rtc,catalogo,simples}`; linha `SIMPLES_TIMEOUT` na tabela de configuração; links para os 3 guias novos; seção **"Sessão persistente x processo por chamada"** com os números medidos da spec 0004 (busca 13,7 ms em sessão quente; 268 ms abrindo processo por consulta; lote de 20 itens 339 ms vs. 987 ms em 20 chamadas); seção **"Lote"** com payload multi-item (recorte de `testdata/operacao-exemplo.json`) e a diferença tudo-ou-nada × observabilidade; seção **"Como testar em 1 minuto"** com smoke stdio executável. |
| `docs/uso-opencode.md` | `24f887c` | Configuração local (stdio, `mcp.servers`) e remota (`http://100.121.193.42:8095`, raiz streamable HTTP, sem `/mcp`); nome do servidor **`calculadora`** obrigatório (nomear `rtc` gera `rtc_rtc_buscar`); exemplos de prompts por fluxo; aviso do header **`Mcp-Protocol-Version`** em HTTP manual (valor = versão negociada no `initialize`, junto de `Mcp-Session-Id`), com sequência curl verificada. |
| `docs/setup-para-agentes.md` | `b5b82a1` | Passo a passo executável: `install.sh` (e fallback `task build`), `RTC_API_URL`/`SIMPLES_API_URL`/`RTC_TIMEOUT`/`SIMPLES_TIMEOUT` e `RTC_DB_PATH` (vazio = banco embutido; só override avançado), checagem stdio com `initialize`+`tools/list` (esperado: 18 tools), teste de fumaça com `rtc_buscar` (offline) e `rtc_calcular` (comportamento com/sem upstream no ar). |
| `docs/troubleshooting.md` | `96f582b` | Casos reais com sintoma/causa/correção: (1) `cafe` sem acento não acha a frase acentuada; (2) NBS `101061900` existe em `NBS` mas sem vínculo em `NBS_APLICAVEL`; (3) NFS-e exige `tpDoc "91"` no não assistido/perfil `nfse`, enquanto o assistido só aceita `55`/`65`; (4) `valorImpostoSeletivo` obrigatório como string mesmo zero (com a pegadinha de que o validator local não exige o campo); (5) `403 invalid Host header` com `tailscale serve` ⇒ bind no IP da tailnet; (bonus) `UPSTREAM_UNAVAILABLE` com catálogo saudável. |
| `RELATORIO_DOCS.md` | este commit | Este relatório. |

## Verificação (evidência, não só afirmação)

- Binário construído em `/tmp/opencode/rtcdocs/rtc-mcp` (sem tocar a árvore) e exercitado por stdio/HTTP:
  - `tools/list` ⇒ **18 tools**, nomes batendo com a tabela do README (inclusive na instância remota `100.121.193.42:8095`, versão `0.5.0`);
  - `rtc_buscar "café"` ⇒ itens `09`/`0901`; `"cafe torrado"` ⇒ `total: 0`; `"café torrado"` ⇒ `09012`;
  - `rtc_classificar_operacao` NBS `101061900` (e `101061100`) em `2027-03-15` ⇒ `total: 0`; NCM `09012100` ⇒ `CST 200`/`cClassTrib 200003`;
  - `rtc_validar_operacao` perfil `nfse` com o exemplo do contrato ⇒ `valido: true`; mesmo payload com `tpDoc "91"` no perfil `simples-assistido` ⇒ `LOCAL-003` ("valor deve ser um de: 55, 65"); item Simples sem `valorImpostoSeletivo` ⇒ passa local (o upstream é quem rejeita);
  - `rtc_calcular` com upstream morto ⇒ `isError` `UPSTREAM_UNAVAILABLE` e o processo segue vivo respondendo ao catálogo na mesma sessão;
  - HTTP: `initialize` na raiz ⇒ `Mcp-Session-Id` + `protocolVersion` negociada; `Host` não-loopback contra bind `127.0.0.1` ⇒ `403` reproduzido.
- Base do catálogo conferida em somente leitura: `NBS_APLICAVEL` tem 0 linhas para `101061900`; `NBS` tem o código com a descrição de instalação elétrica.
- `git diff --check 72f0e72..HEAD` limpo; todos os blocos JSON dos docs novos parseiam; links locais dos 4 arquivos resolvem; `task lint` verde (exit 0). Testes Go não foram rodados porque nenhum código mudou.

## Ressalvas registradas nos textos

- **Tools de spec não documentadas como existentes**: `rtc_operacao_completa` (spec 0004) e `rtc_nfse_*`, `rtc_aliquota_ente`, `rtc_comparar_regimes` etc. (spec 0005) não estão no binário — o README as cita apenas para dizer explicitamente que ainda não existem.
- **`cafe` sem acento**: a redação do troubleshooting foi ajustada ao comportamento medido — a frase sem acento zera a busca, mas o termo isolado `cafe` retorna falsos positivos por substring; não afirmamos "não acha nada".
- **`valorImpostoSeletivo`**: obrigatório no upstream do Simples mesmo zero, mas o `rtc_validar_operacao` local só valida o formato quando presente — documentado como pegadinha para o agente não confiar só na validação local.
