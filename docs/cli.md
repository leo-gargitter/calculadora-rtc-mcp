# CLI para agentes e scripts

O mesmo binário `rtc-mcp` tem três modos. O servidor MCP continua sendo o
padrão — `rtc-mcp` sem subcomando sobe em stdio como sempre, e
`rtc-mcp --http ENDEREÇO` (forma legada) continua valendo. Os subcomandos
`tools` e `call` são uma casca fina sobre o mesmo catálogo e os mesmos
handlers do servidor: nenhuma regra tributária é reimplementada na CLI, o
JSON impresso é o mesmo texto que o servidor devolveria para a tool, e o
envelope de erro é o mesmo `{"erro":{...}}` das respostas `isError`.

| Modo | Para quê |
|---|---|
| `rtc-mcp` / `rtc-mcp serve [--http ENDEREÇO]` | Servidor MCP em stdio (padrão) ou streamable HTTP, para clientes que falam MCP. |
| `rtc-mcp tools [--json]` | Descoberta do catálogo: nome, descrição curta e parâmetros obrigatórios de cada tool. |
| `rtc-mcp call <tool> --json '{...}' [--api-url URL]` | Executa uma tool sem sessão MCP e imprime o JSON da resposta. |

Flags globais, aceitas na raiz e depois dos subcomandos: `-h`/`--help`
(ou o subcomando `help`) mostra o uso e sai com 0; `-v`/`--version` (ou
`version`) imprime `rtc-mcp <versão>`.

## `serve` — o servidor de sempre

```sh
rtc-mcp                                   # stdio: é o padrão, sem subcomando
rtc-mcp serve                             # idêntico, nome explícito
rtc-mcp serve --http 127.0.0.1:8089       # streamable HTTP
rtc-mcp --http :8089                      # forma legada, continua aceita
```

Em stdio, o `stdout` é o protocolo MCP e todo log vai para `stderr` — em
todos os modos, aliás: no `tools --json` e no `call`, o `stdout` é só o
JSON/tabela pedido, o que deixa o resultado pronto para `jq`, `python3`
ou um parser de CI sem recorte de log.

## `tools` — descoberta sem falar MCP

Sem flags, uma tabela (uma linha por tool, em ordem alfabética). Saída
real de `./bin/rtc-mcp tools`:

```text
NOME                              DESCRIÇÃO                                                                                                                                                                                       OBRIGATÓRIOS
rtc_aliquotas                     Devolve a alíquota de referência da União e, quando informado, a do ente (UF/município), com vigência explícita e períodos disponíveis quando não há referência para a data                     —
rtc_base_calculo                  Calcula a base de cálculo unificada de NF-e/NFC-e ou NFS-e                                                                                                                                      payload
rtc_buscar                        Busca textual no catálogo SQLite oficial (NCM, NBS, município, UF, atividade do Simples, CST, cClassTrib, fundamentação, alíquota, redução e versão da base), com ranking e filtro de vigência  dominio, termo
rtc_calcular                      Calcula CBS, IBS e Imposto Seletivo no regime geral (tudo-ou-nada)                                                                                                                              payload
rtc_calcular_observabilidade      Calcula CBS, IBS e IS com erro por item em HTTP 200                                                                                                                                             payload
rtc_classificar_operacao          Devolve CST, cClassTrib, tratamento, tipo de alíquota, flags e reduções vigentes para um NCM ou NBS, ordenado pela aderência à descrição da operação                                            ncm|nbs
rtc_explicar_erro                 Explica um código de erro catalogado, como REG-011                                                                                                                                              codigo
rtc_referencia                    Consulta NCM, NBS, CST/cClassTrib, fundamentações legais e alíquotas                                                                                                                            conjunto
rtc_schema_operacao               Devolve o JSON Schema compacto do perfil de operação (regime-geral, simples-assistido, simples-nao-assistido, nfse), derivado dos OpenAPI oficiais, com required e um exemplo mínimo válido     perfil
rtc_validar_operacao              Pré-valida localmente uma operação: obrigatórios, enums, decimal 13v2, coerência tpDoc/CRT/tpRegimeIBSCBS e item com NCM ou NBS                                                                 perfil, payload
rtc_xml_gerar                     Gera o XML a partir do resultado de cálculo                                                                                                                                                     tipo, payload
rtc_xml_validar                   Valida um XML contra o XSD oficial                                                                                                                                                              tipo, subtipo, xml
simples_atividade                 Consulta uma atividade do Simples Nacional pelo código cAtivSN                                                                                                                                  codigo, data
simples_atividades                Lista as atividades do Simples Nacional vigentes na data                                                                                                                                        data
simples_calcular_nao_assistido    Calcula IBS e CBS do Simples Nacional sem assistência de alíquota, usando aliquotasEfetivas do contribuinte                                                                                     payload
simples_calcular_observabilidade  Calcula IBS e CBS do Simples Nacional com estado por item em HTTP 200                                                                                                                           payload
simples_explicar_erro             Explica um código de erro VSN- do Simples Nacional                                                                                                                                              codigo
simples_versao                    Informa a versão do motor e da base do Simples Nacional                                                                                                                                         —
```

A descrição curta é a primeira frase da descrição MCP da tool. Quando o
schema exige um de vários campos (o `anyOf` de `rtc_classificar_operacao`),
a coluna mostra as alternativas separadas por `|`: `ncm|nbs`.

Com `--json`, o `tools` emite um array JSON com uma entrada por tool
(`name`, `provider`, `description`, `required`, `requiredAnyOf` quando
existe e o `inputSchema` completo) — é o que um agente sem MCP usa para
montar o prompt ou gerar o schema de chamada. Recorte real da saída:

```sh
$ rtc-mcp tools --json | jq 'map({name, provider, required}) | .[0:3]'
[
  {
    "name": "rtc_aliquotas",
    "provider": "catalogo",
    "required": []
  },
  {
    "name": "rtc_base_calculo",
    "provider": "rtc",
    "required": [
      "payload"
    ]
  },
  {
    "name": "rtc_buscar",
    "provider": "catalogo",
    "required": [
      "dominio",
      "termo"
    ]
  }
]
```

## `call` — executar uma tool do shell

```sh
rtc-mcp call <tool> --json '{"argumento": "..."}' [--api-url URL]
```

O JSON de argumentos aceita três formas, para não depender de quoting do
shell em payloads grandes:

- `--json '{...}'` — literal, como no exemplo;
- `--json @arquivo.json` — lê o objeto JSON do arquivo;
- `--json -` — lê o objeto JSON da stdin.

Como atalho, `rtc-mcp call <tool> '{...}'` (JSON como segundo posicional)
também é aceito, e as flags podem vir antes do nome da tool.

Contrato de saída do `call`:

| Situação | stdout | Exit |
|---|---|---|
| A tool executou | JSON literal da resposta (incl. `procedencia` nas respostas de cálculo/catálogo) | 0 |
| A tool retornou erro (validação, upstream fora do ar etc.) | Envelope `{"erro":{"codigo":...,"detalhe":...,"acao":...}}` | 1 |
| Erro de uso (tool inexistente, JSON inválido, `--api-url` inválida) | Mesmo envelope, com `codigo: ENTRADA_INVALIDA` | 1 |

Exemplo real, filtrado com `jq` só para caber na página (sem o filtro, a
saída é o mesmo JSON em uma linha):

```sh
$ rtc-mcp call rtc_buscar --json '{"dominio":"ncm","termo":"2203","limite":1}' \
    | jq '{dominio, total, itens, procedencia: {fonte: .procedencia.fonte, origem: .procedencia.origem, dbVersion: .procedencia.dbVersion}}'
{
  "dominio": "ncm",
  "total": 1,
  "itens": [
    {
      "codigo": "22030000",
      "descricao": "Cervejas de malte.",
      "vigencia": {
        "inicio": "2022-04-01",
        "fim": "9999-12-31"
      }
    }
  ],
  "procedencia": {
    "fonte": "catalogo-local",
    "origem": "embutido",
    "dbVersion": "V0074"
  }
}
```

Diferença importante: `rtc_validar_operacao` com payload inválido
**executa com sucesso** — quem diz se a operação é válida é o campo
`valido`/`erros` da resposta, não o exit code. O exit code 1 do `call`
significa "a chamada falhou" (envelope `erro`), não "a operação foi
rejeitada". Para pré-validar em CI:

```sh
rtc-mcp call rtc_validar_operacao --json @operacao.json \
  | jq -e '.valido' >/dev/null || { echo "operação inválida"; exit 1; }
```

Erro de uso com sugestão — tool digitada quase certa lista as parecidas
(dentro do envelope, para o script continuar parseando JSON):

```sh
$ rtc-mcp call rtc_calc --json '{}'
{"erro":{"codigo":"ENTRADA_INVALIDA","detalhe":"tool \"rtc_calc\" não existe; tools parecidas: rtc_calcular, rtc_calcular_observabilidade","acao":"Confira o nome da tool no catálogo.","sugestao":"Você quis dizer: rtc_calcular, rtc_calcular_observabilidade? Rode 'rtc-mcp tools' para ver o catálogo completo."}}
$ echo "exit=$?"
exit=1
```

### `--api-url`

Sem a flag, valem as variáveis de ambiente de sempre (`RTC_API_URL` para
as tools `rtc_*`, `SIMPLES_API_URL` para as `simples_*`). Com
`--api-url URL`, a URL base vale **só para aquela chamada** e só naquele
processo — um script pode bater em ambientes diferentes sem reiniciar
servidor nenhum:

```sh
rtc-mcp call rtc_calcular --json @operacao.json --api-url http://127.0.0.1:8080/api
rtc-mcp call simples_versao --json '{}' --api-url http://127.0.0.1:8082/api
```

As tools de catálogo local (`rtc_buscar`, `rtc_classificar_operacao`,
`rtc_aliquotas`, `rtc_schema_operacao`, `rtc_validar_operacao`) não usam
a rede nem o `--api-url`: funcionam com o banco embutido no binário, sem
upstream no ar.

## Erros de uso e comandos desconhecidos

Flag desconhecida e comando desconhecido são erros clássicos de CLI:
mensagem em `stderr`, uso logo abaixo, exit 1, `stdout` limpo. Comando ou
tool parecidos com os conhecidos são sugeridos pelo nome:

```sh
$ rtc-mcp tool
rtc-mcp: comando desconhecido "tool"
Você quis dizer: tools?
```

## Por que isso ajuda quem não fala MCP

Shell, CI e cron não mantêm sessão `initialize`/`tools/list`/`tools/call`,
não negociam transporte e frequentemente rodam em ambientes onde só há
`exec` de um binário. Para esses consumidores, o `tools`/`call` muda três
coisas:

1. **Exit code é o sinal.** Sucesso 0, falha 1 — `set -e`, status de job de
   CI e alerta de cron leem isso direto, sem interpretar payload.
2. **stdout é dado, stderr é log.** O JSON (ou o envelope de erro) sai
   limpo no `stdout` para `jq`/`python3`; avisos do catálogo e do upstream
   ficam no `stderr` e podem ser descartados ou arquivados à parte.
3. **Uma chamada = um processo.** Não há servidor para subir, manter vivo
   nem reconfigurar: `--api-url` e as variáveis de ambiente são lidas na
   hora, e cada execução carrega a procedência da resposta (endpoint,
   hash, versão do motor, horário) no próprio JSON — o artefato de CI já
   sai auditável sem acoplar log de servidor.

Para um agente sem cliente MCP, o caminho continua em duas chamadas do
shell: `tools --json` para descobrir nomes, obrigatórios e schemas, e
`call` para executar — sem transplantar um cliente JSON-RPC para dentro
de um script que só precisava do resultado.

Limites honestos: cada `call` paga o start do processo (e o cache em
memória do upstream não sobrevive entre chamadas), então milhares de
chamadas em lote são melhor resolvidas com o `serve` em stdio e um
cliente MCP de verdade. O `call` é o caminho curto e roteável por script,
não o caminho de throughput.
