// Package catalogo expõe o catálogo SQLite oficial da calculadora da RFB como
// um provedor MCP. O banco vai embutido no binário e é extraído para o cache
// do usuário; RTC_DB_PATH é só um override avançado. As tools de catálogo não
// caem para HTTP nem baixam banco pela rede: com RTC_DB_PATH inválido (ou
// falha de extração) a resposta é o erro estável CATALOGO_INDISPONIVEL.
package catalogo

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/contrato"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

const (
	id    = "catalogo"
	title = "Catálogo local da Calculadora RTC"

	toolBuscar      = "rtc_buscar"
	toolClassificar = "rtc_classificar_operacao"
	toolAliquotas   = "rtc_aliquotas"
	toolSchema      = "rtc_schema_operacao"
	toolValidar     = "rtc_validar_operacao"
	fonteCatalogo   = "catalogo-local"
)

// Provider agrega o banco local e as cinco tools de assistência.
type Provider struct {
	db      *catalog.DB
	openErr error
	path    string
	logger  *slog.Logger
}

// New abre o catálogo no start. Sem RTC_DB_PATH, usa o banco embutido extraído
// para o cache do usuário — CATALOGO_INDISPONIVEL não ocorre no caminho normal.
// Um RTC_DB_PATH inválido (ou falha de extração) não derruba o processo: as
// tools de catálogo respondem esse erro e as demais seguem vivas.
func New(cfg catalog.Config, logger *slog.Logger) *Provider {
	if logger == nil {
		logger = slog.Default()
	}
	db, err := catalog.OpenConfig(cfg)
	path := cfg.Path
	if db != nil {
		path = db.Path()
	}
	if err != nil {
		logger.Warn("catálogo local indisponível", "caminho", path, "erro", err)
	}
	return &Provider{db: db, openErr: err, path: path, logger: logger}
}

func (p *Provider) ID() string { return id }

func (p *Provider) Title() string { return title }

func (p *Provider) BaseURL() string {
	if p.db != nil {
		return p.db.Path()
	}
	return p.path
}

func (p *Provider) Configured() bool { return true }

func (p *Provider) Tools() []provider.Tool {
	return []provider.Tool{
		{
			Name:        toolBuscar,
			Description: "Busca textual no catálogo SQLite oficial (NCM, NBS, município, UF, atividade do Simples, CST, cClassTrib, fundamentação, alíquota, redução e versão da base), com ranking e filtro de vigência. Fonte: catálogo local; sem fallback HTTP.",
			InputSchema: json.RawMessage(schemaBuscar),
			Handler:     p.handleBuscar,
		},
		{
			Name:        toolClassificar,
			Description: "Devolve CST, cClassTrib, tratamento, tipo de alíquota, flags e reduções vigentes para um NCM ou NBS, ordenado pela aderência à descrição da operação.",
			InputSchema: json.RawMessage(schemaClassificar),
			Handler:     p.handleClassificar,
		},
		{
			Name:        toolAliquotas,
			Description: "Devolve a alíquota de referência da União e, quando informado, a do ente (UF/município), com vigência explícita e períodos disponíveis quando não há referência para a data.",
			InputSchema: json.RawMessage(schemaAliquotas),
			Handler:     p.handleAliquotas,
		},
		{
			Name:        toolSchema,
			Description: "Devolve o JSON Schema compacto do perfil de operação (regime-geral, simples-assistido, simples-nao-assistido, nfse), derivado dos OpenAPI oficiais, com required e um exemplo mínimo válido.",
			InputSchema: json.RawMessage(schemaSchemaOperacao),
			Handler:     p.handleSchema,
		},
		{
			Name:        toolValidar,
			Description: "Pré-valida localmente uma operação: obrigatórios, enums, decimal 13v2, coerência tpDoc/CRT/tpRegimeIBSCBS e item com NCM ou NBS. Devolve todos os erros com code LOCAL-0xx, pointer e detail.",
			InputSchema: json.RawMessage(schemaValidarOperacao),
			Handler:     p.handleValidar,
		},
	}
}

// Procedencia identifica a fonte local de toda resposta de catálogo. Origem é
// "embutido" (banco extraído do binário para o cache do usuário) ou
// "RTC_DB_PATH" (override avançado); Caminho é o arquivo efetivamente aberto.
type Procedencia struct {
	Fonte       string `json:"fonte"`
	Origem      string `json:"origem,omitempty"`
	Caminho     string `json:"caminho,omitempty"`
	DBVersion   string `json:"dbVersion,omitempty"`
	ExecutadoEm string `json:"executadoEm"`
	DuracaoMs   int64  `json:"duracaoMs"`
}

type respostaBusca struct {
	catalog.BuscaResult
	Procedencia Procedencia `json:"procedencia"`
}

type respostaClassificar struct {
	catalog.ClassificarResult
	Dica        string      `json:"dica,omitempty"`
	Procedencia Procedencia `json:"procedencia"`
}

type respostaAliquotas struct {
	catalog.AliquotasResult
	Procedencia Procedencia `json:"procedencia"`
}

type respostaSchema struct {
	Perfil      string          `json:"perfil"`
	Schema      json.RawMessage `json:"schema"`
	Exemplo     json.RawMessage `json:"exemplo"`
	Procedencia Procedencia     `json:"procedencia"`
}

type respostaValidar struct {
	contrato.ResultadoValidacao
	Procedencia Procedencia `json:"procedencia"`
}

func (p *Provider) procedencia(inicio time.Time) Procedencia {
	versao, origem, caminho := "", catalog.OrigemEmbutido, ""
	if p.db != nil {
		versao = p.db.Version()
		origem = p.db.Origin()
		caminho = p.db.Path()
	} else if strings.TrimSpace(p.path) != "" {
		// Sem banco aberto só quando o override RTC_DB_PATH faliu (ou a
		// extração falhou, sem caminho): a procedência ainda diz de onde
		// o catálogo deveria vir.
		origem, caminho = catalog.OrigemRTCDBPath, p.path
	}
	return Procedencia{
		Fonte:       fonteCatalogo,
		Origem:      origem,
		Caminho:     caminho,
		DBVersion:   versao,
		ExecutadoEm: inicio.UTC().Format(time.RFC3339),
		DuracaoMs:   time.Since(inicio).Milliseconds(),
	}
}

func (p *Provider) handleBuscar(ctx context.Context, raw json.RawMessage) (any, error) {
	inicio := time.Now()
	var args struct {
		Dominio string `json:"dominio"`
		Termo   string `json:"termo"`
		Data    string `json:"data"`
		Limite  int    `json:"limite"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if p.db == nil {
		return nil, p.catalogoIndisponivel()
	}
	result, err := p.db.Buscar(ctx, args.Dominio, args.Termo, args.Data, args.Limite)
	if err != nil {
		return nil, err
	}
	return respostaBusca{BuscaResult: result, Procedencia: p.procedencia(inicio)}, nil
}

func (p *Provider) handleClassificar(ctx context.Context, raw json.RawMessage) (any, error) {
	inicio := time.Now()
	var args struct {
		NCM       string `json:"ncm"`
		NBS       string `json:"nbs"`
		Descricao string `json:"descricao"`
		Data      string `json:"data"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if p.db == nil {
		return nil, p.catalogoIndisponivel()
	}
	result, err := p.db.Classificar(ctx, args.NCM, args.NBS, args.Descricao, args.Data)
	if err != nil {
		return nil, err
	}
	resposta := respostaClassificar{ClassificarResult: result, Procedencia: p.procedencia(inicio)}
	if result.Total == 0 {
		resposta.Dica = "Nenhuma classificação vigente encontrada para o código e a data informados."
	}
	return resposta, nil
}

func (p *Provider) handleAliquotas(ctx context.Context, raw json.RawMessage) (any, error) {
	inicio := time.Now()
	var args struct {
		UF        string `json:"uf"`
		Municipio string `json:"municipio"`
		Data      string `json:"data"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if p.db == nil {
		return nil, p.catalogoIndisponivel()
	}
	result, err := p.db.Aliquotas(ctx, args.UF, args.Municipio, args.Data)
	if err != nil {
		return nil, err
	}
	return respostaAliquotas{AliquotasResult: result, Procedencia: p.procedencia(inicio)}, nil
}

func (p *Provider) handleSchema(_ context.Context, raw json.RawMessage) (any, error) {
	inicio := time.Now()
	var args struct {
		Perfil string `json:"perfil"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	schema, err := contrato.Schema(args.Perfil)
	if err != nil {
		return nil, err
	}
	exemplo, err := contrato.Exemplo(args.Perfil)
	if err != nil {
		return nil, err
	}
	return respostaSchema{Perfil: args.Perfil, Schema: schema, Exemplo: exemplo, Procedencia: p.procedencia(inicio)}, nil
}

func (p *Provider) handleValidar(_ context.Context, raw json.RawMessage) (any, error) {
	inicio := time.Now()
	var args struct {
		Perfil  string          `json:"perfil"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(args.Payload))) == 0 {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'payload' obrigatório",
			"Informe a operação no campo 'payload' como objeto JSON.",
		)
	}
	result, err := contrato.Validar(args.Perfil, args.Payload)
	if err != nil {
		return nil, err
	}
	return respostaValidar{ResultadoValidacao: result, Procedencia: p.procedencia(inicio)}, nil
}

func (p *Provider) catalogoIndisponivel() error {
	if p.openErr != nil {
		return p.openErr
	}
	return rtcclient.NewError(
		rtcclient.CodeCatalogoIndisponivel,
		"catálogo local indisponível",
		"Confira RTC_DB_PATH, que deve apontar para o arquivo calculadora-pro.db do motor oficial, ou remova RTC_DB_PATH para usar o banco embutido no binário.",
	)
}

func decode(raw json.RawMessage, destino any) error {
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = json.RawMessage("{}")
	}
	if err := json.Unmarshal(raw, destino); err != nil {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"argumentos inválidos: "+err.Error(),
			"Envie um objeto JSON conforme o inputSchema da tool.",
		)
	}
	return nil
}

// Close libera o catálogo local. Necessário no Windows, onde o arquivo
// SQLite aberto impede a remoção do diretório temporário nos testes.
func (p *Provider) Close() error {
	if p == nil || p.db == nil {
		return nil
	}
	return p.db.Close()
}
