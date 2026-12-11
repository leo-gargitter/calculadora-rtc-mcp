# Troubleshooting — casos reais

Erros deste servidor são estáveis e acionáveis: tools de cálculo devolvem envelope com `resultado`/`procedencia` ou `isError` com `codigo` (ex.: `UPSTREAM_UNAVAILABLE`, `CATALOGO_INDISPONIVEL`, `ENTRADA_INVALIDA`); a pré-validação local (`rtc_validar_operacao`) devolve `LOCAL-0xx` com `pointer` e `detail`. Abaixo, os casos que já morderam agentes de verdade, com sintoma, causa e correção.

## 1. `cafe` sem acento não acha ("cafe torrado" ⇒ `total: 0`)

**Sintoma:** `rtc_buscar {"dominio":"ncm","termo":"cafe torrado"}` devolve `total: 0` e a dica genérica de "termo mais curto". Já `"café"` devolve os itens esperados (`09`, `0901`…), e `"café torrado"` devolve `09012`.

**Causa:** a busca atual do catálogo usa `LIKE` case-insensitive para ASCII, **sem dobra de acento** — `cafe` não casa com `café` como frase. O `café` isolado engana: buscar só `cafe` até retorna itens, mas por substrings erradas ("Cafeína", "Cafeteiras", "descafeinado"), sem o item acentuado no ranking. (A busca normalizada sem acento está planejada na spec 0004, mas **ainda não está neste binário** — não conte com ela.)

**Correção:** acentue o termo (`café`, `café torrado`), busque por um trecho único acentuado ou vá direto ao código (`termo: "09012100"`, ou `rtc_classificar_operacao` com o NCM). E sempre passe `data` explícita: sem ela, a vigência é filtrada pela data corrente em UTC, o que também pode zerar a busca.

## 2. NBS `101061900` existe, mas não é vinculada a nenhum CST/cClassTrib

**Sintoma:** `rtc_classificar_operacao {"nbs":"101061900","data":"2027-03-15"}` devolve `total: 0` com a dica "Nenhuma classificação vigente encontrada para o código e a data informados." Montar o item com um `cClassTrib` chutado para esse NBS faz o upstream rejeitar a operação como não vinculada.

**Causa:** conferindo a base embutida (`V0074`): o código **existe** em `NBS` ("Serviços de instalação elétrica não classificados em subposições anteriores", vigente desde 2026-01-01), mas tem **zero linhas em `NBS_APLICAVEL`** — ou seja, não há par CST/cClassTrib vigente ligado a ele na data. Não é erro de digitação nem de formato: é ausência de vínculo na base oficial que acompanha o binário.

**Correção:** não invente o par. Confirme o código e a data com `rtc_buscar {"dominio":"nbs",...}`; se `rtc_classificar_operacao` retornar `total: 0` para o NBS e a data do fato gerador, esse NBS não tem classificação utilizável naquela base — use um código efetivamente vinculado para a operação ou trate como divergência de base (ex.: apontar `RTC_DB_PATH` para o `calculadora-pro.db` de um motor mais novo que já traga o vínculo). Nem todo NBS próximo está vinculado: confira um a um em vez de presumir a partir do prefixo.

## 3. NFS-e exige `tpDoc: "91"` — e o cálculo assistido do Simples só aceita `55`/`65`

**Sintoma:** mandar NFS-e (`tpDoc: "91"`) para `simples_calcular_observabilidade` é rejeitado; na pré-validação aparece `LOCAL-003` em `/tpDoc`: "valor deve ser um de: 55, 65".

**Causa:** são contratos diferentes. O cálculo **assistido** do Simples (`simples_calcular_observabilidade`, com `pIBSSN`/`pCBSSN` por item) só atende NF-e (`55`) e NFC-e (`65`). NFS-e é `tpDoc: "91"` e entra pelo cálculo **não assistido**, com o perfil `nfse`:

- use `simples_calcular_nao_assistido` com `tpDoc: "91"` — **sem** `CRT` e **sem** `tpRegimeIBSCBS` (proibidos na NFS-e; `rtc_validar_operacao` acusa `LOCAL-005`);
- informe `opSimpNac` (`1`–`4`); com `opSimpNac` `3` ou `4` são obrigatórios também `regApIBSCBSSN`, `regApTribSN` e `aliquotasEfetivas`;
- itens com `nbs` (não `ncm` junto), `cAtivSN`, `cClassTrib` e `baseCalculo` como string (o exemplo do perfil traz ainda `tribISSQN`/`tpRetISSQN`).

Antes de montar na mão, peça o contrato ao servidor: `rtc_schema_operacao {"perfil":"nfse"}` devolve o schema compacto **e um exemplo mínimo válido** desse perfil; valide com `rtc_validar_operacao {"perfil":"nfse","payload":{...}}` antes de chamar o cálculo.

Não confunda com o regime regular: para **base** de NFS-e no regime geral existe `rtc_base_calculo` com `documento: "nfse"` (endpoint oficial de base unificada de NFS-e) — isso é cálculo de base do regime regular, não o cálculo do Simples com `tpDoc 91`.

## 4. `valorImpostoSeletivo` é obrigatório nos itens do Simples, mesmo zero

**Sintoma:** item do Simples sem `valorImpostoSeletivo` é rejeitado pelo motor, mesmo quando não há Imposto Seletivo na operação.

**Correção:** inclua sempre, como **string** decimal, `"0.00"` quando o IS for zero:

```json
{"numero": 1, "cAtivSN": "01", "cClassTrib": "200003", "ncm": "10063021",
 "baseCalculo": "100.00", "valorImpostoSeletivo": "0.00",
 "pIBSSN": "0.10", "pCBSSN": "0.90"}
```

Detalhes que evitam a próxima rodada de erro:

- é string (`"0.00"`), não número `0` nem `null` — o formato validado é decimal 13v2;
- vale para as duas tools do Simples (`simples_calcular_observabilidade` e `simples_calcular_nao_assistido`), como mostram todos os fixtures em `testdata/operacao-simples.json` e `internal/provider/simples/testdata/nao-assistido.json`;
- pegadinha: a pré-validação local (`rtc_validar_operacao`, perfis `simples-assistido`/`simples-nao-assistido`) só confere o **formato** quando o campo está presente — ausência passa na validação local e só quebra no upstream. Inclua o campo por hábito, não porque o `LOCAL-` reclamou.

No regime regular o campo é outro (`impostoSeletivo` dentro do item, quando há IS) — não misture os dois contratos.

## 5. `403 Forbidden: invalid Host header` ao usar `tailscale serve`

**Sintoma:** cliente MCP via HTTP atrás do `tailscale serve` recebe `403` com o corpo `Forbidden: invalid Host header "<nome-tailnet>"`, mesmo com a URL certa.

**Causa:** proteção anti DNS-rebinding do transporte streamable HTTP do SDK: quando a conexão **chega por loopback** (o `tailscale serve` encaminha para o servidor local, ex.: `127.0.0.1:8095`) mas o header `Host` é o nome/IP da tailnet (não-loopback), o servidor rejeita com 403. Reproduzido localmente: bind em `127.0.0.1` + `Host: minha-maquina.tailnet.ts.net` ⇒ `403`. Não é erro de URL nem de header de protocolo — é o endereço de bind.

**Correção:** suba o servidor escutando no **IP da tailnet** da máquina, não em loopback:

```sh
rtc-mcp --http 100.121.193.42:8095   # IP da tailnet do host que serve
```

(e aponte o `tailscale serve`/o cliente para esse bind, ou acesse `http://100.121.193.42:8095` direto dentro da tailnet). Não existe flag nem variável deste binário para desligar essa proteção — o `rtc-mcp` só expõe `--http`; a correção é o bind, como acima. Bind em `127.0.0.1` continua funcionando para acesso puramente local, com `Host` loopback (`127.0.0.1`/`localhost`).

## 6. Cálculo `UPSTREAM_UNAVAILABLE`, mas catálogo funciona

**Sintoma:** `rtc_buscar` responde normalmente e `rtc_calcular`/`simples_*` voltam `isError` com `codigo: "UPSTREAM_UNAVAILABLE"` ("Suba a Calculadora oficial e aponte RTC_API_URL…").

**Causa:** o MCP está saudável; o motor oficial não está no ar no endereço configurado (`RTC_API_URL` default `http://127.0.0.1:8080/api`; `SIMPLES_API_URL` default `http://127.0.0.1:8082/api`), ou o cliente apontou para a porta/host errados. O processo **não** cai — erro de upstream vira resposta, nunca estimativa.

**Correção:** confira com `curl -fsS` as verificações de `docs/runbooks/upstream.md`; se o motor está em outro host/porta, ajuste a variável **no processo do MCP** (no modo remoto, é o `rtc-mcp --http` do host servidor que precisa enxergar o motor — não o cliente OpenCode). Timeout estourando vira `UPSTREAM_TIMEOUT`: aí vale aumentar `RTC_TIMEOUT`/`SIMPLES_TIMEOUT`.
