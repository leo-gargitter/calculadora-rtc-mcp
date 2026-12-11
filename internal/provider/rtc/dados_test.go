package rtc_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAliquotaEnteSucesso(t *testing.T) {
	casos := []struct {
		nome       string
		args       string
		wantPath   string
		wantQuery  []string
		notInQuery string
	}{
		{"uniao", `{"ente":"uniao","data":"2027-03-15"}`, "/calculadora/dados-abertos/aliquota-uniao", []string{"data=2027-03-15"}, "codigoUf"},
		{"municipio Porto Alegre", `{"ente":"municipio","codigoMunicipio":"4314902","data":"2027-03-15"}`, "/calculadora/dados-abertos/aliquota-municipio", []string{"codigoMunicipio=4314902", "data=2027-03-15"}, ""},
		{"municipio codigo numerico", `{"ente":"MUNICIPIO","codigoMunicipio":4314902,"data":"2027-03-15"}`, "/calculadora/dados-abertos/aliquota-municipio", []string{"codigoMunicipio=4314902"}, ""},
		{"uf por sigla RS vira codigoUf 43", `{"ente":"uf","uf":"RS","data":"2027-03-15"}`, "/calculadora/dados-abertos/aliquota-uf", []string{"codigoUf=43", "data=2027-03-15"}, "uf=RS"},
		{"uf minuscula", `{"ente":"uf","uf":"sp","data":"2027-03-15"}`, "/calculadora/dados-abertos/aliquota-uf", []string{"codigoUf=35"}, ""},
		{"uf por codigoUf explicito", `{"ente":"uf","codigoUf":"35","data":"2027-03-15"}`, "/calculadora/dados-abertos/aliquota-uf", []string{"codigoUf=35"}, ""},
		{"uf numerica direta", `{"ente":"uf","uf":"43","data":"2027-03-15"}`, "/calculadora/dados-abertos/aliquota-uf", []string{"codigoUf=43"}, ""},
		{"sem data usa hoje", `{"ente":"uniao"}`, "/calculadora/dados-abertos/aliquota-uniao", []string{"data="}, ""},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, _, p := startFake(t)
			envelope := callOK(t, toolHandler(t, p, "rtc_aliquota_ente"), tc.args)

			last := fake.last()
			if last.Method != http.MethodGet || last.Path != tc.wantPath {
				t.Errorf("upstream recebeu %s %s, quer GET %s", last.Method, last.Path, tc.wantPath)
			}
			for _, q := range tc.wantQuery {
				if !strings.Contains(last.RawQuery, q) {
					t.Errorf("query = %q, quer conter %q", last.RawQuery, q)
				}
			}
			if tc.notInQuery != "" && strings.Contains(last.RawQuery, tc.notInQuery) {
				t.Errorf("query = %q não deveria conter %q", last.RawQuery, tc.notInQuery)
			}
			if proc := procedencia(t, envelope); !strings.Contains(proc["endpoint"].(string), tc.wantPath) {
				t.Errorf("procedencia.endpoint = %v, quer conter %s", proc["endpoint"], tc.wantPath)
			}
			if resultado, _ := envelope["resultado"].(map[string]any); resultado == nil {
				t.Errorf("resultado = %v", envelope["resultado"])
			}
		})
	}
}

func TestAliquotaEnteErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_aliquota_ente")
	for _, args := range []string{
		`{}`,
		`{"ente":"estado"}`,
		`{"ente":"uf"}`,
		`{"ente":"uf","uf":"XX"}`,
		`{"ente":"municipio"}`,
		`{"ente":"municipio","codigoMunicipio":"  "}`,
	} {
		callErr(t, handler, args, "ENTRADA_INVALIDA")
	}

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/dados-abertos/aliquota-uniao"] = http.StatusServiceUnavailable
	fake.mu.Unlock()
	// 503 é transitório: o cliente repete e mapeia o status final.
	callErr(t, toolHandler(t, p2, "rtc_aliquota_ente"), `{"ente":"uniao","data":"2027-03-15"}`, "UPSTREAM_HTTP_503")

	fake3, _, p3 := startFake(t)
	fake3.mu.Lock()
	fake3.status["/calculadora/dados-abertos/aliquota-municipio"] = http.StatusBadRequest
	fake3.mu.Unlock()
	callErr(t, toolHandler(t, p3, "rtc_aliquota_ente"), `{"ente":"municipio","codigoMunicipio":"4314902","data":"2027-03-15"}`, "UPSTREAM_HTTP_400")
}

func TestFundamentacaoLegalSucesso(t *testing.T) {
	casos := []struct {
		nome      string
		args      string
		wantQuery string
	}{
		{"data explicita", `{"data":"2027-03-15"}`, "data=2027-03-15"},
		{"sem data usa hoje", `{}`, "data="},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, _, p := startFake(t)
			envelope := callOK(t, toolHandler(t, p, "rtc_fundamentacao_legal"), tc.args)

			last := fake.last()
			if last.Method != http.MethodGet || last.Path != "/calculadora/dados-abertos/fundamentacoes-legais" {
				t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
			}
			if !strings.Contains(last.RawQuery, tc.wantQuery) {
				t.Errorf("query = %q, quer conter %q", last.RawQuery, tc.wantQuery)
			}
			if proc := procedencia(t, envelope); proc["endpoint"] != "/calculadora/dados-abertos/fundamentacoes-legais?"+last.RawQuery {
				t.Errorf("procedencia.endpoint = %v", proc["endpoint"])
			}
			if resultado, _ := envelope["resultado"].(map[string]any); resultado == nil {
				t.Errorf("resultado = %v", envelope["resultado"])
			}
		})
	}
}

func TestFundamentacaoLegalErros(t *testing.T) {
	fake, _, p := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/dados-abertos/fundamentacoes-legais"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p, "rtc_fundamentacao_legal"), `{"data":"2027-03-15"}`, "UPSTREAM_HTTP_400")
}
