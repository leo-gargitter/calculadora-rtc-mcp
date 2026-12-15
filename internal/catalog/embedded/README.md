# Banco embutido

`calculadora-pro.db` é o banco SQLite gerado pelo Flyway do repositório oficial
[`ReceitaFederal/calculadora-rtc-regime-regular`](https://github.com/ReceitaFederal/calculadora-rtc-regime-regular)
(MIT), embutido no binário com `//go:embed`.

| Campo | Valor |
|---|---|
| Versão da base | `V0074` |
| Data da base | 2026-11-26 |
| Gerado por | `go run ./cmd/catalog-build --upstream-ref main` (Go puro, sem Java/Flyway) |
| Tamanho | 5,5 MB |

## Por que embutido

O MCP é distribuído como binário único. Sem o banco dentro, as tools de catálogo
(busca de NCM, classificação, alíquotas) ficariam inúteis para quem instala só o
binário — e pedir que a pessoa rode uma aplicação Java para ter busca de NCM é
uma escolha ruim. Embutir 5,5 MB resolve isso sem servidor e sem rede.

## Como é usado

O binário extrai o arquivo na primeira execução para o cache do usuário,
nomeado pelo hash do conteúdo (`<cache>/rtc-mcp/calculadora-pro-<sha256>.db`), e
abre em modo somente leitura. Conteúdo igual, arquivo reaproveitado; conteúdo
novo (release nova), arquivo novo — sem estado velho acumulado.

## Atualização

O workflow `catalog-refresh` (semanal, segunda 06:00 UTC) regenera o banco a
partir do repositório oficial com `cmd/catalog-build` e **abre PR** quando o
conteúdo muda (com `secrets.CATALOG_PR_TOKEN` configurado; sem ele, publica a
branch e deixa o link de comparação no resumo do job). A release compila
sempre a partir do que está no git.

Ao atualizar manualmente:

```sh
go run ./cmd/catalog-build --upstream-ref main --out internal/catalog/embedded/calculadora-pro.db
```

O gerador aplica os scripts oficiais na ordem (`beforeMigrate` → baseline `B0001`
→ `V0002..V0074` → `afterMigrate`), grava `meta_build` com origem/ref/data e
imprime a versão da base. Equivalência com o banco do Flyway é verificada por
contagem e hash de conteúdo das tabelas principais. A geração é reprodutível:
usa a data do commit upstream e normaliza `datetime('now')`, então o workflow
só marca `mudou=true` quando o conteúdo oficial realmente muda.