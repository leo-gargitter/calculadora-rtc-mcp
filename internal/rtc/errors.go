package rtc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
)

// Códigos estáveis de erro expostos pelo MCP.
const (
	CodeUpstreamUnavailable    = "UPSTREAM_UNAVAILABLE"
	CodeUpstreamTimeout        = "UPSTREAM_TIMEOUT"
	CodeUpstreamNaoConfigurado = "UPSTREAM_NAO_CONFIGURADO"
	CodeEntradaInvalida        = "ENTRADA_INVALIDA"
	// CodeAliquotaNaoPublicada indica que o motor respondeu 404 porque não há
	// alíquota de referência publicada para a data — diferente de upstream
	// fora do ar.
	CodeAliquotaNaoPublicada = "ALIQUOTA_NAO_PUBLICADA"
	CodeNaoImplementado      = "NAO_IMPLEMENTADO"
	CodeCatalogoIndisponivel = "CATALOGO_INDISPONIVEL"
)

// Error é o erro estruturado devolvido nas respostas isError das tools.
type Error struct {
	Codigo   string `json:"codigo"`
	Detalhe  string `json:"detalhe"`
	Acao     string `json:"acao,omitempty"`
	Sugestao string `json:"sugestao,omitempty"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Codigo, e.Detalhe)
}

// NewError monta um erro estruturado.
func NewError(codigo, detalhe, acao string) *Error {
	return &Error{Codigo: codigo, Detalhe: detalhe, Acao: acao}
}

// AsError converte qualquer erro em Error, preservando os erros já estruturados.
func AsError(err error) *Error {
	var rtcErr *Error
	if errors.As(err, &rtcErr) {
		return rtcErr
	}
	return &Error{
		Codigo:  CodeUpstreamUnavailable,
		Detalhe: err.Error(),
		Acao:    "Verifique se a Calculadora oficial está no ar em RTC_API_URL.",
	}
}

func upstreamHTTPError(status int, detalhe string) *Error {
	return &Error{
		Codigo:   fmt.Sprintf("UPSTREAM_HTTP_%d", status),
		Detalhe:  detalhe,
		Acao:     "Confira o payload e o endpoint oficial; o detalhe acima é a resposta do upstream.",
		Sugestao: sugestaoUpstream(detalhe),
	}
}

// sugestaoUpstream traduz padrões conhecidos de rejeição do motor em uma ação
// objetiva para o agente. O detalhe original é preservado; a sugestão é
// apenas aditiva.
func sugestaoUpstream(detalhe string) string {
	normalizado := normalizarTexto(detalhe)

	switch {
	case strings.Contains(normalizado, "difere da soma da base de calculo do imposto seletivo"):
		return "Some a base de cálculo do Imposto Seletivo ao valor do Imposto Seletivo (impostoInformado) " +
			"no baseCalculo do item; ex.: base do IS 150.00 + IS 15.00 => baseCalculo 165.00."
	case strings.Contains(normalizado, "ncm de codigo") &&
		strings.Contains(normalizado, "nao vinculad") &&
		strings.Contains(normalizado, "classificacao tributaria"):
		return "Use rtc_classificar_operacao com o NCM e a data do fato gerador para encontrar um par " +
			"CST/cClassTrib válido e ajuste o cClassTrib (ou o NCM) do item."
	case strings.Contains(normalizado, "aliquota") &&
		strings.Contains(normalizado, "ausente") &&
		(strings.Contains(normalizado, "pcbssn") || strings.Contains(normalizado, "pibssn")):
		return "Informe pCBSSN/pIBSSN no item (alíquotas efetivas em pontos percentuais) ou use a tool " +
			"não assistida simples_calcular_nao_assistido, que recebe as alíquotas em aliquotasEfetivas."
	default:
		return ""
	}
}

func normalizarTexto(s string) string {
	trocas := strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i",
		"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u",
		"ç", "c",
		"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
		"É", "E", "È", "E", "Ê", "E", "Ë", "E",
		"Í", "I", "Ì", "I", "Î", "I", "Ï", "I",
		"Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
		"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U",
		"Ç", "C",
	)
	return strings.ToLower(trocas.Replace(s))
}

// isTransportTimeout indica timeout de transporte (deadline do contexto ou
// net.Error com Timeout()). É o critério de retry junto aos HTTP 502/503/504.
func isTransportTimeout(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) ||
		(errors.As(err, &netErr) && netErr.Timeout())
}

func classifyTransportError(err error) *Error {
	if isTransportTimeout(err) {
		return &Error{
			Codigo:  CodeUpstreamTimeout,
			Detalhe: err.Error(),
			Acao:    "Aumente RTC_TIMEOUT ou confirme que o upstream responde.",
		}
	}
	return &Error{
		Codigo:  CodeUpstreamUnavailable,
		Detalhe: err.Error(),
		Acao:    "Suba a Calculadora oficial e aponte RTC_API_URL para a base da API.",
	}
}
