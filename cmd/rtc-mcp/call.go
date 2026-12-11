package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

const callUsageText = `Uso: rtc-mcp call <tool> --json '{...}' [--api-url URL] [-h|--help]

Executa uma tool do catálogo sem sessão MCP e imprime no stdout o JSON
literal da resposta (o mesmo texto que o servidor MCP devolveria). Em erro
imprime o envelope {"erro":{"codigo":...,"detalhe":...}} no stdout e sai
com código 1; em sucesso sai com 0. Logs e erros de uso vão para stderr.

Flags:
  --json '{...}'     Argumentos da tool como objeto JSON (obrigatório).
                     Aceita também --json=@arquivo e --json=- (lê da stdin).
                     Como atalho, um segundo posicional é aceito como JSON.
  --api-url URL      URL base do upstream para esta chamada; sobrepõe
                     RTC_API_URL (tools rtc_*) e SIMPLES_API_URL (tools
                     simples_*) só neste processo. Tools de catálogo local
                     não usam a rede e ignoram a flag.
  -h, --help         Esta ajuda
  -v, --version      Versão do binário

Exemplos:
  rtc-mcp call rtc_buscar --json '{"dominio":"ncm","termo":"2203"}'
  rtc-mcp call rtc_schema_operacao --json '{"perfil":"regime-geral"}'
  rtc-mcp call rtc_calcular --json @operacao.json --api-url http://127.0.0.1:8080/api

Rode 'rtc-mcp tools' para ver o catálogo completo.
`

// runCall executa uma tool do registry em processo, sem transporte MCP.
// O contrato de saída é o do servidor: sucesso → JSON literal da resposta
// no stdout, exit 0; erro da tool → envelope {"erro":{...}} no stdout,
// exit 1. Erros de uso seguem a mesma regra quando dá para montar o
// envelope (tool inexistente, JSON inválido, flag sem valor); flag
// desconhecida é erro de uso clássico em stderr.
func runCall(args []string, stdin io.ReadCloser, stdout, stderr io.Writer, logger *slog.Logger) int {
	toolName, jsonArg, apiURL, seenJSON, _, code, done := parseCallArgs(args, stdout, stderr)
	if done {
		return code
	}

	if toolName == "" {
		return entradaInvalidaEnvelope(stdout,
			"nome da tool obrigatório",
			"Uso: rtc-mcp call <tool> --json '{...}' — rode 'rtc-mcp tools' para ver o catálogo.")
	}
	if !seenJSON || strings.TrimSpace(jsonArg) == "" {
		return entradaInvalidaEnvelope(stdout,
			"flag --json obrigatória",
			"Informe os argumentos como objeto JSON, ex.: rtc-mcp call rtc_buscar --json '{\"dominio\":\"ncm\",\"termo\":\"2203\"}'.")
	}

	argsJSON, err := resolveJSONArg(jsonArg, stdin)
	if err != nil {
		return entradaInvalidaEnvelope(stdout, err.Error(),
			"Uso: --json '{...}', --json=@arquivo.json ou --json=- (stdin).")
	}
	trimmed := strings.TrimSpace(argsJSON)
	if !json.Valid([]byte(trimmed)) || !strings.HasPrefix(trimmed, "{") {
		return entradaInvalidaEnvelope(stdout,
			"--json deve ser um objeto JSON válido",
			"Exemplo: --json '{\"dominio\":\"ncm\",\"termo\":\"2203\"}'. Rode 'rtc-mcp tools --json' para ver o inputSchema de cada tool.")
	}

	apiURL = strings.TrimSpace(apiURL)
	if apiURL != "" {
		if err := validateAPIURL(apiURL); err != nil {
			return entradaInvalidaEnvelope(stdout, err.Error(),
				"Informe --api-url com a URL base completa, ex.: --api-url http://127.0.0.1:8080/api.")
		}
	}

	registry, _ := buildRegistryComAPIURL(logger, apiURL)
	defer registry.Close()
	prov, tool, ok := registry.FindTool(toolName)
	if !ok {
		sugestoes := similarNames(toolName, toolNames(registry), 3)
		detalhe := fmt.Sprintf("tool %q não existe", toolName)
		sugestao := "Rode 'rtc-mcp tools' para ver o catálogo completo."
		if len(sugestoes) > 0 {
			detalhe += fmt.Sprintf("; tools parecidas: %s", strings.Join(sugestoes, ", "))
			sugestao = fmt.Sprintf("Você quis dizer: %s? Rode 'rtc-mcp tools' para ver o catálogo completo.", strings.Join(sugestoes, ", "))
		}
		printErr := &rtcclient.Error{
			Codigo:   rtcclient.CodeEntradaInvalida,
			Detalhe:  detalhe,
			Acao:     "Confira o nome da tool no catálogo.",
			Sugestao: sugestao,
		}
		return printErrorEnvelope(stdout, printErr)
	}

	if !prov.Configured() {
		envs := provider.MissingEnvNames(prov)
		return printErrorEnvelope(stdout, rtcclient.NewError(
			rtcclient.CodeUpstreamNaoConfigurado,
			"provedor '"+prov.ID()+"' não configurado",
			"defina "+strings.Join(envs, ", ")+" para habilitar as tools "+prov.ID()+"_*",
		))
	}

	result, err := tool.Handler(context.Background(), json.RawMessage(trimmed))
	if err != nil {
		return printErrorEnvelope(stdout, rtcclient.AsError(err))
	}
	body, err := json.Marshal(result)
	if err != nil {
		return printErrorEnvelope(stdout, rtcclient.NewError(
			rtcclient.CodeUpstreamUnavailable,
			"não foi possível serializar o resultado: "+err.Error(),
			"Verifique se o upstream responde no endereço configurado.",
		))
	}
	fmt.Fprintln(stdout, string(body))
	return 0
}

// parseCallArgs faz o parse manual de `call` porque a ordem canônica da
// especificação é `call <tool> --json '{...}'` — o pacote flag pararia no
// primeiro posicional (<tool>) e nunca veria as flags seguintes. Aqui as
// flags são aceitas antes ou depois do nome da tool.
func parseCallArgs(args []string, stdout, stderr io.Writer) (toolName, jsonArg, apiURL string, seenJSON bool, positionals []string, code int, done bool) {
	for i := 0; i < len(args); i++ {
		tok := args[i]
		switch {
		case tok == "--":
			positionals = append(positionals, args[i+1:]...)
			i = len(args)
		case tok == "-h" || tok == "--help" || tok == "-help":
			fmt.Fprint(stdout, callUsageText)
			return "", "", "", false, nil, 0, true
		case tok == "-v" || tok == "--version" || tok == "-version":
			fmt.Fprintf(stdout, "rtc-mcp %s\n", version)
			return "", "", "", false, nil, 0, true
		case tok == "--json" || tok == "-json":
			if i+1 >= len(args) {
				return "", "", "", false, nil, entradaInvalidaEnvelope(stdout,
					"--json exige um valor", "Uso: rtc-mcp call <tool> --json '{...}'."), true
			}
			i++
			jsonArg, seenJSON = args[i], true
		case strings.HasPrefix(tok, "--json="):
			jsonArg, seenJSON = strings.TrimPrefix(tok, "--json="), true
		case strings.HasPrefix(tok, "-json="):
			jsonArg, seenJSON = strings.TrimPrefix(tok, "-json="), true
		case tok == "--api-url" || tok == "-api-url":
			if i+1 >= len(args) {
				return "", "", "", false, nil, entradaInvalidaEnvelope(stdout,
					"--api-url exige um valor", "Uso: --api-url http://127.0.0.1:8080/api."), true
			}
			i++
			apiURL = args[i]
		case strings.HasPrefix(tok, "--api-url="):
			apiURL = strings.TrimPrefix(tok, "--api-url=")
		case strings.HasPrefix(tok, "-api-url="):
			apiURL = strings.TrimPrefix(tok, "-api-url=")
		case strings.HasPrefix(tok, "-") && tok != "-":
			fmt.Fprintf(stderr, "rtc-mcp call: flag desconhecida %q\n", tok)
			fmt.Fprint(stderr, callUsageText)
			return "", "", "", false, nil, 1, true
		default:
			positionals = append(positionals, tok)
		}
	}

	if len(positionals) > 0 {
		toolName = positionals[0]
	}
	// Sem --json, o segundo posicional é o JSON (fallback). Com --json,
	// só a tool pode ser posicional. Além disso é argumento inesperado.
	limitePosicionais := 1
	if !seenJSON && len(positionals) > 1 {
		jsonArg, seenJSON = positionals[1], true
		limitePosicionais = 2
	}
	if len(positionals) > limitePosicionais {
		return "", "", "", false, nil, entradaInvalidaEnvelope(stdout,
			fmt.Sprintf("argumento inesperado %q", positionals[limitePosicionais]),
			"Uso: rtc-mcp call <tool> --json '{...}' [--api-url URL]."), true
	}
	return toolName, jsonArg, apiURL, seenJSON, positionals, 0, false
}

func printErrorEnvelope(stdout io.Writer, err *rtcclient.Error) int {
	body, marshalErr := json.Marshal(struct {
		Erro *rtcclient.Error `json:"erro"`
	}{Erro: err})
	if marshalErr != nil {
		body = []byte(`{"erro":{"codigo":"UPSTREAM_UNAVAILABLE","detalhe":"falha ao serializar erro"}}`)
	}
	fmt.Fprintln(stdout, string(body))
	return 1
}

func entradaInvalidaEnvelope(stdout io.Writer, detalhe, acao string) int {
	return printErrorEnvelope(stdout, rtcclient.NewError(rtcclient.CodeEntradaInvalida, detalhe, acao))
}

// resolveJSONArg resolve as formas de --json: literal, @arquivo ou - (stdin).
func resolveJSONArg(valor string, stdin io.Reader) (string, error) {
	if valor == "-" {
		body, err := io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("não foi possível ler os argumentos da stdin: %w", err)
		}
		return string(body), nil
	}
	if strings.HasPrefix(valor, "@") {
		path := strings.TrimSpace(valor[1:])
		if path == "" {
			return "", fmt.Errorf("--json=@ exige o caminho do arquivo após o @")
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("não foi possível ler o arquivo de argumentos %q: %w", path, err)
		}
		return string(body), nil
	}
	return valor, nil
}

func toolNames(registry *provider.Registry) []string {
	nomes := []string{}
	for _, tool := range registry.Tools() {
		nomes = append(nomes, tool.Name)
	}
	return nomes
}

func validateAPIURL(apiURL string) error {
	u, err := url.Parse(apiURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("URL inválida %q (use http://host[:porta]/api)", apiURL)
	}
	return nil
}
