# ADR 0003 — host de provedores e catálogo estável

**Status:** aceito (10/12/2026)

## Contexto

A spec 0001 entregou o cliente MCP da Calculadora do regime regular. A spec
0002 exige agregar a Calculadora do Simples Nacional e permitir uma terceira API
da Receita sem reescrever o núcleo.

## Decisão

O servidor passa a ser um **host de provedores**. Cada provedor implementa
`internal/provider.Provider` e declara seu próprio conjunto de `Tool`s. O
`Registry` monta o catálogo em ordem determinística (provedores por `ID`), e o
`internal/mcpserver` apenas converte `provider.Tool` em tool do SDK MCP.

O provedor `rtc` mantém as oito tools da spec 0001 com nome, schema e semântica
inalterados. O provedor `simples` adiciona as seis tools da spec 0002.

## Regras

- O nome da tool é prefixado pelo `ID()` do provedor (`rtc_*`, `simples_*`).
- Provedor não configurado continua no catálogo e responde
  `UPSTREAM_NAO_CONFIGURADO` citando a variável de ambiente que falta.
- O `doctor` percorre todos os provedores; o processo só falha (exit 1) quando
  nenhum está utilizável.
- A procedência é montada pelo provedor: `engine` identifica o motor correto e
  nenhuma resposta mistura metadados de outro provedor.
- Nenhum cálculo tributário vive neste repositório; os valores do upstream são
  repassados como vieram.

## Consequências

- Adicionar um provedor novo é criar um pacote em `internal/provider/<id>` e
  registrá-lo em `cmd/rtc-mcp/main.go`.
- O teste de extensibilidade (`internal/provider/provider_test.go`) garante que
  registrar/remover provedor altera o catálogo sem tocar no núcleo.
