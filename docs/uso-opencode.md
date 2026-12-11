# Uso no OpenCode

Este servidor MCP pode ser usado de duas formas no OpenCode, com as mesmas 18 tools:

- **Local (stdio)**: o OpenCode sobe o binário `rtc-mcp` na máquina do usuário. É o modo recomendado para uso individual — a sessão fica quente (ver "Sessão persistente x processo por chamada" no `README.md`).
- **Remoto (streamable HTTP)**: o `rtc-mcp` já está no ar em outro host e o OpenCode apenas conecta nele. Nesta configuração, o servidor remoto está em `http://100.121.193.42:8095` (acessível somente pela tailnet).

## Nome do servidor: `calculadora` (não `rtc`)

O OpenCode expõe cada tool como `<nome-do-servidor>_<tool>`. Como as tools já se chamam `rtc_*` e `simples_*`, o nome do servidor **deve ser `calculadora`**:

| Nome configurado | Tool exposta no OpenCode |
|---|---|
| `calculadora` (correto) | `calculadora_rtc_buscar`, `calculadora_rtc_calcular`, `calculadora_simples_calcular_observabilidade`… |
| `rtc` (evitar) | `rtc_rtc_buscar`, `rtc_rtc_calcular`… — prefixo duplicado |

Use `calculadora` como chave do servidor tanto no modo local quanto no remoto. Se você já tinha um servidor `rtc` configurado em outra máquina, renomeie a entrada ao portar a configuração.

## Modo local (stdio)

No `opencode.json` do projeto (raiz do workspace) ou no config global do usuário (`~/.config/opencode/opencode.json(c)`):

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "calculadora": {
        "type": "local",
        "command": ["/home/voce/.local/bin/rtc-mcp"],
        "environment": {
          "RTC_API_URL": "http://127.0.0.1:8080/api",
          "SIMPLES_API_URL": "http://127.0.0.1:8082/api"
        }
      }
    }
  }
}
```

- Ajuste o caminho do `command` ao local onde o `install.sh` instalou o binário (default: `$HOME/.local/bin/rtc-mcp`; a partir do código-fonte, `./bin/rtc-mcp` via `task build`).
- `RTC_API_URL` e `SIMPLES_API_URL` apontam para os motores oficiais Java — sem eles no ar, as tools de cálculo respondem `UPSTREAM_UNAVAILABLE` (as de catálogo continuam funcionando com o banco embutido). Como subir os motores: `docs/runbooks/upstream.md`.
- **Não defina `RTC_DB_PATH` no caso normal**: vazio, o binário usa o banco do catálogo embutido. Defina-o apenas como override avançado, quando a base do motor Java for mais nova que a embutida (ver "Catálogo local" no `README.md`).

Via CLI (equivalente, grava a mesma configuração; use `--global` para valer em todos os projetos):

```sh
opencode mcp add calculadora --global \
  --env RTC_API_URL=http://127.0.0.1:8080/api \
  --env SIMPLES_API_URL=http://127.0.0.1:8082/api \
  -- /home/voce/.local/bin/rtc-mcp
opencode mcp list
```

Depois de salvar, o OpenCode recarrega a configuração automaticamente; use `/mcps` dentro do TUI (ou `opencode mcp list`) para conferir se o servidor `calculadora` aparece como conectado.

## Modo remoto (HTTP)

O servidor remoto roda o mesmo binário com a flag HTTP — ele é quem sobe com `--http <endereço:porta>` (ex.: `--http 100.121.193.42:8095`); no cliente, nada de binário local roda, só a conexão:

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "calculadora": {
        "type": "remote",
        "url": "http://100.121.193.42:8095",
        "oauth": false,
        "protocol": "legacy"
      }
    }
  }
}
```

- A URL é a raiz do servidor streamable HTTP (`http://100.121.193.42:8095`), **sem** sufixo `/mcp` — um `initialize` nessa URL responde `serverInfo.name == "rtc-mcp"` (verificado contra a instância remota).
- `"oauth": false`: este MCP não tem OAuth; sem isso o OpenCode tentaria descobrir um servidor de autorização desnecessariamente.
- `"protocol": "legacy"`: este servidor usa o handshake clássico (`initialize`); a opção pula a sondagem da revisão 2026-07-28 do OpenCode contra um servidor que não a suporta.
- As variáveis `RTC_API_URL` / `SIMPLES_API_URL` são **do processo remoto**, não do cliente: quem sobe o `rtc-mcp --http` é que configura onde estão os motores oficiais daquele host.
- Pré-requisito de rede: a máquina do OpenCode precisa alcançar o IP da tailnet. Fora da tailnet a conexão simplesmente falha.

Via CLI:

```sh
opencode mcp add calculadora --global --url http://100.121.193.42:8095
opencode mcp list
```

## Header `Mcp-Protocol-Version` em HTTP manual

Cliente OpenCode (e os SDKs MCP) cuidam disso sozinhos: após o `initialize`, eles repetem a versão de protocolo negociada no header `Mcp-Protocol-Version` de cada requisição. Quem fala HTTP "na mão" (curl, script) precisa fazer o mesmo — é o fluxo da especificação do transporte streamable:

1. `POST /` com `initialize` (sem o header ainda). Guarde o header de resposta `Mcp-Session-Id` e o `result.protocolVersion` negociado.
2. `POST /` com a notificação `notifications/initialized`, já com `Mcp-Session-Id`.
3. Toda requisição seguinte (`tools/list`, `tools/call`…) com **os dois** headers:

```sh
curl -sS -X POST http://100.121.193.42:8095/ \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -H "Mcp-Session-Id: <id-devolvido-no-initialize>" \
  -H 'Mcp-Protocol-Version: <versão-negociada-no-initialize>' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}'
```

O valor do header é a versão devolvida no `initialize` (no smoke desta documentação usamos `2025-03-26`, aceita pelo servidor) — não copie um valor fixo sem negociar. Enviar uma versão que o servidor não suporta é rejeitado com erro de versão de protocolo.

## Exemplos de prompts

Prompts em linguagem natural bastam; o agente escolhe a tool prefixada (`calculadora_rtc_*` / `calculadora_simples_*`). Os exemplos abaixo seguem o fluxo recomendado: buscar/classificar antes de calcular, e nunca inventar alíquota, CST ou cClassTrib.

Buscar e classificar (catálogo local, sem upstream):

```text
Use calculadora_rtc_buscar para achar o NCM de "café torrado" vigente em 2027-03-15
e depois calculadora_rtc_classificar_operacao com esse NCM para obter CST e
cClassTrib. Não invente os códigos: me mostre os itens encontrados e a procedência.
```

Calcular no regime regular, informando o schema antes de montar o payload:

```text
Primeiro peça calculadora_rtc_schema_operacao com perfil regime-geral e valide com
calculadora_rtc_validar_operacao. Depois calcule com calculadora_rtc_calcular uma
operação em 2027-03-10, município 4314902 (RS), com 2 itens: NCM 10063021
(base 100,00) e NBS 122011200 (base 1200,00), CST/cClassTrib conforme a classificação
vigente. Devolva resultado e procedência, sem arredondar valores.
```

Simples Nacional assistido (NF-e/NFC-e) e explicação de erro:

```text
Calcule com calculadora_simples_calcular_observabilidade uma operação do Simples,
tpDoc 55, CRT 1, em 2027-03-15, item NCM 10063021 com baseCalculo "100.00" e
valorImpostoSeletivo "0.00". Se vier erro VSN-, explique o código com
calculadora_simples_explicar_erro antes de tentar de novo.
```

Alíquotas pela tool de catálogo ou pela de dados abertos:

```text
Quais são as alíquotas de referência para Porto Alegre (4314902) em 2027-03-15?
Use calculadora_rtc_aliquotas e, se faltar vigência, me diga os períodos disponíveis
em vez de estimar um percentual.
```

## Problemas comuns

- Tools aparecendo como `rtc_rtc_buscar`: o servidor foi nomeado `rtc` — renomeie para `calculadora`.
- Servidor configurado mas nenhuma tool responde: confira `opencode mcp list` e o log do processo; em stdio, `stdout` é o protocolo (qualquer `print` no stdout quebra a sessão) e os logs vão para `stderr`.
- Cálculo com `UPSTREAM_UNAVAILABLE`, mas busca funcionando: o MCP está certo e o motor oficial não está no ar no `RTC_API_URL`/`SIMPLES_API_URL` configurado. Ver `docs/troubleshooting.md`.
