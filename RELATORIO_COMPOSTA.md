# Relatório — tool composta `rtc_operacao_completa` + cache de POST

Spec de referência: `specs/0004-performance.md` (lida a partir da branch de spec; esta
worktree parte de `dev`). Escopo implementado sem tocar em `internal/catalog` nem em
`internal/provider/catalogo`.

## O que mudou

### A) Tool composta `rtc_operacao_completa` (`internal/provider/rtc`)

- Nova tool com schema em português, descrição do caminho de 1 chamada e defaults de
  alíquotas nominais (`cbs=8.8`, `ibsEstadual=0.05`, `ibsMunicipal=0.05`).
- Fluxo: busca no catálogo → classificação → validação local → cálculo no motor.
  - Sem `ncm`/`nbs`, busca NCM e, se não houver resultado, NBS.
  - Mais de um candidato: devolve `status=AMBIGUO` com os **5 primeiros** e não chama
    o motor.
  - Validação local com erro: devolve `status=INVALIDO` com `erros` e não chama o motor.
  - Sucesso: devolve `status=CALCULADO`, `codigo`, `cst`, `cClassTrib`, `baseCalculo`,
    `tributos` (`vCBS`, `vIBS`, `vIS`), `total` e `procedencia` no mesmo formato das
    demais tools (`engine`, `upstream`, `endpoint`, `requestSha256`, `cache`).
- O acesso ao catálogo é feito pelas tools do provedor registrado (`rtc_buscar`,
  `rtc_classificar_operacao`, `rtc_validar_operacao`), sem importar `internal/catalog`.
- `provider.Registry` agora injeta um lookup dos provedores em quem implementa
  `ProviderLookupSetter`; a tool composta enxerga o catálogo mesmo sem fiação manual.
- `municipio`/`uf` continuam opcionais na entrada da tool composta. Quando o município
  não é informado, o erro local de campo obrigatório desse único campo é filtrado para
  não invalidar uma entrada que a tool declara opcional.

### B) Cache de POST (`internal/rtc`)

- `Config.PostCacheTTL` + env `RTC_POST_CACHE_TTL` (default `5m`; `0` desliga).
- Teto de entradas reaproveita `RTC_CACHE_MAX_ENTRIES` / `CacheMaxEntries`.
- Chave `sha256(endpoint + corpo canônico)`; o corpo é canonicalizado (chaves
  ordenadas, sem espaços) para reutilizar a mesma operação escrita em ordem diferente,
  sem misturar corpos distintos.
- Cache hit marca `Result.Cache=true` (e portanto `procedencia.cache=true`), zera a
  duração e não chama o upstream. O cache é protegido pelo mesmo mutex do cache de GET,
  seguro para `-race`.
- Aplicado aos POSTs JSON de cálculo (regime regular); POST de XML (`PostRaw`) não entra.

### Ajustes de catálogo de tools nos testes existentes

- Contagens e listas atualizadas de 7→8 (`rtc_*`), 13→14 (host) e 18→19 (binário),
  incluindo `rtc_operacao_completa` no catálogo HTTP.

## Como foi validado

```sh
go test -count=1 -race -run 'TestOperacaoCompleta' ./internal/provider/rtc -v
go test -count=1 -race -run 'TestCachePOST' ./internal/rtc -v
go test -count=1 -race ./...
task lint
```

## Saídas dos testes

### Tool composta

```text
=== RUN   TestOperacaoCompleta
--- PASS: TestOperacaoCompleta (0.02s)
=== RUN   TestOperacaoCompletaAmbiguo
--- PASS: TestOperacaoCompletaAmbiguo (0.00s)
=== RUN   TestOperacaoCompletaInvalidoNaoChamaMotor
--- PASS: TestOperacaoCompletaInvalidoNaoChamaMotor (0.00s)
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc	1.117s
```

### Cache de POST

```text
=== RUN   TestCachePOST
=== RUN   TestCachePOST/duas_chamadas_idênticas_usam_cache
=== RUN   TestCachePOST/ttl_zero_desliga_o_cache
=== RUN   TestCachePOST/corpos_diferentes_não_compartilham_entrada
--- PASS: TestCachePOST (0.03s)
    --- PASS: TestCachePOST/duas_chamadas_idênticas_usam_cache (0.02s)
    --- PASS: TestCachePOST/ttl_zero_desliga_o_cache (0.01s)
    --- PASS: TestCachePOST/corpos_diferentes_não_compartilham_entrada (0.00s)
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc	1.174s
```

### Suíte completa com race

```text
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/cmd/rtc-mcp	12.810s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog	19.944s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/contrato	1.266s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver	1.435s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider	1.193s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo	4.076s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc	1.183s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples	1.101s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc	4.575s
EXIT=0
```

### Lint

```text
task: [lint] go vet ./...
task: [lint] test -z "$(gofmt -l .)" || (gofmt -l . && exit 1)
EXIT=0
```

## Commits desta entrega

- `feat(rtc): cache de POST de cálculo com TTL configurável`
- `test(rtc): cobre cache de POST, TTL zero e corpos distintos`
- `feat(rtc): tool composta rtc_operacao_completa`
- `test(rtc): cobre operação completa calculada, ambígua e inválida`
- `docs: relatório da tool composta e do cache de POST`
