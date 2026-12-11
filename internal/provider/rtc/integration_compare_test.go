//go:build integration

package rtc_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// TestCompararRegimesIntegracaoServicoNBS cobre a tool contra os motores reais
// (RTC_API_URL e SIMPLES_API_URL): serviço NBS 101061100, base 250, em
// 2027-03-15, com aliquotasNominais explícitas. O par CST/cClassTrib é
// obrigatório no motor e é informado para que o cálculo seja efetivamente
// executado (o motor não infere classificação tributária).
func TestCompararRegimesIntegracaoServicoNBS(t *testing.T) {
	tool := acharTool(t, "rtc_comparar_regimes")

	envelope := executar(t, tool, map[string]any{
		"baseCalculo": 250.00,
		"data":        "2027-03-15",
		"municipio":   4314902,
		"uf":          "RS",
		"natureza":    "SERVICO",
		"nbs":         "101061100",
		"cst":         "000",
		"cClassTrib":  "000001",
		"aliquotasNominais": map[string]any{
			"cbs":          8.8,
			"ibsEstadual":  0.05,
			"ibsMunicipal": 0.05,
		},
		"aliquotasEfetivasSimples": map[string]any{
			"anexo":  "anexoIII",
			"pCBSSN": "2.3874",
			"pIBSSN": "0.0263",
			"fatorR": true,
		},
	})

	if envelope["status"] != "COMPLETO" {
		t.Fatalf("status = %v, quer COMPLETO (resposta: %v)", envelope["status"], envelope)
	}

	regular, ok := envelope["regular"].(map[string]any)
	if !ok {
		t.Fatalf("regular ausente: %v", envelope["regular"])
	}
	simples, ok := envelope["simples"].(map[string]any)
	if !ok {
		t.Fatalf("simples ausente: %v", envelope["simples"])
	}
	for nome, lado := range map[string]map[string]any{"regular": regular, "simples": simples} {
		for _, campo := range []string{"vCBS", "vIBS", "vIS", "total"} {
			if valor, _ := lado[campo].(string); strings.TrimSpace(valor) == "" {
				t.Errorf("%s.%s vazio: %v", nome, campo, lado)
			}
		}
		procedencia, ok := lado["procedencia"].(map[string]any)
		if !ok || procedencia["endpoint"] == "" || procedencia["upstream"] == "" {
			t.Errorf("%s sem procedência completa: %v", nome, lado["procedencia"])
		}
	}

	diferenca, ok := envelope["diferenca"].(map[string]any)
	if !ok || diferenca["total"] == "" {
		t.Errorf("diferenca ausente: %v", envelope["diferenca"])
	}

	if saida, err := json.Marshal(envelope); err == nil {
		t.Logf("resposta real COMPLETO: %s", saida)
	}
}

// TestCompararRegimesIntegracaoSemCSTcClassTrib reproduz o caso em que o
// chamador informa só nbs/baseCalculo: a tool resolve o par CST/cClassTrib no
// catálogo local (mesmo mecanismo da rtc_operacao_completa) e usa o mesmo par
// no regime regular e no Simples, sem o motor rejeitar com VAL-001.
func TestCompararRegimesIntegracaoSemCSTcClassTrib(t *testing.T) {
	tool := acharTool(t, "rtc_comparar_regimes")

	envelope := executar(t, tool, map[string]any{
		"baseCalculo": 250.00,
		"data":        "2027-03-15",
		"municipio":   4314902,
		"uf":          "RS",
		"natureza":    "SERVICO",
		"nbs":         "101061100",
		"aliquotasNominais": map[string]any{
			"cbs":          8.8,
			"ibsEstadual":  0.05,
			"ibsMunicipal": 0.05,
		},
		"aliquotasEfetivasSimples": map[string]any{
			"anexo":  "anexoIII",
			"pCBSSN": "2.3874",
			"pIBSSN": "0.0263",
			"fatorR": true,
		},
	})

	if envelope["status"] != "COMPLETO" {
		t.Fatalf("status = %v, quer COMPLETO (resposta: %v)", envelope["status"], envelope)
	}

	regular, ok := envelope["regular"].(map[string]any)
	if !ok {
		t.Fatalf("regular ausente: %v", envelope["regular"])
	}
	simples, ok := envelope["simples"].(map[string]any)
	if !ok {
		t.Fatalf("simples ausente: %v", envelope["simples"])
	}
	for nome, lado := range map[string]map[string]any{"regular": regular, "simples": simples} {
		for _, campo := range []string{"vCBS", "vIBS"} {
			if valor, _ := lado[campo].(string); strings.TrimSpace(valor) == "" {
				t.Errorf("%s.%s nulo/vazio: %v", nome, campo, lado)
			}
		}
	}

	if saida, err := json.Marshal(envelope); err == nil {
		t.Logf("resposta real COMPLETO sem cst/cClassTrib: %s", saida)
	}
}

// TestCompararRegimesIntegracaoSemAliquotasNominais reproduz o 404 de
// /dados-abertos/aliquota-uf em 2027: a tool deve dizer que a alíquota não está
// publicada (pedindo aliquotasNominais), não que o upstream caiu, e precisa
// devolver a procedência do GET que falhou.
func TestCompararRegimesIntegracaoSemAliquotasNominais(t *testing.T) {
	tool := acharTool(t, "rtc_comparar_regimes")

	raw, err := json.Marshal(map[string]any{
		"baseCalculo": 250.00,
		"data":        "2027-03-15",
		"municipio":   4314902,
		"uf":          "RS",
		"natureza":    "SERVICO",
		"nbs":         "101061100",
		"cst":         "000",
		"cClassTrib":  "000001",
		"aliquotasEfetivasSimples": map[string]any{
			"anexo":  "anexoIII",
			"pCBSSN": "2.3874",
			"pIBSSN": "0.0263",
			"fatorR": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := tool.Handler(context.Background(), raw)
	if err == nil {
		t.Fatalf("esperava ALIQUOTA_NAO_PUBLICADA, veio %v", out)
	}
	rtcErr := rtcclient.AsError(err)
	if rtcErr.Codigo == rtcclient.CodeUpstreamUnavailable || rtcErr.Codigo == rtcclient.CodeUpstreamTimeout {
		t.Skipf("upstream não respondeu: %v", err)
	}
	if rtcErr.Codigo != rtcclient.CodeAliquotaNaoPublicada {
		t.Fatalf("codigo = %q, quer %q (%v)", rtcErr.Codigo, rtcclient.CodeAliquotaNaoPublicada, err)
	}
	if !strings.Contains(rtcErr.Acao, "aliquotasNominais") {
		t.Errorf("acao sem instrução para aliquotasNominais: %q", rtcErr.Acao)
	}
	if !strings.Contains(rtcErr.Detalhe, "aliquota") {
		t.Errorf("detalhe não cita o endpoint de alíquota que respondeu 404: %q", rtcErr.Detalhe)
	}

	type procedenciado interface {
		Procedencia() rtcclient.Procedencia
	}
	var pe procedenciado
	if !errors.As(err, &pe) {
		t.Fatalf("erro %T não carrega procedência", err)
	}
	proc := pe.Procedencia()
	if proc.Upstream == "" || proc.Endpoint == "" || proc.RequestSha256 == "" || proc.ExecutadoEm == "" {
		t.Errorf("procedência incompleta do lado que falhou: %+v", proc)
	}
	if saida, err := json.Marshal(struct {
		Erro        *rtcclient.Error      `json:"erro"`
		Procedencia rtcclient.Procedencia `json:"procedencia"`
	}{Erro: rtcErr, Procedencia: proc}); err == nil {
		t.Logf("resposta real de erro com procedência: %s", saida)
	}
}
