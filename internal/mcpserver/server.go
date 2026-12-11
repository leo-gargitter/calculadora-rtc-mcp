package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type service struct {
	registry *provider.Registry
	logger   *slog.Logger
}

// New monta o servidor MCP a partir do catálogo de provedores registrados.
// version vira o serverInfo.version anunciado no handshake MCP.
func New(registry *provider.Registry, logger *slog.Logger, version string) *mcp.Server {
	if logger == nil {
		logger = slog.Default()
	}
	if version == "" {
		version = "dev"
	}
	s := &service{registry: registry, logger: logger}

	server := mcp.NewServer(&mcp.Implementation{
		Name:        "rtc-mcp",
		Title:       "Calculadora de Tributos RTC (RFB)",
		Version:     version,
		Description: "Host MCP das APIs oficiais da Calculadora de Tributos da Receita Federal (LC 214/2025).",
		WebsiteURL:  "https://github.com/ReceitaFederal/calculadora-rtc-regime-regular",
	}, &mcp.ServerOptions{
		Instructions: "Use as tools rtc_* para a Calculadora do regime regular e as tools simples_* para a Calculadora do Simples Nacional. " +
			"Toda resposta de cálculo traz um envelope com 'resultado' (repassado literalmente) e 'procedencia'. " +
			"Os valores tributários são strings do upstream; não arredonde nem converta.",
	})

	if registry == nil {
		return server
	}

	for _, p := range registry.Providers() {
		providerAtual := p
		for _, tool := range providerAtual.Tools() {
			toolAtual := tool
			server.AddTool(&mcp.Tool{
				Name:        toolAtual.Name,
				Description: toolAtual.Description,
				InputSchema: toolAtual.InputSchema,
			}, s.wrap(providerAtual, toolAtual))
		}
	}

	return server
}

func (s *service) wrap(p provider.Provider, tool provider.Tool) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !p.Configured() {
			envs := provider.MissingEnvNames(p)
			return s.errorResult(tool.Name, rtc.NewError(
				rtc.CodeUpstreamNaoConfigurado,
				"provedor '"+p.ID()+"' não configurado",
				"defina "+strings.Join(envs, ", ")+" para habilitar as tools "+p.ID()+"_*",
			)), nil
		}

		args := req.Params.Arguments
		if len(bytes.TrimSpace(args)) == 0 {
			args = json.RawMessage("{}")
		}

		result, err := tool.Handler(ctx, args)
		if err != nil {
			return s.errorResult(tool.Name, err), nil
		}

		body, err := json.Marshal(result)
		if err != nil {
			return s.errorResult(tool.Name, rtc.NewError(
				rtc.CodeUpstreamUnavailable,
				"não foi possível serializar o resultado: "+err.Error(),
				"Verifique se o upstream responde no endereço configurado.",
			)), nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
		}, nil
	}
}

func (s *service) errorResult(tool string, err error) *mcp.CallToolResult {
	rtcErr := rtc.AsError(err)
	s.logger.Warn("tool retornou erro", "tool", tool, "codigo", rtcErr.Codigo, "detalhe", rtcErr.Detalhe)

	type procedenciado interface {
		Procedencia() rtc.Procedencia
	}
	var comProcedencia procedenciado
	var procedencia *rtc.Procedencia
	if errors.As(err, &comProcedencia) {
		proc := comProcedencia.Procedencia()
		procedencia = &proc
	}

	body, marshalErr := json.Marshal(struct {
		Erro        *rtc.Error       `json:"erro"`
		Procedencia *rtc.Procedencia `json:"procedencia,omitempty"`
	}{Erro: rtcErr, Procedencia: procedencia})
	if marshalErr != nil {
		body = []byte(`{"erro":{"codigo":"UPSTREAM_UNAVAILABLE","detalhe":"falha ao serializar erro"}}`)
	}
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
	}
}
