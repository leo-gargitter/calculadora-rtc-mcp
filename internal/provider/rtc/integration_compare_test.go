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
// 2027-03-15, com aliquotasNominais explícitas e sem cst/cClassTrib. O NBS
// 101061100 tem mais de uma classificação no catálogo e todas com redução;
// pela regra nova a tool assume o par padrão 000/000001 (tributação integral),
// registra a escolha em premissas e aplica 8,8% de CBS e 0,1% de IBS.
func TestCompararRegimesIntegracaoServicoNBS(t *testing.T) {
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

	if vCBS, _ := regular["vCBS"].(string); vCBS != "22.00" {
		t.Errorf("regular.vCBS = %q, quer 22.00 (8,8%% de 250 sem redução)", vCBS)
	}
	if vIBS, _ := regular["vIBS"].(string); vIBS != "0.24" {
		t.Errorf("regular.vIBS = %q, quer 0.24 (0,1%% de 250 sem redução)", vIBS)
	}
	if vCBS, _ := simples["vCBS"].(string); vCBS != "5.98" {
		t.Errorf("simples.vCBS = %q, quer 5.98", vCBS)
	}
	if vIBS, _ := simples["vIBS"].(string); vIBS != "0.08" {
		t.Errorf("simples.vIBS = %q, quer 0.08", vIBS)
	}

	premissas, _ := envelope["premissas"].([]any)
	encontrou := false
	for _, premissa := range premissas {
		if texto, ok := premissa.(string); ok && strings.Contains(texto, "classificação padrão 000001") {
			encontrou = true
		}
	}
	if !encontrou {
		t.Errorf("premissas sem a classificação padrão 000001: %v", premissas)
	}

	if saida, err := json.Marshal(envelope); err == nil {
		t.Logf("resposta real COMPLETO: %s", saida)
	}
}

// TestCompararRegimesIntegracaoSemCSTcClassTribComExigencia reproduz o caso em
// que o chamador informa só nbs/baseCalculo e exige classificação explícita.
// Para o NBS 101061100 o catálogo oferece mais de um par CST/cClassTrib, todos
// com redução: a tool devolve AMBIGUO com os candidatos (cst, cClassTrib,
// descrição e redução) sem chamar os motores.
func TestCompararRegimesIntegracaoSemCSTcClassTribComExigencia(t *testing.T) {
	tool := acharTool(t, "rtc_comparar_regimes")

	envelope := executar(t, tool, map[string]any{
		"baseCalculo":                  250.00,
		"data":                         "2027-03-15",
		"municipio":                    4314902,
		"uf":                           "RS",
		"natureza":                     "SERVICO",
		"nbs":                          "101061100",
		"exigirClassificacaoExplicita": true,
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

	if envelope["status"] != "AMBIGUO" {
		t.Fatalf("status = %v, quer AMBIGUO (resposta: %v)", envelope["status"], envelope)
	}
	candidatos, ok := envelope["candidatos"].([]any)
	if !ok || len(candidatos) < 2 {
		t.Fatalf("candidatos = %v, quer pelo menos 2 classificações", envelope["candidatos"])
	}
	for i, raw := range candidatos {
		candidato, _ := raw.(map[string]any)
		if candidato["cst"] == "" || candidato["cClassTrib"] == "" {
			t.Errorf("candidato %d sem cst/cClassTrib: %v", i, candidato)
		}
		if candidato["possuiReducao"] != true {
			t.Errorf("candidato %d deveria registrar a redução: %v", i, candidato)
		}
		if reducoes, _ := candidato["reducoes"].([]any); len(reducoes) == 0 {
			t.Errorf("candidato %d sem detalhe de redução: %v", i, candidato)
		}
		if _, ok := candidato["descricao"].(string); !ok {
			t.Errorf("candidato %d sem descrição: %v", i, candidato)
		}
	}
	if envelope["regular"] != nil {
		t.Errorf("regular não deveria existir em AMBIGUO: %v", envelope["regular"])
	}
	if envelope["simples"] != nil {
		t.Errorf("simples não deveria existir em AMBIGUO: %v", envelope["simples"])
	}

	if saida, err := json.Marshal(envelope); err == nil {
		t.Logf("resposta real AMBIGUO sem cst/cClassTrib: %s", saida)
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
