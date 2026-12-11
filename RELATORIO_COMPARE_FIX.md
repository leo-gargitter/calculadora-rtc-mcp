# Relatório — `rtc_comparar_regimes` escolhia classificação com redução

## Defeito medido

Payload: `rtc_comparar_regimes` com NBS `101061100`, base `250`, data
`2027-03-15`, serviço, `aliquotasNominais` explícitas e alíquotas efetivas do
Simples (anexo III). Sem `cst`/`cClassTrib` no payload, o regime regular saía
com `vCBS=8.80` e `vIBS=0.10` (redução de 60%) em vez do tratamento padrão
`vCBS=22.00` e `vIBS=0.24`. O Simples já estava correto (`5.98`/`0.08`).

## Causa

O catálogo do NBS `101061100` (fallback `CLASSIF_NBS_INDOP_LC`, pois não há
linha em `NBS_APLICAVEL`) devolve dois pares vigentes em `2027-03-15`:

- `cst=200` / `cClassTrib=200045` — redução de 60% em CBS/IBS;
- `cst=200` / `cClassTrib=200046` — redução de 50% em CBS/IBS.

A resolução automática pegava o primeiro item da lista (`itens[0]`) sem
desempate, aplicando a redução de 60%.

## Regra implementada

Quando `cst`/`cClassTrib` não vêm explícitos, a classificação só é escolhida
automaticamente se for inequívoca:

1. Existe exatamente um par → usa esse.
2. Existem vários pares e exatamente um **sem redução** → usa esse.
3. Existem vários pares e exatamente um genérico `000001` → usa esse e registra
   a escolha em `premissas`.
4. Qualquer outro caso → status `AMBIGUO`, com os candidatos (`cst`,
   `cClassTrib`, `descricao`, `possuiReducao` e `reducoes`), sem chamar os
   motores.

Para o NBS `101061100`, os dois pares têm redução e nenhum é `000001`: a
resposta correta é `AMBIGUO`. Os números `22.00`/`0.24` são exigidos no teste
seguinte, com `cst=000`/`cClassTrib=000001` explícitos.

## Mudanças

- `internal/provider/rtc/compare.go`: a resolução automática passou a ler todos
  os pares do catálogo e a aplicar a regra acima; candidatos ambíguos agora
  carregam CST, cClassTrib, descrição e reduções; a escolha automática entre
  vários pares é registrada em `premissas`.
- `internal/catalog/classificar.go`: o fallback por NBS também carrega os
  percentuais de `PERCENTUAL_REDUCAO`, para os candidatos mostrarem a redução
  (60%/50%), não só o booleano.
- `internal/provider/rtc/compare_test.go`: testes unitários para os três
  desempates (ambíguo com candidatos, único sem redução e genérico `000001`).
- `internal/provider/rtc/integration_compare_test.go`: o caso sem
  `cst`/`cClassTrib` agora espera `AMBIGUO` com os candidatos; o caso com
  `cst=000`/`cClassTrib=000001` exige `vCBS=22.00`/`vIBS=0.24` no regular e
  `5.98`/`0.08` no Simples.

## Comando e saída real

```sh
RTC_API_URL=http://127.0.0.1:8080/api \
SIMPLES_API_URL=http://127.0.0.1:8082/api \
RTC_DB_PATH=/home/ubuntu/src/calculadora-rtc/calculadora/db/calculadora-pro.db \
go test -count=1 -tags=integration -run TestCompararRegimesIntegracao ./internal/provider/rtc -v
```

```text
=== RUN   TestCompararRegimesIntegracaoServicoNBS
    integration_compare_test.go:90: resposta real COMPLETO: {"diferenca":{"total":"16.18","vCBS":"16.02","vIBS":"0.16"},"premissas":["Simples calculado com tpDoc 91 (NFS-e) e cAtivSN 09 (serviço).","NFS-e premissa: opSimpNac=3, regApIBSCBSSN=1, regApTribSN=1, tribISSQN=1 e tpRetISSQN=1.","Simples: alíquotas efetivas de anexoIII (pCBSSN=2.3874, pIBSSN=0.0263)."],"regular":{"procedencia":{"cache":false,"duracaoMs":15,"endpoint":"/calculadora/observabilidade/regime-geral","engine":"calculadora-rtc 1.7.3","executadoEm":"2026-12-11T10:49:32Z","requestSha256":"b5298ba1b40ed6721931d40f7c3bdc4b6f40f24f92859783babf134664cdd226","upstream":"http://127.0.0.1:8080/api"},"total":"22.24","vCBS":"22.00","vIBS":"0.24","vIS":"0.00"},"simples":{"procedencia":{"cache":false,"duracaoMs":17,"endpoint":"/calculadora/observabilidade/simples-nacional/nao-assistido","engine":"calculadora-rtc-simples-nacional 1.0.2","executadoEm":"2026-12-11T10:49:32Z","requestSha256":"886412b654b4541771640d61d618a09f8f4eafc9162564bb09efc3b9e3f5e4c2","upstream":"http://127.0.0.1:8082/api"},"total":"6.06","vCBS":"5.98","vIBS":"0.08","vIS":"0.00"},"status":"COMPLETO"}
--- PASS: TestCompararRegimesIntegracaoServicoNBS (0.05s)
=== RUN   TestCompararRegimesIntegracaoSemCSTcClassTrib
    integration_compare_test.go:152: resposta real AMBIGUO sem cst/cClassTrib: {"candidatos":[{"cClassTrib":"200045","cst":"200","descricao":"Operações relacionadas a projetos de reabilitação urbana de zonas históricas e de áreas críticas de recuperação e reconversão urbanística","possuiReducao":true,"reducoes":[{"percentual":"60.0","sigla":"CBS","tributo":"Contribuição Social sobre Bens e Serviços"},{"percentual":"60.0","sigla":"IBSMun","tributo":"Imposto sobre Bens e Serviços"},{"percentual":"60.0","sigla":"IBSUF","tributo":"Imposto sobre Bens e Serviços"}]},{"cClassTrib":"200046","cst":"200","descricao":"Operações com bens imóveis","possuiReducao":true,"reducoes":[{"percentual":"50.0","sigla":"CBS","tributo":"Contribuição Social sobre Bens e Serviços"},{"percentual":"50.0","sigla":"IBSMun","tributo":"Imposto sobre Bens e Serviços"},{"percentual":"50.0","sigla":"IBSUF","tributo":"Imposto sobre Bens e Serviços"}]}],"premissas":null,"regular":null,"status":"AMBIGUO"}
--- PASS: TestCompararRegimesIntegracaoSemCSTcClassTrib (0.01s)
=== RUN   TestCompararRegimesIntegracaoSemAliquotasNominais
    integration_compare_test.go:216: resposta real de erro com procedência: {"erro":{"codigo":"ALIQUOTA_NAO_PUBLICADA","detalhe":"não há alíquota de referência da CBS publicada para 2027-03-15 em /dados-abertos/aliquota-uniao: UPSTREAM_HTTP_404: upstream respondeu HTTP 404: {\"detail\":\"Alíquota de referencia ou padrão não encontrada para o tributo com id 2, UF null, município null e data 2027-03-15\",\"instance\":\"/api/calculadora/dados-abertos/aliquota-uniao\",\"status\":404,\"title\":\"Alíquota não encontrada\",\"type\":\"http://127.0.0.1/errors/aliquota-nao-encontrada\",\"timestamp\":\"2026-12-11T10:49:32.524874304Z\"}","acao":"Informe aliquotasNominais.cbs explicitamente (cbs, ibsEstadual e ibsMunicipal). Em 2027, ano de transição, o motor ainda não publica a alíquota de referência de CBS/IBS (IBS de referência 0,1%); o 404 significa 'sem alíquota publicada', não upstream fora do ar."},"procedencia":{"engine":"calculadora-rtc (versão desconhecida)","upstream":"http://127.0.0.1:8080/api","endpoint":"/calculadora/dados-abertos/aliquota-uniao?data=2027-03-15","requestSha256":"bf4d9968de69cb28548518db1004054f8a1e9bb42d8907d2f27ce369679f14ea","executadoEm":"2026-12-11T10:49:32Z","duracaoMs":3,"cache":false}}
--- PASS: TestCompararRegimesIntegracaoSemAliquotasNominais (0.01s)
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc	0.090s
```

## Verificações

```sh
gofmt -l .        # vazio
go vet ./...      # limpo
go test -count=1 -race ./...
RTC_API_URL=http://127.0.0.1:8080/api SIMPLES_API_URL=http://127.0.0.1:8082/api \
RTC_DB_PATH=/home/ubuntu/src/calculadora-rtc/calculadora/db/calculadora-pro.db \
go test -count=1 -tags=integration ./...
```

Todos os pacotes passaram nos testes com `-race` e na suíte de integração
completa contra os motores em `127.0.0.1:8080` e `127.0.0.1:8082`.
