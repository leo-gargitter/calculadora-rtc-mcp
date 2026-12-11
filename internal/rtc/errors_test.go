package rtc_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func TestUpstreamHTTP422Sugestoes(t *testing.T) {
	casos := []struct {
		nome     string
		detalhe  string
		esperado []string
	}{
		{
			nome:    "base de cálculo do Imposto Seletivo",
			detalhe: "A base de cálculo de CBS e IBS informada 150 difere da soma da base de cálculo do Imposto Seletivo 150 com o Imposto Seletivo informado 15",
			esperado: []string{
				"base de cálculo do Imposto Seletivo",
				"impostoInformado",
				"165.00",
			},
		},
		{
			nome:    "NCM não vinculada à classificação tributária",
			detalhe: "NCM de código 12345678 não vinculada à Classificação Tributária 000001",
			esperado: []string{
				"rtc_classificar_operacao",
				"CST/cClassTrib",
			},
		},
		{
			nome:    "alíquota do Simples ausente",
			detalhe: "Alíquota pCBSSN/pIBSSN ausente no item",
			esperado: []string{
				"pCBSSN/pIBSSN",
				"simples_calcular_nao_assistido",
			},
		},
	}

	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusUnprocessableEntity)
				io.WriteString(w, caso.detalhe)
			}))
			defer server.Close()

			client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
			_, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"x"}`))

			var rtcErr *rtc.Error
			if !errors.As(err, &rtcErr) {
				t.Fatalf("erro = %v, quer *rtc.Error", err)
			}
			if rtcErr.Codigo != "UPSTREAM_HTTP_422" {
				t.Fatalf("codigo = %s, quer UPSTREAM_HTTP_422", rtcErr.Codigo)
			}
			if !strings.Contains(rtcErr.Detalhe, caso.detalhe) {
				t.Errorf("detalhe original não foi preservado: %s", rtcErr.Detalhe)
			}
			if rtcErr.Sugestao == "" {
				t.Fatal("sugestao vazia para padrão conhecido")
			}
			for _, trecho := range caso.esperado {
				if !strings.Contains(rtcErr.Sugestao, trecho) {
					t.Errorf("sugestao sem %q: %s", trecho, rtcErr.Sugestao)
				}
			}
		})
	}
}

func TestUpstreamHTTP422SemPadraoNaoInventaSugestao(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		io.WriteString(w, "erro de validação sem padrão conhecido")
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
	_, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"x"}`))

	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Sugestao != "" {
		t.Fatalf("sugestao = %q, quer vazia", rtcErr.Sugestao)
	}
}
