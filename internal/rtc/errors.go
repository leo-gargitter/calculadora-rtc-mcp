package rtc

import (
	"context"
	"errors"
	"fmt"
	"net"
)

// Códigos estáveis de erro expostos pelo MCP.
const (
	CodeUpstreamUnavailable    = "UPSTREAM_UNAVAILABLE"
	CodeUpstreamTimeout        = "UPSTREAM_TIMEOUT"
	CodeUpstreamNaoConfigurado = "UPSTREAM_NAO_CONFIGURADO"
	CodeEntradaInvalida        = "ENTRADA_INVALIDA"
	CodeNaoImplementado        = "NAO_IMPLEMENTADO"
	CodeCatalogoIndisponivel   = "CATALOGO_INDISPONIVEL"
)

// Error é o erro estruturado devolvido nas respostas isError das tools.
type Error struct {
	Codigo  string `json:"codigo"`
	Detalhe string `json:"detalhe"`
	Acao    string `json:"acao,omitempty"`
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
		Codigo:  fmt.Sprintf("UPSTREAM_HTTP_%d", status),
		Detalhe: detalhe,
		Acao:    "Confira o payload e o endpoint oficial; o detalhe acima é a resposta do upstream.",
	}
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
