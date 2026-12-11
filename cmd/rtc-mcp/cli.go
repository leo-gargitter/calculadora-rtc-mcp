package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const usageText = `rtc-mcp — Calculadora de Tributos RTC (RFB): servidor MCP e CLI para agentes e scripts

Uso:
  rtc-mcp [serve] [--http ENDEREÇO]        Sobe o servidor MCP (stdio é o padrão, sem subcomando)
  rtc-mcp tools [--json]                   Lista as tools do catálogo
  rtc-mcp call <tool> --json '{...}'       Executa uma tool e imprime o JSON da resposta
             [--api-url URL]
  rtc-mcp -h | --help | help               Mostra esta ajuda
  rtc-mcp -v | --version | version         Mostra a versão

Subcomandos:
  serve      Servidor MCP. Sem flags, stdio (protocolo MCP); com --http, streamable HTTP.
  tools      Lista nome, descrição curta e parâmetros obrigatórios de cada tool.
             Com --json, emite um array JSON (nome, provedor, descrição, required, inputSchema).
  call       Executa uma tool sem sessão MCP: sucesso imprime o JSON literal da resposta
             no stdout e sai com 0; erro imprime o envelope {"erro":{...}} no stdout e sai com 1.
             --api-url URL sobrepõe o upstream (RTC_API_URL/SIMPLES_API_URL) só nesta chamada.

Flags globais:
  -h, --help              Ajuda (aceita antes ou depois de serve/tools/call)
  -v, --version           Versão do binário
  --http ENDEREÇO         Só em serve: escuta HTTP neste endereço (ex.: :8089); vazio usa stdio

Exemplos:
  rtc-mcp tools
  rtc-mcp tools --json | jq -r '.[].name'
  rtc-mcp call rtc_buscar --json '{"dominio":"ncm","termo":"2203"}'
  rtc-mcp call rtc_calcular --json '{"payload":{...}}' --api-url http://127.0.0.1:8080/api
  rtc-mcp serve --http 127.0.0.1:8089
`

const serveUsageText = `Uso: rtc-mcp serve [--http ENDEREÇO] [-h|--help] [-v|--version]

Sobe o servidor MCP. Sem --http, fala o protocolo MCP em stdio (stdout é o
protocolo; logs vão para stderr). Com --http ENDEREÇO (ex.: :8089 ou
127.0.0.1:8089), sobe em streamable HTTP nesse endereço. Este é o modo
padrão: rtc-mcp sem subcomando equivale a rtc-mcp serve.
`

const toolsUsageText = `Uso: rtc-mcp tools [--json] [-h|--help] [-v|--version]

Lista as tools do catálogo: nome, descrição curta (primeira frase) e
parâmetros obrigatórios do inputSchema. Com --json, emite um array JSON
com name, provider, description, required, requiredAnyOf (quando o schema
exige um de vários) e inputSchema.
`

// run é o ponto de entrada testável da CLI: despacha subcomando ou, sem
// subcomando/flags legadas, sobe o servidor (stdio por padrão).
func run(args []string, stdin io.ReadCloser, stdout, stderr io.Writer, logger *slog.Logger) int {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	if stdin == nil {
		stdin = io.NopCloser(strings.NewReader(""))
	}
	if len(args) == 0 {
		return runServeCmd(nil, stdin, stdout, stderr, logger)
	}

	switch args[0] {
	case "tools":
		return runTools(args[1:], stdout, stderr, logger)
	case "call":
		return runCall(args[1:], stdin, stdout, stderr, logger)
	case "serve":
		return runServeCmd(args[1:], stdin, stdout, stderr, logger)
	case "help", "-h", "--help", "-help":
		fmt.Fprint(stdout, usageText)
		return 0
	case "version", "-v", "--version", "-version":
		fmt.Fprintf(stdout, "rtc-mcp %s\n", version)
		return 0
	}

	// Modo legado: flags globais na raiz (--http, -v, -h já tratados acima;
	// o restante é parseado pelo serve, que reporta flag desconhecida).
	if strings.HasPrefix(args[0], "-") {
		return runServeCmd(args, stdin, stdout, stderr, logger)
	}

	fmt.Fprintf(stderr, "rtc-mcp: comando desconhecido %q\n", args[0])
	if sugestoes := similarNames(args[0], []string{"tools", "call", "serve", "help", "version"}, 3); len(sugestoes) > 0 {
		fmt.Fprintf(stderr, "Você quis dizer: %s?\n", strings.Join(sugestoes, ", "))
	}
	fmt.Fprint(stderr, usageText)
	return 1
}

func runServeCmd(args []string, stdin io.ReadCloser, stdout, stderr io.Writer, logger *slog.Logger) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {}
	httpAddr := fs.String("http", "", "sobe o servidor em streamable HTTP neste endereço (ex.: :8089); vazio usa stdio")
	versaoCurta := fs.Bool("v", false, "mostra a versão e sai")
	versaoLonga := fs.Bool("version", false, "mostra a versão e sai")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, serveUsageText)
			return 0
		}
		fmt.Fprint(stderr, serveUsageText)
		return 1
	}
	if *versaoCurta || *versaoLonga {
		fmt.Fprintf(stdout, "rtc-mcp %s\n", version)
		return 0
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "rtc-mcp serve: argumento inesperado %q (serve não aceita argumentos posicionais)\n", fs.Arg(0))
		fmt.Fprint(stderr, serveUsageText)
		return 1
	}
	return serveMCP(stdin, stdout, logger, *httpAddr)
}

// serveMCP sobe o servidor MCP em stdio (padrão) ou streamable HTTP.
func serveMCP(stdin io.ReadCloser, stdout io.Writer, logger *slog.Logger, httpAddr string) int {
	registry, _ := buildRegistry(logger)
	defer registry.Close()
	server := mcpserver.New(registry, logger, version)

	if httpAddr != "" {
		if err := serveHTTP(httpAddr, server, logger, providerSummary(registry)); err != nil {
			logger.Error("rtc-mcp: servidor HTTP encerrado", "addr", httpAddr, "erro", err)
			return 1
		}
		return 0
	}

	logger.Info("rtc-mcp em stdio", "versao", version, "provedores", providerSummary(registry))
	transport := &mcp.IOTransport{
		Reader: &gracefulEOFReader{reader: stdin, grace: 250 * time.Millisecond},
		Writer: nopWriteCloser{Writer: stdout},
	}
	if err := server.Run(context.Background(), transport); err != nil {
		logger.Error("servidor stdio encerrado", "erro", err)
		return 1
	}
	return 0
}

// nopWriteCloser adapta um io.Writer ao io.WriteCloser que o transporte
// stdio do SDK pede (os.Stdout já é WriteCloser; buffers de teste não).
type nopWriteCloser struct {
	io.Writer
}

func (nopWriteCloser) Close() error { return nil }

// toolInfo é a representação de uma tool no subcomando tools.
type toolInfo struct {
	Name          string          `json:"name"`
	Provider      string          `json:"provider"`
	Description   string          `json:"description"`
	Required      []string        `json:"required"`
	RequiredAnyOf [][]string      `json:"requiredAnyOf,omitempty"`
	InputSchema   json.RawMessage `json:"inputSchema"`
}

func runTools(args []string, stdout, stderr io.Writer, logger *slog.Logger) int {
	fs := flag.NewFlagSet("tools", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {}
	jsonOut := fs.Bool("json", false, "emite o catálogo como array JSON em vez de tabela")
	versaoCurta := fs.Bool("v", false, "mostra a versão e sai")
	versaoLonga := fs.Bool("version", false, "mostra a versão e sai")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, toolsUsageText)
			return 0
		}
		fmt.Fprint(stderr, toolsUsageText)
		return 1
	}
	if *versaoCurta || *versaoLonga {
		fmt.Fprintf(stdout, "rtc-mcp %s\n", version)
		return 0
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "rtc-mcp tools: argumento inesperado %q\n", fs.Arg(0))
		fmt.Fprint(stderr, toolsUsageText)
		return 1
	}

	registry, _ := buildRegistry(logger)
	defer registry.Close()
	infos := collectToolInfos(registry)

	if *jsonOut {
		body, err := json.MarshalIndent(infos, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "rtc-mcp tools: não foi possível serializar o catálogo: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(body))
		return 0
	}

	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NOME\tDESCRIÇÃO\tOBRIGATÓRIOS")
	for _, info := range infos {
		fmt.Fprintf(w, "%s\t%s\t%s\n", info.Name, info.Description, requiredDisplay(info))
	}
	if err := w.Flush(); err != nil {
		fmt.Fprintf(stderr, "rtc-mcp tools: não foi possível escrever a tabela: %v\n", err)
		return 1
	}
	return 0
}

// collectToolInfos monta o catálogo do registry ordenado por nome.
func collectToolInfos(registry *provider.Registry) []toolInfo {
	infos := []toolInfo{}
	if registry != nil {
		for _, p := range registry.Providers() {
			for _, tool := range p.Tools() {
				required, anyOf := requiredParams(tool.InputSchema)
				infos = append(infos, toolInfo{
					Name:          tool.Name,
					Provider:      p.ID(),
					Description:   shortDescription(tool.Description),
					Required:      required,
					RequiredAnyOf: anyOf,
					InputSchema:   tool.InputSchema,
				})
			}
		}
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].Name < infos[j].Name })
	return infos
}

// requiredDisplay resume os obrigatórios de uma tool para a tabela.
func requiredDisplay(info toolInfo) string {
	if len(info.Required) > 0 {
		return strings.Join(info.Required, ", ")
	}
	if len(info.RequiredAnyOf) > 0 {
		grupos := make([]string, 0, len(info.RequiredAnyOf))
		for _, grupo := range info.RequiredAnyOf {
			grupos = append(grupos, strings.Join(grupo, ","))
		}
		return strings.Join(grupos, "|")
	}
	return "—"
}

// shortDescription devolve a primeira frase da descrição da tool.
func shortDescription(description string) string {
	desc := strings.Join(strings.Fields(description), " ")
	if i := strings.Index(desc, ". "); i > 0 {
		return desc[:i]
	}
	return strings.TrimSuffix(desc, ".")
}

// schemaHead é o recorte de um inputSchema usado para extrair obrigatórios.
type schemaHead struct {
	Required []string     `json:"required"`
	AnyOf    []schemaHead `json:"anyOf"`
	OneOf    []schemaHead `json:"oneOf"`
}

func requiredParams(raw json.RawMessage) (required []string, anyOf [][]string) {
	required = []string{}
	if len(raw) == 0 {
		return required, nil
	}
	var head schemaHead
	if err := json.Unmarshal(raw, &head); err != nil {
		return required, nil
	}
	if head.Required != nil {
		required = head.Required
	}
	for _, grupo := range append(head.AnyOf, head.OneOf...) {
		if len(grupo.Required) > 0 {
			anyOf = append(anyOf, grupo.Required)
		}
	}
	return required, anyOf
}

// similarNames devolve até max candidatos parecidos com target, melhores
// primeiro: correspondência por contains/prefixo tem prioridade, depois a
// menor distância de Levenshtein dentro de um limiar proporcional.
func similarNames(target string, candidates []string, max int) []string {
	if strings.TrimSpace(target) == "" || len(candidates) == 0 || max <= 0 {
		return nil
	}
	alvo := strings.ToLower(strings.TrimSpace(target))
	limiar := len([]rune(alvo)) / 3
	if limiar < 2 {
		limiar = 2
	}

	type scored struct {
		name    string
		dist    int
		boosted bool
	}
	var lista []scored
	for _, cand := range candidates {
		nome := strings.ToLower(cand)
		boosted := strings.Contains(nome, alvo) || strings.Contains(alvo, nome) ||
			strings.HasPrefix(nome, alvo) || strings.HasPrefix(alvo, nome)
		dist := levenshtein(alvo, nome)
		if boosted || dist <= limiar {
			lista = append(lista, scored{name: cand, dist: dist, boosted: boosted})
		}
	}
	sort.Slice(lista, func(i, j int) bool {
		if lista[i].boosted != lista[j].boosted {
			return lista[i].boosted
		}
		if lista[i].dist != lista[j].dist {
			return lista[i].dist < lista[j].dist
		}
		return lista[i].name < lista[j].name
	})
	if len(lista) > max {
		lista = lista[:max]
	}
	nomes := make([]string, 0, len(lista))
	for _, item := range lista {
		nomes = append(nomes, item.name)
	}
	return nomes
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			custo := 1
			if ra[i-1] == rb[j-1] {
				custo = 0
			}
			curr[j] = min3(curr[j-1]+1, prev[j]+1, prev[j-1]+custo)
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}

func min3(a, b, c int) int {
	if a <= b && a <= c {
		return a
	}
	if b <= c {
		return b
	}
	return c
}
