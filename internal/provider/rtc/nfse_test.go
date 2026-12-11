package rtc_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func TestNfseBaseCalculoSucesso(t *testing.T) {
	casos := []struct {
		nome       string
		args       string
		wantAno    float64
		wantISS    bool
		wantPis    bool
		wantCofins bool
	}{
		{
			nome:    "campos diretos em 2027",
			args:    `{"anoFatoGerador":2027,"valorServico":250.00,"descontoIncondicional":5.00}`,
			wantAno: 2027,
		},
		{
			nome:    "payload literal em 2027",
			args:    `{"payload":{"anoFatoGerador":2027,"valorServico":250.00}}`,
			wantAno: 2027,
		},
		{
			nome:       "2026 aceita iss pis e cofins",
			args:       `{"anoFatoGerador":2026,"valorServico":250.00,"iss":5.00,"pis":1.00,"cofins":2.00}`,
			wantAno:    2026,
			wantISS:    true,
			wantPis:    true,
			wantCofins: true,
		},
	}

	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, server, p := startFake(t)
			envelope := callOK(t, toolHandler(t, p, "rtc_nfse_base_calculo"), tc.args)

			resultado, ok := envelope["resultado"].(map[string]any)
			if !ok || resultado["baseCalculo"] != float64(250) {
				t.Fatalf("resultado = %v, quer baseCalculo 250", envelope["resultado"])
			}
			proc := procedencia(t, envelope)
			if proc["endpoint"] != "/calculadora/nfse/base-calculo" {
				t.Errorf("endpoint = %v", proc["endpoint"])
			}
			if proc["upstream"] != server.URL {
				t.Errorf("upstream = %v, quer %s", proc["upstream"], server.URL)
			}

			last := fake.last()
			if last.Method != http.MethodPost || last.Path != "/calculadora/nfse/base-calculo" {
				t.Fatalf("upstream recebeu %s %s", last.Method, last.Path)
			}
			var enviado map[string]any
			if err := json.Unmarshal([]byte(last.Body), &enviado); err != nil {
				t.Fatalf("body enviado não é JSON: %v (%s)", err, last.Body)
			}
			if enviado["anoFatoGerador"] != tc.wantAno || enviado["valorServico"] != float64(250) {
				t.Errorf("body = %s, quer ano %v e valorServico 250", last.Body, tc.wantAno)
			}
			for campo, esperado := range map[string]bool{"iss": tc.wantISS, "pis": tc.wantPis, "cofins": tc.wantCofins} {
				_, presente := enviado[campo]
				if presente != esperado {
					t.Errorf("campo %s presente = %v, quer %v (body: %s)", campo, presente, esperado, last.Body)
				}
			}
		})
	}
}

func TestNfseBaseCalculoRejeitaCamposAPartirDe2027(t *testing.T) {
	casos := []struct {
		nome string
		args string
	}{
		{"iss", `{"anoFatoGerador":2027,"valorServico":250.00,"iss":5.00}`},
		{"pis", `{"anoFatoGerador":2027,"valorServico":250.00,"pis":1.00}`},
		{"cofins", `{"anoFatoGerador":2027,"valorServico":250.00,"cofins":2.00}`},
		{"combinados", `{"payload":{"anoFatoGerador":2028,"valorServico":250.00,"iss":5.00,"pis":1.00,"cofins":2.00}}`},
	}

	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, _, p := startFake(t)
			err := callErr(t, toolHandler(t, p, "rtc_nfse_base_calculo"), tc.args, rtcclient.CodeEntradaInvalida)
			if !strings.Contains(err.Detalhe, "2027") && !strings.Contains(err.Detalhe, "2028") {
				t.Errorf("detalhe = %q, quer explicação sobre o ano do fato gerador", err.Detalhe)
			}
			if !strings.Contains(strings.ToLower(err.Acao), "remova") {
				t.Errorf("acao = %q, quer instrução para remover os campos", err.Acao)
			}
			if got := fake.countPath("/calculadora/nfse/base-calculo"); got != 0 {
				t.Errorf("upstream chamado %d vez(es), quer 0: a validação deve ser local", got)
			}
		})
	}
}

func TestNfseLocalOperacaoSucesso(t *testing.T) {
	fake, _, p := startFake(t)
	envelope := callOK(t, toolHandler(t, p, "rtc_nfse_local_operacao"),
		`{"cIndOp":"100301","dataOcorrenciaFatoGerador":"2027-03-15"}`)

	resultado, ok := envelope["resultado"].(map[string]any)
	if !ok || resultado["cIndOp"] != "100301" || resultado["codigoLocalFornecimento"] != float64(11) {
		t.Fatalf("resultado = %v", envelope["resultado"])
	}
	last := fake.last()
	if last.Method != http.MethodGet || last.Path != "/calculadora/nfse/local-operacao" {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
	if !strings.Contains(last.RawQuery, "cIndOp=100301") || !strings.Contains(last.RawQuery, "dataOcorrenciaFatoGerador=2027-03-15") {
		t.Errorf("query = %q", last.RawQuery)
	}
	if proc := procedencia(t, envelope); !strings.HasPrefix(proc["endpoint"].(string), "/calculadora/nfse/local-operacao?") {
		t.Errorf("endpoint = %v", proc["endpoint"])
	}
}

func TestNfseIndicadoresListaSucesso(t *testing.T) {
	fake, _, p := startFake(t)
	envelope := callOK(t, toolHandler(t, p, "rtc_nfse_indicadores"),
		`{"dataOcorrenciaFatoGerador":"2027-03-15","nbs":"101061100"}`)

	resultado, ok := envelope["resultado"].([]any)
	if !ok || len(resultado) != 1 {
		t.Fatalf("resultado = %v, quer lista com 1 indicador", envelope["resultado"])
	}
	last := fake.last()
	if last.Method != http.MethodGet || last.Path != "/calculadora/nfse/indicador-operacao" {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
	if !strings.Contains(last.RawQuery, "dataOcorrenciaFatoGerador=2027-03-15") || !strings.Contains(last.RawQuery, "nbs=101061100") {
		t.Errorf("query = %q", last.RawQuery)
	}
}

func TestNfseIndicadoresValidaSucesso(t *testing.T) {
	fake, _, p := startFake(t)
	payload := `{"cIndOp":"100301","cClassTrib":"620001","nbs":"115021000","dataOcorrenciaFatoGerador":"2027-03-15"}`
	envelope := callOK(t, toolHandler(t, p, "rtc_nfse_indicadores"), `{"payload":`+payload+`}`)

	resultado, ok := envelope["resultado"].(map[string]any)
	if !ok || resultado["valido"] != true {
		t.Fatalf("resultado = %v, quer valido=true", envelope["resultado"])
	}
	last := fake.last()
	if last.Method != http.MethodPost || last.Path != "/calculadora/nfse/indicador-operacao/validate" {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
	if last.Body != payload {
		t.Errorf("body = %s, quer payload literal %s", last.Body, payload)
	}
}

func TestNfseSituacoesNBSucesso(t *testing.T) {
	fake, _, p := startFake(t)
	envelope := callOK(t, toolHandler(t, p, "rtc_nfse_situacoes_por_nbs"),
		`{"nbs":"101061100","data":"2027-03-15"}`)

	resultado, ok := envelope["resultado"].([]any)
	if !ok || len(resultado) != 1 {
		t.Fatalf("resultado = %v, quer lista com 1 classificação", envelope["resultado"])
	}
	last := fake.last()
	if last.Method != http.MethodGet || last.Path != "/calculadora/nfse/situacoes-classificacoes-tributarias" {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
	if !strings.Contains(last.RawQuery, "nbs=101061100") || !strings.Contains(last.RawQuery, "data=2027-03-15") {
		t.Errorf("query = %q", last.RawQuery)
	}
}

func TestNfseSituacoesNBSFiltrosOpcionais(t *testing.T) {
	fake, _, p := startFake(t)
	callOK(t, toolHandler(t, p, "rtc_nfse_situacoes_por_nbs"), `{"nbs":"101061100","filtros":{"data":"2027-03-15"}}`)

	last := fake.last()
	if last.Path != "/calculadora/nfse/situacoes-classificacoes-tributarias" {
		t.Errorf("path = %q", last.Path)
	}
	if !strings.Contains(last.RawQuery, "nbs=101061100") || !strings.Contains(last.RawQuery, "data=2027-03-15") {
		t.Errorf("query = %q", last.RawQuery)
	}
}

func TestNfseErros422Repassados(t *testing.T) {
	casos := []struct {
		nome     string
		path     string
		tool     string
		args     string
		wantPath []string
	}{
		{"base de cálculo", "/calculadora/nfse/base-calculo", "rtc_nfse_base_calculo", `{"anoFatoGerador":2027,"valorServico":250.00}`, nil},
		{"local da operação", "/calculadora/nfse/local-operacao", "rtc_nfse_local_operacao", `{"cIndOp":"100301","dataOcorrenciaFatoGerador":"2027-03-15"}`, nil},
		{"indicadores", "/calculadora/nfse/indicador-operacao", "rtc_nfse_indicadores", `{"dataOcorrenciaFatoGerador":"2027-03-15"}`, nil},
		{"validação de indicador", "/calculadora/nfse/indicador-operacao/validate", "rtc_nfse_indicadores", `{"payload":{"cIndOp":"100301","cClassTrib":"620001","nbs":"115021000","dataOcorrenciaFatoGerador":"2027-03-15"}}`, nil},
		{"situações por NBS", "/calculadora/nfse/situacoes-classificacoes-tributarias", "rtc_nfse_situacoes_por_nbs", `{"nbs":"101061100","data":"2027-03-15"}`, nil},
	}

	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, _, p := startFake(t)
			fake.mu.Lock()
			fake.status[tc.path] = http.StatusUnprocessableEntity
			fake.mu.Unlock()

			err := callErr(t, toolHandler(t, p, tc.tool), tc.args, "UPSTREAM_HTTP_422")
			if !strings.Contains(err.Detalhe, "422") {
				t.Errorf("detalhe = %q, quer o status 422 do upstream", err.Detalhe)
			}
		})
	}
}

func TestNfseValidacoesDeEntrada(t *testing.T) {
	_, _, p := startFake(t)

	callErr(t, toolHandler(t, p, "rtc_nfse_local_operacao"), `{"dataOcorrenciaFatoGerador":"2027-03-15"}`, rtcclient.CodeEntradaInvalida)
	callErr(t, toolHandler(t, p, "rtc_nfse_local_operacao"), `{"cIndOp":"100301"}`, rtcclient.CodeEntradaInvalida)
	callErr(t, toolHandler(t, p, "rtc_nfse_indicadores"), `{}`, rtcclient.CodeEntradaInvalida)
	callErr(t, toolHandler(t, p, "rtc_nfse_base_calculo"), `{"valorServico":250.00}`, rtcclient.CodeEntradaInvalida)
	callErr(t, toolHandler(t, p, "rtc_nfse_base_calculo"), `{"anoFatoGerador":2027}`, rtcclient.CodeEntradaInvalida)
}
