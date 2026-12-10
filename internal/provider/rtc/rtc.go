// Package rtc expõe a Calculadora de Tributos da RFB no regime regular como
// um provedor do host MCP.
package rtc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/doctor"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

const (
	id    = "rtc"
	title = "Calculadora RTC — regime regular"

	toolCalcular        = "rtc_calcular"
	toolObservabilidade = "rtc_calcular_observabilidade"
	toolExplicarErro    = "rtc_explicar_erro"
	toolBaseCalculo     = "rtc_base_calculo"
	toolXMLGerar        = "rtc_xml_gerar"
	toolXMLValidar      = "rtc_xml_validar"
	toolReferencia      = "rtc_referencia"
	toolDoctor          = "rtc_doctor"
)

// Provider agrega o cliente HTTP e as oito tools do regime regular.
type Provider struct {
	client    *rtcclient.Client
	logger    *slog.Logger
	providers func() []provider.Provider
}

// New cria o provedor do regime regular a partir da configuração RTC_*.
func New(cfg rtcclient.Config, logger *slog.Logger) *Provider {
	if logger == nil {
		logger = slog.Default()
	}
	return &Provider{
		client: rtcclient.NewClient(cfg),
		logger: logger,
	}
}

// SetProviders permite ao rtc_doctor enxergar todos os provedores do host.
func (p *Provider) SetProviders(f func() []provider.Provider) {
	p.providers = f
}

func (p *Provider) ID() string { return id }

func (p *Provider) Title() string { return title }

func (p *Provider) BaseURL() string { return p.client.BaseURL() }

func (p *Provider) Configured() bool { return true }

func (p *Provider) Tools() []provider.Tool {
	return []provider.Tool{
		{
			Name:        toolCalcular,
			Description: "Calcula CBS, IBS e Imposto Seletivo no regime geral (tudo-ou-nada). Endpoint oficial: POST /calculadora/regime-geral da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaCalcular),
			Handler:     p.handleCalcular,
		},
		{
			Name:        toolObservabilidade,
			Description: "Calcula CBS, IBS e IS com erro por item em HTTP 200. Endpoint oficial: POST /calculadora/observabilidade/regime-geral da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaObservabilidade),
			Handler:     p.handleObservabilidade,
		},
		{
			Name:        toolExplicarErro,
			Description: "Explica um código de erro catalogado, como REG-011. Endpoint oficial: GET /calculadora/observabilidade/erros?codigo= da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaExplicarErro),
			Handler:     p.handleExplicarErro,
		},
		{
			Name:        toolBaseCalculo,
			Description: "Calcula a base de cálculo unificada de NF-e/NFC-e ou NFS-e. Endpoint oficial: POST /calculadora/base-calculo/base-calculo-unificada ou POST /calculadora/base-calculo/base-calculo-unificada-nfse da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaBaseCalculo),
			Handler:     p.handleBaseCalculo,
		},
		{
			Name:        toolXMLGerar,
			Description: "Gera o XML a partir do resultado de cálculo. Endpoint oficial: POST /calculadora/xml/generate?tipo= da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaXMLGerar),
			Handler:     p.handleXMLGerar,
		},
		{
			Name:        toolXMLValidar,
			Description: "Valida um XML contra o XSD oficial. Endpoint oficial: POST /calculadora/xml/validate?tipo=&subtipo= da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaXMLValidar),
			Handler:     p.handleXMLValidar,
		},
		{
			Name:        toolReferencia,
			Description: "Consulta NCM, NBS, CST/cClassTrib, fundamentações legais e alíquotas. Endpoint oficial: GET /calculadora/dados-abertos/... da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaReferencia),
			Handler:     p.handleReferencia,
		},
	}
}

func (p *Provider) Check(ctx context.Context) []provider.Check {
	checks := []provider.Check{{
		Nome:    "base-url",
		OK:      true,
		Detalhe: p.client.BaseURL(),
	}}

	result, err := p.client.GetJSON(ctx, "/calculadora/dados-abertos/versao")
	if err != nil {
		checks = append(checks, provider.Check{
			Nome:     "upstream",
			Detalhe:  fmt.Sprintf("%s não respondeu: %v", p.client.BaseURL(), err),
			Faltando: "suba a Calculadora oficial do regime regular e aponte RTC_API_URL para a base da API (default http://127.0.0.1:8080/api)",
		})
		return checks
	}

	appVersion, dbVersion := result.AppVersion, result.DBVersion
	if appVersion == "" || dbVersion == "" {
		var versao struct {
			VersaoApp string `json:"versaoApp"`
			VersaoDb  string `json:"versaoDb"`
		}
		if json.Unmarshal(result.Body, &versao) == nil {
			if appVersion == "" {
				appVersion = versao.VersaoApp
			}
			if dbVersion == "" {
				dbVersion = versao.VersaoDb
			}
		}
	}

	engine := rtcclient.EngineLabel(appVersion)
	checks = append(checks, provider.Check{
		Nome:    "upstream",
		OK:      true,
		Detalhe: fmt.Sprintf("alcançável em %s (%s)", p.client.BaseURL(), engine),
	})
	if dbVersion == "" {
		checks = append(checks, provider.Check{
			Nome:     "banco",
			Detalhe:  "versão do banco não informada pelo motor",
			Faltando: "rode ./mvnw flyway:migrate -Dflyway.configFiles=./flyway/flyway-pro.conf na raiz da Calculadora oficial",
		})
	} else {
		checks = append(checks, provider.Check{
			Nome:    "banco",
			OK:      true,
			Detalhe: "versão " + dbVersion,
		})
	}
	return checks
}

func (p *Provider) handleCalcular(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	if err := validatePayload(args.Payload); err != nil {
		return nil, err
	}
	result, err := p.client.PostJSON(ctx, "/calculadora/regime-geral", args.Payload)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleObservabilidade(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	if err := validatePayload(args.Payload); err != nil {
		return nil, err
	}
	result, err := p.client.PostJSON(ctx, "/calculadora/observabilidade/regime-geral", args.Payload)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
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
			"Informe um código de erro, por exemplo REG-011.",
		)
	}

	endpoint := "/calculadora/observabilidade/erros?codigo=" + url.QueryEscape(codigo)
	result, err := p.client.GetJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleBaseCalculo(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	if err := validatePayload(args.Payload); err != nil {
		return nil, err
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
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"documento inválido: "+documento,
			"Use documento='nfe' (NF-e/NFC-e) ou documento='nfse' (NFS-e).",
		)
	}

	result, err := p.client.PostJSON(ctx, endpoint, args.Payload)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleXMLGerar(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	if err := validatePayload(args.Payload); err != nil {
		return nil, err
	}
	tipo := strings.TrimSpace(args.Tipo)
	if tipo == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'tipo' obrigatório",
			"Informe o tipo do documento (nfe, nfce, cte, cte-simplificado, bpe ou nf3e).",
		)
	}

	endpoint := "/calculadora/xml/generate?tipo=" + url.QueryEscape(tipo)
	result, err := p.client.PostRaw(ctx, endpoint, args.Payload, "application/json", "application/xml")
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), true)
}

func (p *Provider) handleXMLValidar(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	tipo := strings.TrimSpace(args.Tipo)
	subtipo := strings.TrimSpace(args.Subtipo)
	xml := strings.TrimSpace(args.XML)
	if tipo == "" || subtipo == "" || xml == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campos 'tipo', 'subtipo' e 'xml' são obrigatórios",
			"Informe tipo (ex.: nfe), subtipo (grupo ou nota) e o XML completo.",
		)
	}

	endpoint := "/calculadora/xml/validate?tipo=" + url.QueryEscape(tipo) + "&subtipo=" + url.QueryEscape(subtipo)
	result, err := p.client.PostRaw(ctx, endpoint, []byte(args.XML), "application/xml", "application/json")
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleReferencia(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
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
			return nil, rtcclient.NewError(
				rtcclient.CodeEntradaInvalida,
				"conjunto aliquota-uf exige filtros.codigoUf",
				"Informe filtros: {\"codigoUf\":\"43\"}.",
			)
		}
	case "aliquota-municipio":
		path = "aliquota-municipio"
		if filtros.Get("codigoMunicipio") == "" {
			return nil, rtcclient.NewError(
				rtcclient.CodeEntradaInvalida,
				"conjunto aliquota-municipio exige filtros.codigoMunicipio",
				"Informe filtros: {\"codigoMunicipio\":\"4314902\"}.",
			)
		}
	default:
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"conjunto inválido: "+conjunto,
			"Use ncm, nbs, cst-cclasstrib, fundamentacoes, aliquota-uniao, aliquota-uf ou aliquota-municipio.",
		)
	}

	if filtros.Get("data") == "" {
		filtros.Set("data", time.Now().UTC().Format("2006-01-02"))
	}

	endpoint := "/calculadora/dados-abertos/" + path + "?" + filtros.Encode()
	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleDoctor(ctx context.Context, _ json.RawMessage) (any, error) {
	started := time.Now()
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}

	providers := []provider.Provider{p}
	if p.providers != nil {
		providers = p.providers()
	}
	relatorio := doctor.Executar(ctx, providers, dir)

	body, err := json.Marshal(relatorio)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeUpstreamUnavailable,
			"não foi possível montar o relatório: "+err.Error(),
			"Rode 'rtc-mcp doctor' no terminal.",
		)
	}

	engine := relatorio.Engine
	if engine == "" {
		engine = rtcclient.EngineLabel("")
	}
	procedencia := rtcclient.Procedencia{
		Engine:        engine,
		Upstream:      p.client.BaseURL(),
		Endpoint:      "doctor",
		RequestSha256: sha256Hex("doctor"),
		ExecutadoEm:   started.UTC().Format(time.RFC3339),
		DuracaoMs:     time.Since(started).Milliseconds(),
		Cache:         false,
	}

	return struct {
		Resultado   json.RawMessage       `json:"resultado"`
		Procedencia rtcclient.Procedencia `json:"procedencia"`
	}{
		Resultado:   json.RawMessage(body),
		Procedencia: procedencia,
	}, nil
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

type envelope struct {
	Resultado   json.RawMessage       `json:"resultado"`
	Procedencia rtcclient.Procedencia `json:"procedencia"`
}

func envelopeResult(result *rtcclient.Result, upstream string, text bool) (any, error) {
	resultado := json.RawMessage(result.Body)
	if text {
		quoted, err := json.Marshal(string(result.Body))
		if err != nil {
			return nil, rtcclient.NewError(
				rtcclient.CodeUpstreamUnavailable,
				"não foi possível serializar o resultado textual: "+err.Error(),
				"Verifique o upstream (rtc-mcp doctor).",
			)
		}
		resultado = quoted
	}

	return envelope{
		Resultado:   resultado,
		Procedencia: result.Provenance(upstream),
	}, nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
