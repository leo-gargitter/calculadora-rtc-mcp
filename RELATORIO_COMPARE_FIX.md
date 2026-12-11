# Relatório — fix de `rtc_comparar_regimes` sem `cst`/`cClassTrib`

## Mudanças

- `internal/provider/rtc/compare.go`: quando o chamador não informa o par
  `cst`/`cClassTrib`, a tool resolve o par no catálogo local pelo mesmo caminho
  de `rtc_operacao_completa` (`buscarCandidatos`/`classificarOperacao` via
  `p.providers()`/`SetProviderLookup`). Um candidato é usado; mais de um
  devolve `{"status":"AMBIGUO","candidatos":[...]}` sem chamar os motores;
  catálogo indisponível devolve erro pedindo `cst`/`cClassTrib` explícitos. O
  mesmo par é enviado ao regime regular e ao Simples.
- `internal/catalog/classificar.go`: fallback de classificação por NBS via
  `CLASSIF_NBS_INDOP_LC` quando não há linha em `NBS_APLICAVEL` (caso do NBS
  101061100).
- `internal/provider/rtc/integration_compare_test.go`: novo caso exato sem
  `cst`/`cClassTrib`, esperando `COMPLETO` e `vCBS`/`vIBS` não nulos nos dois
  lados.
- `internal/provider/rtc/integration_tools_test.go`: o helper de integração
  monta o registry com o provedor de catálogo, como o servidor MCP real.

## Comando executado

```sh
RTC_API_URL=http://127.0.0.1:8080/api SIMPLES_API_URL=http://127.0.0.1:8082/api RTC_DB_PATH=/home/ubuntu/src/calculadora-rtc/calculadora/db/calculadora-pro.db go test -count=1 -tags=integration -run TestCompararRegimes ./internal/provider/rtc -v
```

## Saída

```text
=== RUN   TestCompararRegimesCompleto
--- PASS: TestCompararRegimesCompleto (0.01s)
=== RUN   TestCompararRegimesParcialSemAliquotasEfetivas
--- PASS: TestCompararRegimesParcialSemAliquotasEfetivas (0.00s)
=== RUN   TestCompararRegimesErroNoRegularTemProcedencia
--- PASS: TestCompararRegimesErroNoRegularTemProcedencia (0.00s)
=== RUN   TestCompararRegimesUsaCache
--- PASS: TestCompararRegimesUsaCache (0.00s)
=== RUN   TestCompararRegimesResolveAliquotasNominais
--- PASS: TestCompararRegimesResolveAliquotasNominais (0.00s)
=== RUN   TestCompararRegimesBemUsaNFe
--- PASS: TestCompararRegimesBemUsaNFe (0.00s)
=== RUN   TestCompararRegimesAliquotaNaoPublicadaTemProcedencia
--- PASS: TestCompararRegimesAliquotaNaoPublicadaTemProcedencia (0.00s)
=== RUN   TestCompararRegimesInconsistenciaPropagaErroDoMotor
--- PASS: TestCompararRegimesInconsistenciaPropagaErroDoMotor (0.00s)
=== RUN   TestCompararRegimesInconsistenciaDoSimplesTemProcedencia
--- PASS: TestCompararRegimesInconsistenciaDoSimplesTemProcedencia (0.00s)
=== RUN   TestCompararRegimesLeTotaisPorItemSemTotal
--- PASS: TestCompararRegimesLeTotaisPorItemSemTotal (0.00s)
=== RUN   TestCompararRegimesIntegracaoServicoNBS
    integration_compare_test.go:75: resposta real COMPLETO: {"diferenca":{"total":"16.18","vCBS":"16.02","vIBS":"0.16"},"premissas":["Simples calculado com tpDoc 91 (NFS-e) e cAtivSN 09 (serviço).","NFS-e premissa: opSimpNac=3, regApIBSCBSSN=1, regApTribSN=1, tribISSQN=1 e tpRetISSQN=1.","Simples: alíquotas efetivas de anexoIII (pCBSSN=2.3874, pIBSSN=0.0263)."],"regular":{"procedencia":{"cache":false,"duracaoMs":11,"endpoint":"/calculadora/observabilidade/regime-geral","engine":"calculadora-rtc 1.7.3","executadoEm":"2026-12-11T10:36:54Z","requestSha256":"b5298ba1b40ed6721931d40f7c3bdc4b6f40f24f92859783babf134664cdd226","upstream":"http://127.0.0.1:8080/api"},"total":"22.24","vCBS":"22.00","vIBS":"0.24","vIS":"0.00"},"simples":{"procedencia":{"cache":false,"duracaoMs":15,"endpoint":"/calculadora/observabilidade/simples-nacional/nao-assistido","engine":"calculadora-rtc-simples-nacional 1.0.2","executadoEm":"2026-12-11T10:36:54Z","requestSha256":"886412b654b4541771640d61d618a09f8f4eafc9162564bb09efc3b9e3f5e4c2","upstream":"http://127.0.0.1:8082/api"},"total":"6.06","vCBS":"5.98","vIBS":"0.08","vIS":"0.00"},"status":"COMPLETO"}
--- PASS: TestCompararRegimesIntegracaoServicoNBS (0.04s)
=== RUN   TestCompararRegimesIntegracaoSemCSTcClassTrib
    integration_compare_test.go:127: resposta real COMPLETO sem cst/cClassTrib: {"diferenca":{"total":"2.84","vCBS":"2.82","vIBS":"0.02"},"premissas":["Simples calculado com tpDoc 91 (NFS-e) e cAtivSN 09 (serviço).","NFS-e premissa: opSimpNac=3, regApIBSCBSSN=1, regApTribSN=1, tribISSQN=1 e tpRetISSQN=1.","Simples: alíquotas efetivas de anexoIII (pCBSSN=2.3874, pIBSSN=0.0263)."],"regular":{"procedencia":{"cache":false,"duracaoMs":10,"endpoint":"/calculadora/observabilidade/regime-geral","engine":"calculadora-rtc 1.7.3","executadoEm":"2026-12-11T10:36:54Z","requestSha256":"ec955ed304bbe153ba01986cd0defabcd8d3a997be2f74d1393a58c560b9e749","upstream":"http://127.0.0.1:8080/api"},"total":"8.90","vCBS":"8.80","vIBS":"0.10","vIS":"0.00"},"simples":{"procedencia":{"cache":false,"duracaoMs":14,"endpoint":"/calculadora/observabilidade/simples-nacional/nao-assistido","engine":"calculadora-rtc-simples-nacional 1.0.2","executadoEm":"2026-12-11T10:36:54Z","requestSha256":"a6b1fb8a2b6cb407f24c90a07f8ac091c2ccde29b9aba2d237d4120e229efbdc","upstream":"http://127.0.0.1:8082/api"},"total":"6.06","vCBS":"5.98","vIBS":"0.08","vIS":"0.00"},"status":"COMPLETO"}
--- PASS: TestCompararRegimesIntegracaoSemCSTcClassTrib (0.04s)
=== RUN   TestCompararRegimesIntegracaoSemAliquotasNominais
    integration_compare_test.go:191: resposta real de erro com procedência: {"erro":{"codigo":"ALIQUOTA_NAO_PUBLICADA","detalhe":"não há alíquota de referência da CBS publicada para 2027-03-15 em /dados-abertos/aliquota-uniao: UPSTREAM_HTTP_404: upstream respondeu HTTP 404: {\"detail\":\"Alíquota de referencia ou padrão não encontrada para o tributo com id 2, UF null, município null e data 2027-03-15\",\"instance\":\"/api/calculadora/dados-abertos/aliquota-uniao\",\"status\":404,\"title\":\"Alíquota não encontrada\",\"type\":\"http://127.0.0.1/errors/aliquota-nao-encontrada\",\"timestamp\":\"2026-12-11T10:36:54.312613888Z\"}","acao":"Informe aliquotasNominais.cbs explicitamente (cbs, ibsEstadual e ibsMunicipal). Em 2027, ano de transição, o motor ainda não publica a alíquota de referência de CBS/IBS (IBS de referência 0,1%); o 404 significa 'sem alíquota publicada', não upstream fora do ar."},"procedencia":{"engine":"calculadora-rtc (versão desconhecida)","upstream":"http://127.0.0.1:8080/api","endpoint":"/calculadora/dados-abertos/aliquota-uniao?data=2027-03-15","requestSha256":"bf4d9968de69cb28548518db1004054f8a1e9bb42d8907d2f27ce369679f14ea","executadoEm":"2026-12-11T10:36:54Z","duracaoMs":3,"cache":false}}
--- PASS: TestCompararRegimesIntegracaoSemAliquotasNominais (0.01s)
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc	0.127s
```
