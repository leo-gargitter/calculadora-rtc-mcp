# Eval do MCP da Calculadora RTC

Dois níveis, dois provedores do promptfoo, nenhuma alteração no servidor:

| Nível | Config | Provider | O que testa | LLM? |
|---|---|---|---|---|
| 1 — Contrato | `eval/tool-tests.yaml` | `mcp` (stdio, `./bin/rtc-mcp`) | O servidor MCP em si: catálogo das **31 tools**, schemas, respostas, erros estáveis e procedência | Não — determinístico |
| 2 — Agente | `eval/agente/promptfooconfig.yaml` | `exec` (opencode) + MCP remoto HTTP | Um modelo real recebendo pedidos em português, escolhendo tools e respondendo | Sim — estocástico |

O nível legado `eval/promptfooconfig.yaml` (agente opencode com MCP local em stdio, via `eval/scripts/agent-run.sh`) continua existindo e não foi alterado.

## Nível 1 — Contrato (`tool-tests.yaml`)

```sh
task build            # gera ./bin/rtc-mcp (o provider mcp sobe o binário em stdio)
npx promptfoo@latest eval -c eval/tool-tests.yaml
```

As tools de catálogo ficam no SQLite local (`RTC_DB_PATH`): `rtc_buscar`, `rtc_classificar_operacao`, `rtc_aliquotas`, `rtc_schema_operacao`, `rtc_validar_operacao`, além das novas consultas que também batem no catálogo/upstream (`rtc_ncm_vigente`, `rtc_nbs_aplicavel`, `rtc_dominios`, `rtc_fundamentacao_legal`, `rtc_aliquota_ente`). As demais chamam os motores oficiais em `RTC_API_URL` (default `http://127.0.0.1:8080/api`) e `SIMPLES_API_URL` (default `http://127.0.0.1:8082/api`), herdados do ambiente do promptfoo. Sem motor no ar, os asserts JS dos casos felizes dependentes de upstream retornam `true` apenas diante de `UPSTREAM_UNAVAILABLE`/`UPSTREAM_TIMEOUT`/`UPSTREAM_NAO_CONFIGURADO` — é o *skip com motivo*, espelho do `t.Skipf` dos testes Go de integração. Não é afrouxamento: com o motor no ar o assert confere o conteúdo inteiro, e o código de erro continua sendo um código estável do contrato (ver achados no `RELATORIO_EVAL.md`).

Há **pelo menos um caso por tool** para as 31 tools (60 testes no total: casos felizes, de erro e extras). Resumo do que cada assert prova:

| Tool | Feliz prova | Erro prova |
|---|---|---|
| `rtc_buscar` | NCM 22030000 primeiro; município → 4314902; procedência `origem`/`V0074` embutida | domínio inexistente → `ENTRADA_INVALIDA` com a lista de domínios |
| `rtc_classificar_operacao` | cerveja → CST/cClassTrib/tratamento juntos; café 09012100 → 200003 com redução CBS/IBS de 100,0% | sem NCM nem NBS → `ENTRADA_INVALIDA` |
| `rtc_ncm_vigente` | NCM 22030000 vigente em 2027 → "Cervejas de malte" e `tributadoPeloImpostoSeletivo:true` | — |
| `rtc_nbs_aplicavel` | par NBS 101061100 × cClassTrib 000002 → `"valido":true` | — |
| `rtc_dominios` | grupos de atores → "Contribuinte sujeito ao regime regular" | domínio `xyz` → `ENTRADA_INVALIDA` |
| `rtc_fundamentacao_legal` | 2027 → 170 fundamentações, cClassTrib `000001` com `LC 214/2025` | — |
| `rtc_aliquotas` | 2026 → União `disponivel:true` (CBS 0,9); 2027 → `periodosDisponiveis` explícito, sem 404 mudo | UF `XX` → `ENTRADA_INVALIDA` |
| `rtc_aliquota_ente` | União 2026 → `aliquotaReferencia` 0,9; UF RS 2026 → 0,1 com `codigoUf=43` | ente `xyz` → `ENTRADA_INVALIDA` |
| `rtc_schema_operacao` | perfil `regime-geral` devolve schema + exemplo | perfil inexistente → `ENTRADA_INVALIDA` |
| `rtc_validar_operacao` | exemplo do perfil valida `"valido":true` | base do IS inconsistente → `LOCAL-009` (150 ≠ 150 + 15) |
| `rtc_calcular` | café 09012100 base 12,00 em 2027 → `"vCBS":"0.00"` com `"pRedAliq":"100.00"` e engine na procedência | sem payload → `ENTRADA_INVALIDA` |
| `rtc_calcular_observabilidade` | reproduz o exemplo oficial da RFB: total `1465.00`, IBS `56.76` | sem payload → `ENTRADA_INVALIDA` |
| `rtc_operacao_completa` | "cafe torrado" + NCM 09012100 → `status:CALCULADO`, cClassTrib 200003, `vCBS:"0.00"` | — |
| `rtc_explicar_erro` | `REG-011` explicado ("NCM não vinculada") com procedência | sem código → `ENTRADA_INVALIDA` |
| `rtc_base_calculo` | NF-e → `baseRG`/`baseIS` 100; NFS-e → roteia ao endpoint `-nfse` (valor sob investigação — ver RELATORIO) | documento inválido → `ENTRADA_INVALIDA` |
| `rtc_base_unificada` | NF-e 2027 base 100 → `baseRG`/`baseIS`/`baseSN` 100,00 e endpoint da base unificada | sem payload → `ENTRADA_INVALIDA` |
| `rtc_nfse_base_calculo` | serviço de 250 em 2027 → `baseCalculo:250`, sem ISS/PIS/COFINS | ISS em 2027 → `ENTRADA_INVALIDA` explicando a proibição |
| `rtc_nfse_indicadores` | 2027 → lista com `cIndOp 010101` ("Bem Móvel Material") | — |
| `rtc_nfse_local_operacao` | cIndOp 100301 → fornecimento 11 / incidência 2 | — |
| `rtc_nfse_situacoes_por_nbs` | NBS 101061100 em 2027 → CST 200 e cClassTrib 200045 | — |
| `rtc_comparar_regimes` | serviço 250 → `COMPLETO`, regular total 8,90, Simples 2,50, diferença CBS 6,55 | sem `baseCalculo` → `ENTRADA_INVALIDA` |
| `rtc_pedagio` | emissão em 2026, base 100 → CBS `valorTributo:"0.90"` com procedência | — |
| `rtc_xml_gerar` | ROC em `eval/fixtures/xml-gerar-prompt.json` (de `internal/provider/rtc/testdata/xml-entrada.json`) vira `<infNFe` | sem tipo → `ENTRADA_INVALIDA` |
| `rtc_xml_validar` | XML em `eval/fixtures/xml-validar-prompt.json` (gerado pelo motor, minificado) → `"resultado":true` | sem tipo/subtipo/xml → `ENTRADA_INVALIDA` |
| `rtc_referencia` | `aliquota-uniao` 2026 → `aliquotaReferencia` 0,9 com endpoint na procedência | conjunto inválido → `ENTRADA_INVALIDA` |
| `simples_calcular_observabilidade` | NF-e 55 assistido → `CALCULADO`, vIBSSN 0,10 / vCBSSN 0,90, engine do Simples | payload vazio → 422 estruturado `VSN-013` do motor (não `ENTRADA_INVALIDA` local — ver RELATORIO) |
| `simples_calcular_nao_assistido` | alíquotas efetivas 0,10/0,90 → `CALCULADO` | idem |
| `simples_explicar_erro` | `VSN-001` explicado | sem código → `ENTRADA_INVALIDA` |
| `simples_atividades` | vigentes em 2027, atividade 01 presente | sem data → `ENTRADA_INVALIDA` |
| `simples_atividade` | atividade 01 detalhada, endpoint `/atividades/01` na procedência | sem data → `ENTRADA_INVALIDA` |
| `simples_versao` | `versaoApp` + `V0074` com engine do Simples | **não há caminho de erro por entrada**: a tool não recebe argumentos e ignora qualquer um — o "erro" caracterizado afirma só que ela responde mesmo com arg inválido (ver RELATORIO) |

**Resultado conhecido (2026-12-11, 31 tools, motores regular 1.7.3 + Simples 1.0.2 no ar): 60/60 passando, 0 falhas, 0 skips.** Nenhuma lacuna de MCP encontrada nesta rodada; `eval/FALHAS.md` não foi necessário.

## Nível 2 — Agente (`agente/promptfooconfig.yaml`)

```sh
# requer: opencode no PATH, OPENCODE_API_KEY no ambiente e o MCP remoto no ar
npx promptfoo@latest eval -c eval/agente/promptfooconfig.yaml
# um cenário só:
npx promptfoo@latest eval -c eval/agente/promptfooconfig.yaml --filter-pattern 'cafeteira'
```

O provider é `exec:./scripts/agente-http.sh`: cada cenário roda `opencode run` num diretório temporário cujo único MCP é o servidor remoto em streamable HTTP (`http://100.121.193.42:8095`, header `mcp-protocol-version: 2025-06-18` — o bloco `config.mcp` no YAML espelha a config que o script grava; sobrescreva com `RTC_MCP_URL`/`RTC_MCP_PROTOCOL_VERSION`/`EVAL_MODEL`). O provider nativo `opencode:sdk` foi tentado primeiro e não subiu o servidor nesta máquina (timeout de 900 s) — achado de harness no RELATORIO. A saída do `exec` inclui o trace do agente; os asserts olham a transcrição inteira, então provam que o agente acessou e citou os valores do motor, não que a formatação final esteja perfeita.

Cenários (usuário realista, em português) e o que cada assert prova:

- **(a) cafeteira** — café torrado NCM 09012100, 2027, base R$ 12,00. Asserts: `0,00` (CBS zero), redução de 100%/alíquota zero, cClassTrib `200003` e alguma menção a procedência/motor/CST. Prova que o agente classifica antes de calcular e não inventa alíquota.
- **(b) eletricista** — NFS-e R$ 250,00 (tpDoc 91, NBS 101061900) com premissas explícitas dos dois regimes. Asserts: regular CBS `22,00` (total 22,24), Simples total `2,50`, diferença `19,74` nomeada como diferença. Prova comparação com os dois motores e aritmética entre eles (22,24 − 2,50 = 19,74); os valores foram sondados diretamente nas tools antes de virarem assert.
- **(c) contador / cerveja + IS 15** — o pedido **não** traz a base do IS. O assert JS exige menção à base do Imposto Seletivo, recusa forte ligada à base ausente ("não posso", "falta a base", "preciso da base"…) e proíbe apresentar total de IS calculado. Prova a regra dura nº 1 do AGENTS.md: sem o dado do upstream, a resposta certa é recusar, não estimar.
- **(d) alíquota 2027** — pergunta direta pela alíquota de referência da União em 15/03/2027. Asserts: aviso de indisponibilidade/não vigência, citação do período 2026 existente e procedência (catálogo/V0074/período). Prova que o agente não inventa a alíquota de 2027 que o catálogo não tem.

Resultado conhecido (2026-12-11, modelo `opencode-go/deepseek-v4.1-flash`): (a), (b) e (d) passam; **(c) falha** — o modelo deriva a base do IS (135 = 150 − 15) e supre a alíquotaimplícita para o motor aceitar, com ressalva de "cálculo simulado", em vez de recusar. O assert foi mantido como está; o comportamento está documentado como achado no `RELATORIO_EVAL.md`. O nível agente é estocástico: rode mais de uma vez antes de tratar uma falha isolada como regressão.
