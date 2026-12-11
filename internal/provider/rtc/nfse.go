package rtc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// nfseBaseCalculoCampos é a lista fechada de NfseBaseCalculoInput aceita pela
// tool. O upstream continua sendo a autoridade sobre a validação de negócio.
var nfseBaseCalculoCampos = []string{
	"anoFatoGerador",
	"valorServico",
	"descontoIncondicional",
	"vCalcReeRepRes",
	"vCalcDedRedIBSCBS",
	"iss",
	"pis",
	"cofins",
}

func (p *Provider) handleNfseBaseCalculo(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeNfseArgs(raw)
	if err != nil {
		return nil, err
	}
	payload, err := nfseBaseCalculoPayload(args)
	if err != nil {
		return nil, err
	}
	if err := validarNfseBaseCalculo(payload); err != nil {
		return nil, err
	}

	result, err := p.client.PostJSON(ctx, "/calculadora/nfse/base-calculo", payload)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleNfseLocalOperacao(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeNfseArgs(raw)
	if err != nil {
		return nil, err
	}

	cIndOp := nfseStringArg(args, "cIndOp")
	if cIndOp == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'cIndOp' obrigatório",
			"Informe o código do Indicador de Operação da NFS-e, com 6 dígitos (ex.: 100301).",
		)
	}
	data := nfseStringArg(args, "dataOcorrenciaFatoGerador")
	if data == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'dataOcorrenciaFatoGerador' obrigatório",
			"Informe a data do fato gerador no formato YYYY-MM-DD (ex.: 2027-03-15).",
		)
	}

	filtros := url.Values{}
	filtros.Set("cIndOp", cIndOp)
	filtros.Set("dataOcorrenciaFatoGerador", data)
	endpoint := "/calculadora/nfse/local-operacao?" + filtros.Encode()

	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleNfseIndicadores(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeNfseArgs(raw)
	if err != nil {
		return nil, err
	}

	if payload, ok := nfsePayloadArg(args); ok {
		result, err := p.client.PostJSON(ctx, "/calculadora/nfse/indicador-operacao/validate", payload)
		if err != nil {
			return nil, err
		}
		return envelopeResult(result, p.client.BaseURL(), false)
	}

	data := nfseStringArg(args, "dataOcorrenciaFatoGerador")
	if data == "" {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'dataOcorrenciaFatoGerador' obrigatório",
			"Informe a data do fato gerador no formato YYYY-MM-DD ou envie 'payload' para validar uma combinação de indicador.",
		)
	}

	filtros := url.Values{}
	filtros.Set("dataOcorrenciaFatoGerador", data)
	if nbs := nfseStringArg(args, "nbs"); nbs != "" {
		filtros.Set("nbs", nbs)
	}
	endpoint := "/calculadora/nfse/indicador-operacao?" + filtros.Encode()

	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func (p *Provider) handleNfseSituacoesNBS(ctx context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeNfseArgs(raw)
	if err != nil {
		return nil, err
	}

	filtros := url.Values{}
	if nbs := nfseStringArg(args, "nbs"); nbs != "" {
		filtros.Set("nbs", nbs)
	}
	if data := nfseStringArg(args, "data"); data != "" {
		filtros.Set("data", data)
	}

	endpoint := "/calculadora/nfse/situacoes-classificacoes-tributarias"
	if len(filtros) > 0 {
		endpoint += "?" + filtros.Encode()
	}

	result, err := p.client.GetCachedJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return envelopeResult(result, p.client.BaseURL(), false)
}

func decodeNfseArgs(raw json.RawMessage) (map[string]json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return map[string]json.RawMessage{}, nil
	}

	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"argumentos inválidos: "+err.Error(),
			"Envie um objeto JSON conforme o inputSchema da tool.",
		)
	}
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	return args, nil
}

func nfseBaseCalculoPayload(args map[string]json.RawMessage) (json.RawMessage, error) {
	if payload, ok := nfsePayloadArg(args); ok {
		return payload, nil
	}

	objeto := make(map[string]json.RawMessage, len(nfseBaseCalculoCampos))
	for _, campo := range nfseBaseCalculoCampos {
		if valor, ok := args[campo]; ok {
			objeto[campo] = valor
		}
	}
	if len(objeto) == 0 {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campos de NfseBaseCalculoInput obrigatórios",
			"Informe ao menos 'anoFatoGerador' e 'valorServico' (ou um objeto em 'payload').",
		)
	}
	payload, err := json.Marshal(objeto)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"não foi possível montar o payload: "+err.Error(),
			"Envie os campos de NfseBaseCalculoInput conforme o inputSchema da tool.",
		)
	}
	return payload, nil
}

func nfsePayloadArg(args map[string]json.RawMessage) (json.RawMessage, bool) {
	raw, ok := args["payload"]
	if !ok {
		return nil, false
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, false
	}
	return json.RawMessage(raw), true
}

func validarNfseBaseCalculo(payload json.RawMessage) error {
	var campos map[string]json.RawMessage
	if err := json.Unmarshal(payload, &campos); err != nil || campos == nil {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"payload deve ser um objeto JSON de NfseBaseCalculoInput",
			"Envie 'anoFatoGerador' e 'valorServico' como um objeto JSON.",
		)
	}

	rawAno, ok := campos["anoFatoGerador"]
	if !ok {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'anoFatoGerador' obrigatório",
			"Informe o ano do fato gerador da NFS-e (ex.: 2027).",
		)
	}
	var ano int
	if err := json.Unmarshal(rawAno, &ano); err != nil {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'anoFatoGerador' deve ser um inteiro",
			"Informe o ano do fato gerador da NFS-e (ex.: 2027).",
		)
	}
	if _, ok := campos["valorServico"]; !ok {
		return rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'valorServico' obrigatório",
			"Informe o valor do serviço prestado, em reais.",
		)
	}

	if ano < 2027 {
		return nil
	}

	proibidos := make([]string, 0, 3)
	for _, campo := range []string{"iss", "pis", "cofins"} {
		if valor, presente := campos[campo]; presente && strings.TrimSpace(string(valor)) != "null" {
			proibidos = append(proibidos, campo)
		}
	}
	if len(proibidos) == 0 {
		return nil
	}

	return rtcclient.NewError(
		rtcclient.CodeEntradaInvalida,
		fmt.Sprintf(
			"os campos %s não podem ser informados para anoFatoGerador %d: PIS e COFINS são proibidos a partir de 2027",
			strings.Join(proibidos, ", "), ano,
		),
		"Remova iss, pis e cofins do payload. A partir de 2027 a NFS-e é tributada por IBS/CBS e o motor oficial rejeita esses campos.",
	)
}

func nfseStringArg(args map[string]json.RawMessage, chave string) string {
	if valor := rawString(args[chave]); valor != "" {
		return valor
	}
	rawFiltros, ok := args["filtros"]
	if !ok {
		return ""
	}
	var filtros map[string]json.RawMessage
	if err := json.Unmarshal(rawFiltros, &filtros); err != nil {
		return ""
	}
	return rawString(filtros[chave])
}

func rawString(raw json.RawMessage) string {
	texto := strings.TrimSpace(string(raw))
	if texto == "" || texto == "null" {
		return ""
	}
	var valor string
	if err := json.Unmarshal(raw, &valor); err == nil {
		return strings.TrimSpace(valor)
	}
	return strings.TrimSpace(strings.Trim(texto, `"`))
}
