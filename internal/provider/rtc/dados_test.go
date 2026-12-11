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

func TestNcmVigenteSucesso(t *testing.T) {
	casos := []struct {
		nome       string
		args       string
		wantPath   string
		wantQuery  []string
		notInQuery string
	}{
		{"vigentes data explicita", `{"data":"2027-03-15"}`, "/calculadora/dados-abertos/ncm/vigentes", []string{"data=2027-03-15"}, "ncm="},
		{"sem data usa hoje", `{}`, "/calculadora/dados-abertos/ncm/vigentes", []string{"data="}, ""},
		{"ncm exato", `{"ncm":"22030000","data":"2027-03-15"}`, "/calculadora/dados-abertos/ncm", []string{"ncm=22030000", "data=2027-03-15"}, "vigentes"},
		{"termo e limite repassados", `{"termo":"cerveja","limite":10,"data":"2027-03-15"}`, "/calculadora/dados-abertos/ncm/vigentes", []string{"termo=cerveja", "limite=10", "data=2027-03-15"}, ""},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, _, p := startFake(t)
			envelope := callOK(t, toolHandler(t, p, "rtc_ncm_vigente"), tc.args)

			// A consulta pode cair em cache só em repetição; aqui cada caso é único.
			var req recordedRequest
			for _, r := range fake.snapshot() {
				if r.Path == tc.wantPath {
					req = r
				}
			}
			if req.Method != http.MethodGet {
				t.Fatalf("upstream não recebeu GET %s: %v", tc.wantPath, fake.snapshot())
			}
			for _, q := range tc.wantQuery {
				if !strings.Contains(req.RawQuery, q) {
					t.Errorf("query = %q, quer conter %q", req.RawQuery, q)
				}
			}
			if tc.notInQuery != "" && strings.Contains(req.RawQuery, tc.notInQuery) {
				t.Errorf("query = %q não deveria conter %q", req.RawQuery, tc.notInQuery)
			}
			if proc := procedencia(t, envelope); !strings.Contains(proc["endpoint"].(string), tc.wantPath) {
				t.Errorf("procedencia.endpoint = %v", proc["endpoint"])
			}
		})
	}
}

func TestNcmVigenteErros(t *testing.T) {
	fake, _, p := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/dados-abertos/ncm/vigentes"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p, "rtc_ncm_vigente"), `{"data":"2027-03-15"}`, "UPSTREAM_HTTP_400")

	fake2, _, p2 := startFake(t)
	fake2.mu.Lock()
	fake2.status["/calculadora/dados-abertos/ncm"] = http.StatusNotFound
	fake2.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_ncm_vigente"), `{"ncm":"99999999","data":"2027-03-15"}`, "UPSTREAM_HTTP_404")
}

func TestNbsAplicavelSucesso(t *testing.T) {
	casos := []struct {
		nome       string
		args       string
		wantQuery  []string
		notInQuery string
	}{
		{"data", `{"cClassTrib":"000002","nbs":"101061100","data":"2027-03-15"}`, []string{"cClassTrib=000002", "nbs=101061100", "dataOcorrenciaFatoGerador=2027-03-15"}, "data=2027"},
		{"dataOcorrenciaFatoGerador tem precedencia", `{"cClassTrib":"000002","nbs":"101061100","data":"2026-01-01","dataOcorrenciaFatoGerador":"2027-03-15"}`, []string{"dataOcorrenciaFatoGerador=2027-03-15"}, "2026-01-01"},
		{"sem data usa hoje", `{"cClassTrib":"000002","nbs":"101061100"}`, []string{"dataOcorrenciaFatoGerador="}, ""},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, _, p := startFake(t)
			envelope := callOK(t, toolHandler(t, p, "rtc_nbs_aplicavel"), tc.args)

			last := fake.last()
			wantPath := "/calculadora/dados-abertos/classificacoes-tributarias/nbs-aplicavel"
			if last.Method != http.MethodGet || last.Path != wantPath {
				t.Errorf("upstream recebeu %s %s, quer GET %s", last.Method, last.Path, wantPath)
			}
			for _, q := range tc.wantQuery {
				if !strings.Contains(last.RawQuery, q) {
					t.Errorf("query = %q, quer conter %q", last.RawQuery, q)
				}
			}
			if tc.notInQuery != "" && strings.Contains(last.RawQuery, tc.notInQuery) {
				t.Errorf("query = %q não deveria conter %q", last.RawQuery, tc.notInQuery)
			}
			if proc := procedencia(t, envelope); !strings.Contains(proc["endpoint"].(string), wantPath) {
				t.Errorf("procedencia.endpoint = %v", proc["endpoint"])
			}
		})
	}
}

func TestNbsAplicavelErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_nbs_aplicavel")
	callErr(t, handler, `{"nbs":"101061100"}`, "ENTRADA_INVALIDA")
	callErr(t, handler, `{"cClassTrib":"000002"}`, "ENTRADA_INVALIDA")
	callErr(t, handler, `{}`, "ENTRADA_INVALIDA")

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/dados-abertos/classificacoes-tributarias/nbs-aplicavel"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_nbs_aplicavel"), `{"cClassTrib":"000002","nbs":"101061100","data":"2027-03-15"}`, "UPSTREAM_HTTP_400")
}

func TestDominiosSucesso(t *testing.T) {
	casos := []struct {
		nome       string
		args       string
		wantPath   string
		wantQuery  []string
		notInQuery string
	}{
		{"atores papel via filtros", `{"dominio":"atores","filtros":{"papel":"FORNECEDOR","data":"2027-03-15"}}`, "/calculadora/dados-abertos/ator/grupos", []string{"papel=FORNECEDOR", "data=2027-03-15"}, ""},
		{"atores sem data usa hoje", `{"dominio":"atores"}`, "/calculadora/dados-abertos/ator/grupos", []string{"data="}, ""},
		{"dfe com parametros", `{"dominio":"dfe","parametros":{"data":"2027-03-15"}}`, "/calculadora/dados-abertos/dfe/grupos", []string{"data=2027-03-15"}, ""},
		{"dfe sem parametros", `{"dominio":"dfe"}`, "/calculadora/dados-abertos/dfe/grupos", nil, "data="},
		{"transferencias-cbs", `{"dominio":"transferencias-cbs"}`, "/calculadora/dados-abertos/transferencias-cbs", nil, ""},
		{"transferencias-ibs", `{"dominio":"transferencias-ibs"}`, "/calculadora/dados-abertos/transferencias-ibs", nil, ""},
		{"redutores-compra-governamental", `{"dominio":"redutores-compra-governamental"}`, "/calculadora/dados-abertos/redutores-compra-governamental", nil, ""},
		{"nomenclatura campos proprios", `{"dominio":"nomenclatura","siglaDfe":"NF-e","cClassTrib":"000002","data":"2027-03-15"}`, "/calculadora/dados-abertos/nomenclatura/NF-e/000002", []string{"data=2027-03-15"}, "siglaDfe"},
		{"nomenclatura via filtros", `{"dominio":"nomenclatura","filtros":{"siglaDfe":"NF-e","cClassTrib":"000002","data":"2027-03-15"}}`, "/calculadora/dados-abertos/nomenclatura/NF-e/000002", []string{"data=2027-03-15"}, "cClassTrib="},
		{"class-trib-por-dfe", `{"dominio":"class-trib-por-dfe","siglaDfe":"NF-e","cClassTrib":"000002","data":"2027-03-15"}`, "/calculadora/dados-abertos/classificacoes-tributarias/cbs-ibs/NF-e/000002", []string{"data=2027-03-15"}, "siglaDfe"},
		{"class-trib-por-dfe data padrao hoje", `{"dominio":"class-trib-por-dfe","siglaDfe":"NF-e","parametros":{"cClassTrib":"000002"}}`, "/calculadora/dados-abertos/classificacoes-tributarias/cbs-ibs/NF-e/000002", []string{"data="}, ""},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, _, p := startFake(t)
			envelope := callOK(t, toolHandler(t, p, "rtc_dominios"), tc.args)

			var req recordedRequest
			for _, r := range fake.snapshot() {
				if strings.HasPrefix(r.Path, "/calculadora/dados-abertos/") {
					req = r
				}
			}
			if req.Method != http.MethodGet || req.Path != tc.wantPath {
				t.Fatalf("upstream recebeu %s %s, quer GET %s", req.Method, req.Path, tc.wantPath)
			}
			for _, q := range tc.wantQuery {
				if !strings.Contains(req.RawQuery, q) {
					t.Errorf("query = %q, quer conter %q", req.RawQuery, q)
				}
			}
			if tc.notInQuery != "" && strings.Contains(req.RawQuery, tc.notInQuery) {
				t.Errorf("query = %q não deveria conter %q", req.RawQuery, tc.notInQuery)
			}
			if proc := procedencia(t, envelope); !strings.Contains(proc["endpoint"].(string), tc.wantPath) {
				t.Errorf("procedencia.endpoint = %v", proc["endpoint"])
			}
			if resultado, _ := envelope["resultado"].(map[string]any); resultado == nil {
				t.Errorf("resultado = %v", envelope["resultado"])
			}
		})
	}
}

func TestDominiosErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_dominios")
	for _, args := range []string{
		`{}`,
		`{"dominio":"inexistente"}`,
		`{"dominio":"nomenclatura","siglaDfe":"NF-e"}`,
		`{"dominio":"nomenclatura","cClassTrib":"000002"}`,
		`{"dominio":"class-trib-por-dfe","siglaDfe":"NF-e"}`,
	} {
		callErr(t, handler, args, "ENTRADA_INVALIDA")
	}

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/dados-abertos/transferencias-cbs"] = http.StatusInternalServerError
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_dominios"), `{"dominio":"transferencias-cbs"}`, "UPSTREAM_HTTP_500")
}

func TestBaseUnificadaSucesso(t *testing.T) {
	fake, _, p := startFake(t)

	payload := `{"anoFatoGerador":2027,"tipoDocumento":55,"natureza":"BEM","vProd":1000.00}`
	envelope := callOK(t, toolHandler(t, p, "rtc_base_unificada"), `{"payload":`+payload+`}`)

	last := fake.last()
	if last.Method != http.MethodPost || last.Path != "/calculadora/base-calculo/base-calculo-unificada" {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
	if last.Body != payload {
		t.Errorf("upstream recebeu body %s, quer payload literal %s", last.Body, payload)
	}
	if last.ContentType != "application/json" {
		t.Errorf("Content-Type = %q", last.ContentType)
	}
	resultado, _ := envelope["resultado"].(map[string]any)
	if resultado == nil || resultado["baseRG"] != float64(100) {
		t.Errorf("resultado = %v, quer baseRG 100", envelope["resultado"])
	}
	if proc := procedencia(t, envelope); proc["endpoint"] != "/calculadora/base-calculo/base-calculo-unificada" {
		t.Errorf("procedencia.endpoint = %v", proc["endpoint"])
	}
}

func TestBaseUnificadaErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_base_unificada")
	callErr(t, handler, `{}`, "ENTRADA_INVALIDA")
	callErr(t, handler, `{"payload":[1,2]}`, "ENTRADA_INVALIDA")

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/base-calculo/base-calculo-unificada"] = http.StatusUnprocessableEntity
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_base_unificada"), `{"payload":{"vProd":1}}`, "UPSTREAM_HTTP_422")
}

func TestPedagioSucesso(t *testing.T) {
	fake, _, p := startFake(t)

	payload := `{"dataHoraEmissao":"2027-01-01T09:50:05-03:00","codigoMunicipioOrigem":4314902,"ufMunicipioOrigem":"RS","cst":"000","cClassTrib":"000002","baseCalculo":200.00,"trechos":[{"numero":1,"municipio":"Porto Alegre","uf":"RS","extensao":10.5}]}`
	envelope := callOK(t, toolHandler(t, p, "rtc_pedagio"), `{"payload":`+payload+`}`)

	last := fake.last()
	if last.Method != http.MethodPost || last.Path != "/calculadora/pedagio" {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
	if last.Body != payload {
		t.Errorf("upstream recebeu body %s, quer payload literal %s", last.Body, payload)
	}
	resultado, _ := envelope["resultado"].(map[string]any)
	if resultado == nil || resultado["baseCalculo"] != "200.00" || resultado["totalTributos"] != "17.90" {
		t.Errorf("resultado = %v, quer strings de valor preservadas", envelope["resultado"])
	}
	if proc := procedencia(t, envelope); proc["endpoint"] != "/calculadora/pedagio" {
		t.Errorf("procedencia.endpoint = %v", proc["endpoint"])
	}
}

func TestPedagioErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_pedagio")
	callErr(t, handler, `{}`, "ENTRADA_INVALIDA")
	callErr(t, handler, `{"payload":"x"}`, "ENTRADA_INVALIDA")

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/pedagio"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_pedagio"), `{"payload":{"cst":"000"}}`, "UPSTREAM_HTTP_400")

	p3 := newProviderFor("http://127.0.0.1:1")
	callErr(t, toolHandler(t, p3, "rtc_pedagio"), `{"payload":{"cst":"000"}}`, "UPSTREAM_UNAVAILABLE")
}

func TestFundamentacaoLegalErros(t *testing.T) {
	fake, _, p := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/dados-abertos/fundamentacoes-legais"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p, "rtc_fundamentacao_legal"), `{"data":"2027-03-15"}`, "UPSTREAM_HTTP_400")
}
