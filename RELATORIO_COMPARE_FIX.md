# RELATÓRIO — correção de `rtc_comparar_regimes` contra os motores reais

## Sintoma

A tool passava nos testes com `httptest`, mas contra os motores reais
(`RTC_API_URL=http://127.0.0.1:8080/api` e `SIMPLES_API_URL=http://127.0.0.1:8082/api`):

1. sem `aliquotasNominais`, devolvia `UPSTREAM_UNAVAILABLE` porque
   `GET /dados-abertos/aliquota-*` responde 404 em 2027-03-15;
2. com `aliquotasNominais`, mas sem `cst`/`cClassTrib`, devolvia
   `ENTRADA_INVALIDA` de contrato ("resposta do regime regular sem
   `total.tribCalc.IBSCBSTot.gCBS.vCBS`") em vez de propagar a rejeição do motor;
3. a procedência do lado que falhou não acompanhava o erro estruturado.

## Causas e correções (`internal/provider/rtc/compare.go`)

### 1. 404 de alíquota virou `ALIQUOTA_NAO_PUBLICADA`

Em 2027 — primeiro ano de transição — o motor ainda não publica alíquota de
referência de CBS/IBS. O IBS de referência é 0,1%, mas os endpoints
`/dados-abertos/aliquota-uniao`, `/aliquota-uf` e `/aliquota-municipio`
respondem 404 com "Alíquota de referencia ou padrão não encontrada". Isso não é
upstream indisponível: é ausência de alíquota publicada para a data.

Agora o 404 vira o código estável `ALIQUOTA_NAO_PUBLICADA`
(`internal/rtc/errors.go`), com detalhe do endpoint/data e ação explícita para
informar `aliquotasNominais.cbs`, `aliquotasNominais.ibsEstadual` e
`aliquotasNominais.ibsMunicipal`. Outros erros de alíquota continuam como
`UPSTREAM_UNAVAILABLE`.

### 2. Erros do motor são propagados com o pointer

Antes de tentar ler os totais, a resposta agora verifica `objetos[].estadoItem`.
Qualquer estado diferente de `CALCULADO`/`CALCULO_SIMULADO` (por exemplo
`INCONSISTENCIA_ENTRADA`, `NAO_IMPLEMENTADO`, `FALHA_TECNICA`) vira erro com o
código do motor (`REG-xxx`, `VAL-xxx`, `VSN-xxx`), o `pointer` e o `detail`
originais — em vez de "resposta sem total". O caso real do payload sem
`cst`/`cClassTrib` agora devolve:

```json
{
  "erro": {
    "codigo": "VAL-001",
    "detalhe": "regime regular rejeitou a operação: VAL-001 em #/itens/0/cst: Campo 'cst' must not be null; VAL-001 em #/itens/0/cClassTrib: Campo 'cClassTrib' must not be null",
    "acao": "Corrija o campo indicado pelo pointer e chame novamente; use rtc_explicar_erro para o código do motor."
  }
}
```

### 3. Leitura do resultado do regime regular

A resposta real de um serviço calculado traz os valores tanto em
`total.tribCalc.IBSCBSTot.gCBS.vCBS` / `gIBS.vIBS` quanto por item em
`objetos[].tribCalc.IBSCBS.gIBSCBS.gCBS.vCBS` / `vIBS`. A tool prefere os totais
oficiais e, quando eles não estão presentes, soma os grupos por item
(`objetos[].tribCalc.IBSCBS.gIBSCBS`), sem reinterpretar alíquota nem arredondar.

### 4. Procedência no erro

`ALIQUOTA_NAO_PUBLICADA` agora carrega a procedência do GET que falhou
(upstream, endpoint com query, `requestSha256`, horário e duração). Falhas ao
ler o resultado do regular/Simples já carregavam a procedência do POST
correspondente; o novo caminho de inconsistência preserva esse comportamento.

## Testes

- `internal/provider/rtc/compare_test.go`: 404 de alíquota com procedência,
  propagação de `REG-029`/`VSN-020` com pointer, leitura por item quando o
  `total` não vem.
- `internal/provider/rtc/integration_compare_test.go` (`//go:build integration`):
  sem mock, contra `RTC_API_URL`/`SIMPLES_API_URL`.

### Integração — serviço NBS 101061100, base 250, 2027-03-15

O par `cst=000`/`cClassTrib=000001` é informado porque o motor não infere
classificação tributária (sem ele, a resposta real é
`INCONSISTENCIA_ENTRADA`). Saída real do teste:

```json
{"diferenca":{"total":"16.18","vCBS":"16.02","vIBS":"0.16"},"premissas":["Simples calculado com tpDoc 91 (NFS-e) e cAtivSN 09 (serviço).","NFS-e premissa: opSimpNac=3, regApIBSCBSSN=1, regApTribSN=1, tribISSQN=1 e tpRetISSQN=1.","Simples: alíquotas efetivas de anexoIII (pCBSSN=2.3874, pIBSSN=0.0263)."],"regular":{"procedencia":{"cache":false,"duracaoMs":70,"endpoint":"/calculadora/observabilidade/regime-geral","engine":"calculadora-rtc 1.7.3","executadoEm":"2026-12-11T03:55:45Z","requestSha256":"b5298ba1b40ed6721931d40f7c3bdc4b6f40f24f92859783babf134664cdd226","upstream":"http://127.0.0.1:8080/api"},"total":"22.24","vCBS":"22.00","vIBS":"0.24","vIS":"0.00"},"simples":{"procedencia":{"cache":false,"duracaoMs":30,"endpoint":"/calculadora/observabilidade/simples-nacional/nao-assistido","engine":"calculadora-rtc-simples-nacional 1.0.2","executadoEm":"2026-12-11T03:55:45Z","requestSha256":"4cfdc5751b2011a7de5018d3191ea4d6d8c3b9ce5a0834e6501a40fcc8f7cacd","upstream":"http://127.0.0.1:8082/api"},"total":"6.06","vCBS":"5.98","vIBS":"0.08","vIS":"0.00"},"status":"COMPLETO"}
```

### Integração — sem `aliquotasNominais`

```json
{"erro":{"codigo":"ALIQUOTA_NAO_PUBLICADA","detalhe":"não há alíquota de referência da CBS publicada para 2027-03-15 em /dados-abertos/aliquota-uniao: UPSTREAM_HTTP_404: upstream respondeu HTTP 404: {\"detail\":\"Alíquota de referencia ou padrão não encontrada para o tributo com id 2, UF null, município null e data 2027-03-15\",\"instance\":\"/api/calculadora/dados-abertos/aliquota-uniao\",\"status\":404,\"title\":\"Alíquota não encontrada\",\"type\":\"http://127.0.0.1/errors/aliquota-nao-encontrada\",\"timestamp\":\"2026-12-11T03:55:45.430691178Z\"}","acao":"Informe aliquotasNominais.cbs explicitamente (cbs, ibsEstadual e ibsMunicipal). Em 2027, ano de transição, o motor ainda não publica a alíquota de referência de CBS/IBS (IBS de referência 0,1%); o 404 significa 'sem alíquota publicada', não upstream fora do ar."},"procedencia":{"engine":"calculadora-rtc (versão desconhecida)","upstream":"http://127.0.0.1:8080/api","endpoint":"/calculadora/dados-abertos/aliquota-uniao?data=2027-03-15","requestSha256":"bf4d9968de69cb28548518db1004054f8a1e9bb42d8907d2f27ce369679f14ea","executadoEm":"2026-12-11T03:55:45Z","duracaoMs":16,"cache":false}}
```

## Verificação executada

```sh
task lint                          # vet + gofmt: ok
go test -count=1 -race ./...       # ok
go test -count=1 -tags=integration ./internal/provider/rtc ./internal/rtc ./internal/provider/simples  # ok
```

## Commits

- `fix(rtc): corrige comparação de regimes contra motores reais`
- `test(rtc): cobre comparação de regimes com motores reais`
- `docs: registra relatório da correção de comparação de regimes`
