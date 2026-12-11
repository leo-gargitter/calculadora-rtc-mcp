package rtc

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

const (
	statusCompleto = "COMPLETO"
	statusParcial  = "PARCIAL"
	statusAmbiguo  = "AMBIGUO"

	endpointRegular = "/calculadora/observabilidade/regime-geral"
	endpointSimples = "/calculadora/observabilidade/simples-nacional/nao-assistido"
)

const (
	defaultSimplesBaseURL = "http://127.0.0.1:8082/api"
	defaultSimplesTimeout = 30 * time.Second
)

// CompareConfigFromEnv lê SIMPLES_API_URL e SIMPLES_TIMEOUT para a tool
// composta. Os defaults espelham o provedor do Simples Nacional.
func CompareConfigFromEnv() CompareConfig {
	cfg := CompareConfig{
		SimplesBaseURL: defaultSimplesBaseURL,
		SimplesTimeout: defaultSimplesTimeout,
	}
	if v := strings.TrimSpace(os.Getenv("SIMPLES_API_URL")); v != "" {
		cfg.SimplesBaseURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("SIMPLES_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.SimplesTimeout = d
		}
	}
	return cfg
}

// rawNumber aceita tanto número JSON quanto string numérica, preservando o
// literal recebido (sem float64 no caminho).
type rawNumber string

func (n *rawNumber) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*n = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*n = rawNumber(strings.TrimSpace(s))
		return nil
	}
	*n = rawNumber(string(trimmed))
	return nil
}

type aliquotasEfetivasSimplesArgs struct {
	Anexo  string    `json:"anexo"`
	PCBSSN rawNumber `json:"pCBSSN"`
	PIBSSN rawNumber `json:"pIBSSN"`
	FatorR *bool     `json:"fatorR"`
}

type aliquotasNominaisArgs struct {
	CBS          rawNumber `json:"cbs"`
	IBSEstadual  rawNumber `json:"ibsEstadual"`
	IBSMunicipal rawNumber `json:"ibsMunicipal"`
}

type compararArgs struct {
	BaseCalculo                  rawNumber                     `json:"baseCalculo"`
	Data                         string                        `json:"data"`
	Municipio                    rawNumber                     `json:"municipio"`
	UF                           string                        `json:"uf"`
	Natureza                     string                        `json:"natureza"`
	NCM                          string                        `json:"ncm"`
	NBS                          string                        `json:"nbs"`
	Descricao                    string                        `json:"descricao"`
	CST                          string                        `json:"cst"`
	CClassTrib                   string                        `json:"cClassTrib"`
	ExigirClassificacaoExplicita bool                          `json:"exigirClassificacaoExplicita"`
	AliquotasEfetivasSimples     *aliquotasEfetivasSimplesArgs `json:"aliquotasEfetivasSimples"`
	AliquotasNominais            *aliquotasNominaisArgs        `json:"aliquotasNominais"`
}

type compareSide struct {
	VCBS        string                `json:"vCBS"`
	VIBS        string                `json:"vIBS"`
	VIS         string                `json:"vIS"`
	Total       string                `json:"total"`
	Procedencia rtcclient.Procedencia `json:"procedencia"`
}

type compareDifference struct {
	VCBS  string `json:"vCBS"`
	VIBS  string `json:"vIBS"`
	Total string `json:"total"`
}

type compareResult struct {
	Status     string             `json:"status"`
	Regular    *compareSide       `json:"regular"`
	Simples    *compareSide       `json:"simples,omitempty"`
	Diferenca  *compareDifference `json:"diferenca,omitempty"`
	Candidatos []any              `json:"candidatos,omitempty"`
	Premissas  []string           `json:"premissas"`
}

type reducaoClassificacao struct {
	Tributo    string `json:"tributo,omitempty"`
	Sigla      string `json:"sigla,omitempty"`
	Percentual string `json:"percentual,omitempty"`
}

type classificacaoComparar struct {
	CST           string                 `json:"cst"`
	CClassTrib    string                 `json:"cclassTrib"`
	Descricao     string                 `json:"descricao,omitempty"`
	PossuiReducao bool                   `json:"possuiReducao,omitempty"`
	Reducoes      []reducaoClassificacao `json:"reducoes,omitempty"`
}

type classificarCompararResposta struct {
	Itens []classificacaoComparar `json:"itens"`
	Total int                     `json:"total"`
}

type candidatoClassificacao struct {
	CST           string                 `json:"cst"`
	CClassTrib    string                 `json:"cClassTrib"`
	Descricao     string                 `json:"descricao,omitempty"`
	PossuiReducao bool                   `json:"possuiReducao"`
	Reducoes      []reducaoClassificacao `json:"reducoes,omitempty"`
}

func (c classificacaoComparar) candidato() candidatoClassificacao {
	return candidatoClassificacao{
		CST:           c.CST,
		CClassTrib:    c.CClassTrib,
		Descricao:     c.Descricao,
		PossuiReducao: c.PossuiReducao,
		Reducoes:      c.Reducoes,
	}
}

func (c classificacaoComparar) semReducao() bool {
	return !c.PossuiReducao && len(c.Reducoes) == 0
}

type compareCacheEntry struct {
	result  compareResult
	expires time.Time
}

type procedencedError struct {
	base *rtcclient.Error
	proc rtcclient.Procedencia
}

func (e *procedencedError) Error() string                      { return e.base.Error() }
func (e *procedencedError) Unwrap() error                      { return e.base }
func (e *procedencedError) Procedencia() rtcclient.Procedencia { return e.proc }

func (p *Provider) handleCompararRegimes(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeCompararArgs(raw)
	if err != nil {
		return nil, err
	}
	base, municipio, natureza, err := validateCompararArgs(args)
	if err != nil {
		return nil, err
	}

	cst, cClassTrib, candidatos, classificacaoPremissas, err := p.resolverClassificacaoComparar(ctx, args)
	if err != nil {
		return nil, err
	}
	if len(candidatos) > 0 {
		if len(candidatos) > 5 {
			candidatos = candidatos[:5]
		}
		return compareResult{Status: statusAmbiguo, Candidatos: candidatos}, nil
	}
	args.CST = cst
	args.CClassTrib = cClassTrib

	nominais, premissas, err := p.resolveAliquotasNominais(ctx, args, municipio)
	if err != nil {
		return nil, err
	}
	premissas = append(classificacaoPremissas, premissas...)

	regularPayload, err := buildRegularPayload(args, base, municipio, nominais)
	if err != nil {
		return nil, err
	}
	regularBody, err := json.Marshal(regularPayload)
	if err != nil {
		return nil, rtcclient.NewError(rtcclient.CodeEntradaInvalida, "não foi possível montar o payload do regime regular: "+err.Error(), "Confira os campos da operação.")
	}

	simplesPayload, simplesPremissas, err := buildSimplesPayload(args, base, natureza)
	if err != nil {
		return nil, err
	}
	premissas = append(premissas, simplesPremissas...)

	var simplesBody []byte
	if simplesPayload != nil {
		simplesBody, err = json.Marshal(simplesPayload)
		if err != nil {
			return nil, rtcclient.NewError(rtcclient.CodeEntradaInvalida, "não foi possível montar o payload do Simples: "+err.Error(), "Confira os campos da operação.")
		}
	}

	cacheKey := compareCacheKey(regularBody, simplesBody)
	if cached, ok := p.comparisonCacheGet(cacheKey); ok {
		return cached, nil
	}

	started := p.now()
	regularResult, err := p.client.PostJSON(ctx, endpointRegular, regularBody)
	if err != nil {
		return nil, &procedencedError{
			base: rtcclient.AsError(err),
			proc: failureProvenance(p.client.BaseURL(), endpointRegular, rtcclient.EngineLabel(""), regularBody, started, p.now()),
		}
	}
	regularSide, err := sideFromRegular(regularResult, p.client.BaseURL())
	if err != nil {
		return nil, &procedencedError{base: rtcclient.AsError(err), proc: regularResult.Provenance(p.client.BaseURL())}
	}

	if simplesPayload == nil {
		result := compareResult{
			Status:    statusParcial,
			Regular:   &regularSide,
			Premissas: append(premissas, "Simples não calculado: informe aliquotasEfetivasSimples (anexo, pCBSSN e pIBSSN) para comparar os regimes."),
		}
		p.comparisonCachePut(cacheKey, result)
		return result, nil
	}

	if p.simples == nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeUpstreamNaoConfigurado,
			"cliente do Simples Nacional não configurado",
			"Defina SIMPLES_API_URL para habilitar a comparação com o Simples.",
		)
	}

	simplesStarted := p.now()
	simplesResult, err := p.simples.PostJSON(ctx, endpointSimples, simplesBody)
	if err != nil {
		return nil, &procedencedError{
			base: rtcclient.AsError(err),
			proc: failureProvenance(p.simples.BaseURL(), endpointSimples, simplesEngineLabel(""), simplesBody, simplesStarted, p.now()),
		}
	}
	simplesSide, err := sideFromSimples(simplesResult, p.simples.BaseURL())
	if err != nil {
		return nil, &procedencedError{base: rtcclient.AsError(err), proc: simplesResult.ProvenanceWithEngine(p.simples.BaseURL(), simplesEngineLabel(simplesResult.AppVersion))}
	}

	diferenca, err := differenceBetween(regularSide, simplesSide)
	if err != nil {
		return nil, err
	}

	result := compareResult{
		Status:    statusCompleto,
		Regular:   &regularSide,
		Simples:   &simplesSide,
		Diferenca: diferenca,
		Premissas: premissas,
	}
	p.comparisonCachePut(cacheKey, result)
	return result, nil
}

func decodeCompararArgs(raw json.RawMessage) (*compararArgs, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = json.RawMessage("{}")
	}
	var args compararArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"argumentos inválidos: "+err.Error(),
			"Envie um objeto JSON conforme o inputSchema de rtc_comparar_regimes.",
		)
	}
	return &args, nil
}

func validateCompararArgs(args *compararArgs) (string, string, string, error) {
	base := strings.TrimSpace(string(args.BaseCalculo))
	if base == "" {
		return "", "", "", entradaInvalida("campo 'baseCalculo' obrigatório", "Informe a base de cálculo como número.")
	}
	d, err := parseDecimal(base)
	if err != nil || d.value.Sign() < 0 {
		return "", "", "", entradaInvalida("campo 'baseCalculo' inválido: "+base, "Informe um número decimal não negativo.")
	}

	data := strings.TrimSpace(args.Data)
	if data == "" {
		return "", "", "", entradaInvalida("campo 'data' obrigatório", "Informe a data do fato gerador no formato AAAA-MM-DD.")
	}
	if _, err := time.Parse("2006-01-02", data); err != nil {
		return "", "", "", entradaInvalida("campo 'data' inválido: "+data, "Use o formato AAAA-MM-DD.")
	}

	municipio := strings.TrimSpace(string(args.Municipio))
	if municipio == "" {
		return "", "", "", entradaInvalida("campo 'municipio' obrigatório", "Informe o código IBGE do município, por exemplo 4314902.")
	}
	if _, err := strconv.ParseInt(municipio, 10, 64); err != nil {
		return "", "", "", entradaInvalida("campo 'municipio' inválido: "+municipio, "Informe o código IBGE numérico do município.")
	}

	uf := strings.ToUpper(strings.TrimSpace(args.UF))
	if len(uf) != 2 {
		return "", "", "", entradaInvalida("campo 'uf' inválido: "+args.UF, "Informe a sigla da UF com duas letras, por exemplo RS.")
	}

	natureza := strings.ToUpper(strings.TrimSpace(args.Natureza))
	switch natureza {
	case "BEM", "SERVICO":
	default:
		return "", "", "", entradaInvalida("campo 'natureza' inválido: "+args.Natureza, "Use 'BEM' ou 'SERVICO'.")
	}

	if efetivas := args.AliquotasEfetivasSimples; efetivas != nil {
		anexo := strings.TrimSpace(efetivas.Anexo)
		switch anexo {
		case "anexoI", "anexoII", "anexoIII", "anexoIV", "anexoV":
		default:
			return "", "", "", entradaInvalida("campo 'aliquotasEfetivasSimples.anexo' inválido: "+efetivas.Anexo, "Use anexoI, anexoII, anexoIII, anexoIV ou anexoV.")
		}
		if strings.TrimSpace(string(efetivas.PCBSSN)) == "" || strings.TrimSpace(string(efetivas.PIBSSN)) == "" {
			return "", "", "", entradaInvalida("aliquotasEfetivasSimples exige pCBSSN e pIBSSN", "Informe as duas alíquotas efetivas do anexo, em pontos percentuais.")
		}
	}

	return base, municipio, natureza, nil
}

func entradaInvalida(detalhe, acao string) *rtcclient.Error {
	return rtcclient.NewError(rtcclient.CodeEntradaInvalida, detalhe, acao)
}

// resolverClassificacaoComparar reaproveita o mecanismo de catálogo da
// rtc_operacao_completa para obter o par CST/cClassTrib quando o chamador
// informa apenas nbs/ncm. Se a busca devolver mais de um código, ou se a
// classificação vigente tiver mais de um par e nenhuma regra de desempate
// segura, devolve os candidatos para o handler responder AMBIGUO sem chamar
// os motores.
func (p *Provider) resolverClassificacaoComparar(ctx context.Context, args *compararArgs) (string, string, []any, []string, error) {
	cst := strings.TrimSpace(args.CST)
	cClassTrib := strings.TrimSpace(args.CClassTrib)
	if cst != "" || cClassTrib != "" {
		return cst, cClassTrib, nil, nil, nil
	}

	opArgs := &operacaoCompletaArgs{
		Descricao: strings.TrimSpace(args.Descricao),
		NCM:       strings.TrimSpace(args.NCM),
		NBS:       strings.TrimSpace(args.NBS),
		Data:      strings.TrimSpace(args.Data),
		UF:        strings.ToUpper(strings.TrimSpace(args.UF)),
	}

	codigo, dominio, candidatosCodigo, err := p.resolverCodigoOperacao(ctx, opArgs)
	if err != nil {
		return "", "", nil, nil, erroCatalogoClassificacao(err)
	}
	if len(candidatosCodigo) > 1 {
		candidatos := make([]any, 0, len(candidatosCodigo))
		for _, candidato := range candidatosCodigo {
			candidatos = append(candidatos, candidato)
		}
		return "", "", candidatos, nil, nil
	}
	if codigo == "" {
		return "", "", nil, nil, entradaInvalida(
			"não foi possível resolver ncm/nbs a partir dos dados informados",
			"Informe 'cst' e 'cClassTrib' explicitamente, ou um 'ncm'/'nbs' válido.",
		)
	}

	entrada := map[string]any{
		"descricao": opArgs.Descricao,
		"data":      opArgs.Data,
	}
	entrada[dominio] = codigo
	var resposta classificarCompararResposta
	if err := p.chamarToolCatalogo(ctx, toolCatalogoClassificar, entrada, &resposta); err != nil {
		return "", "", nil, nil, erroCatalogoClassificacao(err)
	}
	if len(resposta.Itens) == 0 {
		return "", "", nil, nil, entradaInvalida(
			"catálogo não devolveu cst/cClassTrib vigente para "+codigo,
			"Informe 'cst' e 'cClassTrib' explicitamente.",
		)
	}

	escolha := escolherClassificacaoComparar(resposta.Itens, codigo, dominio, args.ExigirClassificacaoExplicita)
	if len(escolha.Candidatos) > 0 {
		return "", "", escolha.Candidatos, nil, nil
	}
	if escolha.CST == "" || escolha.CClassTrib == "" {
		return "", "", nil, nil, entradaInvalida(
			"catálogo não devolveu cst/cClassTrib vigente para "+codigo,
			"Informe 'cst' e 'cClassTrib' explicitamente.",
		)
	}
	return escolha.CST, escolha.CClassTrib, nil, escolha.Premissas, nil
}

const (
	classificacaoPadraoCST        = "000"
	classificacaoPadraoCClassTrib = "000001"
)

type classificacaoEscolhida struct {
	CST        string
	CClassTrib string
	Candidatos []any
	Premissas  []string
}

// escolherClassificacaoComparar aplica a mesma semântica em rtc_comparar_regimes
// e rtc_operacao_completa. O catálogo só é usado automaticamente quando há
// exatamente um par sem redução. Se houver vários pares, ou todos tiverem
// redução, a escolha padrão é a tributação integral 000/000001 — a menos que o
// chamador exija classificação explícita, quando os candidatos são devolvidos.
func escolherClassificacaoComparar(itens []classificacaoComparar, codigo, dominio string, exigirExplicita bool) classificacaoEscolhida {
	if len(itens) == 0 {
		return classificacaoEscolhida{}
	}

	var semReducao []classificacaoComparar
	for _, item := range itens {
		if item.semReducao() {
			semReducao = append(semReducao, item)
		}
	}
	if len(semReducao) == 1 {
		escolhida := semReducao[0]
		var premissas []string
		if len(itens) > 1 {
			premissas = append(premissas, "Classificação resolvida no catálogo: cst="+escolhida.CST+
				" cClassTrib="+escolhida.CClassTrib+" (único par sem redução entre "+
				strconv.Itoa(len(itens))+" pares).")
		}
		return classificacaoEscolhida{CST: escolhida.CST, CClassTrib: escolhida.CClassTrib, Premissas: premissas}
	}

	if exigirExplicita {
		candidatos := make([]any, 0, len(itens))
		for _, item := range itens {
			candidatos = append(candidatos, item.candidato())
		}
		return classificacaoEscolhida{Candidatos: candidatos}
	}

	premissa := "classificação padrão 000001 (tributação integral); o código " +
		strings.ToUpper(strings.TrimSpace(dominio)) + " " + codigo + " tem " +
		strconv.Itoa(len(itens)) + " candidatos no catálogo e nenhum inequívoco — informe cClassTrib se houver tratamento específico"
	return classificacaoEscolhida{
		CST:        classificacaoPadraoCST,
		CClassTrib: classificacaoPadraoCClassTrib,
		Premissas:  []string{premissa},
	}
}

func erroCatalogoClassificacao(err error) error {
	rtcErr := rtcclient.AsError(err)
	if rtcErr.Codigo == rtcclient.CodeCatalogoIndisponivel {
		return rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"catálogo indisponível para resolver cst/cClassTrib: "+rtcErr.Error(),
			"Informe 'cst' e 'cClassTrib' explicitamente para comparar os regimes.",
		)
	}
	return err
}

type nominalRates struct {
	cbs          string
	ibsEstadual  string
	ibsMunicipal string
}

// resolveAliquotasNominais completa as alíquotas que o agente não informou.
//
// Em 2027 — primeiro ano de transição — o motor ainda não publica alíquota de
// referência de CBS/IBS: o IBS de referência é 0,1%, mas os endpoints
// /dados-abertos/aliquota-* respondem 404 ("Alíquota de referencia ou padrão
// não encontrada"). Esse 404 significa "sem alíquota publicada para a data",
// não upstream indisponível: quem chama precisa informar aliquotasNominais
// explicitamente. Por isso ele vira ALIQUOTA_NAO_PUBLICADA com ação clara.
func (p *Provider) resolveAliquotasNominais(ctx context.Context, args *compararArgs, municipio string) (nominalRates, []string, error) {
	var rates nominalRates
	var premissas []string

	if args.AliquotasNominais != nil {
		rates.cbs = strings.TrimSpace(string(args.AliquotasNominais.CBS))
		rates.ibsEstadual = strings.TrimSpace(string(args.AliquotasNominais.IBSEstadual))
		rates.ibsMunicipal = strings.TrimSpace(string(args.AliquotasNominais.IBSMunicipal))
	}

	if rates.cbs == "" {
		value, proc, err := p.aliquotaEnte(ctx, "/calculadora/dados-abertos/aliquota-uniao", url.Values{"data": {strings.TrimSpace(args.Data)}})
		if err != nil {
			if isAliquotaNaoPublicada(err) {
				return nominalRates{}, nil, &procedencedError{
					base: erroAliquotaNaoPublicada("CBS", "cbs", "/dados-abertos/aliquota-uniao", strings.TrimSpace(args.Data), err),
					proc: proc,
				}
			}
			premissas = append(premissas, "CBS nominal não informada nem resolvida em /dados-abertos/aliquota-uniao; o campo foi omitido, sem valor inventado.")
		} else {
			rates.cbs = value
			premissas = append(premissas, "Alíquota nominal da CBS resolvida em /dados-abertos/aliquota-uniao: "+value+".")
		}
	}

	if rates.ibsEstadual == "" {
		codigoUf, err := codigoUF(args.UF, municipio)
		if err != nil {
			return nominalRates{}, nil, err
		}
		value, proc, err := p.aliquotaEnte(ctx, "/calculadora/dados-abertos/aliquota-uf", url.Values{
			"codigoUf": {codigoUf},
			"data":     {strings.TrimSpace(args.Data)},
		})
		if err != nil {
			base := erroAliquotaNominal("IBS estadual", "/dados-abertos/aliquota-uf", err)
			if isAliquotaNaoPublicada(err) {
				base = erroAliquotaNaoPublicada("IBS estadual", "ibsEstadual", "/dados-abertos/aliquota-uf", strings.TrimSpace(args.Data), err)
			}
			return nominalRates{}, nil, &procedencedError{base: base, proc: proc}
		}
		rates.ibsEstadual = value
		premissas = append(premissas, "Alíquota nominal do IBS estadual resolvida em /dados-abertos/aliquota-uf (codigoUf="+codigoUf+"): "+value+".")
	}

	if rates.ibsMunicipal == "" {
		value, proc, err := p.aliquotaEnte(ctx, "/calculadora/dados-abertos/aliquota-municipio", url.Values{
			"codigoMunicipio": {municipio},
			"data":            {strings.TrimSpace(args.Data)},
		})
		if err != nil {
			base := erroAliquotaNominal("IBS municipal", "/dados-abertos/aliquota-municipio", err)
			if isAliquotaNaoPublicada(err) {
				base = erroAliquotaNaoPublicada("IBS municipal", "ibsMunicipal", "/dados-abertos/aliquota-municipio", strings.TrimSpace(args.Data), err)
			}
			return nominalRates{}, nil, &procedencedError{base: base, proc: proc}
		}
		rates.ibsMunicipal = value
		premissas = append(premissas, "Alíquota nominal do IBS municipal resolvida em /dados-abertos/aliquota-municipio (codigoMunicipio="+municipio+"): "+value+".")
	}

	return rates, premissas, nil
}

func (p *Provider) aliquotaEnte(ctx context.Context, endpoint string, filtros url.Values) (string, rtcclient.Procedencia, error) {
	consulta := endpoint + "?" + filtros.Encode()
	started := p.now()
	result, err := p.client.GetCachedJSON(ctx, consulta)
	if err != nil {
		proc := failureProvenanceGet(p.client.BaseURL(), consulta, rtcclient.EngineLabel(""), started, p.now())
		return "", proc, err
	}
	proc := result.Provenance(p.client.BaseURL())
	obj, err := decodeJSONObject(result.Body)
	if err != nil {
		return "", proc, entradaInvalida("resposta de alíquota do ente não é objeto JSON", "Verifique o contrato do endpoint /dados-abertos no upstream.")
	}
	for _, chave := range []string{"aliquotaPropria", "aliquotaReferencia"} {
		if valor, ok := lookupScalar(obj, chave); ok && strings.TrimSpace(valor) != "" {
			return valor, proc, nil
		}
	}
	return "", proc, entradaInvalida("resposta de alíquota do ente sem aliquotaPropria/aliquotaReferencia", "Verifique o contrato do endpoint /dados-abertos no upstream.")
}

func isAliquotaNaoPublicada(err error) bool {
	return rtcclient.AsError(err).Codigo == "UPSTREAM_HTTP_404"
}

func erroAliquotaNaoPublicada(nome, campo, endpoint, data string, err error) *rtcclient.Error {
	return rtcclient.NewError(
		rtcclient.CodeAliquotaNaoPublicada,
		"não há alíquota de referência da "+nome+" publicada para "+data+" em "+endpoint+": "+err.Error(),
		"Informe aliquotasNominais."+campo+" explicitamente (cbs, ibsEstadual e ibsMunicipal). "+
			"Em 2027, ano de transição, o motor ainda não publica a alíquota de referência de CBS/IBS (IBS de referência 0,1%); "+
			"o 404 significa 'sem alíquota publicada', não upstream fora do ar.",
	)
}

func erroAliquotaNominal(nome, endpoint string, err error) *rtcclient.Error {
	return rtcclient.NewError(
		rtcclient.CodeUpstreamUnavailable,
		"não foi possível obter a alíquota nominal da "+nome+" em "+endpoint+": "+err.Error(),
		"Informe aliquotasNominais."+nome+" explicitamente ou verifique o upstream em RTC_API_URL.",
	)
}

var ufCodigoIBGE = map[string]string{
	"AC": "12", "AL": "27", "AP": "16", "AM": "13", "BA": "29", "CE": "23",
	"DF": "53", "ES": "32", "GO": "52", "MA": "21", "MT": "51", "MS": "50",
	"MG": "31", "PA": "15", "PB": "25", "PR": "41", "PE": "26", "PI": "22",
	"RJ": "33", "RN": "24", "RS": "43", "RO": "11", "RR": "14", "SC": "42",
	"SP": "35", "SE": "28", "TO": "17",
}

func codigoUF(sigla, municipio string) (string, error) {
	if codigo, ok := ufCodigoIBGE[strings.ToUpper(strings.TrimSpace(sigla))]; ok {
		return codigo, nil
	}
	if len(municipio) >= 2 {
		prefixo := municipio[:2]
		if _, err := strconv.Atoi(prefixo); err == nil {
			return prefixo, nil
		}
	}
	return "", entradaInvalida("não foi possível resolver o código IBGE da UF "+sigla, "Informe a sigla de uma UF válida ou o município IBGE completo.")
}

func buildRegularPayload(args *compararArgs, base, municipio string, rates nominalRates) (map[string]any, error) {
	nominais := map[string]any{}
	if rates.cbs != "" {
		nominais["cbs"] = json.Number(rates.cbs)
	}
	if rates.ibsEstadual != "" {
		nominais["ibsEstadual"] = json.Number(rates.ibsEstadual)
	}
	if rates.ibsMunicipal != "" {
		nominais["ibsMunicipal"] = json.Number(rates.ibsMunicipal)
	}
	item := map[string]any{
		"numero":            1,
		"baseCalculo":       json.Number(base),
		"aliquotasNominais": nominais,
	}
	if v := strings.TrimSpace(args.NCM); v != "" {
		item["ncm"] = v
	}
	if v := strings.TrimSpace(args.NBS); v != "" {
		item["nbs"] = v
	}
	if v := strings.TrimSpace(args.CST); v != "" {
		item["cst"] = v
	}
	if v := strings.TrimSpace(args.CClassTrib); v != "" {
		item["cClassTrib"] = v
	}

	tpDoc := 55
	if strings.EqualFold(strings.TrimSpace(args.Natureza), "SERVICO") {
		tpDoc = 91
	}

	return map[string]any{
		"id":            "rtc-comparar-regimes",
		"versao":        "0.0.1",
		"dhFatoGerador": strings.TrimSpace(args.Data) + "T00:00:00-03:00",
		"municipio":     json.Number(municipio),
		"uf":            strings.ToUpper(strings.TrimSpace(args.UF)),
		"tpDoc":         tpDoc,
		"itens":         []any{item},
	}, nil
}

func buildSimplesPayload(args *compararArgs, base, natureza string) (map[string]any, []string, error) {
	if args.AliquotasEfetivasSimples == nil {
		return nil, nil, nil
	}

	cAtivSN := "01"
	tpDoc := "55"
	premissas := []string{"Simples calculado com tpDoc 55 (NF-e) e cAtivSN 01 (bem)."}
	if natureza == "SERVICO" {
		cAtivSN = "09"
		tpDoc = "91"
		premissas = []string{"Simples calculado com tpDoc 91 (NFS-e) e cAtivSN 09 (serviço)."}
	}

	efetivas := args.AliquotasEfetivasSimples
	item := map[string]any{
		"numero":               1,
		"cAtivSN":              cAtivSN,
		"baseCalculo":          formatBase(base),
		"valorImpostoSeletivo": "0.00",
	}
	if v := strings.TrimSpace(args.NCM); v != "" {
		item["ncm"] = v
	}
	if v := strings.TrimSpace(args.NBS); v != "" {
		item["nbs"] = v
	}
	if v := strings.TrimSpace(args.CST); v != "" {
		item["cst"] = v
	}
	if v := strings.TrimSpace(args.CClassTrib); v != "" {
		item["cClassTrib"] = v
	}

	payload := map[string]any{
		"id":     "rtc-comparar-regimes",
		"versao": "2.0.0",
		"data":   strings.TrimSpace(args.Data),
		"tpDoc":  tpDoc,
		"itens":  []any{item},
	}

	if natureza == "SERVICO" {
		payload["opSimpNac"] = "3"
		payload["regApIBSCBSSN"] = "1"
		payload["regApTribSN"] = "1"
		item["tribISSQN"] = "1"
		item["tpRetISSQN"] = "1"
		premissas = append(premissas, "NFS-e premissa: opSimpNac=3, regApIBSCBSSN=1, regApTribSN=1, tribISSQN=1 e tpRetISSQN=1.")
	} else {
		payload["CRT"] = "1"
	}

	aliquotas := map[string]any{
		efetivas.Anexo: map[string]any{
			"pCBSSN": strings.TrimSpace(string(efetivas.PCBSSN)),
			"pIBSSN": strings.TrimSpace(string(efetivas.PIBSSN)),
		},
	}
	if efetivas.FatorR != nil {
		aliquotas["fatorR"] = *efetivas.FatorR
	}
	payload["aliquotasEfetivas"] = aliquotas
	premissas = append(premissas, "Simples: alíquotas efetivas de "+efetivas.Anexo+" (pCBSSN="+strings.TrimSpace(string(efetivas.PCBSSN))+", pIBSSN="+strings.TrimSpace(string(efetivas.PIBSSN))+").")

	return payload, premissas, nil
}

func formatBase(base string) string {
	d, err := parseDecimal(base)
	if err != nil {
		return base
	}
	if d.scale >= 2 {
		return d.String()
	}
	aligned := d.scaleTo(2)
	return aligned.String()
}

type motorError struct {
	Code    string
	Pointer string
	Detail  string
	Title   string
}

// errosDoMotor extrai os erros item a item que o motor devolve em HTTP 200.
// O estado CALCULADO/CALCULO_SIMULADO é sucesso; qualquer outro é rejeição.
func errosDoMotor(obj map[string]any) ([]motorError, bool) {
	objetos, ok := obj["objetos"].([]any)
	if !ok {
		return nil, false
	}
	var erros []motorError
	falhou := false
	for _, raw := range objetos {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		estado := textoDe(item["estadoItem"])
		if estado == "" || estado == "CALCULADO" || estado == "CALCULO_SIMULADO" {
			continue
		}
		falhou = true
		lista, _ := item["erros"].([]any)
		for _, rawErro := range lista {
			erro, ok := rawErro.(map[string]any)
			if !ok {
				continue
			}
			erros = append(erros, motorError{
				Code:    textoDe(erro["code"]),
				Pointer: textoDe(erro["pointer"]),
				Detail:  textoDe(erro["detail"]),
				Title:   textoDe(erro["title"]),
			})
		}
	}
	return erros, falhou
}

func motorFailureError(origem string, erros []motorError) *rtcclient.Error {
	if len(erros) == 0 {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			origem+" não calculou o item e não devolveu erros detalhados",
			"Confira o payload; use rtc_calcular_observabilidade para ver o estado de cada item.",
		)
	}

	partes := make([]string, 0, len(erros))
	codigo := ""
	for _, erro := range erros {
		if codigo == "" {
			codigo = erro.Code
		}
		parte := erro.Code
		if erro.Pointer != "" {
			if parte != "" {
				parte += " em "
			}
			parte += erro.Pointer
		}
		texto := erro.Detail
		if texto == "" {
			texto = erro.Title
		}
		if texto != "" {
			if parte != "" {
				parte += ": "
			}
			parte += texto
		}
		if parte != "" {
			partes = append(partes, parte)
		}
	}
	if codigo == "" {
		codigo = rtcclient.CodeEntradaInvalida
	}
	return rtcclient.NewError(
		codigo,
		origem+" rejeitou a operação: "+strings.Join(partes, "; "),
		"Corrija o campo indicado pelo pointer e chame novamente; use rtc_explicar_erro para o código do motor.",
	)
}

// totaisRegimeRegular prefere os totais oficiais do motor e, quando eles não
// vieram (por exemplo na resposta de um item de serviço calculado só com os
// grupos por item), soma os valores de objetos[].tribCalc.IBSCBS.gIBSCBS.
func totaisRegimeRegular(obj map[string]any) (string, string, string, bool) {
	vCBS, okCBS := valorPreenchido(obj, "total", "tribCalc", "IBSCBSTot", "gCBS", "vCBS")
	vIBS, okIBS := valorPreenchido(obj, "total", "tribCalc", "IBSCBSTot", "gIBS", "vIBS")
	if okCBS && okIBS {
		vIS, ok := valorPreenchido(obj, "total", "tribCalc", "ISTot", "vIS")
		if !ok {
			vIS = "0.00"
		}
		return vCBS, vIBS, vIS, true
	}
	return totaisDosItens(obj)
}

func totaisDosItens(obj map[string]any) (string, string, string, bool) {
	objetos, ok := obj["objetos"].([]any)
	if !ok || len(objetos) == 0 {
		return "", "", "", false
	}
	cbs := make([]string, 0, len(objetos))
	ibs := make([]string, 0, len(objetos))
	is := make([]string, 0, len(objetos))
	for _, raw := range objetos {
		item, ok := raw.(map[string]any)
		if !ok {
			return "", "", "", false
		}
		itemCBS, ok := valorPreenchido(item, "tribCalc", "IBSCBS", "gIBSCBS", "gCBS", "vCBS")
		if !ok {
			return "", "", "", false
		}
		itemIBS, ok := valorPreenchido(item, "tribCalc", "IBSCBS", "gIBSCBS", "vIBS")
		if !ok {
			return "", "", "", false
		}
		itemIS, ok := valorPreenchido(item, "tribCalc", "IS", "vIS")
		if !ok {
			itemIS = "0.00"
		}
		cbs = append(cbs, itemCBS)
		ibs = append(ibs, itemIBS)
		is = append(is, itemIS)
	}
	vCBS, err := sumDecimals(cbs...)
	if err != nil {
		return "", "", "", false
	}
	vIBS, err := sumDecimals(ibs...)
	if err != nil {
		return "", "", "", false
	}
	vIS, err := sumDecimals(is...)
	if err != nil {
		return "", "", "", false
	}
	return vCBS, vIBS, vIS, true
}

func valorPreenchido(obj map[string]any, path ...string) (string, bool) {
	valor, ok := lookupPath(obj, path...)
	if !ok || strings.TrimSpace(valor) == "" {
		return "", false
	}
	return valor, true
}

func textoDe(value any) string {
	texto, ok := scalarString(value)
	if !ok {
		return ""
	}
	return strings.TrimSpace(texto)
}

func sideFromRegular(result *rtcclient.Result, upstream string) (compareSide, error) {
	obj, err := decodeJSONObject(result.Body)
	if err != nil {
		return compareSide{}, entradaInvalida("resposta do regime regular não é objeto JSON", "Verifique o contrato de /calculadora/observabilidade/regime-geral.")
	}
	if erros, falhou := errosDoMotor(obj); falhou {
		return compareSide{}, motorFailureError("regime regular", erros)
	}
	vCBS, vIBS, vIS, ok := totaisRegimeRegular(obj)
	if !ok {
		return compareSide{}, entradaInvalida(
			"resposta do regime regular sem total.tribCalc.IBSCBSTot.gCBS.vCBS/vIBS nem objetos[].tribCalc.IBSCBS.gIBSCBS.gCBS.vCBS/vIBS",
			"Verifique o contrato do endpoint de observabilidade.",
		)
	}
	total, err := sumDecimals(vCBS, vIBS, vIS)
	if err != nil {
		return compareSide{}, entradaInvalida("valores do regime regular inválidos: "+err.Error(), "Verifique se o upstream devolveu números/strings decimais.")
	}
	return compareSide{
		VCBS:        vCBS,
		VIBS:        vIBS,
		VIS:         vIS,
		Total:       total,
		Procedencia: result.Provenance(upstream),
	}, nil
}

func sideFromSimples(result *rtcclient.Result, upstream string) (compareSide, error) {
	obj, err := decodeJSONObject(result.Body)
	if err != nil {
		return compareSide{}, entradaInvalida("resposta do Simples não é objeto JSON", "Verifique o contrato de /calculadora/observabilidade/simples-nacional/nao-assistido.")
	}
	if erros, falhou := errosDoMotor(obj); falhou {
		return compareSide{}, motorFailureError("Simples Nacional", erros)
	}
	vCBS, ok := lookupPath(obj, "total", "vCBSSNtot")
	if !ok {
		return compareSide{}, entradaInvalida("resposta do Simples sem total.vCBSSNtot", "Verifique o contrato do endpoint não assistido.")
	}
	vIBS, ok := lookupPath(obj, "total", "vIBSSNtot")
	if !ok {
		return compareSide{}, entradaInvalida("resposta do Simples sem total.vIBSSNtot", "Verifique o contrato do endpoint não assistido.")
	}
	vIS, ok := lookupPath(obj, "total", "totalIs")
	if !ok || strings.TrimSpace(vIS) == "" {
		vIS = "0.00"
	}
	total, ok := lookupPath(obj, "total", "totalTributos")
	if !ok || strings.TrimSpace(total) == "" {
		total, err = sumDecimals(vCBS, vIBS, vIS)
		if err != nil {
			return compareSide{}, entradaInvalida("valores do Simples inválidos: "+err.Error(), "Verifique se o upstream devolveu números/strings decimais.")
		}
	}
	return compareSide{
		VCBS:        vCBS,
		VIBS:        vIBS,
		VIS:         vIS,
		Total:       total,
		Procedencia: result.ProvenanceWithEngine(upstream, simplesEngineLabel(result.AppVersion)),
	}, nil
}

func differenceBetween(regular, simples compareSide) (*compareDifference, error) {
	vCBS, err := subtractDecimals(regular.VCBS, simples.VCBS)
	if err != nil {
		return nil, entradaInvalida("não foi possível calcular a diferença de CBS: "+err.Error(), "Verifique os valores devolvidos pelos dois motores.")
	}
	vIBS, err := subtractDecimals(regular.VIBS, simples.VIBS)
	if err != nil {
		return nil, entradaInvalida("não foi possível calcular a diferença de IBS: "+err.Error(), "Verifique os valores devolvidos pelos dois motores.")
	}
	total, err := subtractDecimals(regular.Total, simples.Total)
	if err != nil {
		return nil, entradaInvalida("não foi possível calcular a diferença total: "+err.Error(), "Verifique os valores devolvidos pelos dois motores.")
	}
	return &compareDifference{VCBS: vCBS, VIBS: vIBS, Total: total}, nil
}

func simplesEngineLabel(appVersion string) string {
	if appVersion == "" {
		return "calculadora-rtc-simples-nacional (versão desconhecida)"
	}
	return "calculadora-rtc-simples-nacional " + appVersion
}

func failureProvenance(baseURL, endpoint, engine string, payload []byte, started, finished time.Time) rtcclient.Procedencia {
	return rtcclient.Procedencia{
		Engine:        engine,
		Upstream:      baseURL,
		Endpoint:      endpoint,
		RequestSha256: sha256Hex(string(payload)),
		ExecutadoEm:   started.UTC().Format(time.RFC3339),
		DuracaoMs:     finished.Sub(started).Milliseconds(),
		Cache:         false,
	}
}

// failureProvenanceGet replica o hash de request do cliente (método + URL) para
// que a procedência de um GET de alíquota que falhou continue auditável.
func failureProvenanceGet(baseURL, endpoint, engine string, started, finished time.Time) rtcclient.Procedencia {
	fullURL := strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(endpoint, "/")
	return rtcclient.Procedencia{
		Engine:        engine,
		Upstream:      baseURL,
		Endpoint:      endpoint,
		RequestSha256: sha256Hex("GET " + fullURL),
		ExecutadoEm:   started.UTC().Format(time.RFC3339),
		DuracaoMs:     finished.Sub(started).Milliseconds(),
		Cache:         false,
	}
}

func compareCacheKey(regular, simples []byte) string {
	return sha256Hex(string(regular)) + "|" + sha256Hex(string(simples))
}

func (p *Provider) comparisonCacheGet(key string) (compareResult, bool) {
	if p.cacheTTL <= 0 {
		return compareResult{}, false
	}
	now := p.now()
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()
	entry, ok := p.cache[key]
	if !ok {
		return compareResult{}, false
	}
	if !now.Before(entry.expires) {
		p.comparisonCacheDeleteLocked(key)
		return compareResult{}, false
	}
	result := copyCompareResult(entry.result)
	markCached(&result, now)
	return result, true
}

func (p *Provider) comparisonCachePut(key string, result compareResult) {
	if p.cacheTTL <= 0 {
		return
	}
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()
	if _, ok := p.cache[key]; !ok {
		p.cacheOrder = append(p.cacheOrder, key)
	}
	p.cache[key] = compareCacheEntry{result: copyCompareResult(result), expires: p.now().Add(p.cacheTTL)}
	for len(p.cache) > p.cacheMaxEntries {
		evicted := false
		for len(p.cacheOrder) > 0 {
			oldest := p.cacheOrder[0]
			p.cacheOrder = p.cacheOrder[1:]
			if _, present := p.cache[oldest]; present {
				delete(p.cache, oldest)
				evicted = true
				break
			}
		}
		if !evicted {
			break
		}
	}
}

func (p *Provider) comparisonCacheDeleteLocked(key string) {
	delete(p.cache, key)
	for i, k := range p.cacheOrder {
		if k == key {
			p.cacheOrder = append(p.cacheOrder[:i], p.cacheOrder[i+1:]...)
			break
		}
	}
}

func copyCompareResult(result compareResult) compareResult {
	copy := result
	copy.Premissas = append([]string(nil), result.Premissas...)
	if result.Regular != nil {
		side := *result.Regular
		copy.Regular = &side
	}
	if result.Simples != nil {
		side := *result.Simples
		copy.Simples = &side
	}
	if result.Diferenca != nil {
		diff := *result.Diferenca
		copy.Diferenca = &diff
	}
	return copy
}

func markCached(result *compareResult, now time.Time) {
	if result.Regular != nil {
		result.Regular.Procedencia.Cache = true
		result.Regular.Procedencia.ExecutadoEm = now.UTC().Format(time.RFC3339)
		result.Regular.Procedencia.DuracaoMs = 0
	}
	if result.Simples != nil {
		result.Simples.Procedencia.Cache = true
		result.Simples.Procedencia.ExecutadoEm = now.UTC().Format(time.RFC3339)
		result.Simples.Procedencia.DuracaoMs = 0
	}
}

func decodeJSONObject(body []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, errUnexpectedJSON
	}
	return obj, nil
}

var errUnexpectedJSON = jsonError("JSON não é objeto")

type jsonError string

func (e jsonError) Error() string { return string(e) }

func lookupPath(obj map[string]any, path ...string) (string, bool) {
	var current any = obj
	for _, chave := range path {
		m, ok := current.(map[string]any)
		if !ok {
			return "", false
		}
		current, ok = m[chave]
		if !ok {
			return "", false
		}
	}
	return scalarString(current)
}

func lookupScalar(obj map[string]any, chave string) (string, bool) {
	value, ok := obj[chave]
	if !ok {
		return "", false
	}
	return scalarString(value)
}

func scalarString(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	default:
		return "", false
	}
}
