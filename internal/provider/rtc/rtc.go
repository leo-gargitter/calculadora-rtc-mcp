// Package rtc expõe a Calculadora de Tributos da RFB no regime regular como
// um provedor do host MCP.
package rtc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

const (
	id    = "rtc"
	title = "Calculadora RTC — regime regular"

	toolCalcular          = "rtc_calcular"
	toolObservabilidade   = "rtc_calcular_observabilidade"
	toolExplicarErro      = "rtc_explicar_erro"
	toolBaseCalculo       = "rtc_base_calculo"
	toolXMLGerar          = "rtc_xml_gerar"
	toolXMLValidar        = "rtc_xml_validar"
	toolReferencia        = "rtc_referencia"
	toolCompararRegimes   = "rtc_comparar_regimes"
	toolAliquotaEnte      = "rtc_aliquota_ente"
	toolFundamentacao     = "rtc_fundamentacao_legal"
	toolNcmVigente        = "rtc_ncm_vigente"
	toolNbsAplicavel      = "rtc_nbs_aplicavel"
	toolDominios          = "rtc_dominios"
	toolBaseUnificada     = "rtc_base_unificada"
	toolPedagio           = "rtc_pedagio"
	toolNfseBaseCalculo   = "rtc_nfse_base_calculo"
	toolNfseLocalOperacao = "rtc_nfse_local_operacao"
	toolNfseIndicadores   = "rtc_nfse_indicadores"
	toolNfseSituacoesNBS  = "rtc_nfse_situacoes_por_nbs"
)

// Provider agrega o cliente HTTP e as tools do regime regular.
type Provider struct {
	client    *rtcclient.Client
	simples   *rtcclient.Client
	logger    *slog.Logger
	providers func() []provider.Provider

	// Cache do resultado composto (regime regular + Simples), separado do
	// cache de GET de dados abertos mantido pelo cliente.
	cacheTTL        time.Duration
	cacheMaxEntries int
	cacheMu         sync.Mutex
	cache           map[string]compareCacheEntry
	cacheOrder      []string
	now             func() time.Time
}

// CompareConfig aponta o provedor para a Calculadora do Simples Nacional, usada
// pela tool composta de comparação de regimes.
type CompareConfig struct {
	SimplesBaseURL string
	SimplesTimeout time.Duration
}

// New cria o provedor do regime regular a partir da configuração RTC_* e usa
// SIMPLES_API_URL/SIMPLES_TIMEOUT para a comparação de regimes.
func New(cfg rtcclient.Config, logger *slog.Logger) *Provider {
	return NewWithCompare(cfg, CompareConfigFromEnv(), logger)
}

// NewWithCompare cria o provedor com a configuração explícita do Simples.
func NewWithCompare(cfg rtcclient.Config, compare CompareConfig, logger *slog.Logger) *Provider {
	if logger == nil {
		logger = slog.Default()
	}
	p := &Provider{
		client:          rtcclient.NewClient(cfg),
		logger:          logger,
		cacheTTL:        cfg.CacheTTL,
		cacheMaxEntries: cfg.CacheMaxEntries,
		cache:           make(map[string]compareCacheEntry),
		now:             time.Now,
	}
	if p.cacheMaxEntries <= 0 {
		p.cacheMaxEntries = rtcclient.DefaultCacheMaxEntries
	}
	if compare.SimplesBaseURL != "" {
		client := rtcclient.NewClient(rtcclient.Config{
			BaseURL: compare.SimplesBaseURL,
			Timeout: compare.SimplesTimeout,
		})
		// O Simples publica a versão do motor em /versao.
		client.SetVersionEndpoint("/versao")
		p.simples = client
	}
	return p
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
		{
			Name:        toolCompararRegimes,
			Description: "Compara a mesma operação no regime regular e no Simples Nacional, devolvendo os dois lados e a diferença. Endpoint oficial: POST /calculadora/observabilidade/regime-geral e POST /calculadora/observabilidade/simples-nacional/nao-assistido.",
			InputSchema: json.RawMessage(schemaCompararRegimes),
			Handler:     p.handleCompararRegimes,
		},
		{
			Name:        toolAliquotaEnte,
			Description: "Resolve a alíquota padrão/referência vigente (CBS da União ou IBS de UF/município) — use antes de montar a operação, em vez de informar a alíquota na mão. Para ente='municipio' informe codigoMunicipio IBGE (ex.: 4314902, Porto Alegre); para ente='uf' informe uf (sigla, ex.: RS) ou codigoUf IBGE; para ente='uniao' informe só a data. Endpoint oficial: GET /calculadora/dados-abertos/aliquota-uf, GET /calculadora/dados-abertos/aliquota-municipio ou GET /calculadora/dados-abertos/aliquota-uniao da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaAliquotaEnte),
			Handler:     p.handleAliquotaEnte,
		},
		{
			Name:        toolFundamentacao,
			Description: "Responde 'por que esse tratamento?': lista as fundamentações legais vigentes na data, base legal dos CST/cClassTrib. Use para justificar o tratamento aplicado, não para calcular. Endpoint oficial: GET /calculadora/dados-abertos/fundamentacoes-legais da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaFundamentacaoLegal),
			Handler:     p.handleFundamentacaoLegal,
		},
		{
			Name:        toolNcmVigente,
			Description: "Confere a vigência de NCM: sem 'ncm', lista os NCM vigentes na data; com 'ncm' (código exato), consulta só aquele NCM na data. Informe 'data' explicitamente quando a operação tiver fato gerador em data passada/futura. Endpoint oficial: GET /calculadora/dados-abertos/ncm/vigentes ou GET /calculadora/dados-abertos/ncm da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaNcmVigente),
			Handler:     p.handleNcmVigente,
		},
		{
			Name:        toolNbsAplicavel,
			Description: "Valida o par NBS×cClassTrib na data do fato gerador — use antes de classificar um serviço para não emitir com par rejeitado pelo motor. Informe cClassTrib, nbs e a data (campo 'data' ou 'dataOcorrenciaFatoGerador'). Endpoint oficial: GET /calculadora/dados-abertos/classificacoes-tributarias/nbs-aplicavel da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaNbsAplicavel),
			Handler:     p.handleNbsAplicavel,
		},
		{
			Name:        toolDominios,
			Description: "Consulta domínios auxiliares de referência (grupos de atores/DFe, transferências CBS/IBS a entes governamentais, redutor de compra governamental, nomenclatura aplicável e classificação tributária por DFe) para montar a operação. Parâmetros extras vão em 'filtros' ou 'parametros' e são repassados como query; nomenclatura e class-trib-por-dfe exigem siglaDfe e cClassTrib. Endpoint oficial: GET /calculadora/dados-abertos/ator/grupos, /dfe/grupos, /transferencias-cbs, /transferencias-ibs, /redutores-compra-governamental, /nomenclatura/{siglaDfe}/{cClassTrib} ou /classificacoes-tributarias/cbs-ibs/{siglaDfe}/{cClassTrib} da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaDominios),
			Handler:     p.handleDominios,
		},
		{
			Name:        toolBaseUnificada,
			Description: "Calcula de uma vez as três bases (regime regular IBS/CBS, Imposto Seletivo e Simples Nacional) a partir dos campos da nota — anoFatoGerador, tipoDocumento, natureza BEM|SERVICO, vProd, vFrete, vICMS, vISSQN etc., repassados literalmente. É a mesma base de rtc_base_calculo com documento='nfe', dedicada quando só as 3 bases interessam. Endpoint oficial: POST /calculadora/base-calculo/base-calculo-unificada da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaBaseUnificada),
			Handler:     p.handleBaseUnificada,
		},
		{
			Name:        toolPedagio,
			Description: "Calcula o tributo do pedágio sobre os trechos a partir de dataHoraEmissao, codigoMunicipioOrigem, ufMunicipioOrigem, cst, cClassTrib, baseCalculo e trechos, repassados literalmente ao upstream. Endpoint oficial: POST /calculadora/pedagio da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaPedagio),
			Handler:     p.handlePedagio,
		},
		{
			Name:        toolOperacaoCompleta,
			Description: "Endpoint oficial: POST /calculadora/regime-geral da Calculadora de Tributos da RFB. Resolve busca no catálogo, classificação, validação local e cálculo em uma única chamada quando o usuário descreve a operação. Se houver mais de um código candidato, devolve AMBIGUO com os candidatos em vez de escolher; se a validação local falhar, devolve INVALIDO sem chamar o motor.",
			InputSchema: json.RawMessage(schemaOperacaoCompleta),
			Handler:     p.handleOperacaoCompleta,
		},
		{
			Name:        toolNfseBaseCalculo,
			Description: "Calcula a base de cálculo de uma NFS-e no período de transição. Use quando precisar da base do serviço antes de apurar IBS/CBS. Informe anoFatoGerador e valorServico; a partir de 2027 não envie iss, pis nem cofins, pois o motor rejeita esses campos. Endpoint oficial: POST /calculadora/nfse/base-calculo da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaNfseBaseCalculo),
			Handler:     p.handleNfseBaseCalculo,
		},
		{
			Name:        toolNfseLocalOperacao,
			Description: "Consulta o local de fornecimento e o local de incidência de uma NFS-e a partir do indicador de operação (cIndOp) e da data do fato gerador. Use para saber onde o IBS/CBS incide no serviço. Endpoint oficial: GET /calculadora/nfse/local-operacao?cIndOp=&dataOcorrenciaFatoGerador= da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaNfseLocalOperacao),
			Handler:     p.handleNfseLocalOperacao,
		},
		{
			Name:        toolNfseIndicadores,
			Description: "Lista os indicadores de operação (cIndOp) vigentes na data do fato gerador; informe nbs para receber também prestacaoServicoOnerosa e adquirenteExterior. Se enviar payload, valida a combinação cIndOp/cClassTrib/nbs/cTribNac em vez de listar. Endpoint oficial: GET /calculadora/nfse/indicador-operacao e POST /calculadora/nfse/indicador-operacao/validate da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaNfseIndicadores),
			Handler:     p.handleNfseIndicadores,
		},
		{
			Name:        toolNfseSituacoesNBS,
			Description: "Lista as classificações e situações tributárias (CST/cClassTrib) associadas a um código NBS em uma data. Use para escolher o par CST/cClassTrib de um serviço. Filtros opcionais: nbs e data, repassados ao upstream. Endpoint oficial: GET /calculadora/nfse/situacoes-classificacoes-tributarias da Calculadora de Tributos da RFB.",
			InputSchema: json.RawMessage(schemaNfseSituacoesNBS),
			Handler:     p.handleNfseSituacoesNBS,
		},
	}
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

type toolArgs struct {
	Payload                   json.RawMessage   `json:"payload"`
	Codigo                    string            `json:"codigo"`
	Documento                 string            `json:"documento"`
	Tipo                      string            `json:"tipo"`
	Subtipo                   string            `json:"subtipo"`
	XML                       string            `json:"xml"`
	Conjunto                  string            `json:"conjunto"`
	Data                      string            `json:"data"`
	Filtros                   map[string]string `json:"filtros"`
	Ente                      string            `json:"ente"`
	UF                        flexString        `json:"uf"`
	CodigoUf                  flexString        `json:"codigoUf"`
	CodigoMunicipio           flexString        `json:"codigoMunicipio"`
	Ncm                       flexString        `json:"ncm"`
	Termo                     string            `json:"termo"`
	Limite                    flexString        `json:"limite"`
	CClassTrib                flexString        `json:"cClassTrib"`
	NBS                       flexString        `json:"nbs"`
	DataOcorrenciaFatoGerador string            `json:"dataOcorrenciaFatoGerador"`
	Dominio                   string            `json:"dominio"`
	SiglaDfe                  string            `json:"siglaDfe"`
	Papel                     string            `json:"papel"`
	Parametros                stringMap         `json:"parametros"`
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
				"Verifique se a Calculadora oficial está no ar em RTC_API_URL.",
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

func (p *Provider) handleBaseUnificada(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	if err := validatePayload(args.Payload); err != nil {
		return nil, err
	}
	result, err := p.client.PostJSON(ctx, "/calculadora/base-calculo/base-calculo-unificada", args.Payload)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handlePedagio(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}
	if err := validatePayload(args.Payload); err != nil {
		return nil, err
	}
	result, err := p.client.PostJSON(ctx, "/calculadora/pedagio", args.Payload)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleAliquotaEnte(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}

	consulta := url.Values{}
	if strings.TrimSpace(args.Data) != "" {
		consulta.Set("data", strings.TrimSpace(args.Data))
	} else {
		consulta.Set("data", time.Now().UTC().Format("2006-01-02"))
	}

	path := ""
	switch ente := strings.ToLower(strings.TrimSpace(args.Ente)); ente {
	case "uf":
		codigoUf, err := resolveCodigoUf(args)
		if err != nil {
			return nil, err
		}
		path = "aliquota-uf"
		consulta.Set("codigoUf", codigoUf)
	case "municipio":
		codigoMunicipio := strings.TrimSpace(string(args.CodigoMunicipio))
		if codigoMunicipio == "" {
			return nil, rtcclient.NewError(
				rtcclient.CodeEntradaInvalida,
				"ente 'municipio' exige codigoMunicipio",
				"Informe o código IBGE do município, por exemplo codigoMunicipio='4314902' (Porto Alegre).",
			)
		}
		path = "aliquota-municipio"
		consulta.Set("codigoMunicipio", codigoMunicipio)
	case "uniao":
		path = "aliquota-uniao"
	default:
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"ente inválido: "+ente,
			"Use ente='uf' (com uf ou codigoUf), ente='municipio' (com codigoMunicipio) ou ente='uniao'.",
		)
	}

	endpoint := "/calculadora/dados-abertos/" + path + "?" + consulta.Encode()
	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleFundamentacaoLegal(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}

	data := strings.TrimSpace(args.Data)
	if data == "" {
		data = time.Now().UTC().Format("2006-01-02")
	}
	endpoint := "/calculadora/dados-abertos/fundamentacoes-legais?data=" + url.QueryEscape(data)
	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleNcmVigente(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}

	consulta := url.Values{}
	data := strings.TrimSpace(args.Data)
	if data == "" {
		data = time.Now().UTC().Format("2006-01-02")
	}
	consulta.Set("data", data)

	path := "ncm/vigentes"
	if ncm := strings.TrimSpace(string(args.Ncm)); ncm != "" {
		path = "ncm"
		consulta.Set("ncm", ncm)
	}
	if termo := strings.TrimSpace(args.Termo); termo != "" {
		consulta.Set("termo", termo)
	}
	if limite := strings.TrimSpace(string(args.Limite)); limite != "" {
		consulta.Set("limite", limite)
	}

	endpoint := "/calculadora/dados-abertos/" + path + "?" + consulta.Encode()
	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleNbsAplicavel(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}

	cClassTrib := strings.TrimSpace(string(args.CClassTrib))
	nbs := strings.TrimSpace(string(args.NBS))
	if cClassTrib == "" || nbs == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campos 'cClassTrib' e 'nbs' são obrigatórios",
			"Informe o par a validar, por exemplo cClassTrib='000002' e nbs='101061100'.",
		)
	}

	data := strings.TrimSpace(args.DataOcorrenciaFatoGerador)
	if data == "" {
		data = strings.TrimSpace(args.Data)
	}
	if data == "" {
		data = time.Now().UTC().Format("2006-01-02")
	}

	consulta := url.Values{}
	consulta.Set("cClassTrib", cClassTrib)
	consulta.Set("nbs", nbs)
	consulta.Set("dataOcorrenciaFatoGerador", data)
	endpoint := "/calculadora/dados-abertos/classificacoes-tributarias/nbs-aplicavel?" + consulta.Encode()
	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleDominios(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs(raw)
	if err != nil {
		return nil, err
	}

	consulta := url.Values{}
	for _, origem := range []stringMap{args.Filtros, args.Parametros} {
		for chave, valor := range origem {
			if chave = strings.TrimSpace(chave); chave != "" {
				consulta.Set(chave, valor)
			}
		}
	}
	if data := strings.TrimSpace(args.Data); data != "" {
		consulta.Set("data", data)
	}
	if papel := strings.TrimSpace(args.Papel); papel != "" {
		consulta.Set("papel", papel)
	}

	path := ""
	exigeDataPadrao := false
	switch dominio := strings.ToLower(strings.TrimSpace(args.Dominio)); dominio {
	case "atores":
		path = "ator/grupos"
		exigeDataPadrao = true
	case "dfe":
		path = "dfe/grupos"
	case "transferencias-cbs":
		path = "transferencias-cbs"
	case "transferencias-ibs":
		path = "transferencias-ibs"
	case "redutores-compra-governamental":
		path = "redutores-compra-governamental"
	case "nomenclatura", "class-trib-por-dfe":
		siglaDfe := strings.TrimSpace(args.SiglaDfe)
		if siglaDfe == "" {
			siglaDfe = strings.TrimSpace(consulta.Get("siglaDfe"))
		}
		cClassTrib := strings.TrimSpace(string(args.CClassTrib))
		if cClassTrib == "" {
			cClassTrib = strings.TrimSpace(consulta.Get("cClassTrib"))
		}
		if siglaDfe == "" || cClassTrib == "" {
			return nil, rtcclient.NewError(
				rtcclient.CodeEntradaInvalida,
				"dominio '"+dominio+"' exige siglaDfe e cClassTrib",
				"Informe siglaDfe (ex.: 'NF-e') e cClassTrib (ex.: '000002') como campos próprios ou dentro de filtros/parametros.",
			)
		}
		consulta.Del("siglaDfe")
		consulta.Del("cClassTrib")
		if dominio == "nomenclatura" {
			path = "nomenclatura/" + url.PathEscape(siglaDfe) + "/" + url.PathEscape(cClassTrib)
		} else {
			path = "classificacoes-tributarias/cbs-ibs/" + url.PathEscape(siglaDfe) + "/" + url.PathEscape(cClassTrib)
		}
		exigeDataPadrao = true
	default:
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"domínio inválido: "+dominio,
			"Use dominio='atores', 'dfe', 'transferencias-cbs', 'transferencias-ibs', 'redutores-compra-governamental', 'nomenclatura' ou 'class-trib-por-dfe'.",
		)
	}

	if exigeDataPadrao && consulta.Get("data") == "" {
		consulta.Set("data", time.Now().UTC().Format("2006-01-02"))
	}

	endpoint := "/calculadora/dados-abertos/" + path
	if len(consulta) > 0 {
		endpoint += "?" + consulta.Encode()
	}
	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

// codigoUfPorSigla mapeia a sigla da UF para o código IBGE que o upstream
// exige em GET /aliquota-uf (o parâmetro é codigoUf numérico, não a sigla).
var codigoUfPorSigla = map[string]string{
	"AC": "12", "AL": "27", "AP": "16", "AM": "13", "BA": "29",
	"CE": "23", "DF": "53", "ES": "32", "GO": "52", "MA": "21",
	"MT": "51", "MS": "50", "MG": "31", "PA": "15", "PB": "25",
	"PR": "41", "PE": "26", "PI": "22", "RJ": "33", "RN": "24",
	"RS": "43", "RO": "11", "RR": "14", "SC": "42", "SP": "35",
	"SE": "28", "TO": "17",
}

func resolveCodigoUf(args *toolArgs) (string, error) {
	if codigo := strings.TrimSpace(string(args.CodigoUf)); codigo != "" {
		return codigo, nil
	}
	uf := strings.ToUpper(strings.TrimSpace(string(args.UF)))
	if uf == "" {
		return "", rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"ente 'uf' exige uf ou codigoUf",
			"Informe a sigla (uf='RS') ou o código IBGE da UF (codigoUf='43').",
		)
	}
	if codigo, ok := codigoUfPorSigla[uf]; ok {
		return codigo, nil
	}
	if soDigitos(uf) {
		return uf, nil
	}
	return "", rtcclient.NewError(
		rtcclient.CodeEntradaInvalida,
		"uf inválida: "+uf,
		"Informe a sigla de uma UF válida, por exemplo uf='RS'.",
	)
}

func soDigitos(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// stringMap é um mapa de parâmetros de consulta cujos valores aceitam
// string, número ou booleano JSON, preservados como literal textual.
type stringMap map[string]string

type flexString string

// UnmarshalJSON aceita string ou número, para que campos como limite e
// código de município funcionem com qualquer tipo de JSON que o agente envie.
func (f *flexString) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" || trimmed == "" {
		*f = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	*f = flexString(trimmed)
	return nil
}
