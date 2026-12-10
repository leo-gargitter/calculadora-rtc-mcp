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
| `RTC_TIMEOUT` | `30s` | timeout por chamada ao upstream (formato Go, ex.: `10s`, `1m`) |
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

## Catálogo local

O banco do catálogo (`calculadora-pro.db`, 5,5 MB, base `V0074`) vem **embutido no binário**. Não há configuração necessária: sem nenhuma variável, as tools de catálogo (`rtc_buscar`, `rtc_classificar_operacao`, `rtc_aliquotas`) funcionam de imediato, sem rede e sem download.

Na primeira execução, o binário extrai o banco embutido para `os.UserCacheDir()/rtc-mcp/calculadora-pro-<12 primeiros caracteres do SHA-256>.db`, de forma atômica (arquivo temporário + rename), e abre somente leitura. Nas execuções seguintes o mesmo arquivo é reaproveitado, sem sobrescrever; uma release nova, com banco novo, extrai para um nome novo. A procedência de cada resposta de catálogo informa `origem: "embutido"`, o `caminho` do arquivo aberto e a versão da base (`dbVersion`).

`RTC_DB_PATH` existe só como override avançado: defina-o para apontar ao `calculadora-pro.db` do motor Java quando a base dele for mais nova que a embutida. Nesse modo a procedência informa `origem: "RTC_DB_PATH"` e o caminho configurado; se o caminho não existir, as tools de catálogo respondem `CATALOGO_INDISPONIVEL` com o caminho e a ação a tomar — sem cair para o banco embutido silenciosamente e sem baixar nada pela rede.

## Tools

Toda resposta de cálculo é um envelope com `resultado` (repassado literalmente pelo upstream, strings continuam strings) e `procedencia` (endpoint, hash do request, versão do motor, horário e duração). As tools `simples_*` também aceitam a operação no nível raiz, sem o envelope `payload`.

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

## Subir a calculadora oficial

Ver `docs/runbooks/upstream.md`. Resumo: Java 25, `mvnw flyway:migrate` para gerar o banco, `java -Dspring.profiles.active=offline -jar target/api-regime-geral.jar` a partir da raiz do repositório. O Simples Nacional sobe na porta 8082 e exige copiar a pasta `flyway/` do repositório do regime regular.

## Licença

MIT. O motor oficial é MIT, © Receita Federal do Brasil / SERPRO.
