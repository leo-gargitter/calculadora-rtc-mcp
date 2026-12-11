package rtc

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

const (
	toolOperacaoCompleta = "rtc_operacao_completa"

	toolCatalogoBuscar      = "rtc_buscar"
	toolCatalogoClassificar = "rtc_classificar_operacao"
	toolCatalogoValidar     = "rtc_validar_operacao"
)

// SetProviders injeta a lista de provedores usada pela tool composta para
// resolver busca, classificação e validação no catálogo local. O host MCP usa
// SetProviderLookup para enxergar o registry depois de montado.
func (p *Provider) SetProviders(providers ...provider.Provider) {
	p.providers = func() []provider.Provider { return providers }
}

// SetProviderLookup injeta uma função que devolve o catálogo de provedores no
// momento da chamada. É o modo usado por buildRegistry para evitar cópia.
func (p *Provider) SetProviderLookup(lookup func() []provider.Provider) {
	p.providers = lookup
}

type operacaoCompletaArgs struct {
	Descricao                    string                 `json:"descricao"`
	NCM                          string                 `json:"ncm"`
	NBS                          string                 `json:"nbs"`
	BaseCalculo                  json.Number            `json:"baseCalculo"`
	Data                         string                 `json:"data"`
	Municipio                    json.Number            `json:"municipio"`
	UF                           string                 `json:"uf"`
	CST                          string                 `json:"cst"`
	CClassTrib                   string                 `json:"cClassTrib"`
	ExigirClassificacaoExplicita bool                   `json:"exigirClassificacaoExplicita"`
	AliquotasNominais            *aliquotasNominaisArgs `json:"aliquotasNominais"`
}

type candidatoOperacao struct {
	Codigo    string          `json:"codigo"`
	Descricao string          `json:"descricao"`
	Extras    json.RawMessage `json:"extras,omitempty"`
	Vigencia  json.RawMessage `json:"vigencia,omitempty"`
}

type buscaOperacaoResposta struct {
	Itens []candidatoOperacao `json:"itens"`
	Total int                 `json:"total"`
}

type classificacaoOperacao struct {
	CST        string `json:"cst"`
	CClassTrib string `json:"cclassTrib"`
}

type classificarOperacaoResposta struct {
	Itens []classificacaoOperacao `json:"itens"`
	Total int                     `json:"total"`
}

type erroValidacao struct {
	Code    string `json:"code"`
	Pointer string `json:"pointer"`
	Detail  string `json:"detail"`
}

type validarOperacaoResposta struct {
	Valido *bool           `json:"valido"`
	Erros  []erroValidacao `json:"erros"`
}

type tributosOperacaoCompleta struct {
	VCBS json.RawMessage `json:"vCBS"`
	VIBS json.RawMessage `json:"vIBS"`
	VIS  json.RawMessage `json:"vIS"`
}

type respostaOperacaoCompleta struct {
	Status      string                    `json:"status"`
	Codigo      string                    `json:"codigo,omitempty"`
	CST         string                    `json:"cst,omitempty"`
	CClassTrib  string                    `json:"cClassTrib,omitempty"`
	BaseCalculo json.RawMessage           `json:"baseCalculo,omitempty"`
	Tributos    *tributosOperacaoCompleta `json:"tributos,omitempty"`
	Total       json.RawMessage           `json:"total,omitempty"`
	Candidatos  []any                     `json:"candidatos,omitempty"`
	Premissas   []string                  `json:"premissas,omitempty"`
	Erros       []erroValidacao           `json:"erros,omitempty"`
	Procedencia *rtcclient.Procedencia    `json:"procedencia,omitempty"`
}

func (p *Provider) handleOperacaoCompleta(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeOperacaoCompletaArgs(raw)
	if err != nil {
		return nil, err
	}
	if err := validarEntradaOperacaoCompleta(args); err != nil {
		return nil, err
	}

	codigo, dominio, candidatos, err := p.resolverCodigoOperacao(ctx, args)
	if err != nil {
		return nil, err
	}
	if len(candidatos) > 1 {
		if len(candidatos) > 5 {
			candidatos = candidatos[:5]
		}
		ambiguos := make([]any, 0, len(candidatos))
		for _, candidato := range candidatos {
			ambiguos = append(ambiguos, candidato)
		}
		return respostaOperacaoCompleta{Status: "AMBIGUO", Candidatos: ambiguos}, nil
	}
	if codigo == "" {
		return respostaOperacaoCompleta{
			Status: "INVALIDO",
			Erros: []erroValidacao{{
				Code:    "LOCAL-000",
				Pointer: "/descricao",
				Detail:  "nenhum código NCM ou NBS encontrado para a descrição informada",
			}},
		}, nil
	}

	var escolha classificacaoEscolhida
	if args.CST != "" || args.CClassTrib != "" {
		escolha = classificacaoEscolhida{CST: args.CST, CClassTrib: args.CClassTrib}
	} else {
		itensClassificacao, err := p.classificarOperacao(ctx, args, dominio, codigo)
		if err != nil {
			return nil, err
		}
		escolha = escolherClassificacaoComparar(itensClassificacao, codigo, dominio, args.ExigirClassificacaoExplicita)
	}
	if len(escolha.Candidatos) > 5 {
		escolha.Candidatos = escolha.Candidatos[:5]
	}
	if len(escolha.Candidatos) > 0 {
		return respostaOperacaoCompleta{Status: "AMBIGUO", Codigo: codigo, Candidatos: escolha.Candidatos, Premissas: escolha.Premissas}, nil
	}
	if escolha.CST == "" || escolha.CClassTrib == "" {
		return respostaOperacaoCompleta{
			Status: "INVALIDO",
			Codigo: codigo,
			Erros: []erroValidacao{{
				Code:    "LOCAL-000",
				Pointer: "/ncm",
				Detail:  "nenhuma classificação tributária vigente encontrada para o código informado",
			}},
		}, nil
	}
	classificacao := classificacaoOperacao{CST: escolha.CST, CClassTrib: escolha.CClassTrib}

	payload, err := montarPayloadOperacaoCompleta(args, dominio, codigo, classificacao)
	if err != nil {
		return nil, err
	}

	validacao, err := p.validarOperacao(ctx, payload)
	if err != nil {
		return nil, err
	}
	erros := filtrarErrosOpcionais(validacao.Erros, args.Municipio.String())
	invalido := len(erros) > 0
	if !invalido && validacao.Valido != nil && !*validacao.Valido && len(validacao.Erros) == 0 {
		invalido = true
	}
	if invalido {
		return respostaOperacaoCompleta{Status: "INVALIDO", Codigo: codigo, Erros: erros}, nil
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"não foi possível montar o payload do cálculo: "+err.Error(),
			"Confira os campos da operação.",
		)
	}
	result, err := p.client.PostJSON(ctx, "/calculadora/regime-geral", body)
	if err != nil {
		return nil, err
	}

	resposta := resumoCalculoOperacaoCompleta(result.Body, codigo, classificacao, args.BaseCalculo)
	resposta.Premissas = escolha.Premissas
	procedencia := result.Provenance(p.client.BaseURL())
	resposta.Procedencia = &procedencia
	return resposta, nil
}

func decodeOperacaoCompletaArgs(raw json.RawMessage) (*operacaoCompletaArgs, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = json.RawMessage("{}")
	}
	var args operacaoCompletaArgs
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&args); err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"argumentos inválidos: "+err.Error(),
			"Envie um objeto JSON conforme o inputSchema da tool.",
		)
	}
	return &args, nil
}

func validarEntradaOperacaoCompleta(args *operacaoCompletaArgs) error {
	args.Descricao = strings.TrimSpace(args.Descricao)
	args.NCM = strings.TrimSpace(args.NCM)
	args.NBS = strings.TrimSpace(args.NBS)
	args.Data = strings.TrimSpace(args.Data)
	args.UF = strings.ToUpper(strings.TrimSpace(args.UF))
	args.CST = strings.TrimSpace(args.CST)
	args.CClassTrib = strings.TrimSpace(args.CClassTrib)

	if args.Descricao == "" && args.NCM == "" && args.NBS == "" {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campos 'descricao', 'ncm' ou 'nbs' são obrigatórios",
			"Descreva a operação ou informe o código NCM/NBS.",
		)
	}
	if args.NCM != "" && args.NBS != "" {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"informe 'ncm' ou 'nbs', não ambos",
			"Escolha uma nomenclatura para a operação.",
		)
	}
	if strings.TrimSpace(args.BaseCalculo.String()) == "" {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'baseCalculo' obrigatório",
			"Informe a base de cálculo da operação como número.",
		)
	}
	if args.Data == "" {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'data' obrigatório",
			"Informe a data do fato gerador no formato AAAA-MM-DD.",
		)
	}
	if _, err := time.Parse("2006-01-02", args.Data); err != nil {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"data inválida: "+args.Data,
			"Use o formato AAAA-MM-DD (ex.: 2027-03-15).",
		)
	}
	if args.UF != "" && len(args.UF) != 2 {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"uf inválida: "+args.UF,
			"Informe a sigla com duas letras (ex.: RS).",
		)
	}
	return nil
}

func (p *Provider) resolverCodigoOperacao(ctx context.Context, args *operacaoCompletaArgs) (string, string, []candidatoOperacao, error) {
	if args.NCM != "" {
		return args.NCM, "ncm", nil, nil
	}
	if args.NBS != "" {
		return args.NBS, "nbs", nil, nil
	}

	candidatos, err := p.buscarCandidatos(ctx, "ncm", args)
	if err != nil {
		return "", "", nil, err
	}
	if len(candidatos) == 0 {
		candidatos, err = p.buscarCandidatos(ctx, "nbs", args)
		if err != nil {
			return "", "", nil, err
		}
		if len(candidatos) > 0 {
			return candidatoUnico(candidatos), "nbs", candidatos, nil
		}
		return "", "", nil, nil
	}
	return candidatoUnico(candidatos), "ncm", candidatos, nil
}

func candidatoUnico(candidatos []candidatoOperacao) string {
	if len(candidatos) != 1 {
		return ""
	}
	return candidatos[0].Codigo
}

func (p *Provider) buscarCandidatos(ctx context.Context, dominio string, args *operacaoCompletaArgs) ([]candidatoOperacao, error) {
	var resposta buscaOperacaoResposta
	err := p.chamarToolCatalogo(ctx, toolCatalogoBuscar, map[string]any{
		"dominio": dominio,
		"termo":   args.Descricao,
		"data":    args.Data,
		"limite":  6,
	}, &resposta)
	if err != nil {
		return nil, err
	}
	return resposta.Itens, nil
}

func (p *Provider) classificarOperacao(ctx context.Context, args *operacaoCompletaArgs, dominio, codigo string) ([]classificacaoComparar, error) {
	entrada := map[string]any{
		"descricao": args.Descricao,
		"data":      args.Data,
	}
	entrada[dominio] = codigo

	var resposta classificarCompararResposta
	if err := p.chamarToolCatalogo(ctx, toolCatalogoClassificar, entrada, &resposta); err != nil {
		return nil, err
	}
	return resposta.Itens, nil
}

func (p *Provider) validarOperacao(ctx context.Context, payload map[string]any) (validarOperacaoResposta, error) {
	var resposta validarOperacaoResposta
	err := p.chamarToolCatalogo(ctx, toolCatalogoValidar, map[string]any{
		"perfil":  "regime-geral",
		"payload": payload,
	}, &resposta)
	return resposta, err
}

func (p *Provider) chamarToolCatalogo(ctx context.Context, nome string, entrada any, destino any) error {
	handler, ok := p.localizarToolCatalogo(nome)
	if !ok {
		return rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"tool de catálogo '"+nome+"' indisponível",
			"Registre o provedor de catálogo no host MCP para usar rtc_operacao_completa.",
		)
	}
	raw, err := json.Marshal(entrada)
	if err != nil {
		return rtcclient.NewError(rtcclient.CodeEntradaInvalida, "argumentos inválidos: "+err.Error(), "Confira os campos da operação.")
	}
	resultado, err := handler(ctx, raw)
	if err != nil {
		return err
	}
	body, err := json.Marshal(resultado)
	if err != nil {
		return rtcclient.NewError(rtcclient.CodeCatalogoIndisponivel, "resposta do catálogo inválida: "+err.Error(), "Confira a versão do catálogo local.")
	}
	if err := json.Unmarshal(body, destino); err != nil {
		return rtcclient.NewError(rtcclient.CodeCatalogoIndisponivel, "resposta do catálogo inválida: "+err.Error(), "Confira a versão do catálogo local.")
	}
	return nil
}

func (p *Provider) localizarToolCatalogo(nome string) (func(context.Context, json.RawMessage) (any, error), bool) {
	if p.providers == nil {
		return nil, false
	}
	for _, prov := range p.providers() {
		if prov == nil {
			continue
		}
		for _, tool := range prov.Tools() {
			if tool.Name == nome && tool.Handler != nil {
				return tool.Handler, true
			}
		}
	}
	return nil, false
}

func montarPayloadOperacaoCompleta(args *operacaoCompletaArgs, dominio, codigo string, classificacao classificacaoOperacao) (map[string]any, error) {
	aliquotas := aliquotasNominaisArgs{}
	if args.AliquotasNominais != nil {
		aliquotas = *args.AliquotasNominais
	}
	aliquotas.CBS = numeroOuDefault(aliquotas.CBS, "8.8")
	aliquotas.IBSEstadual = numeroOuDefault(aliquotas.IBSEstadual, "0.05")
	aliquotas.IBSMunicipal = numeroOuDefault(aliquotas.IBSMunicipal, "0.05")

	item := map[string]any{
		"numero":      1,
		"cst":         classificacao.CST,
		"cClassTrib":  classificacao.CClassTrib,
		"baseCalculo": args.BaseCalculo,
		"quantidade":  1,
		"unidade":     "UN",
		"aliquotasNominais": map[string]any{
			"cbs":          aliquotas.CBS,
			"ibsEstadual":  aliquotas.IBSEstadual,
			"ibsMunicipal": aliquotas.IBSMunicipal,
		},
	}
	item[dominio] = codigo

	id := sha256Hex(strings.Join([]string{
		args.Descricao, codigo, classificacao.CST, classificacao.CClassTrib,
		args.BaseCalculo.String(), args.Data, args.Municipio.String(), args.UF,
	}, "|"))

	payload := map[string]any{
		"id":            "rtc-operacao-completa-" + id,
		"versao":        "1.0.0",
		"dhFatoGerador": args.Data + "T00:00:00-03:00",
		"itens":         []any{item},
	}
	if strings.TrimSpace(args.Municipio.String()) != "" {
		payload["municipio"] = args.Municipio
	}
	if args.UF != "" {
		payload["uf"] = args.UF
	}
	return payload, nil
}

func numeroOuDefault(valor rawNumber, padrao string) rawNumber {
	if strings.TrimSpace(string(valor)) == "" {
		return rawNumber(padrao)
	}
	return valor
}

func filtrarErrosOpcionais(erros []erroValidacao, municipio string) []erroValidacao {
	if strings.TrimSpace(municipio) != "" {
		return erros
	}
	filtrados := make([]erroValidacao, 0, len(erros))
	for _, erro := range erros {
		if erro.Pointer == "/municipio" && erro.Code == "LOCAL-001" {
			continue
		}
		filtrados = append(filtrados, erro)
	}
	return filtrados
}

type rocOperacaoCompleta struct {
	Objetos []rocObjeto     `json:"objetos"`
	Total   json.RawMessage `json:"total"`
}

type rocObjeto struct {
	TribCalc rocTributos `json:"tribCalc"`
}

type rocTributos struct {
	IS     rocIS     `json:"IS"`
	IBSCBS rocIBSCBS `json:"IBSCBS"`
}

type rocIS struct {
	VIS json.RawMessage `json:"vIS"`
}

type rocIBSCBS struct {
	CST        string      `json:"CST"`
	CClassTrib string      `json:"cClassTrib"`
	GIBSCBS    rocGrupoIBS `json:"gIBSCBS"`
}

type rocGrupoIBS struct {
	VBC  json.RawMessage `json:"vBC"`
	VIBS json.RawMessage `json:"vIBS"`
	GCBS rocCBS          `json:"gCBS"`
}

type rocCBS struct {
	VCBS json.RawMessage `json:"vCBS"`
}

type rocTotal struct {
	TribCalc struct {
		ISTot     rocIS `json:"ISTot"`
		IBSCBSTot struct {
			VBCIBSCBS json.RawMessage `json:"vBCIBSCBS"`
			GIBS      struct {
				VIBS json.RawMessage `json:"vIBS"`
			} `json:"gIBS"`
			GCBS rocCBS `json:"gCBS"`
		} `json:"IBSCBSTot"`
	} `json:"tribCalc"`
}

func resumoCalculoOperacaoCompleta(body []byte, codigo string, classificacao classificacaoOperacao, baseCalculo json.Number) respostaOperacaoCompleta {
	var roc rocOperacaoCompleta
	_ = json.Unmarshal(body, &roc)

	var total rocTotal
	if len(roc.Total) > 0 {
		_ = json.Unmarshal(roc.Total, &total)
	}

	resposta := respostaOperacaoCompleta{
		Status:     "CALCULADO",
		Codigo:     codigo,
		CST:        classificacao.CST,
		CClassTrib: classificacao.CClassTrib,
		Total:      rawOuNulo(roc.Total),
	}
	var itemVIS, itemVIBS, itemVCBS, itemVBC json.RawMessage
	if len(roc.Objetos) > 0 {
		item := roc.Objetos[0].TribCalc
		if item.IBSCBS.CST != "" {
			resposta.CST = item.IBSCBS.CST
		}
		if item.IBSCBS.CClassTrib != "" {
			resposta.CClassTrib = item.IBSCBS.CClassTrib
		}
		itemVIS = item.IS.VIS
		itemVBC = item.IBSCBS.GIBSCBS.VBC
		itemVIBS = item.IBSCBS.GIBSCBS.VIBS
		itemVCBS = item.IBSCBS.GIBSCBS.GCBS.VCBS
	}

	resposta.BaseCalculo = rawOuValor(primeiroRaw(itemVBC, total.TribCalc.IBSCBSTot.VBCIBSCBS), baseCalculo.String())
	resposta.Tributos = &tributosOperacaoCompleta{
		VCBS: rawOuNulo(primeiroRaw(itemVCBS, total.TribCalc.IBSCBSTot.GCBS.VCBS)),
		VIBS: rawOuNulo(primeiroRaw(itemVIBS, total.TribCalc.IBSCBSTot.GIBS.VIBS)),
		VIS:  rawOuNulo(primeiroRaw(itemVIS, total.TribCalc.ISTot.VIS)),
	}
	return resposta
}

func primeiroRaw(valores ...json.RawMessage) json.RawMessage {
	for _, valor := range valores {
		if len(valor) > 0 && string(valor) != "null" {
			return valor
		}
	}
	return nil
}

func rawOuNulo(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

func rawOuValor(raw json.RawMessage, valor string) json.RawMessage {
	if len(raw) > 0 && string(raw) != "null" {
		return raw
	}
	if strings.TrimSpace(valor) == "" {
		return json.RawMessage("null")
	}
	return json.RawMessage(valor)
}
