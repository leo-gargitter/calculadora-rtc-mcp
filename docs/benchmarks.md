# Benchmarks reproduzíveis

Benchmarks Go (`*_test.go` com `b.ReportAllocs()`) para as três superfícies
de custo do MCP: catálogo SQLite local, cliente HTTP do upstream e servidor
MCP completo por stdio. Nenhum benchmark usa rede externa: o catálogo é o
banco embutido versionado (`internal/catalog/embedded/calculadora-pro.db`,
V0074, 15.162 NCMs), o HTTP é `httptest` em loopback com latência simulada
de 20 ms, e o stdio executa o binário local falando apenas com o catálogo.
As datas de vigência são fixas nos casos, então os resultados são estáveis
o suficiente para CI — os valores absolutos variam com a máquina; as razões
entre casos são a parte comparável.

## Como rodar

```sh
task bench           # go test -bench . -benchmem -run='^$' -count=1 ./...
task bench:compare   # compara com bench-old.txt via benchstat, se disponível
```

`bench:compare` roda os benchmarks `BENCH_COUNT` vezes (padrão 3; saída em
`bench-new.txt`), cria `bench-old.txt` na primeira vez e depois imprime a
comparação do benchstat. Sem benchstat instalado ele avisa como instalar
(`go install golang.org/x/perf/cmd/benchstat@latest`) e sai sem falhar, no
mesmo padrão do `catalog:verify`. Na execução abaixo o benchstat não estava
instalado, por isso a tabela é de uma única rodada (`-count=1`), sem análise
estatística: trate diferenças pequenas como ruído.

## Execução real (2026-12-11)

Ambiente: linux/amd64, Intel(R) Core(TM) 5 210H, Go 1.26.10.
Comando: `go test -bench . -benchmem -run='^$' -count=1 ./...`
(saída verbatim; pacotes sem benchmarks aparecem só com PASS/ok):

```text
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/cmd/catalog-build	0.003s
goos: linux
goarch: amd64
pkg: github.com/leo-gargitter/calculadora-rtc-mcp/cmd/rtc-mcp
cpu: Intel(R) Core(TM) 5 210H
BenchmarkMCPStdioInitialize-12            	       4	 272561509 ns/op	   34352 B/op	     204 allocs/op
BenchmarkMCPStdioProcessoPorChamada-12    	       4	 287418841 ns/op	   53716 B/op	     287 allocs/op
BenchmarkMCPStdioSessaoQuente-12          	      99	  11619076 ns/op	   15902 B/op	      87 allocs/op
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/cmd/rtc-mcp	10.462s
goos: linux
goarch: amd64
pkg: github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog
cpu: Intel(R) Core(TM) 5 210H
BenchmarkBuscar/cafe_torrado-12         	     177	   6715476 ns/op	    3565 B/op	      74 allocs/op
BenchmarkBuscar/cerveja-12              	     178	   6699070 ns/op	   13155 B/op	     185 allocs/op
BenchmarkBuscar/a-12                    	      14	  85136019 ns/op	18900764 B/op	  373928 allocs/op
BenchmarkBuscar/codigo_exato_09012100-12         	     175	   6932146 ns/op	    2948 B/op	      74 allocs/op
BenchmarkClassificar/com_descricao-12            	     951	   1170037 ns/op	  125723 B/op	    2035 allocs/op
BenchmarkClassificar/sem_descricao-12            	    1234	    965454 ns/op	   49640 B/op	     966 allocs/op
BenchmarkAliquotas/uniao-12                      	   24024	     48593 ns/op	    1680 B/op	      49 allocs/op
BenchmarkAliquotas/uf_rs-12                      	    7045	    161874 ns/op	    5871 B/op	     163 allocs/op
BenchmarkAliquotas/municipio_porto_alegre-12     	    7194	    181780 ns/op	    6499 B/op	     189 allocs/op
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog	14.759s
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/contrato	0.003s
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver	0.008s
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider	0.004s
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo	0.007s
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc	0.003s
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples	0.004s
goos: linux
goarch: amd64
pkg: github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc
cpu: Intel(R) Core(TM) 5 210H
BenchmarkPostJSONComLatencia20ms-12      	      56	  20986018 ns/op	   14044 B/op	     121 allocs/op
BenchmarkGetJSONComLatencia20ms-12       	      56	  21002939 ns/op	   10367 B/op	     108 allocs/op
BenchmarkCacheHit-12                     	 8527470	       188.1 ns/op	     208 B/op	       2 allocs/op
BenchmarkCacheMiss-12                    	      56	  20965639 ns/op	   10857 B/op	     111 allocs/op
BenchmarkRetry503SucessoNaTerceira-12    	       3	 447578008 ns/op	   98306 B/op	     497 allocs/op
PASS
ok  	github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc	8.082s
```

## O que cada coluna significa

- **ns/op** — tempo de parede médio por operação do loop (setup e aquecimento
  ficam fora, via `b.ResetTimer()`). É o custo percebido pelo agente.
- **B/op** — bytes alocados no heap por operação, no processo de teste.
- **allocs/op** — número de alocações por operação. Pressão de GC correlata:
  muito antes de virar latência, allocs altos viram pausa e contenção.

Nos benchmarks stdio, B/op e allocs/op contam **só o cliente MCP** (o
`go test`); o servidor roda em outro processo e suas alocações não são
visíveis ao `-benchmem`. Neles, o número relevante é o ns/op, que inclui os
dois processos e o pipe.

## Leitura dos resultados

### Catálogo (`internal/catalog/bench_test.go`)

| caso | ns/op | B/op | allocs/op | leitura |
|---|---|---|---|---|
| `Buscar/cafe_torrado` | 6,7 ms | 3.565 | 74 | busca textual comum |
| `Buscar/cerveja` | 6,7 ms | 13.155 | 185 | idem; 5 resultados devolvidos |
| `Buscar/a` | 85,1 ms | 18.900.764 | 373.928 | **degenerado — ver RELATORIO_BENCH.md** |
| `Buscar/codigo_exato_09012100` | 6,9 ms | 2.948 | 74 | código exato não é mais rápido |
| `Classificar/com_descricao` | 1,17 ms | 125.723 | 2.035 | 3 consultas + ordenação por aderência |
| `Classificar/sem_descricao` | 0,97 ms | 49.640 | 966 | sem o custo do scoring por descrição |
| `Aliquotas/uniao` | 48,6 µs | 1.680 | 49 | 1 consulta pequena |
| `Aliquotas/uf_rs` | 161,9 µs | 5.871 | 163 | + resolver UF |
| `Aliquotas/municipio` | 181,8 µs | 6.499 | 189 | + resolver município |

O piso de ~6,7 ms vale até para o código exato: o `WHERE` combina igualdade,
prefixo e `LIKE '%termo%'` sobre código e descrição, então o SQLite varre a
tabela em vez de usar a chave primária, e cada linha casada é sanitizada e
materializada em Go antes de qualquer corte. Para termos normais o custo é
aceitável; para `a` ele explode porque 11.278 descrições vigentes casam e
são todas montadas/ordenadas para devolver 8 itens (detalhe e medição de
contagem no `RELATORIO_BENCH.md`).

`Classificar` com descrição paga ~0,2 ms e ~1.069 allocs a mais que sem
descrição: o comparador de ordenação recalcula a pontuação (normalização de
texto) a cada comparação. Como o número de classificações por prefixo é
pequeno, o custo absoluto é baixo — fica registrado como observação, não
prioridade.

`Aliquotas` é a operação mais barata do catálogo: dezenas de microssegundos,
porque as tabelas de alíquota são minúsculas e as consultas são por igualdade.

### Cliente HTTP (`internal/rtc/bench_test.go`, httptest com 20 ms simulados)

| caso | ns/op | B/op | allocs/op | leitura |
|---|---|---|---|---|
| `PostJSON` (20 ms) | 21,0 ms | 14.044 | 121 | 20 ms de sono + ~1 ms de transporte/serialização |
| `GetJSON` (20 ms) | 21,0 ms | 10.367 | 108 | idem |
| `CacheMiss` (20 ms) | 21,0 ms | 10.857 | 111 | endpoint único por iteração: sempre miss |
| `CacheHit` | 188 ns | 208 | 2 | mapa + mutex, nenhuma requisição |
| `Retry503` 2× → 200 | 447,6 ms | 98.306 | 497 | dominado pelo backoff, não pela latency |

A latência simulada fixa o piso: 21,0 ms medidos contra 20 ms de sono
significam ~1 ms de overhead de loopback/cliente por chamada — nenhum sinal
de custo escondido no cliente. O hit de cache (188 ns) é quatro ordens de
grandeza menor que o miss, o que quantifica o ganho do cache de dados
abertos: ele elimina a chamada inteira, não apenas a reduz.

O retry é o caso de maior ns/op e o menos preciso (3 amostras no benchtime
padrão): 503, 503, 200 esperado custa os backoffs de 100 ms + 300 ms com
jitter de até 25% sobre cada um — faixa de 400–500 ms; os 447,6 ms medidos
estão dentro dela. Ou seja, recuperar de falha transitória custa ~0,45 s por
chamada bem-sucedida, por desenho da política, não por lentidão do servidor.

### Servidor MCP por stdio (`cmd/rtc-mcp/bench_test.go`)

| caso | ns/op | B/op (cliente) | allocs/op (cliente) | leitura |
|---|---|---|---|---|
| `Initialize` | 272,6 ms | 34.352 | 204 | processo novo + handshake |
| `ProcessoPorChamada` | 287,4 ms | 53.716 | 287 | initialize + 1 tools/call + fechar |
| `SessaoQuente` | 11,6 ms | 15.902 | 87 | tools/call sem cold start |

`Initialize` inclui subir o processo Go (que hasheia os 5,6 MB do banco
embutido na inicialização do pacote), abrir/validar o SQLite e completar o
handshake JSON-RPC. O aquecimento prévio paga a extração do banco na
primeira vez; num cliente real ela acontece uma única vez por máquina.

A sessão quente faz a mesma busca `cerveja` que custa 6,7 ms em processo:
os ~4,9 ms restantes são o overhead do protocolo (JSON-RPC sobre stdio,
validação e serialização dos dois lados). É o custo por turno do agente
quando a sessão fica aberta.

### Processo por chamada vs. sessão

| desenho | custo |
|---|---|
| 1 consulta, processo novo (`ProcessoPorChamada`) | 287,4 ms |
| 1 consulta, sessão quente | 11,6 ms |
| 20 consultas, sessão quente (1 initialize + 20×11,6 ms) | ~505 ms |
| 20 consultas, 1 processo por consulta (20×287,4 ms) | ~5.749 ms |

Uma consulta isolada em processo novo custa ~25× a mesma consulta em sessão
quente (287,4 / 11,6). Em lote de 20, a sessão continua ~11× mais rápida,
porque o cold start é amortizado. Isso confirma, nesta máquina, a decisão
da spec 0004: sessão persistente é o modo suportado; abrir um processo por
consulta é a interface cara — não o cálculo nem o catálogo. O cold start
medido (272,6 ms) é da mesma ordem dos 268 ms registrados na VM da spec
0004, apesar da arquitetura diferente (amd64 aqui, arm64 lá).

## Limites desta medição

- `-count=1` e benchtime padrão de 1 s: benchmarks de ~270 ms/op
  (`Initialize`, `ProcessoPorChamada`) têm 4 amostras e o retry tem 3.
  Use `BENCH_COUNT=3 task bench:compare` (ou `-benchtime` maior) antes de
  concluir regressões finas; o benchstat separa sinal de ruído.
- Tudo em loopback/local: nenhum número aqui representa latência de rede
  real com o upstream da RFB.
- O banco muda entre releases do catálogo; `Buscar` com tabelas maiores
  tende a custar mais, na proporção da varredura.
