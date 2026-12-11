# RELATORIO_BENCH — gargalos encontrados pelos benchmarks

Achados da rodada de benchmarks reproduzíveis (`docs/benchmarks.md`),
branch `feat/bench`, 2026-12-11 (linux/amd64, Go 1.26.10, catálogo embutido
V0074 com 15.162 NCMs). **Este relatório não corrige nada**: a correção é de
outro agente; aqui ficam a evidência e as opções, com números.

## Achado principal: `Buscar` materializa e ordena tudo antes de cortar

`internal/catalog/search.go`, `searchLimit` (linhas 260–353):

1. A consulta SQL (linhas 292–295) **não tem `LIMIT`** — ela devolve todas
   as linhas que casam com o `WHERE` (igualdade OR prefixo OR contém, sobre
   código e descrição).
2. Cada linha é montada por completo no loop (linhas 307–333): `Scan`,
   sanitização da descrição e `json.Unmarshal` dos extras.
3. Só então a lista é ordenada em Go (linhas 342–348) e truncada para
   `limite` (linhas 349–351) — ou seja, o trabalho é proporcional ao número
   de casamentos, não ao número de itens devolvidos.
4. O comparador agrava: a cada comparação ele chama `rankItem` nos dois
   lados, e `rankItem` (linhas 420–435) faz `strings.ToLower` de código e
   descrição **a cada chamada**, sem reaproveitar nada — O(n log n)
   comparações × realocações de strings.

### Evidência

Contagem somente-leitura no banco embutido, replicando o filtro de vigência
de `Buscar` para 2027-03-15 (consulta equivalente ao `WHERE` de
`searchLimit`):

| termo | linhas que casam na tabela NCM | itens devolvidos (limite 8) |
|---|---|---|
| `a` | 11.278 (74% da tabela) | 8 |
| `cerveja` | 5 | 5 |

Benchmarks correspondentes (`task bench`, saída completa em
`docs/benchmarks.md`):

| caso | ns/op | B/op | allocs/op |
|---|---|---|---|
| `Buscar/cerveja` | 6,7 ms | 13.155 | 185 |
| `Buscar/codigo_exato_09012100` | 6,9 ms | 2.948 | 74 |
| `Buscar/cafe_torrado` | 6,7 ms | 3.565 | 74 |
| **`Buscar/a`** | **85,1 ms** | **18.900.764** | **373.928** |

Para `a`, 99,93% das linhas materializadas são descartadas depois da
ordenação: ~18,9 MB alocados e 373.928 alocações por operação para devolver
8 itens — 12,7× o tempo e ~2.000× as alocações de `cerveja`. O termo é
adversarial, mas nada no caminho o impede: um agente que busca `"a"`
(tradução de uma palavra solta, por exemplo) paga 85 ms e ~19 MB de lixo por
chamada, repetível a cada turno.

Mesmo sem o caso degenerado, o piso de ~6,7 ms para qualquer termo —
inclusive código exato, que poderia ser uma busca por chave — é o custo da
varredura completa: com `LIKE '%termo%'` não há índice utilizável para o
`WHERE` combinado, e todas as linhas casadas são montadas antes do corte.

### Opções de correção (para o agente responsável, não aplicadas aqui)

Em ordem de invasividade:

1. **Duas fases na própria `searchLimit`**: fase 1 busca só código+descrição
   (sem extras/sanitização completa), ranqueia com o ranker atual calculado
   **uma vez por item** (decorate-sort-undecorate, com os `ToLower`
   pré-computados), trunca; fase 2 hidrata extras/vigência apenas dos
   sobreviventes. Mantém a semântica de ranking atual e elimina o grosso
   das alocações, mas continua varrendo a tabela.
2. **Ranking no SQL + `LIMIT`**: expressar o ranking como `CASE` no
   `ORDER BY` e limitar no banco. Além de cortar a transferência, habilita
   o SQLite a parar cedo quando há índice. Exige equivalência cuidadosa com
   `rankItem` — em especial o rank "início de palavra" (rank 2), que não é
   um predicado simples de SQL.
3. **Índice normalizado em memória** (decisão 4 da spec 0004): troca a
   varredura por estruturas próprias construídas no primeiro uso; resolve
   também a sensibilidade a acento. É a opção estrutural e a mais cara.

Qualquer uma das três deve ser validada pelos testes de ranking existentes
(`TestBuscarNCMRankingEVigencia`, `TestBuscarMunicipioRankingExatoPrimeiro`)
e pela regressão deste benchmark (`Buscar/a` deve cair para a casa de poucos
ms e poucos KB/op).

### Caso irmão, não medido: domínio `aliquota` em `Buscar`

`buscarAliquotas` (search.go:355-416) roda `searchLimit` três vezes (uma por
tabela de alíquota), cada uma materializando/ordenando/truncando como
acima, e depois ordena a lista mesclada de novo. Hoje as tabelas são
pequenas (3 linhas em `ALIQUOTA_REFERENCIA`), então o custo é invisível —
mas o padrão é o mesmo do achado principal e herda a correção dele. Não
confundir com `Aliquotas()` (a tool `rtc_aliquotas`), que é uma consulta por
igualdade e mede 48,6 µs–181,8 µs.

## Achado secundário: `Classificar` recalcula pontuação dentro do comparador

`internal/catalog/classificar.go`, `sortPorAderencia` (linhas 267–299): o
comparador chama `pontuar`, que por sua vez chama `normalizarTexto`
(linhas 301–317, com `strings.Builder`) sobre descrição+tratamento a cada
comparação. A evidência está no par de benchmarks:

| caso | ns/op | B/op | allocs/op |
|---|---|---|---|
| `Classificar/com_descricao` | 1,17 ms | 125.723 | 2.035 |
| `Classificar/sem_descricao` | 0,97 ms | 49.640 | 966 |

Com descrição, são +0,20 ms, +76 KB e +1.069 allocs por operação — o custo
do scoring repetido O(n log n). Como o número de classificações por prefixo
é pequeno, o impacto absoluto é baixo (não é prioridade); se a correção do
achado principal mexer em ranking, vale o mesmo conserto barato: pontuar
uma vez por item antes de ordenar.

## O que foi medido e está saudável

- **Cliente HTTP** (`internal/rtc`): POST/GET contra httptest com 20 ms de
  sono medem 21,0 ms — ~1 ms de overhead de cliente/transporte em loopback.
  Nenhum custo escondido.
- **Cache de dados abertos**: hit a 188 ns/op contra 21,0 ms do miss; o
  cache elimina a chamada inteira. O miss com chave única por iteração não
  mostra anomalia de alocação (111 allocs/op, comparável ao GET sem cache).
- **`Aliquotas`**: 48,6 µs (União) a 181,8 µs (município) por operação.
- **Retry**: 447,6 ms para 503,503→200 — dentro da faixa de desenho
  (backoffs de 100 ms + 300 ms com jitter de até 25% = 400–500 ms). É custo
  intencional da política, não gargalo.
- **Cold start do servidor** (272,6 ms até o `initialize`): alto em termos
  absolutos, mas é o custo fixo já conhecido da spec 0004, pago uma única
  vez por sessão; a alavanca é manter a sessão (ver `docs/benchmarks.md`,
  "Processo por chamada vs. sessão"), não otimizar o boot.

## Método

- Benchmarks: `internal/catalog/bench_test.go`,
  `internal/rtc/bench_test.go`, `cmd/rtc-mcp/bench_test.go`; execução via
  `task bench` (saída bruta em `docs/benchmarks.md`).
- Contagens de linhas: SQLite somente-leitura sobre
  `internal/catalog/embedded/calculadora-pro.db`, com o filtro de vigência
  de `Buscar` para 2027-03-15.
- Nenhum arquivo de produção foi alterado por este relatório.
