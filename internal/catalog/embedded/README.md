# Banco embutido

`calculadora-pro.db` é o banco SQLite gerado pelo Flyway do repositório oficial
[`ReceitaFederal/calculadora-rtc-regime-regular`](https://github.com/ReceitaFederal/calculadora-rtc-regime-regular)
(MIT), embutido no binário com `//go:embed`.

| Campo | Valor |
|---|---|
| Versão da base | `V0074` |
| Data da base | 2026-11-26 |
| Gerado por | `./mvnw flyway:migrate -Dflyway.configFiles=./flyway/flyway-pro.conf` |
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

O workflow de release regenera o banco a partir do repositório oficial antes de
compilar (JDK 25 + Flyway) e sobrescreve este arquivo. Se a geração falhar, a
release usa o arquivo comitado e o aviso aparece no log do job.

Ao atualizar manualmente: rode o `flyway:migrate` no repositório oficial, copie
`calculadora/db/calculadora-pro.db` para cá e atualize a tabela acima.
