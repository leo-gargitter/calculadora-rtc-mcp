//go:build integration

package rtc_test

import (
	"testing"
)

// Lacunas 2–5 do spec 0005 contra o motor oficial real. As alíquotas de
// referência só têm carga de 2026 na base offline atual (2027-03-15 devolve
// 404 do upstream), por isso os casos de alíquota/pedágio usam 2026.
func TestDadosAliquotasIntegracao(t *testing.T) {
	uniao := executar(t, acharTool(t, "rtc_aliquota_ente"), map[string]any{
		"ente": "uniao", "data": "2026-06-01",
	})
	if _, ok := uniao["resultado"].(map[string]any)["aliquotaReferencia"]; !ok {
		t.Errorf("aliquota-uniao resultado = %v", uniao["resultado"])
	}

	uf := executar(t, acharTool(t, "rtc_aliquota_ente"), map[string]any{
		"ente": "uf", "uf": "RS", "data": "2026-06-01",
	})
	if proc, _ := uf["procedencia"].(map[string]any); proc == nil {
		t.Errorf("aliquota-uf sem procedencia: %v", uf)
	}

	municipio := executar(t, acharTool(t, "rtc_aliquota_ente"), map[string]any{
		"ente": "municipio", "codigoMunicipio": "4314902", "data": "2026-06-01",
	})
	if _, ok := municipio["resultado"].(map[string]any)["aliquotaReferencia"]; !ok {
		t.Errorf("aliquota-municipio resultado = %v", municipio["resultado"])
	}
}

func TestDadosFundamentacaoENcmIntegracao(t *testing.T) {
	fund := executar(t, acharTool(t, "rtc_fundamentacao_legal"), map[string]any{
		"data": "2027-03-15",
	})
	if lista, ok := fund["resultado"].([]any); !ok || len(lista) == 0 {
		t.Errorf("fundamentacoes resultado = %T %v", fund["resultado"], fund["resultado"])
	}

	ncm := executar(t, acharTool(t, "rtc_ncm_vigente"), map[string]any{
		"ncm": "22030000", "data": "2027-03-15",
	})
	if resultado, _ := ncm["resultado"].(map[string]any); resultado["capitulo"] == nil {
		t.Errorf("ncm resultado = %v", ncm["resultado"])
	}
}

func TestDadosNbsEDominiosIntegracao(t *testing.T) {
	nbs := executar(t, acharTool(t, "rtc_nbs_aplicavel"), map[string]any{
		"cClassTrib": "000002", "nbs": "101061100", "data": "2027-03-15",
	})
	if resultado, _ := nbs["resultado"].(map[string]any); resultado["valido"] != true {
		t.Errorf("nbs-aplicavel resultado = %v, quer valido=true", nbs["resultado"])
	}

	transf := executar(t, acharTool(t, "rtc_dominios"), map[string]any{
		"dominio": "transferencias-ibs",
	})
	if lista, ok := transf["resultado"].([]any); !ok || len(lista) == 0 {
		t.Errorf("transferencias-ibs resultado = %v", transf["resultado"])
	}

	nomenclatura := executar(t, acharTool(t, "rtc_dominios"), map[string]any{
		"dominio": "nomenclatura", "siglaDfe": "NF-e", "cClassTrib": "000002", "data": "2027-03-15",
	})
	if resultado, _ := nomenclatura["resultado"].(map[string]any); resultado["nomenclatura"] == nil {
		t.Errorf("nomenclatura resultado = %v", nomenclatura["resultado"])
	}
}

func TestDadosBaseUnificadaEPedagioIntegracao(t *testing.T) {
	base := executar(t, acharTool(t, "rtc_base_unificada"), map[string]any{
		"payload": map[string]any{
			"anoFatoGerador": 2026, "tipoDocumento": 55, "natureza": "BEM", "vProd": 1000,
		},
	})
	if resultado, _ := base["resultado"].(map[string]any); resultado["baseRG"] == nil || resultado["baseIS"] == nil || resultado["baseSN"] == nil {
		t.Errorf("base-unificada resultado = %v, quer baseRG/baseIS/baseSN", base["resultado"])
	}

	pedagio := executar(t, acharTool(t, "rtc_pedagio"), map[string]any{
		"payload": map[string]any{
			"dataHoraEmissao":       "2026-06-01T09:50:05-03:00",
			"codigoMunicipioOrigem": 4314902,
			"ufMunicipioOrigem":     "RS",
			"cst":                   "000",
			"cClassTrib":            "000002",
			"baseCalculo":           200.0,
			"trechos": []any{map[string]any{
				"numero": 1, "municipio": 4314902, "uf": "RS", "extensao": 10.5,
			}},
		},
	})
	if resultado, _ := pedagio["resultado"].(map[string]any); resultado["total"] == nil {
		t.Errorf("pedagio resultado = %v, quer total", pedagio["resultado"])
	}
}
