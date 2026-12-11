# 0004 — Performance percebida: sessão, lote, tool composta, busca normalizada e cache

Status: aceita · Data: 2026-12-11

## Contexto medido

Benchmark na VM (`ubuntu@leo-hermes`, arm64), sessão MCP quente contra o motor local:

| operação | mediana |
|---|---|
| `rtc_classificar_operacao` (catálogo) | 3,2 ms |
| `rtc_buscar` (catálogo) | 13,7 ms |
| `rtc_calcular_observabilidade` (1 item) | 28,6 ms |
| SQL direto no SQLite | 2,0 ms |
| abrir o binário + inicializar (stdio, uma chamada) | **268 ms** |
| 20 itens em uma chamada | 339 ms (16,9 ms/item) |
| 20 chamadas separadas | 987 ms (46 ms/item) |

O gargalo aparente não é o cálculo: é (a) **cold start por chamada** quando o cliente não mantém
sessão, (b) **número de turnos do agente**, e (c) busca sensível a acento, que devolve vazio e
força tentativa e erro.

## Decisões

1. **Sessão persistente é o modo suportado.** stdio mantém o processo vivo; `--http` (streamable
   HTTP) mantém sessão por `Mcp-Session-Id`. Documentar que abrir um processo por consulta custa 20×.
2. **Lote é o caminho para volume.** As tools de cálculo aceitam N itens por payload; calcular em
   lote numa chamada é ~3× mais rápido que N chamadas.
3. **Tool composta** `rtc_operacao_completa`: resolve busca → classificação → validação → cálculo
   numa única chamada, reduzindo turnos do agente. Quando a entrada é ambígua, devolve
   candidatos em vez de escolher por conta própria.
4. **Índice em memória normalizado** para busca no catálogo: sem acento, minúsculo, com ranking
   (exato > prefixo > início > contém). O banco continua somente leitura e não é redistribuído;
   o índice é construído em memória no primeiro uso.
5. **Cache de POST** (cálculo) com TTL curto, chave `sha256(endpoint + corpo)`. Cálculo é
   determinístico para a mesma entrada e a mesma versão de motor.

## Critérios de aceite (executáveis)

- `go test -run TestBuscaSemAcento ./internal/catalog` — busca `"cafe torrado"` devolve `09012100`.
- `go test -run TestBuscaLatencia ./internal/catalog` — 100 buscas, p95 < 5 ms.
- `go test -run TestOperacaoCompleta ./internal/provider/rtc` — uma chamada devolve `vBC`,
  `vCBS`, `vIBS` e `procedencia` para NCM `09012100` base 12,00 em 2027-03-15.
- `go test -run TestCachePOST ./internal/rtc` — segunda chamada idêntica devolve
  `procedencia.cache = true` e leva < 5 ms.
- `go test -count=1 -race ./...` e `task lint` limpos.

## Fora de escopo

Qualquer alteração nas aplicações da Receita (motores Java). O MCP apenas consome as APIs.
