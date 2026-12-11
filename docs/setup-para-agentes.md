# Setup para agentes — passo a passo executável

Roteiro para um agente instalar e configurar o `calculadora-rtc-mcp` do zero e provar que funcionou. Cada passo tem o comando e o resultado esperado; não pule para o cálculo antes de o `tools/list` responder.

> Regra do transporte: `stdout` é o protocolo MCP. Nunca rode o binário "no escuro" esperando um prompt — fale JSON-RPC (passo 4) ou deixe um cliente MCP (OpenCode etc.) subir o processo. Logs vão para `stderr`.

## 1. Instalar o binário

Linux/macOS (`amd64`/`arm64`), via instalador oficial (detecta OS/arch, baixa a última release e confere o checksum `SHA256SUMS`):

```sh
curl -fsSL https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.sh | sh
command -v rtc-mcp        # esperado: $HOME/.local/bin/rtc-mcp (INSTALL_DIR default)
```

Versão/diretório específicos: `VERSION=v0.2.0 INSTALL_DIR="$HOME/bin" sh install.sh` (mesmas variáveis do `README.md`). Sem rede ou a partir do código-fonte clonado: `task build` gera `./bin/rtc-mcp`. No Windows, use `scripts/install.ps1` — ver `docs/instalacao-windows.md`.

## 2. Apontar para os motores oficiais

As tools de cálculo chamam as APIs Java oficiais; as de catálogo usam o banco SQLite embutido. Variáveis (defaults entre parênteses):

| Variável | Default | O que é |
|---|---|---|
| `RTC_API_URL` | `http://127.0.0.1:8080/api` | API do regime regular |
| `SIMPLES_API_URL` | `http://127.0.0.1:8082/api` | API do Simples Nacional |
| `RTC_TIMEOUT` / `SIMPLES_TIMEOUT` | `30s` | Timeout por chamada ao upstream (opcional) |
| `RTC_DB_PATH` | _(vazio)_ | **Override avançado**: caminho do `calculadora-pro.db` do motor Java |

Sobre `RTC_DB_PATH`:

- **Vazio (não definir) é o caminho normal**: o binário extrai o banco embutido para o cache do usuário (`os.UserCacheDir()/rtc-mcp/…`) e abre somente leitura — nada a baixar, nenhuma configuração.
- Defina-o **somente** se a base gerada pelo motor Java local for mais nova que a embutida; nesse caso aponte para o caminho absoluto do `calculadora-pro.db` dele.
- Caminho inexistente ⇒ tools de catálogo respondem `CATALOGO_INDISPONIVEL` com o caminho e a ação a tomar (não há fallback silencioso nem download pela rede); as demais tools seguem vivas na mesma sessão.

Se os motores ainda não estão no ar, suba-os antes do passo 6 — procedimento e checagem rápida em `docs/runbooks/upstream.md` (Java 25; regime regular na 8080, Simples na 8082). Verificação esperada:

```sh
curl -fsS http://127.0.0.1:8080/api/api-docs >/dev/null && echo ok
curl -fsS http://127.0.0.1:8080/api/calculadora/dados-abertos/versao
curl -fsS http://127.0.0.1:8082/api/versao
```

## 3. Configurar o cliente MCP

No OpenCode, o nome do servidor deve ser **`calculadora`** (o OpenCode prefixa `<servidor>_<tool>`; nomear `rtc` gera `rtc_rtc_buscar`). Configuração completa (local e remota) em `docs/uso-opencode.md`. Em qualquer cliente MCP stdio, o equivalente é: comando = caminho do binário do passo 1, `env` = variáveis do passo 2.

## 4. Checar com `tools/list` (stdio, sem cliente)

```sh
{ printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}'; sleep 0.3; printf '%s\n' '{"jsonrpc":"2.0","method":"notifications/initialized"}' '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}'; sleep 1; } | rtc-mcp 2>/tmp/rtc-mcp.log | python3 -c "
import sys,json
for line in sys.stdin:
    d=json.loads(line)
    if d.get('id')==1: print('serverInfo:',d['result']['serverInfo']['name'],d['result']['serverInfo']['version'])
    if d.get('id')==2: print('tools:',len(d['result']['tools'])); print(sorted(t['name'] for t in d['result']['tools']))
"
```

Esperado: `serverInfo: rtc-mcp <versão>` e `tools: 18`, com:

```text
rtc_aliquotas, rtc_base_calculo, rtc_buscar, rtc_calcular,
rtc_calcular_observabilidade, rtc_classificar_operacao, rtc_explicar_erro,
rtc_referencia, rtc_schema_operacao, rtc_validar_operacao, rtc_xml_gerar,
rtc_xml_validar, simples_atividade, simples_atividades,
simples_calcular_nao_assistido, simples_calcular_observabilidade,
simples_explicar_erro, simples_versao
```

Se vier menos que 18 ou nada vier: confira o caminho do binário, releia `/tmp/rtc-mcp.log` (stderr) e confirme que nenhum `print` sai no stdout — o log de subida (`rtc-mcp em stdio`, com a versão e os provedores) deve estar no stderr.

## 5. Teste de fumaça — catálogo (funciona offline)

Via `tools/call` de `rtc_buscar` (mesma sessão do passo 4, adicionando a chamada `id:3` antes do `sleep 1` final):

```json
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"rtc_buscar","arguments":{"dominio":"ncm","termo":"café","data":"2027-03-15"}}}
```

Esperado: `itens` com `09` e `0901` ("Café, mesmo torrado ou descafeinado…") e `procedencia.fonte == "catalogo-local"`, `origem == "embutido"`, `dbVersion` preenchida. Este passo não toca rede: se ele falha, o problema é binário/banco, não upstream.

## 6. Teste de fumaça — cálculo (`rtc_calcular`)

Com o motor do regime regular no ar (passo 2), chame `rtc_calcular` com o `payload` de `testdata/operacao-exemplo.json` (operação de 4 itens; no OpenCode, peça ao agente para usar a tool `calculadora_rtc_calcular` com esse payload):

- **Motor no ar** ⇒ resposta com `resultado` (tributos calculados, strings preservadas) e `procedencia.endpoint` contendo `/calculadora/regime-geral`.
- **Motor fora do ar** ⇒ `isError: true` com `codigo == "UPSTREAM_UNAVAILABLE"` e `acao` mandando subir a Calculadora em `RTC_API_URL` — e o **processo continua vivo**: repita a busca do passo 5 na mesma sessão e ela responde. Isso prova instalação correta com upstream ausente; não "conserte" inventando resultado.

## 7. Fechamento

Reporte ao usuário, com evidência (não só afirmação): caminho e versão do binário (log de subida no stderr), valores de `RTC_API_URL`/`SIMPLES_API_URL` em uso (se omitiu `RTC_DB_PATH`, diga que o catálogo embutido está em uso), `tools: 18` do passo 4 e o resultado dos dois testes de fumaça. Problemas que aparecerem depois (busca sem acento, NFS-e, Simples, 403 em HTTP) estão em `docs/troubleshooting.md`.
