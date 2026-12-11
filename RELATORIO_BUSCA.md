# Relatório — BUSCA da SPEC 0004 (índice em memória normalizado)

Branch: `feature/busca-normalizada` · Escopo: somente a parte de busca de
`specs/0004-performance.md`. Nenhum arquivo fora de `internal/catalog` foi
alterado (este relatório é a exceção, pedido expresso da tarefa);
`internal/provider/rtc`, `internal/rtc` e `docs/` ficaram intocados.
Nenhuma dependência nova (`go.mod` inalterado), nenhum cgo — o driver
continua `modernc.org/sqlite` com `CGO_ENABLED=0`.

## Commits

| commit | mensagem |
|---|---|
| `b4fb1d4` | `feat(catalog): índice em memória normalizado para NCM, NBS e municípios` |
| `7e75222` | `feat(catalog): devolve folhas da posição casada em NCM e NBS` |
| `7bf345e` | `perf(catalog): índice invertido por token para a busca no catálogo` |
| `375f1ea` | `test(catalog): cobre busca sem acento, ranking, folhas e latência` |
| (este) | `docs:` este relatório |

## O que mudou

Arquivos: `internal/catalog/busca_indice.go` (novo), `internal/catalog/search.go`,
`internal/catalog/catalog.go` (campos do índice no `DB`), `internal/catalog/busca_test.go` (novo).

1. **Normalização** (`normalizarParaBusca`, sem dependência externa): remove
   acentos (mapa de latinos do português + descarte de marcas combinantes
   U+0300–U+036F), passa para minúsculas e colapsa espaços. Aplicada ao termo
   e às chaves indexadas; a descrição devolvida ao agente continua a oficial
   sanitizada (tags HTML removidas e entidades decodificadas, como antes —
   o índice guarda o texto já passado por `sanitizarTexto`).
2. **Índice em memória lazy** (`sync.Once` no `DB`, construído na primeira
   busca): códigos, descrições sanitizadas, extras e vigência de NCM (~15 mil
   linhas), NBS e municípios do banco **somente leitura**. Nada é escrito no
   `.db`. Os demais domínios de `rtc_buscar` seguem pelo caminho SQL atual.
3. **Ranking** sobre os textos normalizados: exato (código ou descrição) >
   prefixo de código > início da descrição > início de palavra > contém na
   descrição/código; desempate por código; limite respeitado. O nível
   “início de palavra” entre o início e o contém preserva a ordem já vigente
   (ex.: `22030000` “Cervejas de malte.” antes de `22029100` “-- Cerveja…”).
   O mesmo ranking normalizado passou a ordenar também os resultados do
   caminho SQL (`rankItem`).
4. **Folhas da posição** (NCM/NBS): a hierarquia oficial é por prefixo de
   código e as descrições são fragmentos — a folha `09012100` é só
   “-- Não descafeinado”; quem contém “café torrado” é o pai `09012`. Por
   isso, quando a busca casa um heading intermediário, as folhas dele são
   acrescentadas ao resultado, marcadas com o novo campo
   `folhaDaPosicao` (ex.: `09012100` com `folhaDaPosicao:"09012"`; quando o
   termo é o próprio código da posição, ex. `09012`, as folhas diretas
   ganham a mesma marca). Folhas expandidas entram com penalidade no ranking
   (depois das correspondências diretas), sem furar o limite.
   Resultado prático: `rtc_buscar{dominio:"ncm", termo:"cafe torrado"}`
   devolve `[09012, 09012100, 09012200]`, com as duas folhas marcadas.
5. **Índice invertido por token** (commit de performance): para termos com
   letra em domínios de códigos só de dígitos, os candidatos vêm dos tokens
   da descrição (estreitados pela primeira trigrama do token no vocabulário)
   e são verificados pelo ranking completo — o resultado é idêntico ao da
   varredura, só que sem varrer 15 mil descrições. Fora dessas condições
   (termo só de dígitos/pontuação, códigos com letra, conjunto grande
   demais), volta a varredura total sobre as entradas normalizadas.

## Benchmarks antes/depois

Mesmo harness temporário nos dois momentos (100 buscas por termo, banco
embutido, `data=2026-12-11`, `limite=8`, índice frio/primeira busca fora da
medição; harness removido após medir — os números “depois” são reproduzíveis
por `TestBuscaLatencia` para o termo `cafe torrado`).

| termo | antes (SQL/LIKE) | depois (índice) |
|---|---|---|
| `cerveja` (ncm) | p50 27,36 ms · p95 40,35 ms · 5 itens | p50 4,28 µs · p95 5,44 µs · 7 itens* |
| `cafe torrado` (ncm) | p50 25,45 ms · p95 34,49 ms · **0 itens** | p50 8,56 µs · p95 10,20 µs · 3 itens |
| `09012` (ncm) | p50 27,93 ms · p95 48,79 ms | p50 905 µs · p95 1,17 ms (varredura: termo só de dígitos) |
| `Porto Alegre` (municipio) | p50 17,72 ms · p95 22,87 ms | p50 12,68 µs · p95 15,48 µs |

\* `cerveja` ganha 2 itens depois: as folhas `23031000`/`23032000` do heading
`2303` casado (comportamento novo do item 4). Os 5 primeiros itens são os
mesmos de antes, na mesma ordem.

Ressalvas: máquina compartilhada, valores absolutos variam entre execuções
(o baseline da própria SPEC 0004 mediu `rtc_buscar` em 13,7 ms na VM de
referência; nesta máquina o SQL/LIKE ficou em ~25–40 ms). Nas execuções
finais de verificação, `TestBuscaLatencia` logou p95 entre ~14 µs e ~41 µs
(conforme a rodada, inclusive sob `-race` no harness ad hoc), sempre muito
abaixo do limiar de 5 ms. Termos só de código seguem em varredura completa
do índice normalizado (~1 ms de p95 para `09012`).

Antes do índice invertido, só a varredura em memória já media p50 ≈ 1,0 ms
para `cafe torrado`, mas o p95 oscilava acima de 5 ms em máquina carregada —
foi isso que motivou o commit `perf(catalog)`.

## Verificação (comandos executados)

```sh
go test -run TestBuscaSemAcento ./internal/catalog        # ok — 'cafe torrado' acha 09012100 (folha de 09012)
go test -run TestBuscaLatencia -v ./internal/catalog      # ok — 100 buscas, p95 ≈ 14 µs < 5 ms (skip em -short)
go test -run TestRankingPrefixo ./internal/catalog         # ok — código exato primeiro; prefixo desempata por código
go test -run TestPosicaoDevolveFolhas ./internal/catalog   # ok — '09012' devolve 09012100/09012200 com folhaDaPosicao
go test -count=1 -race ./...                               # ok — todos os pacotes
task lint                                                  # ok — go vet + gofmt limpos
```

Também validados ad hoc (harness temporário, removido): bateria de termos
contra o superconjunto do índice por token (parciais, hifenizados, com
pontuação, só dígitos, sem casamento) comparando com varredura total sobre
o banco embutido — nenhuma correspondência real fora dos candidatos.
