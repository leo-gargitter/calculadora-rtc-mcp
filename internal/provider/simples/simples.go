// Package simples expõe a Calculadora de Tributos do Simples Nacional como um
// provedor do host MCP.
package simples

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

const (
	id    = "simples"
	title = "Calculadora RTC — Simples Nacional"

	toolCalcularObservabilidade = "simples_calcular_observabilidade"
	toolCalcularNaoAssistido    = "simples_calcular_nao_assistido"
	toolExplicarErro            = "simples_explicar_erro"
	toolAtividades              = "simples_atividades"
	toolAtividade               = "simples_atividade"
	toolVersao                  = "simples_versao"
)

// Provider agrega o cliente HTTP e as seis tools do Simples Nacional.
type Provider struct {
	client *rtcclient.Client
	logger *slog.Logger
}

// New cria o provedor do Simples Nacional a partir da configuração SIMPLES_*.
func New(cfg Config, logger *slog.Logger) *Provider {
	if logger == nil {
		logger = slog.Default()
	}
	return &Provider{
		client: rtcclient.NewClient(rtcclient.Config{
			BaseURL:  cfg.BaseURL,
			Timeout:  cfg.Timeout,
			CacheTTL: 0,
		}),
		logger: logger,
	}
}

func (p *Provider) ID() string { return id }

func (p *Provider) Title() string { return title }

func (p *Provider) BaseURL() string { return p.client.BaseURL() }

func (p *Provider) Configured() bool { return true }

// EngineLabel monta o rótulo do motor oficial do Simples Nacional.
func EngineLabel(appVersion string) string {
	if appVersion == "" {
		return "calculadora-rtc-simples-nacional (versão desconhecida)"
	}
	return "calculadora-rtc-simples-nacional " + appVersion
}

func (p *Provider) Tools() []provider.Tool {
	return []provider.Tool{
		{
			Name:        toolCalcularObservabilidade,
			Description: "Calcula IBS e CBS do Simples Nacional com estado por item em HTTP 200. Endpoint oficial: POST /calculadora/observabilidade/simples-nacional da Calculadora de Tributos do Simples Nacional.",
			InputSchema: json.RawMessage(schemaCalcularObservabilidade),
			Handler:     p.handleCalcularObservabilidade,
		},
		{
			Name:        toolCalcularNaoAssistido,
			Description: "Calcula IBS e CBS do Simples Nacional sem assistência de alíquota, usando aliquotasEfetivas do contribuinte. Endpoint oficial: POST /calculadora/observabilidade/simples-nacional/nao-assistido da Calculadora de Tributos do Simples Nacional.",
			InputSchema: json.RawMessage(schemaCalcularNaoAssistido),
			Handler:     p.handleCalcularNaoAssistido,
		},
		{
			Name:        toolExplicarErro,
			Description: "Explica um código de erro VSN- do Simples Nacional. Endpoint oficial: GET /calculadora/observabilidade/simples-nacional/erros?codigo= da Calculadora de Tributos do Simples Nacional.",
			InputSchema: json.RawMessage(schemaExplicarErro),
			Handler:     p.handleExplicarErro,
		},
		{
			Name:        toolAtividades,
			Description: "Lista as atividades do Simples Nacional vigentes na data. Endpoint oficial: GET /calculadora/simples-nacional/atividades?data= da Calculadora de Tributos do Simples Nacional.",
			InputSchema: json.RawMessage(schemaAtividades),
			Handler:     p.handleAtividades,
		},
		{
			Name:        toolAtividade,
			Description: "Consulta uma atividade do Simples Nacional pelo código cAtivSN. Endpoint oficial: GET /calculadora/simples-nacional/atividades/{codigo}?data= da Calculadora de Tributos do Simples Nacional.",
			InputSchema: json.RawMessage(schemaAtividade),
			Handler:     p.handleAtividade,
		},
		{
			Name:        toolVersao,
			Description: "Informa a versão do motor e da base do Simples Nacional. Endpoint oficial: GET /versao da Calculadora de Tributos do Simples Nacional.",
			InputSchema: json.RawMessage(schemaVersao),
			Handler:     p.handleVersao,
		},
	}
}

func (p *Provider) Check(ctx context.Context) []provider.Check {
	checks := []provider.Check{{
		Nome:    "base-url",
		OK:      true,
		Detalhe: p.client.BaseURL(),
	}}

	result, err := p.client.GetJSON(ctx, "/versao")
	if err != nil {
		checks = append(checks, provider.Check{
			Nome:     "upstream",
			Detalhe:  fmt.Sprintf("%s não respondeu: %v", p.client.BaseURL(), err),
			Faltando: "suba a Calculadora do Simples Nacional na porta 8082 e aponte SIMPLES_API_URL para a base da API (default http://127.0.0.1:8082/api); antes do migrate, copie a pasta flyway/ do repositório do regime regular",
		})
		return checks
	}

	var versao struct {
		VersaoApp  string `json:"versaoApp"`
		VersaoDb   string `json:"versaoDb"`
		ArquivoDb  string `json:"arquivoDb"`
		Ambiente   string `json:"ambiente"`
		DataVersao string `json:"dataVersaoDb"`
	}
	_ = json.Unmarshal(result.Body, &versao)

	appVersion := result.AppVersion
	if appVersion == "" {
		appVersion = versao.VersaoApp
	}
	dbVersion := result.DBVersion
	if dbVersion == "" {
		dbVersion = versao.VersaoDb
	}

	engine := EngineLabel(appVersion)
	detalhe := fmt.Sprintf("alcançável em %s (%s)", p.client.BaseURL(), engine)
	if versao.Ambiente != "" {
		detalhe += ", ambiente " + versao.Ambiente
	}
	checks = append(checks, provider.Check{
		Nome:    "upstream",
		OK:      true,
		Detalhe: detalhe,
	})

	if dbVersion == "" {
		checks = append(checks, provider.Check{
			Nome:     "banco",
			Detalhe:  "versão do banco não informada pelo motor",
			Faltando: "copie a pasta flyway/ do repositório do regime regular e rode ./mvnw flyway:migrate -Dflyway.configFiles=./flyway/flyway-pro.conf no repositório do Simples",
		})
	} else {
		detalheBanco := "versão " + dbVersion
		if versao.ArquivoDb != "" {
			detalheBanco += " (" + versao.ArquivoDb + ")"
		}
		if versao.DataVersao != "" {
			detalheBanco += ", " + versao.DataVersao
		}
		checks = append(checks, provider.Check{
			Nome:    "banco",
			OK:      true,
			Detalhe: detalheBanco,
		})
	}
	return checks
}

type toolArgs struct {
	Payload    json.RawMessage `json:"payload"`
	Codigo     string          `json:"codigo"`
	Data       string          `json:"data"`
	Anexos     []string        `json:"anexos"`
	TpDoc      string          `json:"tpDoc"`
	CClassTrib string          `json:"cClassTrib"`
}

func decodeArgs(raw json.RawMessage) (*toolArgs, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = json.RawMessage("{}")
	}
	var args toolArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"argumentos inválidos: "+err.Error(),
			"Envie um objeto JSON conforme o inputSchema da tool.",
		)
	}
	return &args, nil
}

func validatePayload(payload json.RawMessage) error {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'payload' obrigatório",
			"Informe a operação no campo 'payload' como objeto JSON.",
		)
	}
	if !json.Valid([]byte(trimmed)) {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"payload não é JSON válido",
			"Informe a operação no campo 'payload' como objeto JSON.",
		)
	}
	if !strings.HasPrefix(trimmed, "{") {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"payload deve ser um objeto JSON",
			"Informe a operação no campo 'payload' como objeto JSON.",
		)
	}
	return nil
}

func (p *Provider) handleCalcularObservabilidade(ctx context.Context, raw json.RawMessage) (any, error) {
	payload, err := extractPayload(raw)
	if err != nil {
		return nil, err
	}
	result, err := p.client.PostJSON(ctx, "/calculadora/observabilidade/simples-nacional", payload)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL())
}

func (p *Provider) handleCalcularNaoAssistido(ctx context.Context, raw json.RawMessage) (any, error) {
	payload, err := extractPayload(raw)
	if err != nil {
		return nil, err
	}
	result, err := p.client.PostJSON(ctx, "/calculadora/observabilidade/simples-nacional/nao-assistido", payload)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL())
}

// extractPayload aceita tanto o envelope {"payload": {...}} usado pelas tools
// rtc_* quanto a operação no nível raiz (formato do OperacaoSimplesInput).
func extractPayload(raw json.RawMessage) (json.RawMessage, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(args.Payload)) != "" {
		if err := validatePayload(args.Payload); err != nil {
			return nil, err
		}
		return args.Payload, nil
	}
	if err := validatePayload(raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func (p *Provider) handleExplicarErro(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	codigo := strings.TrimSpace(args.Codigo)
	if codigo == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'codigo' obrigatório",
			"Informe um código de erro, por exemplo VSN-001.",
		)
	}
	result, err := p.client.GetJSON(ctx, "/calculadora/observabilidade/simples-nacional/erros?codigo="+url.QueryEscape(codigo))
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL())
}

func (p *Provider) handleAtividades(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	data := strings.TrimSpace(args.Data)
	if data == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'data' obrigatório",
			"Informe a data de referência no formato YYYY-MM-DD.",
		)
	}

	filtros := url.Values{}
	filtros.Set("data", data)
	if len(args.Anexos) > 0 {
		filtros.Set("anexos", strings.Join(args.Anexos, ","))
	}
	if tpDoc := strings.TrimSpace(args.TpDoc); tpDoc != "" {
		filtros.Set("tpDoc", tpDoc)
	}
	if cClassTrib := strings.TrimSpace(args.CClassTrib); cClassTrib != "" {
		filtros.Set("cClassTrib", cClassTrib)
	}

	result, err := p.client.GetJSON(ctx, "/calculadora/simples-nacional/atividades?"+filtros.Encode())
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL())
}

func (p *Provider) handleAtividade(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	codigo := strings.TrimSpace(args.Codigo)
	data := strings.TrimSpace(args.Data)
	if codigo == "" || data == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campos 'codigo' e 'data' são obrigatórios",
			"Informe o cAtivSN (ex.: 09) e a data de referência (YYYY-MM-DD).",
		)
	}

	filtros := url.Values{}
	filtros.Set("data", data)
	if tpDoc := strings.TrimSpace(args.TpDoc); tpDoc != "" {
		filtros.Set("tpDoc", tpDoc)
	}
	if cClassTrib := strings.TrimSpace(args.CClassTrib); cClassTrib != "" {
		filtros.Set("cClassTrib", cClassTrib)
	}

	endpoint := "/calculadora/simples-nacional/atividades/" + url.PathEscape(codigo) + "?" + filtros.Encode()
	result, err := p.client.GetJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL())
}

func (p *Provider) handleVersao(ctx context.Context, _ json.RawMessage) (any, error) {
	result, err := p.client.GetJSON(ctx, "/versao")
	if err != nil {
		return nil, err
	}
	if result.AppVersion == "" {
		var versao struct {
			VersaoApp string `json:"versaoApp"`
		}
		if json.Unmarshal(result.Body, &versao) == nil {
			result.AppVersion = versao.VersaoApp
		}
	}
	return envelopeResult(result, p.client.BaseURL())
}

type envelope struct {
	Resultado   json.RawMessage       `json:"resultado"`
	Procedencia rtcclient.Procedencia `json:"procedencia"`
}

func envelopeResult(result *rtcclient.Result, upstream string) (any, error) {
	return envelope{
		Resultado:   json.RawMessage(result.Body),
		Procedencia: result.ProvenanceWithEngine(upstream, EngineLabel(result.AppVersion)),
	}, nil
}
