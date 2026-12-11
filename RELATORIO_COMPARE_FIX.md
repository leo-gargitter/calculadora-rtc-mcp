# Relatório — classificação automática útil sem inventar redução

## Defeito medido

A regra anterior era segura, mas inútil: para NBS `101061100` o catálogo local
devolve dois pares vigentes em `2027-03-15`, ambos com redução:

- `cst=200` / `cClassTrib=200045` — reabilitação urbana, redução de 60%;
- `cst=200` / `cClassTrib=200046` — operações com bens imóveis, redução de 50%.

Sem `cst`/`cClassTrib` no payload, `rtc_comparar_regimes` respondia `AMBIGUO`
com esses candidatos e não calculava. A tabela local tem apenas 118 linhas de
`NBS_APLICAVEL`, e o fallback `CLASSIF_NBS_INDOP_LC` tem mapeamento pobre: exigir
o par explícito em todo NBS ambíguo tornava a tool pouco utilizável.

## Regra implementada

Mesma semântica em `rtc_comparar_regimes` e `rtc_operacao_completa`:

1. Se o payload trouxer `cst`/`cClassTrib`, usa o par informado, sem consultar a
   classificação do catálogo.
2. Senão, consulta o catálogo local e só escolhe sozinho quando existe
   **exatamente um par sem redução**.
3. Havendo vários pares, ou todos com redução, **não devolve `AMBIGUO` por
   padrão**: usa o par de tributação integral `CST 000` / `cClassTrib 000001` e
   registra em `premissas`:

   `classificação padrão 000001 (tributação integral); o código NBS <x> tem N candidatos no catálogo e nenhum inequívoco — informe cClassTrib se houver tratamento específico`

4. Só devolve `AMBIGUO`, com os candidatos e as reduções, quando o novo
   argumento booleano `exigirClassificacaoExplicita` for `true`.
5. A resolução de NCM continua como estava: código exato quando informado e
   folhas na busca por descrição.

Os dois schemas MCP ganharam `exigirClassificacaoExplicita` (default `false`);
`rtc_operacao_completa` também passou a aceitar `cst`/`cClassTrib` explícitos.

## Mudanças

- `internal/provider/rtc/compare.go`: helper único de decisão
  (`escolherClassificacaoComparar`) aplica a regra e devolve escolha, candidatos
  e premissas; a comparação passa a usar `000/000001` quando não há par
  inequívoco.
- `internal/provider/rtc/operacao_completa.go`: aplica o mesmo helper, aceita
  classificação explícita e expõe `premissas` na resposta; candidatos de
  classificação e de busca usam o mesmo formato.
- `internal/provider/rtc/schemas.go`: adiciona `exigirClassificacaoExplicita`
  às duas tools e `cst`/`cClassTrib` à operação completa.
- `internal/provider/rtc/compare_test.go` e `operacao_completa_test.go`:
  cobrem padrão `000001`, premissa com contagem de candidatos e `AMBIGUO` sob
  exigência explícita.
- `internal/provider/rtc/integration_compare_test.go`: NBS `101061100`, base
  `250`, `2027-03-15`, sem par explícito, agora espera `COMPLETO` com
  `vCBS=22.00`/`vIBS=0.24`; o mesmo payload com
  `exigirClassificacaoExplicita=true` espera `AMBIGUO` com candidatos.

## Comando e saída real (motores reais)

```sh
RTC_API_URL=http://127.0.0.1:8080/api \
SIMPLES_API_URL=http://127.0.0.1:8082/api \
RTC_DB_PATH=/home/ubuntu/src/calculadora-rtc/calculadora/db/calculadora-pro.db \
go test -count=1 -tags=integration -run 'TestCompararRegimesIntegracao' ./internal/provider/rtc -v
```

```text
=== RUN   TestCompararRegimesIntegracaoServicoNBS
    integration_compare_test.go:98: resposta real COMPLETO: {"diferenca":{"total":"16.18","vCBS":"16.02","vIBS":"0.16"},"premissas":["classificação padrão 000001 (tributação integral); o código NBS 101061100 tem 2 candidatos no catálogo e nenhum inequívoco — informe cClassTrib se houver tratamento específico","Simples calculado com tpDoc 91 (NFS-e) e cAtivSN 09 (serviço).","NFS-e premissa: opSimpNac=3, regApIBSCBSSN=1, regApTribSN=1, tribISSQN=1 e tpRetISSQN=1.","Simples: alíquotas efetivas de anexoIII (pCBSSN=2.3874, pIBSSN=0.0263)."],"regular":{"procedencia":{"cache":false,"duracaoMs":13,"endpoint":"/calculadora/observabilidade/regime-geral","engine":"calculadora-rtc 1.7.3","executadoEm":"2026-12-11T11:33:23Z","requestSha256":"b5298ba1b40ed6721931d40f7c3bdc4b6f40f24f92859783babf134664cdd226","upstream":"http://127.0.0.1:8080/api"},"total":"22.24","vCBS":"22.00","vIBS":"0.24","vIS":"0.00"},"simples":{"procedencia":{"cache":false,"duracaoMs":20,"endpoint":"/calculadora/observabilidade/simples-nacional/nao-assistido","engine":"calculadora-rtc-simples-nacional 1.0.2","executadoEm":"2026-12-11T11:33:23Z","requestSha256":"886412b654b4541771640d61d618a09f8f4eafc9162564bb09efc3b9e3f5e4c2","upstream":"http://127.0.0.1:8082/api"},"total":"6.06","vCBS":"5.98","vIBS":"0.08","vIS":"0.00"},"status":"COMPLETO"}
--- PASS: TestCompararRegimesIntegracaoServicoNBS (0.04s)
=== RUN   TestCompararRegimesIntegracaoSemCSTcClassTribComExigencia
    integration_compare_test.go:161: resposta real AMBIGUO sem cst/cClassTrib: {"candidatos":[{"cClassTrib":"200045","cst":"200","descricao":"Operações relacionadas a projetos de reabilitação urbana de zonas históricas e de áreas críticas de recuperação e reconversão urbanística","possuiReducao":true,"reducoes":[{"percentual":"60.0","sigla":"CBS","tributo":"Contribuição Social sobre Bens e Serviços"},{"percentual":"60.0","sigla":"IBSMun","tributo":"Imposto sobre Bens e Serviços"},{"percentual":"60.0","sigla":"IBSUF","tributo":"Imposto sobre Bens e Serviços"}]},{"cClassTrib":"200046","cst":"200","descricao":"Operações com bens imóveis","possuiReducao":true,"reducoes":[{"percentual":"50.0","sigla":"CBS","tributo":"Contribuição Social sobre Bens e Serviços"},{"percentual":"50.0","sigla":"IBSMun","tributo":"Imposto sobre Bens e Serviços"},{"percentual":"50.0","sigla":"IBSUF","tributo":"Imposto sobre Bens e Serviços"}]}],"premissas":null,"regular":null,"status":"AMBIGUO"}
--- PASS: TestCompararRegimesIntegracaoSemCSTcClassTribComExigencia (0.01s)
=== RUN   TestCompararRegimesIntegracaoSemAliquotasNominais
    integration_compare_test.go:225: resposta real de erro com procedência: {"erro":{"codigo":"ALIQUOTA_NAO_PUBLICADA","detalhe":"não há alíquota de referência da CBS publicada para 2027-03-15 em /dados-abertos/aliquota-uniao: UPSTREAM_HTTP_404: upstream respondeu HTTP 404: {\"detail\":\"Alíquota de referencia ou padrão não encontrada para o tributo com id 2, UF null, município null e data 2027-03-15\",\"instance\":\"/api/calculadora/dados-abertos/aliquota-uniao\",\"status\":404,\"title\":\"Alíquota não encontrada\",\"type\":\"http://127.0.0.1/errors/aliquota-nao-encontrada\",\"timestamp\":\"2026-12-11T11:33:23.748303561Z\"}","acao":"Informe aliquotasNominais.cbs explicitamente (cbs, ibsEstadual e ibsMunicipal). Em 2027, ano de transição, o motor ainda não publica a alíquota de referência de CBS/IBS (IBS de referência 0,1%); o 404 significa 'sem alíquota publicada', não upstream fora do ar."},"procedencia":{"engine":"calculadora-rtc (versão desconhecida)","upstream":"http://127.0.0.1:8080/api","endpoint":"/calculadora/dados-abertos/aliquota-uniao?data=2027-03-15","requestSha256":"bf4d9968de69cb28548518db1004054f8a1e9bb42d8907d2f27ce369679f14ea","executadoEm":"2026-12-11T11:33:23Z","duracaoMs":3,"cache":false}}
--- PASS: TestCompararRegimesIntegracaoSemAliquotasNominais (0.01s)
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc	0.082s
```

## Verificações

```sh
gofmt -l .        # vazio
go vet ./...      # limpo
go test -count=1 -race ./...
```

```text
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/cmd/catalog-build	1.626s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/cmd/rtc-mcp	8.652s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog	32.528s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/contrato	1.127s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver	1.321s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider	1.052s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo	9.807s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc	1.687s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples	1.027s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc	4.484s
```

Suíte de integração completa contra os motores em `127.0.0.1:8080` e
`127.0.0.1:8082` (com `RTC_DB_PATH` apontando para o banco oficial):

```sh
RTC_API_URL=http://127.0.0.1:8080/api \
SIMPLES_API_URL=http://127.0.0.1:8082/api \
RTC_DB_PATH=/home/ubuntu/src/calculadora-rtc/calculadora/db/calculadora-pro.db \
go test -count=1 -tags=integration ./...
```

```text
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/cmd/catalog-build	0.467s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/cmd/rtc-mcp	2.710s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog	7.596s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/contrato	0.014s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver	0.079s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider	0.015s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo	1.750s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc	1.091s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples	0.057s
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc	3.481s
```
