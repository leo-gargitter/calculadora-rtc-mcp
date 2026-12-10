# Experiência do agente — mapa de atrito

> Objetivo: medir se um agente consegue, sozinho, sair de "quero calcular o IBS/CBS desta operação" até um resultado correto — e onde ele trava. Cada afirmação aqui tem evidência de uma chamada real contra os motores em 10/12/2026 (regime regular 1.7.3, Simples 1.0.2).

## 1. O caminho que o agente precisa percorrer

| # | Pergunta do agente | O que a API oferece | Verdicto |
|---|---|---|---|
| 1 | "Quais campos a operação exige?" | OpenAPI em `/api/api-docs` (170 KB) ou Swagger HTML | ⚠️ exige ler 170 KB fora do MCP |
| 2 | "Qual o NCM de cerveja?" | `GET /dados-abertos/ncm/vigentes` → **10.516 itens, 721 KB**, sem busca | ❌ bloqueio |
| 3 | "Qual CST/cClassTrib para esse NCM?" | `GET /classificacoes-tributarias/cbs-ibs/{cst}` → 56 itens/40 KB para CST 200; nada que mapeie NCM→cClassTrib | ❌ bloqueio |
| 4 | "Qual alíquota nominal?" | `GET /aliquota-uniao?data=` → `{"aliquotaReferencia":0.9}` só em 2026; 2027+ devolve 404 sem explicação | ⚠️ confuso |
| 5 | "Monte a operação" | schema opaco no MCP (`payload: object`) | ❌ sem guia |
| 6 | "Errei algo?" | cálculo com observabilidade devolve `code`, `pointer`, `detail` | ✅ bom |
| 7 | "O que significa REG-011?" | `GET /observabilidade/erros?codigo=` | ✅ bom |

**Custo medido**: para montar um cálculo simples (arroz + cerveja, 4 itens) eu precisei de 6 chamadas e ~930 KB de contexto, a maior parte descartável.

## 2. Atritos, em ordem de dor

### A. NCM sem busca textual (bloqueio) — **721 KB**

`/ncm/vigentes` devolve os 10.516 NCMs com descrição, sem `q=`, sem paginação. O agente só acerta se já souber o código. Despejar 721 KB no contexto é caro e degrada a qualidade da resposta do modelo.

### B. Sem ponte NCM → CST/cClassTrib (bloqueio)

`ncm-aplicavel` exige `ncm` **e** `cClassTrib` (valida o par), mas nada responde "quais cClassTrib se aplicam ao NCM 22030000". O agente teria de iterar 56 cClassTrib × NCM e testar um a um.

### C. Schema de entrada invisível

As tools de cálculo recebem `payload` como objeto livre (`additionalProperties: true`). O agente não sabe que `dhFatoGerador`, `municipio` e `uf` são obrigatórios, nem que `aliquotasNominais` tem três subcampos. Descobre errando — e cada erro custa uma rodada.

### D. Campos obrigatórios variam por perfil

`tpDoc` (55/65), `CRT` (1/2/3/4), `aliquotasEfetivas` (Simples não assistido), `pIBSSN`/`pCBSSN` (Simples assistido). Os erros são bons (`VSN-004`, `VSN-006`, `VSN-039`) mas chegam **depois** do envio, um por vez.

### E. Data obrigatória em tudo, sem default

`ncm`, `ncm/vigentes`, `classificacoes-*`, `aliquota-*` exigem `data` (YYYY-MM-DD). Sem default, o agente inventa uma data — e inventar data de vigência em matéria tributária é erro de conteúdo, não de forma.

### F. Nomes de parâmetro divergentes

`aliquota-uf` exige `codigoUf` (código IBGE numérico), não `siglaUf`. `ncm-aplicavel` exige `cClassTrib`. Quem chuta pelo nome do recurso erra.

### G. Volumes grandes em qualquer listagem

NCM 721 KB, cClassTrib 40 KB por CST. Um agente que faz três consultas queima metade da janela de contexto com dado de referência.

## 3. O que corrigimos do nosso lado (MCP)

Nada disso exige mudança na RFB — é camada nossa:

1. **`rtc_buscar_ncm(termo, limite)`** — busca textual sobre o catálogo vigente, relevância simples (prefixo, palavra, código), devolve no máximo N itens (`ncm`, `descricao`, `capitulo`). Mata o atrito A e G.
2. **`rtc_sugerir_classificacao(ncm, descricaoOperacao)`** — lista CST/cClassTrib candidatos e **valida o par** com `ncm-aplicavel` antes de devolver só o que funciona. Mata o atrito B.
3. **`rtc_schema_operacao(perfil)`** — devolve o JSON Schema real (extraído do OpenAPI, versionado em `docs/upstream/`), com obrigatórios marcados e um exemplo mínimo preenchido por perfil (`regime-geral`, `simples-assistido`, `simples-nao-assistido`, `nfse`). Mata o atrito C.
4. **Pré-validação local** antes de chamar o upstream: obrigatórios, enums, formato de valor (13v2), coerência `tpDoc`/`CRT`. Erro volta no mesmo formato do upstream (`code`, `pointer`, `detail`) mas em milissegundos e com **todos** os problemas, não um por vez. Mata D.
5. **`data` com default** = data do fato gerador informada ou hoje, sempre explícita na resposta; quando o upstream devolve 404 de alíquota, a resposta explica que a referência só existe para o ano de transição. Mata E e parte de F.
6. **Paginação e teto de itens** em toda tool de referência (`limite` com default 20, máximo 100) — nenhuma resposta nossa passa de ~50 KB. Mata G.

## 4. O que vale pedir para a RFB (melhorar a calculadora, não só o MCP)

Sugestões prontas para virar issue nos repositórios oficiais:

1. `GET /dados-abertos/ncm?q=cerveja&page=&size=` — busca textual com paginação (hoje só por código exato).
2. `GET /dados-abertos/ncm/{ncm}/classificacoes?data=` — o mapa inverso que falta.
3. `data` opcional em todos os endpoints de referência, default = data corrente, com `vigenciaAplicada` no corpo.
4. `aliquota-*` devolvendo lista com `vigenciaInicio`/`vigenciaFim` em vez de 404 quando não há referência para a data.
5. Endpoint de "contrato para agentes": JSON compacto com campos obrigatórios por perfil e um exemplo mínimo (o `/api-docs` tem 170 KB e 106 schemas; ninguém precisa de tudo).
6. Erros com `suggestion` (o que fazer) além de `detail` — o `REG-011` já aponta o `pointer`, falta o próximo passo.
7. Limite/teto de resposta explícito nos endpoints de catálogo (`?size=`), para o cliente não precisar baixar 721 KB.

## 5. Prioridade

| Ordem | Item | Impacto | Esforço |
|---|---|---|---|
| 1 | `rtc_buscar_ncm` | destrava o passo mais custoso do fluxo | baixo |
| 2 | `rtc_sugerir_classificacao` | destrava o segundo passo, que hoje não existe | médio |
| 3 | `rtc_schema_operacao` + pré-validação | reduz de 3–4 rodadas de erro para 1 | médio |
| 4 | default de `data` e mensagens de 404 explicadas | confusão silenciosa | baixo |
| 5 | teto de itens e paginação em todas as tools | custo de contexto | baixo |
| 6 | issues upstream (seção 4) | melhora a plataforma toda | externo |

## 6. Referência de evidências (10/12/2026)

| Evidência | Valor |
|---|---|
| `GET /dados-abertos/ncm/vigentes?data=2027-03-15` | 721.771 bytes, 10.516 itens |
| `GET /classificacoes-tributarias/cbs-ibs/200?data=2027-03-15` | 40.277 bytes, 56 itens |
| `GET /dados-abertos/ncm?ncm=22030000&data=2027-03-15` | só `capitulo`/`subitem`/flags — não diz cClassTrib |
| `GET /dados-abertos/ncm` (sem params) | 400 — `ncm` e `data` são obrigatórios |
| `GET /aliquota-uniao?data=2026-12-10` | 200 `{"aliquotaReferencia":0.9}` |
| `GET /aliquota-uniao?data=2027-01-01` | 404, sem explicação de vigência |
| `GET /aliquota-uf?siglaUf=RS` | 400 — o parâmetro é `codigoUf` |
| `GET /api/api-docs` | 170 KB, 51 endpoints, 106 schemas |
