package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/doctor"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	toolCalcular        = "rtc_calcular"
	toolObservabilidade = "rtc_calcular_observabilidade"
	toolExplicarErro    = "rtc_explicar_erro"
	toolBaseCalculo     = "rtc_base_calculo"
	toolXMLGerar        = "rtc_xml_gerar"
	toolXMLValidar      = "rtc_xml_validar"
	toolReferencia      = "rtc_referencia"
	toolDoctor          = "rtc_doctor"
)

type service struct {
	client *rtc.Client
	logger *slog.Logger
}

type toolArgs struct {
	Payload   json.RawMessage   `json:"payload"`
	Codigo    string            `json:"codigo"`
	Documento string            `json:"documento"`
	Tipo      string            `json:"tipo"`
	Subtipo   string            `json:"subtipo"`
	XML       string            `json:"xml"`
	Conjunto  string            `json:"conjunto"`
	Data      string            `json:"data"`
	Filtros   map[string]string `json:"filtros"`
}

// New monta o servidor MCP com as oito tools da spec.
func New(client *rtc.Client, logger *slog.Logger) *mcp.Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &service{client: client, logger: logger}

	server := mcp.NewServer(&mcp.Implementation{
		Name:        "rtc-mcp",
		Title:       "Calculadora de Tributos RTC (RFB)",
		Version:     "0.1.0",
		Description: "Cliente MCP da API oficial da Calculadora de Tributos da Receita Federal (LC 214/2025).",
		WebsiteURL:  "https://github.com/ReceitaFederal/calculadora-rtc-regime-regular",
	}, &mcp.ServerOptions{
		Instructions: "Use as tools rtc_* para consultar a API oficial da Calculadora de Tributos da RFB. " +
			"Toda resposta de cálculo traz um envelope com 'resultado' (repassado literalmente) e 'procedencia'. " +
			"Os valores tributários são strings do upstream; não arredonde nem converta.",
	})

	server.AddTool(&mcp.Tool{
		Name:        toolCalcular,
		Description: "Calcula CBS, IBS e Imposto Seletivo no regime geral (tudo-ou-nada). Endpoint oficial: POST /calculadora/regime-geral da Calculadora de Tributos da RFB.",
		InputSchema: json.RawMessage(schemaCalcular),
	}, s.handleCalcular)

	server.AddTool(&mcp.Tool{
		Name:        toolObservabilidade,
		Description: "Calcula CBS, IBS e IS com erro por item em HTTP 200. Endpoint oficial: POST /calculadora/observabilidade/regime-geral da Calculadora de Tributos da RFB.",
		InputSchema: json.RawMessage(schemaObservabilidade),
	}, s.handleObservabilidade)

	server.AddTool(&mcp.Tool{
		Name:        toolExplicarErro,
		Description: "Explica um código de erro catalogado, como REG-011. Endpoint oficial: GET /calculadora/observabilidade/erros?codigo= da Calculadora de Tributos da RFB.",
		InputSchema: json.RawMessage(schemaExplicarErro),
	}, s.handleExplicarErro)

	server.AddTool(&mcp.Tool{
		Name:        toolBaseCalculo,
		Description: "Calcula a base de cálculo unificada de NF-e/NFC-e ou NFS-e. Endpoint oficial: POST /calculadora/base-calculo/base-calculo-unificada ou POST /calculadora/base-calculo/base-calculo-unificada-nfse da Calculadora de Tributos da RFB.",
		InputSchema: json.RawMessage(schemaBaseCalculo),
	}, s.handleBaseCalculo)

	server.AddTool(&mcp.Tool{
		Name:        toolXMLGerar,
		Description: "Gera o XML a partir do resultado de cálculo. Endpoint oficial: POST /calculadora/xml/generate?tipo= da Calculadora de Tributos da RFB.",
		InputSchema: json.RawMessage(schemaXMLGerar),
	}, s.handleXMLGerar)

	server.AddTool(&mcp.Tool{
		Name:        toolXMLValidar,
		Description: "Valida um XML contra o XSD oficial. Endpoint oficial: POST /calculadora/xml/validate?tipo=&subtipo= da Calculadora de Tributos da RFB.",
		InputSchema: json.RawMessage(schemaXMLValidar),
	}, s.handleXMLValidar)

	server.AddTool(&mcp.Tool{
		Name:        toolReferencia,
		Description: "Consulta NCM, NBS, CST/cClassTrib, fundamentações legais e alíquotas. Endpoint oficial: GET /calculadora/dados-abertos/... da Calculadora de Tributos da RFB.",
		InputSchema: json.RawMessage(schemaReferencia),
	}, s.handleReferencia)

	server.AddTool(&mcp.Tool{
		Name:        toolDoctor,
		Description: "Diagnostica Java 25, banco Flyway e upstream acessível. Endpoint oficial: GET /calculadora/dados-abertos/versao da Calculadora de Tributos da RFB.",
		InputSchema: json.RawMessage(schemaDoctor),
	}, s.handleDoctor)

	return server
}

func (s *service) handleCalcular(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, err := decodeArgs(req.Params.Arguments)
	if err != nil {
		return s.errorResult(toolCalcular, err), nil
	}
	if err := validatePayload(args.Payload); err != nil {
		return s.errorResult(toolCalcular, err), nil
	}
	result, err := s.client.PostJSON(ctx, "/calculadora/regime-geral", args.Payload)
	if err != nil {
		return s.errorResult(toolCalcular, err), nil
	}
	return envelopeResult(result, s.client.BaseURL(), false), nil
}

func (s *service) handleObservabilidade(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, err := decodeArgs(req.Params.Arguments)
	if err != nil {
		return s.errorResult(toolObservabilidade, err), nil
	}
	if err := validatePayload(args.Payload); err != nil {
		return s.errorResult(toolObservabilidade, err), nil
	}
	result, err := s.client.PostJSON(ctx, "/calculadora/observabilidade/regime-geral", args.Payload)
	if err != nil {
		return s.errorResult(toolObservabilidade, err), nil
	}
	return envelopeResult(result, s.client.BaseURL(), false), nil
}

func (s *service) handleExplicarErro(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, err := decodeArgs(req.Params.Arguments)
	if err != nil {
		return s.errorResult(toolExplicarErro, err), nil
	}
	codigo := strings.TrimSpace(args.Codigo)
	if codigo == "" {
		return s.errorResult(toolExplicarErro, rtc.NewError(
			rtc.CodeEntradaInvalida,
			"campo 'codigo' obrigatório",
			"Informe um código de erro, por exemplo REG-011.",
		)), nil
	}

	endpoint := "/calculadora/observabilidade/erros?codigo=" + url.QueryEscape(codigo)
	result, err := s.client.GetJSON(ctx, endpoint)
	if err != nil {
		return s.errorResult(toolExplicarErro, err), nil
	}
	return envelopeResult(result, s.client.BaseURL(), false), nil
}

func (s *service) handleBaseCalculo(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, err := decodeArgs(req.Params.Arguments)
	if err != nil {
		return s.errorResult(toolBaseCalculo, err), nil
	}
	if err := validatePayload(args.Payload); err != nil {
		return s.errorResult(toolBaseCalculo, err), nil
	}

	documento := strings.ToLower(strings.TrimSpace(args.Documento))
	if documento == "" {
		documento = "nfe"
	}
	endpoint := ""
	switch documento {
	case "nfe":
		endpoint = "/calculadora/base-calculo/base-calculo-unificada"
	case "nfse":
		endpoint = "/calculadora/base-calculo/base-calculo-unificada-nfse"
	default:
		return s.errorResult(toolBaseCalculo, rtc.NewError(
			rtc.CodeEntradaInvalida,
			"documento inválido: "+documento,
			"Use documento='nfe' (NF-e/NFC-e) ou documento='nfse' (NFS-e).",
		)), nil
	}

	result, err := s.client.PostJSON(ctx, endpoint, args.Payload)
	if err != nil {
		return s.errorResult(toolBaseCalculo, err), nil
	}
	return envelopeResult(result, s.client.BaseURL(), false), nil
}

func (s *service) handleXMLGerar(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, err := decodeArgs(req.Params.Arguments)
	if err != nil {
		return s.errorResult(toolXMLGerar, err), nil
	}
	if err := validatePayload(args.Payload); err != nil {
		return s.errorResult(toolXMLGerar, err), nil
	}
	tipo := strings.TrimSpace(args.Tipo)
	if tipo == "" {
		return s.errorResult(toolXMLGerar, rtc.NewError(
			rtc.CodeEntradaInvalida,
			"campo 'tipo' obrigatório",
			"Informe o tipo do documento (nfe, nfce, cte, cte-simplificado, bpe ou nf3e).",
		)), nil
	}

	endpoint := "/calculadora/xml/generate?tipo=" + url.QueryEscape(tipo)
	result, err := s.client.PostRaw(ctx, endpoint, args.Payload, "application/json", "application/xml")
	if err != nil {
		return s.errorResult(toolXMLGerar, err), nil
	}
	return envelopeResult(result, s.client.BaseURL(), true), nil
}

func (s *service) handleXMLValidar(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, err := decodeArgs(req.Params.Arguments)
	if err != nil {
		return s.errorResult(toolXMLValidar, err), nil
	}
	tipo := strings.TrimSpace(args.Tipo)
	subtipo := strings.TrimSpace(args.Subtipo)
	xml := strings.TrimSpace(args.XML)
	if tipo == "" || subtipo == "" || xml == "" {
		return s.errorResult(toolXMLValidar, rtc.NewError(
			rtc.CodeEntradaInvalida,
			"campos 'tipo', 'subtipo' e 'xml' são obrigatórios",
			"Informe tipo (ex.: nfe), subtipo (grupo ou nota) e o XML completo.",
		)), nil
	}

	endpoint := "/calculadora/xml/validate?tipo=" + url.QueryEscape(tipo) + "&subtipo=" + url.QueryEscape(subtipo)
	result, err := s.client.PostRaw(ctx, endpoint, []byte(args.XML), "application/xml", "application/json")
	if err != nil {
		return s.errorResult(toolXMLValidar, err), nil
	}
	return envelopeResult(result, s.client.BaseURL(), false), nil
}

func (s *service) handleReferencia(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, err := decodeArgs(req.Params.Arguments)
	if err != nil {
		return s.errorResult(toolReferencia, err), nil
	}

	filtros := url.Values{}
	for chave, valor := range args.Filtros {
		if strings.TrimSpace(chave) != "" {
			filtros.Set(chave, valor)
		}
	}
	if args.Data != "" {
		filtros.Set("data", args.Data)
	}

	conjunto := strings.ToLower(strings.TrimSpace(args.Conjunto))
	path := ""
	switch conjunto {
	case "ncm":
		if filtros.Get("ncm") != "" {
			path = "ncm"
		} else {
			path = "ncm/vigentes"
		}
	case "nbs":
		if filtros.Get("nbs") != "" {
			path = "nbs"
		} else {
			path = "nbs/lista"
		}
	case "cst-cclasstrib":
		path = "situacoes-tributarias/cbs-ibs"
	case "fundamentacoes":
		path = "fundamentacoes-legais"
	case "aliquota-uniao":
		path = "aliquota-uniao"
	case "aliquota-uf":
		path = "aliquota-uf"
		if filtros.Get("codigoUf") == "" {
			return s.errorResult(toolReferencia, rtc.NewError(
				rtc.CodeEntradaInvalida,
				"conjunto aliquota-uf exige filtros.codigoUf",
				"Informe filtros: {\"codigoUf\":\"43\"}.",
			)), nil
		}
	case "aliquota-municipio":
		path = "aliquota-municipio"
		if filtros.Get("codigoMunicipio") == "" {
			return s.errorResult(toolReferencia, rtc.NewError(
				rtc.CodeEntradaInvalida,
				"conjunto aliquota-municipio exige filtros.codigoMunicipio",
				"Informe filtros: {\"codigoMunicipio\":\"4314902\"}.",
			)), nil
		}
	default:
		return s.errorResult(toolReferencia, rtc.NewError(
			rtc.CodeEntradaInvalida,
			"conjunto inválido: "+conjunto,
			"Use ncm, nbs, cst-cclasstrib, fundamentacoes, aliquota-uniao, aliquota-uf ou aliquota-municipio.",
		)), nil
	}

	if filtros.Get("data") == "" {
		filtros.Set("data", time.Now().UTC().Format("2006-01-02"))
	}

	endpoint := "/calculadora/dados-abertos/" + path + "?" + filtros.Encode()
	result, err := s.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return s.errorResult(toolReferencia, err), nil
	}
	return envelopeResult(result, s.client.BaseURL(), false), nil
}

func (s *service) handleDoctor(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	started := time.Now()
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	relatorio := doctor.Executar(ctx, s.client, dir)

	body, err := json.Marshal(relatorio)
	if err != nil {
		return s.errorResult(toolDoctor, rtc.NewError(
			rtc.CodeUpstreamUnavailable,
			"não foi possível montar o relatório: "+err.Error(),
			"Rode 'rtc-mcp doctor' no terminal.",
		)), nil
	}

	engine := relatorio.Engine
	if engine == "" {
		engine = rtc.EngineLabel("")
	}
	procedencia := rtc.Procedencia{
		Engine:        engine,
		Upstream:      s.client.BaseURL(),
		Endpoint:      "doctor",
		RequestSha256: sha256Hex("doctor"),
		ExecutadoEm:   started.UTC().Format(time.RFC3339),
		DuracaoMs:     time.Since(started).Milliseconds(),
		Cache:         false,
	}

	envelope := struct {
		Resultado   json.RawMessage `json:"resultado"`
		Procedencia rtc.Procedencia `json:"procedencia"`
	}{
		Resultado:   body,
		Procedencia: procedencia,
	}
	envelopeJSON, err := json.Marshal(envelope)
	if err != nil {
		return s.errorResult(toolDoctor, rtc.NewError(
			rtc.CodeUpstreamUnavailable,
			"não foi possível serializar o envelope: "+err.Error(),
			"Rode 'rtc-mcp doctor' no terminal.",
		)), nil
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(envelopeJSON)}},
	}, nil
}

func (s *service) errorResult(tool string, err error) *mcp.CallToolResult {
	rtcErr := rtc.AsError(err)
	s.logger.Warn("tool retornou erro", "tool", tool, "codigo", rtcErr.Codigo, "detalhe", rtcErr.Detalhe)

	body, marshalErr := json.Marshal(struct {
		Erro *rtc.Error `json:"erro"`
	}{Erro: rtcErr})
	if marshalErr != nil {
		body = []byte(`{"erro":{"codigo":"UPSTREAM_UNAVAILABLE","detalhe":"falha ao serializar erro"}}`)
	}
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
	}
}

func decodeArgs(raw json.RawMessage) (*toolArgs, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = json.RawMessage("{}")
	}
	var args toolArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, rtc.NewError(
			rtc.CodeEntradaInvalida,
			"argumentos inválidos: "+err.Error(),
			"Envie um objeto JSON conforme o inputSchema da tool.",
		)
	}
	return &args, nil
}

func validatePayload(payload json.RawMessage) error {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return rtc.NewError(
			rtc.CodeEntradaInvalida,
			"campo 'payload' obrigatório",
			"Informe a operação no campo 'payload' como objeto JSON.",
		)
	}
	if !json.Valid([]byte(trimmed)) {
		return rtc.NewError(
			rtc.CodeEntradaInvalida,
			"payload não é JSON válido",
			"Informe a operação no campo 'payload' como objeto JSON.",
		)
	}
	if !strings.HasPrefix(trimmed, "{") {
		return rtc.NewError(
			rtc.CodeEntradaInvalida,
			"payload deve ser um objeto JSON",
			"Informe a operação no campo 'payload' como objeto JSON.",
		)
	}
	return nil
}

func envelopeResult(result *rtc.Result, upstream string, text bool) *mcp.CallToolResult {
	resultado := json.RawMessage(result.Body)
	if text {
		quoted, err := json.Marshal(string(result.Body))
		if err != nil {
			return errorEnvelope(rtc.NewError(
				rtc.CodeUpstreamUnavailable,
				"não foi possível serializar o resultado textual: "+err.Error(),
				"Verifique o upstream (rtc-mcp doctor).",
			))
		}
		resultado = quoted
	}

	envelope := struct {
		Resultado   json.RawMessage `json:"resultado"`
		Procedencia rtc.Procedencia `json:"procedencia"`
	}{
		Resultado:   resultado,
		Procedencia: result.Provenance(upstream),
	}

	body, err := json.Marshal(envelope)
	if err != nil {
		return errorEnvelope(rtc.NewError(
			rtc.CodeUpstreamUnavailable,
			"não foi possível montar o envelope: "+err.Error(),
			"Verifique o upstream (rtc-mcp doctor).",
		))
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
	}
}

func errorEnvelope(err error) *mcp.CallToolResult {
	body, _ := json.Marshal(struct {
		Erro *rtc.Error `json:"erro"`
	}{Erro: rtc.AsError(err)})
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
