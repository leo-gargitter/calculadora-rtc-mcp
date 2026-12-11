# 0005 — Cobertura completa da API oficial e experiência de agente

Status: aceita · Data: 2026-12-11

## Inventário (medido)

API do motor oficial: **51 paths** (regime regular) + **7 paths** (Simples). Nosso MCP expõe 18 tools.
Abaixo, o que a API oferece e ainda não cobrimos.

### Lacuna 1 — NFS-e (serviços)

Serviço (o caso do eletricista) não tem caminho feliz hoje: o cálculo do Simples só aceita
NF-e/NFC-e e a NFS-e é rejeitada; a classificação por NBS não devolve par válido.

Endpoints: `POST /calculadora/nfse/base-calculo` (`NfseBaseCalculoInput`: anoFatoGerador,
valorServico, descontoIncondicional, vCalcReeRepRes, vCalcDedRedIBSCBS, iss, pis, cofins),
`GET /calculadora/nfse/local-operacao?cIndOp&dataOcorrenciaFatoGerador`,
`GET /calculadora/nfse/indicador-operacao`, `POST /calculadora/nfse/indicador-operacao/validate`,
`GET /calculadora/nfse/situacoes-classificacoes-tributarias`,
`GET /calculadora/nfse/locais-fornecimento`, `GET /calculadora/nfse/locais-incidencia`,
`POST /calculadora/base-calculo/base-calculo-unificada-nfse`.

Tools novas: `rtc_nfse_base_calculo`, `rtc_nfse_local_operacao`, `rtc_nfse_indicadores`,
`rtc_nfse_situacoes_por_nbs`.

### Lacuna 2 — alíquotas reais por ente

`GET /dados-abertos/aliquota-uf?uf&data`, `/aliquota-municipio?codigoMunicipio&data`,
`/aliquota-uniao?data`. Hoje o usuário precisa informar a alíquota na mão.
Tool nova: `rtc_aliquota_ente` (resolve alíquota padrão/referência por UF, município ou União).

### Lacuna 3 — fundamentação legal

`GET /dados-abertos/fundamentacoes-legais?data`. Responde "por que esse tratamento" com a base
legal. Tool nova: `rtc_fundamentacao_legal`.

### Lacuna 4 — vigência e domínio

`GET /dados-abertos/ncm/vigentes?data`, `/nbs-aplicaveis`, `/nbs/lista`,
`/classificacoes-tributarias/nbs-aplicavel?cClassTrib&nbs&dataOcorrenciaFatoGerador`,
`/classificacoes-tributarias/{siglaDfe}/{cClassTrib}`, `/nomenclatura/{siglaDfe}/{cClassTrib}`,
`/ator/grupos`, `/dfe/grupos`, `/redutores-compra-governamental`,
`/transferencias-cbs`, `/transferencias-ibs`.
Tools novas: `rtc_ncm_vigente`, `rtc_nbs_aplicavel`, `rtc_dominios` (atores, DFe, transferências,
redutor) — consulta local/upstream com procedência.

### Lacuna 5 — base unificada e pedágio

`POST /calculadora/base-calculo/base-calculo-unificada` (calcula as 3 bases: RG/IBS-CBS, IS, SN
numa chamada, com `natureza: BEM|SERVICO` e os campos de transição vProd/vFrete/vICMS/vISSQN/etc.).
`POST /calculadora/pedagio` (`PedagioInput`: dataHoraEmissao, codigoMunicipioOrigem, ufMunicipioOrigem,
cst, cClassTrib, baseCalculo, trechos).
Tools novas: `rtc_base_unificada`, `rtc_pedagio`.

### Lacuna 6 — comparação de regimes

A UI oficial tem "Comparar com outro regime". Tool composta: `rtc_comparar_regimes`
roda a mesma operação no regime regular e no Simples e devolve os dois lados + diferença,
com as premissas explícitas (anexo, alíquotas efetivas).

## Critérios de aceite

- Cada tool nova tem teste unitário com upstream simulado (`httptest`) e devolve `procedencia`.
- `rtc_aliquota_ente` devolve alíquota vigente para `4314902` (Porto Alegre) em `2027-03-15`.
- `rtc_nfse_base_calculo` calcula NFS-e de R$ 250,00 em 2027 e devolve a base sem os campos de
  PIS/COFINS/ISS (proibidos a partir de 2027) — deve falhar com mensagem clara se informados.
- `rtc_comparar_regimes` devolve `regular.total` e `simples.total` e `diferenca` para
  base 250,00, NBS `101061100`, 2027-03-15.
- `task lint` e `go test -count=1 -race ./...` limpos; catálogo de tools coerente nos testes de contagem.

## Fora de escopo

Não alterar as aplicações da Receita. Nenhuma tool reimplementa cálculo: repassa e devolve literal.
