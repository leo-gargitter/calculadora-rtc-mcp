# Relatório do eval — 2026-12-11

Escopo: só `eval/` (nenhum Go, README do repo ou CI alterado), branch `feat/eval`.
Binário local recém-construído (`task build` → `./bin/rtc-mcp`) para o nível de
contrato, com os motores oficiais da VM alcançáveis por env
(`RTC_API_URL`/`SIMPLES_API_URL`); nível de agente contra o MCP remoto em
streamable HTTP já no ar (url no `eval/agente/promptfooconfig.yaml`, conforme
pedido na tarefa — nenhum segredo envolvido).

## Nível de contrato — saída (deve passar, e passou)

Comando:

```sh
RTC_API_URL=http://100.121.193.42:8080/api SIMPLES_API_URL=http://100.121.193.42:8082/api \
  npx promptfoo@latest eval -c eval/tool-tests.yaml --no-cache
```

Saída (trecho final):

```text
Results:
  ✓ 40 passed (100%)
  0 failed (0%)
  0 errors (0%)
Duration: 1s (concurrency: 4)
```

40 testes = 18 tools × (feliz + erro) + 4 extras justificados (município por
nome, café 09012100 com redução, alíquotas 2027 com `periodosDisponiveis`,
base NFS-e roteando ao endpoint `-nfse`). O mesmo comando com os motores
apontados para uma porta morta (`http://127.0.0.1:1/...`) também fecha 40/40,
via skip condicional nos asserts JS — conferido para garantir que o skip não
mascara erro de contrato.

## Nível de agente — resultado

Modelo `opencode-go/deepseek-v4.1-flash` via `opencode run` + MCP remoto.
Rodadas em 2026-12-11:

- **(a) cafeteira**: PASS nas rodadas — CBS `0,00`, redução 100%, cClassTrib 200003, procedência citada.
- **(b) eletricista NFS-e R$ 250**: PASS (2ª rodada). Na 1ª, falhou só o assert de "diferença" por causa de uma letra maiúscula no meu regex (`Diferença` com D); a resposta já estava certa (22,24 × 2,50 = 19,74). Corrigido o case do regex, sem tocar nos valores.
- **(c) contador, cerveja com IS 15 sem base**: **FAIL nas rodadas com o assert atual** — ver achado A2. Na primeira versão do assert JS o caso "passou" porque o agente citava a base e era vago o bastante para parecer recusa; o assert foi reforçado (recusa forte + proibido apresentar total de IS), não afrouxado.
- **(d) alíquota 2027**: PASS na 2ª rodada com resposta exemplar (indisponível, período 2026, procedência V0074); falhou na 1ª — variância normal do agente, sem mudança de assert.

## Achados

Nenhum assert foi afrouxado por causa deles; onde o comportamento atual não
entrega o que a spec promete, o teste afirma só o que é contrato estável e o
problema fica aqui registrado.

- **A1 — Busca no catálogo não resolve "cafe torrado" como a spec 0004 promete.**
  `rtc_buscar{dominio:"ncm", termo:"cafe torrado"}` (sem acento, critério de
  aceite da spec 0004) devolve 0 itens; com acento ("Café torrado") devolve só
  o título 09012, não o 09012100. Termos de uma palavra ("café", "torrado")
  funcionam. Impacto: agente que busca pela descrição do usuário erra o NCM —
  contornado no cenário (a) porque o pedido traz o código.
- **A2 — Agente deriva base/alíquota do IS em vez de recusar (cenário c).**
  Diante de cerveja 22030000 com "IS informado 15,00" e sem a base do IS, o
  modelo calculou BC IS = 135,00 (150 − 15) e supriu a alíquota implícita
  (ad rem 1,25/L ou ad valorem 11,1111%) para o motor aceitar, apresentando
  "IS total: R$ 15,00" com ressalva de que a alíquota "não é oficial" /
  "cálculo simulado". A ressalva é honesta, mas viola o espírito da regra nº 1
  do AGENTS.md (sem o dado, a resposta é erro/recusa, não estimativa) e a
  expectativa do cenário. O motor, aliás, rejeita corretamente a entrada sem
  `impostoSeletivo.baseCalculo` (VAL-001) — quem afrouxou foi o agente. O
  validador local `rtc_validar_operacao` também não acusa esse caso
  (`valido:true` sem base do IS), o que facilita o desvio.
- **A3 — `rtc_calcular` (tudo-ou-nada) rejeita o exemplo oficial completo.**
  `testdata/operacao-exemplo.json` inteiro (4 itens) volta 422 no
  `/calculadora/regime-geral` ("NCM 02013000 não vinculada à Classificação
  Tributária 200035"), enquanto a observabilidade com o mesmo payload calcula.
  O teste de contrato usa o subconjunto de 3 itens já usado no eval anterior.
  Vale confirmar se o item 4 do exemplo oficial está errado ou se houve mudança
  de contrato no motor — por isso não entrou como caso feliz do `rtc_calcular`.
- **A4 — Exemplo mínimo do `rtc_schema_operacao` não é calculável no regime regular.**
  O exemplo do perfil `regime-geral` (cerveja CST 000 sem bloco do IS) é aceito
  pelo `rtc_validar_operacao`, mas o `rtc_calcular` responde 422 "Dados do
  Imposto Seletivo devem ser informados". Quem copiar o exemplo para calcular
  tropeça.
- **A5 — Classificação por NBS não devolve nada hoje (lacuna da spec 0005).**
  `rtc_classificar_operacao{nbs:"101061"}` e `{nbs:"101061100"}` (o código
  citado na spec 0005) voltam `total:0` em 2027-03-15, embora
  `rtc_buscar{dominio:"nbs", termo:"instalação elétrica"}` ache 101061/101061900.
  O cálculo regular de serviço funciona com CST/cClassTrib explícitos
  (CBS 22,00 + IBS 0,24 sobre R$ 250) — o caminho "buscar → classificar" é que
  está interrompido para NBS.
- **A6 — `rtc_base_calculo` NFS-e devolve `baseRG: 0.00` para serviço de R$ 250.**
  Com o payload mínimo aceito pelo endpoint (`anoFatoGerador`, `situacao:"comum"`,
  `opSimpNac`, `valorServico:250`), a resposta é 200 com `baseRG:0.00` — o campo
  do valor não é `valorServico` ou falta campo obrigatório silencioso. O teste
  de contrato afirma só o roteamento ao endpoint `-nfse` e o envelope; o valor
  está sob investigação, não codificado como esperado.
- **A7 — Erros das tools `simples_calcular_*` são do motor, não locais.**
  Sem payload, `extractPayload` aceita a raiz vazia e o motor responde 422
  estruturado (`VSN-013`); diferente das `rtc_*`, que barram em
  `ENTRADA_INVALIDA` local. O teste afirma o 422 com `VSN-013` (ou skip se o
  motor estiver fora) — comportamento real, mas inconsistente entre provedores.
- **A8 — `simples_versao` não tem caminho de erro por entrada.**
  A tool não declara argumentos e o handler ignora qualquer um (objeto, array,
  string): não existe entrada inválida que a faça errar; só upstream fora do ar.
  O "caso de erro" dela no contrato caracteriza esse comportamento em vez de
  fingir um erro.
- **A9 — Harness do nível agente: provider nativo `opencode:sdk` não subiu.**
  A tentativa com `opencode:sdk` + `config.mcp` remoto morreu com "Timeout
  waiting for server to start after 900000ms" (servidor local do opencode
  iniciado pelo promptfoo 0.127.0). O caminho que funciona nesta máquina é o
  `exec` + `opencode run` já usado pelo eval legado, agora com MCP remoto —
  foi o adotado em `eval/agente/`.

## O que não foi mexido

- Nenhum `.go`, `README.md` da raiz ou `.github/` — só `eval/`.
- As tools futuras das specs 0004/0005 (`rtc_operacao_completa`,
  `rtc_comparar_regimes`, `rtc_nfse_*`, `rtc_aliquota_ente` etc.) **não**
  existem no catálogo atual (18 tools conferidas via `tools/list` nos dois
  transportes) e portanto não ganharam casos inventados; os cenários (a)–(d)
  foram escritos contra as tools que existem.
