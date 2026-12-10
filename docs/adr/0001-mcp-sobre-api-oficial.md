# ADR 0001 — MCP cliente da API oficial, não reimplementação

**Status:** aceito (10/12/2026)

## Contexto

A RFB publicou a Calculadora RTC como API REST Java/Spring (MIT, 1,3 mil estrelas, 400 forks). Ela encapsula tabelas oficiais (NCM, NBS, cClassTrib, alíquotas por ente), regras de redução e as validações do documento fiscal. Existem três servidores MCP em Python, todos clientes finos dessa API.

Reimplementar o cálculo em Go significaria manter, por conta própria, tabela oficial que muda por lei, memória de cálculo e arredondamento — com risco de divergir em centavos e sem base legal para o número.

## Decisão

1. O MCP é **cliente** da API oficial. Não há cálculo próprio, nem fallback estimado: se o upstream não responde, a resposta é erro.
2. O resultado do upstream é repassado **literalmente** (valores em string permanecem string). O MCP adiciona um envelope `procedencia`, nunca altera `resultado`.
3. `rtc-mcp doctor` é parte do produto, não acessório: Java 25 + banco Flyway são a barreira real de entrada, e o diagnóstico é o que diferencia este servidor dos existentes.
4. Dados abertos (NCM, NBS, CST, alíquotas) passam por cache em memória com TTL, porque são read-only e respondem a maioria das perguntas de um agente.

## Consequências

- Dependência operacional do upstream (processo Java à parte). Aceitável: é o preço de não inventar tributo.
- Mudança de contrato do upstream quebra o teste de referência — que é o comportamento desejado (alarme cedo).
- Features que não existem no regime regular (Simples Nacional, por exemplo) **não são oferecidas**, mesmo que concorrentes as exponham.
