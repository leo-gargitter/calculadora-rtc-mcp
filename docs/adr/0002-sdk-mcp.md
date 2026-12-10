# ADR 0002 — SDK MCP oficial (`modelcontextprotocol/go-sdk`)

**Status:** aceito (10/12/2026)

## Contexto

A spec 0001 exige tools, transporte stdio (default) e streamable HTTP (`--http :PORTA`). O candidato natural é o SDK oficial em Go; a alternativa seria `github.com/mark3labs/mcp-go`.

## Decisão

Adotamos `github.com/modelcontextprotocol/go-sdk` v1.9.1.

A versão disponível sustenta os três requisitos:

- `mcp.Server.AddTool` com `inputSchema` JSON explícito;
- `mcp.StdioTransport` / `mcp.IOTransport` para stdio;
- `mcp.NewStreamableHTTPHandler` para HTTP streamable.

Não foi necessário recorrer ao `mark3labs/mcp-go`.

## Detalhes de implementação

- As tools usam a API “raw” (`Server.AddTool` + `mcp.ToolHandler`), não a API genérica com inferência de schema. Isso permite declarar o `inputSchema` como JSON explícito e receber `arguments` em `json.RawMessage`, preservando o payload byte a byte (sem passar por `float64`).
- O transporte stdio usa `mcp.IOTransport` sobre `os.Stdin`/`os.Stdout` com um leitor que atrasa o EOF em 250 ms. Sem isso, um cliente que fecha o stdin imediatamente (o `printf initialize | rtc-mcp` da spec) encerra a sessão antes de o servidor escrever a resposta.
- Logs vão exclusivamente para `stderr` via `log/slog`; `stdout` carrega apenas o protocolo.

## Consequências

- Uma dependência de SDK oficial, com atualização simples.
- O comportamento de shutdown em EOF depende de uma pequena espera; documentada aqui para não ser removida por engano.
