# calculadora-rtc-mcp

Servidor [MCP](https://modelcontextprotocol.io) em Go para a **Calculadora de Tributos da Receita Federal** — Reforma Tributária do Consumo (LC 214/2025): CBS, IBS e Imposto Seletivo.

O cálculo é feito pelo motor oficial publicado pela RFB ([`ReceitaFederal/calculadora-rtc-regime-regular`](https://github.com/ReceitaFederal/calculadora-rtc-regime-regular), MIT). Este projeto **não reimplementa regra tributária**: ele expõe a API oficial a agentes de IA, com procedência por resposta.

## Instalação

Instalador (detecta OS/arch, baixa a última release e confere o checksum):

```sh
curl -fsSL https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.sh | sh
```

Instalar uma versão específica e/ou em outro diretório:

```sh
VERSION=v0.2.0 INSTALL_DIR="$HOME/bin" \
  curl -fsSL https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.sh | sh
```

`INSTALL_DIR` default: `$HOME/.local/bin`. As releases publicam `rtc-mcp_<os>_<arch>` para `linux`/`darwin` em `amd64`/`arm64`, com `SHA256SUMS`.

Do código-fonte:

```sh
task build          # ./bin/rtc-mcp (version=dev)
task snapshot       # ./dist/rtc-mcp_{linux,darwin}_{amd64,arm64}
task checksums      # ./dist/SHA256SUMS
```

## Windows

No Windows, o instalador é o `scripts/install.ps1` (PowerShell): detecta a arquitetura (`amd64`/`arm64`), baixa o zip da release, confere o checksum e adiciona o diretório ao PATH do usuário:

```powershell
irm https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.ps1 | iex
```

Download manual do zip, PATH, configuração no OpenCode e como subir a calculadora oficial no Windows: ver [docs/instalacao-windows.md](docs/instalacao-windows.md).

## Configuração

| Variável | Default | Descrição |
|---|---|---|
| `RTC_API_URL` | `http://127.0.0.1:8080/api` | base da API oficial do regime regular |
| `SIMPLES_API_URL` | `http://127.0.0.1:8082/api` | base da API oficial do Simples Nacional |
| `RTC_TIMEOUT` | `30s` | timeout por chamada ao upstream do regime regular (formato Go, ex.: `10s`, `1m`) |
| `SIMPLES_TIMEOUT` | `30s` | timeout por chamada ao upstream do Simples Nacional (formato Go) |
| `RTC_CACHE_TTL` | `10m` | cache dos dados abertos do regime regular (NCM, NBS, alíquotas) |
| `RTC_CACHE_MAX_ENTRIES` | `500` | teto de entradas do cache em memória dos dados abertos; ao exceder, a entrada mais antiga é descartada primeiro (FIFO); valor inválido ou `<= 0` volta ao default `500` |
| `RTC_DB_PATH` | _(vazio)_ | override avançado, não necessário: caminho do `calculadora-pro.db` do motor Java; vazio usa o banco embutido (ver "Catálogo local") |

O cache dos dados abertos (usado por `rtc_referencia`) guarda no máximo `RTC_CACHE_MAX_ENTRIES` entradas (default `500`), com expiração por `RTC_CACHE_TTL`. Ao inserir além do teto, a entrada mais antiga é descartada primeiro (política FIFO) — o tamanho do cache nunca ultrapassa o limite configurado.

Chamadas ao upstream têm retry limitado: em HTTP 502/503/504 ou timeout de transporte, o cliente tenta até 3 vezes com backoff exponencial curto (100ms, 300ms, com jitter), respeitando o contexto da chamada; erros 4xx (e 500) não são repetidos.

### Claude Code

Em `.mcp.json` do projeto (ou no config de usuário):

```json
{
  "mcpServers": {
    "rtc": {
      "command": "/home/voce/.local/bin/rtc-mcp",
      "env": {
        "RTC_API_URL": "http://127.0.0.1:8080/api",
        "SIMPLES_API_URL": "http://127.0.0.1:8082/api",
        "RTC_TIMEOUT": "30s",
        "RTC_CACHE_TTL": "10m"
      }
    }
  }
}
```

Ou via CLI:

```sh
claude mcp add rtc \
  -e RTC_API_URL=http://127.0.0.1:8080/api \
  -e SIMPLES_API_URL=http://127.0.0.1:8082/api \
  -- /home/voce/.local/bin/rtc-mcp
```

### Hermes

Em `~/.config/hermes/config.json` (mesmo formato de `mcpServers`):

```json
{
  "mcpServers": {
    "rtc": {
      "command": "/home/voce/.local/bin/rtc-mcp",
      "args": [],
      "env": {
        "RTC_API_URL": "http://127.0.0.1:8080/api",
        "SIMPLES_API_URL": "http://127.0.0.1:8082/api",
        "RTC_TIMEOUT": "30s",
        "RTC_CACHE_TTL": "10m"
      }
    }
  }
}
```

HTTP (streamable): `./bin/rtc-mcp --http :8089`.

Documentação de uso:

- [Uso no OpenCode](docs/uso-opencode.md) — configuração local (stdio) e remota (HTTP), nome do servidor e exemplos de prompts.
- [Setup para agentes](docs/setup-para-agentes.md) — passo a passo executável para instalar, configurar e validar.
- [Troubleshooting](docs/troubleshooting.md) — casos reais de busca, NFS-e, Simples e HTTP na tailnet.

## Catálogo local

O banco do catálogo (`calculadora-pro.db`, 5,5 MB, base `V0074`) vem **embutido no binário**. Não há configuração necessária: sem nenhuma variável, as tools de catálogo (`rtc_buscar`, `rtc_classificar_operacao`, `rtc_aliquotas`) funcionam de imediato, sem rede e sem download.

Na primeira execução, o binário extrai o banco embutido para `os.UserCacheDir()/rtc-mcp/calculadora-pro-<12 primeiros caracteres do SHA-256>.db`, de forma atômica (arquivo temporário + rename), e abre somente leitura. Nas execuções seguintes o mesmo arquivo é reaproveitado, sem sobrescrever; uma release nova, com banco novo, extrai para um nome novo. A procedência de cada resposta de catálogo informa `origem: "embutido"`, o `caminho` do arquivo aberto e a versão da base (`dbVersion`).

`RTC_DB_PATH` existe só como override avançado: defina-o para apontar ao `calculadora-pro.db` do motor Java quando a base dele for mais nova que a embutida. Nesse modo a procedência informa `origem: "RTC_DB_PATH"` e o caminho configurado; se o caminho não existir, as tools de catálogo respondem `CATALOGO_INDISPONIVEL` com o caminho e a ação a tomar — sem cair para o banco embutido silenciosamente e sem baixar nada pela rede.

## Tools

Toda resposta de cálculo é um envelope com `resultado` (repassado literalmente pelo upstream, strings continuam strings) e `procedencia` (endpoint, hash do request, versão do motor, horário e duração). As tools `simples_*` também aceitam a operação no nível raiz, sem o envelope `payload`.

Tabela completa do `tools/list` atual — **18 tools** (conferida em `cmd/rtc-mcp/main.go` e nos providers em `internal/provider/`):

| Tool | Fonte | Argumentos mínimos | Retorna |
|---|---|---|---|
| `rtc_calcular` | Regime regular (upstream) | `payload` (`OperacaoInput`) | `{resultado, procedencia}`; cálculo tudo-ou-nada via `POST /calculadora/regime-geral` |
| `rtc_calcular_observabilidade` | Regime regular (upstream) | `payload` (`OperacaoInput`) | `{resultado, procedencia}` com erro por item em HTTP 200 via `POST /calculadora/observabilidade/regime-geral` |
| `rtc_explicar_erro` | Regime regular (upstream) | `codigo` (ex.: `REG-011`) | Descrição e fundamentação do código de erro |
| `rtc_base_calculo` | Regime regular (upstream) | `payload`; `documento` opcional: `nfe` (default) ou `nfse` | Base de cálculo unificada de NF-e/NFC-e ou NFS-e |
| `rtc_xml_gerar` | Regime regular (upstream) | `tipo` + `payload` (resultado de cálculo, `ROCDomain`) | XML gerado como string em `resultado` |
| `rtc_xml_validar` | Regime regular (upstream) | `tipo` + `subtipo` (`grupo`/`nota`) + `xml` | Booleano em `resultado` indicando se o XML validou contra o XSD oficial |
| `rtc_referencia` | Regime regular (upstream) | `conjunto`; `filtros` e `data` opcionais | Dados abertos de `ncm`, `nbs`, `cst-cclasstrib`, `fundamentacoes`, `aliquota-uniao`, `aliquota-uf` ou `aliquota-municipio` |
| `rtc_buscar` | Catálogo local (SQLite embutido) | `dominio` + `termo`; `data` e `limite` opcionais (default 8, máx. 50) | Itens de NCM, NBS, município, UF, atividade do Simples, CST, cClassTrib, fundamentação, alíquota, redução ou versão da base, com ranking e vigência |
| `rtc_classificar_operacao` | Catálogo local | `ncm` **ou** `nbs`; `descricao` e `data` opcionais | Pares CST/cClassTrib vigentes com tratamento, tipo de alíquota, flags e reduções, ordenados pela aderência à descrição |
| `rtc_aliquotas` | Catálogo local | Todos opcionais: `uf`, `municipio`, `data` | Alíquota de referência da União e, quando informado o ente, a do ente; sem vigência na data, devolve os períodos disponíveis |
| `rtc_schema_operacao` | Catálogo local (contrato embutido) | `perfil`: `regime-geral`, `simples-assistido`, `simples-nao-assistido` ou `nfse` | JSON Schema compacto do perfil + exemplo mínimo válido |
| `rtc_validar_operacao` | Catálogo local (validação prévia) | `perfil` + `payload` | Todos os erros locais de uma vez (`LOCAL-0xx`, com `pointer` e `detail`), antes de chamar o upstream |
| `simples_calcular_observabilidade` | Simples Nacional (upstream) | `payload` (ou a operação na raiz) | IBS/CBS do Simples com estado por item em HTTP 200 (cálculo assistido) |
| `simples_calcular_nao_assistido` | Simples Nacional (upstream) | `payload` com `aliquotasEfetivas` (ou a operação na raiz) | IBS/CBS do Simples sem assistência de alíquota, com as alíquotas efetivas do contribuinte |
| `simples_explicar_erro` | Simples Nacional (upstream) | `codigo` (ex.: `VSN-001`) | Descrição e fundamentação do código `VSN-` |
| `simples_atividades` | Simples Nacional (upstream) | `data`; `anexos`, `tpDoc` e `cClassTrib` opcionais | Atividades do Simples vigentes na data |
| `simples_atividade` | Simples Nacional (upstream) | `codigo` (`cAtivSN`) + `data` | Atividade do Simples na data informada |
| `simples_versao` | Simples Nacional (upstream) | `{}` (sem argumentos) | Versão do motor e da base do Simples Nacional |

> Esta tabela reflete o binário atual. Tools citadas em `specs/0004-performance.md` e `specs/0005-cobertura-completa.md` (ex.: `rtc_operacao_completa`, `rtc_nfse_*`, `rtc_comparar_regimes`) ainda **não** estão no `tools/list` — não as chame.

### `rtc_calcular`

Calcula CBS, IBS e Imposto Seletivo no regime geral (tudo-ou-nada). Argumento mínimo — recorte de `testdata/operacao-exemplo.json`:

```json
{
  "payload": {
    "id": "6194602ea71cbf9431c236de4409d920",
    "versao": "1.0.0",
    "dhFatoGerador": "2027-03-10T10:00:00-03:00",
    "municipio": 4314902,
    "uf": "RS",
    "itens": [
      {
        "numero": 1, "ncm": "10063021", "cst": "200", "cClassTrib": "200003",
        "baseCalculo": 100.00, "quantidade": 20, "unidade": "KG",
        "aliquotasNominais": { "cbs": 8.8, "ibsEstadual": 0.05, "ibsMunicipal": 0.05 }
      }
    ]
  }
}
```

Retorna `{resultado, procedencia}` com os tributos calculados; qualquer erro de item vira `isError`.

### `rtc_calcular_observabilidade`

Mesmo cálculo, mas com erro por item em HTTP 200. Usa o mesmo `payload` acima; retorna `resultado` com o estado de cada item e a `procedencia`.

```json
{
  "payload": {
    "id": "6194602ea71cbf9431c236de4409d920",
    "versao": "1.0.0",
    "dhFatoGerador": "2027-03-10T10:00:00-03:00",
    "municipio": 4314902,
    "uf": "RS",
    "itens": [
      {
        "numero": 1, "ncm": "10063021", "cst": "200", "cClassTrib": "200003",
        "baseCalculo": 100.00, "quantidade": 20, "unidade": "KG",
        "aliquotasNominais": { "cbs": 8.8, "ibsEstadual": 0.05, "ibsMunicipal": 0.05 }
      }
    ]
  }
}
```

### `rtc_base_calculo`

Base de cálculo unificada de NF-e/NFC-e (`documento: "nfe"`, default) ou NFS-e (`"nfse"`). Argumento mínimo de `internal/provider/rtc/testdata/base-calculo.json`:

```json
{
  "documento": "nfe",
  "payload": {
    "anoFatoGerador": 2027,
    "tipoDocumento": 55,
    "natureza": "BEM",
    "vProd": 100.0
  }
}
```

Retorna `{resultado, procedencia}` com a base calculada (ex.: `baseRG`).

### `rtc_xml_gerar`

Gera o XML a partir de um resultado de cálculo (ROCDomain). Argumento mínimo de `internal/provider/rtc/testdata/xml-entrada.json` (recorte):

```json
{
  "tipo": "nfe",
  "payload": {
    "oper": {
      "gCompraGov": { "tpEnteGov": 2, "pRedutor": "50.00", "tpOperGov": 1 }
    },
    "objetos": [
      {
        "nObj": 1,
        "tribCalc": {
          "IS": {
            "CSTIS": "000", "cClassTribIS": "000001", "vBCIS": "200.00",
            "pIS": "14.00", "pISEspec": "21.30", "uTrib": "VN",
            "qTrib": "1", "vIS": "49.30"
          },
          "IBSCBS": {
            "CST": "550", "cClassTrib": "550001",
            "gIBSCBS": {
              "vBC": "249.30",
              "gIBSUF": { "pIBSUF": "0.00", "vIBSUF": "0.00" },
              "gIBSMun": { "pIBSMun": "0.00", "vIBSMun": "0.00" },
              "vIBS": "0.00",
              "gCBS": { "pCBS": "0.00", "vCBS": "0.00" }
            }
          }
        }
      }
    ]
  }
}
```

O fixture completo está em `internal/provider/rtc/testdata/xml-entrada.json`. Retorna `{resultado, procedencia}` com `resultado` sendo o XML gerado (string).

### `rtc_xml_validar`

Valida um XML contra o XSD oficial. `xml` deve receber o XML retornado por `rtc_xml_gerar`:

```json
{
  "tipo": "nfe",
  "subtipo": "grupo",
  "xml": "<XML retornado por rtc_xml_gerar>"
}
```

Retorna `{resultado, procedencia}` com `resultado` booleano indicando se o XML validou.

### `simples_calcular_observabilidade`

Calcula IBS e CBS do Simples com estado por item em HTTP 200. Argumento mínimo de `testdata/operacao-simples.json`:

```json
{
  "payload": {
    "id": "6194602ea71cbf9431c236de4409d920",
    "versao": "2.0.0",
    "data": "2027-03-15",
    "tpDoc": "55",
    "CRT": "1",
    "itens": [
      {
        "numero": 1,
        "cAtivSN": "01",
        "cClassTrib": "200003",
        "ncm": "10063021",
        "baseCalculo": "100.00",
        "valorImpostoSeletivo": "0.00",
        "pIBSSN": "0.10",
        "pCBSSN": "0.90"
      }
    ]
  }
}
```

Retorna `{resultado, procedencia}` com `estadoItem`, `tribCalc` e totais (`vIBSSNtot`, `vCBSSNtot`, `totalTributos`).

### `simples_calcular_nao_assistido`

Simples sem assistência de alíquota: as alíquotas efetivas vêm de `aliquotasEfetivas`. Argumento mínimo de `internal/provider/simples/testdata/nao-assistido.json`:

```json
{
  "payload": {
    "id": "a1b2c3",
    "versao": "2.0.0",
    "data": "2027-03-15",
    "tpDoc": "55",
    "CRT": "1",
    "aliquotasEfetivas": { "anexoI": { "pCBSSN": "0.90", "pIBSSN": "0.10" } },
    "itens": [
      {
        "numero": 1, "cAtivSN": "01", "cClassTrib": "200003",
        "ncm": "10063021", "baseCalculo": "100.00", "valorImpostoSeletivo": "0.00"
      }
    ]
  }
}
```

Retorna `{resultado, procedencia}` com o cálculo por item usando as alíquotas informadas.

### Tools de leitura

| Tool | Argumento mínimo | Retorna |
|---|---|---|
| `rtc_explicar_erro` | `{"codigo":"REG-011"}` | descrição e fundamentação do código de erro do regime regular |
| `rtc_referencia` | `{"conjunto":"ncm"}` | dados abertos do conjunto (`ncm`, `nbs`, `cst-cclasstrib`, `fundamentacoes`, `aliquota-uniao`, `aliquota-uf`, `aliquota-municipio`), com `filtros` e `data` opcionais |
| `simples_explicar_erro` | `{"codigo":"VSN-001"}` | descrição e fundamentação do código de erro `VSN-` |
| `simples_atividades` | `{"data":"2027-03-15"}` | atividades do Simples vigentes na data (filtros opcionais `anexos`, `tpDoc`, `cClassTrib`) |
| `simples_atividade` | `{"codigo":"09","data":"2027-03-15"}` | atividade do `cAtivSN` na data informada |
| `simples_versao` | `{}` | versão do motor e da base do Simples Nacional |

## Sessão persistente x processo por chamada

O modo suportado é **sessão persistente**: no stdio, o cliente (OpenCode, Claude Code, Hermes etc.) mantém um único processo `rtc-mcp` vivo; no HTTP streamable, a sessão é mantida por `Mcp-Session-Id`. Abrir um processo novo para cada consulta é cerca de 20× mais lento, porque cada processo paga inicialização + handshake antes da primeira tool.

Números medidos (`specs/0004-performance.md`, VM `ubuntu@leo-hermes` arm64, sessão MCP quente contra o motor local):

| Operação | Mediana medida |
|---|---|
| `rtc_buscar` (catálogo) em sessão quente | **13,7 ms** |
| `rtc_classificar_operacao` (catálogo) em sessão quente | 3,2 ms |
| `rtc_calcular_observabilidade` (1 item) em sessão quente | 28,6 ms |
| Abrir o binário + inicializar (stdio, uma chamada) | **268 ms por consulta** |
| 20 itens em **uma** chamada (lote) | **339 ms** (16,9 ms/item) |
| 20 itens em **20 chamadas** separadas | **987 ms** (46 ms/item) |

Leitura prática: deixe o cliente subir o servidor uma vez e reutilizar a sessão; para volume, use lote (próxima seção) em vez de N processos ou N turnos de agente.

## Lote

As tools de cálculo aceitam **N itens no mesmo `payload`**: monte `payload.itens` com todos os itens da operação e faça **uma** chamada. Cada item carrega seu próprio `numero`, `ncm` **ou** `nbs`, `cst`/`cClassTrib` (regime regular) ou `cAtivSN`/`cClassTrib` (Simples) e sua base. A resposta devolve um único envelope `{resultado, procedencia}` para a chamada inteira; nas variantes de observabilidade, o `resultado` traz o estado item a item.

Exemplo multi-item (recorte de `testdata/operacao-exemplo.json`, com 2 itens):

```json
{
  "payload": {
    "id": "6194602ea71cbf9431c236de4409d920",
    "versao": "1.0.0",
    "dhFatoGerador": "2027-03-10T10:00:00-03:00",
    "municipio": 4314902,
    "uf": "RS",
    "itens": [
      {
        "numero": 1, "ncm": "10063021", "cst": "200", "cClassTrib": "200003",
        "baseCalculo": 100.00, "quantidade": 20, "unidade": "KG",
        "aliquotasNominais": { "cbs": 8.8, "ibsEstadual": 0.05, "ibsMunicipal": 0.05 }
      },
      {
        "numero": 2, "nbs": "122011200", "cst": "200", "cClassTrib": "200028",
        "baseCalculo": 1200.00,
        "aliquotasNominais": { "cbs": 8.8, "ibsEstadual": 0.05, "ibsMunicipal": 0.05 }
      }
    ]
  }
}
```

Diferença de erro entre as variantes, importante em lote:

- `rtc_calcular` é **tudo-ou-nada**: qualquer item inválido vira `isError` na chamada inteira.
- `rtc_calcular_observabilidade` (e as `simples_*` de observabilidade) devolve o estado de cada item em HTTP 200 — prefira-a quando quiser diagnosticar um lote item a item sem perder os itens bons.

## Como testar em 1 minuto

Pré-requisito: binário instalado (`install.sh` acima, em `$HOME/.local/bin/rtc-mcp`) ou construído do código (`task build`, em `./bin/rtc-mcp`). As tools de catálogo (`rtc_buscar` etc.) funcionam **sem rede**, com o banco embutido; já o cálculo exige o motor oficial no ar em `RTC_API_URL` (ver "Subir a calculadora oficial").

1. **Handshake + `tools/list` em stdio** (não rode o binário "no escuro" no terminal: `stdout` é o protocolo MCP):

    ```sh
    { printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}'; sleep 0.3; printf '%s\n' '{"jsonrpc":"2.0","method":"notifications/initialized"}' '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"rtc_buscar","arguments":{"dominio":"ncm","termo":"café","data":"2027-03-15"}}}'; sleep 1; } | ./bin/rtc-mcp 2>/dev/null | python3 -c "
    import sys,json
    for line in sys.stdin:
        d=json.loads(line)
        if d.get('id')==1: print('serverInfo:',d['result']['serverInfo'])
        if d.get('id')==2: print('tools:',len(d['result']['tools']))
        if d.get('id')==3: print('buscar:',d['result']['content'][0]['text'][:220])
    "
    ```

    Esperado: `serverInfo.name == "rtc-mcp"`, `tools: 18` e uma busca por `café` com itens (começando por `09`/`0901`) e `procedencia.fonte == "catalogo-local"`.

2. **Cálculo de fumaça**: com o motor no ar, chame `rtc_calcular` com o `payload` de `testdata/operacao-exemplo.json` (4 itens) — a resposta traz `resultado` + `procedencia` (com `procedencia.endpoint` contendo `/calculadora/regime-geral`). Se o motor estiver fora, o esperado é `isError` com `codigo == "UPSTREAM_UNAVAILABLE"` **e o processo continua vivo** (a busca do passo 1 volta a responder na mesma sessão) — sinal de que o MCP instalou certo e falta subir o motor, não de que a instalação quebrou.

Para o passo a passo completo (instalação, variáveis, `tools/list`, fumaça de cálculo), ver [docs/setup-para-agentes.md](docs/setup-para-agentes.md).

## Subir a calculadora oficial

Ver `docs/runbooks/upstream.md`. Resumo: Java 25, `mvnw flyway:migrate` para gerar o banco, `java -Dspring.profiles.active=offline -jar target/api-regime-geral.jar` a partir da raiz do repositório. O Simples Nacional sobe na porta 8082 e exige copiar a pasta `flyway/` do repositório do regime regular.

## Licença

MIT. O motor oficial é MIT, © Receita Federal do Brasil / SERPRO.
