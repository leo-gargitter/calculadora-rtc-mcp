package rtc_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

type recordedRequest struct {
	Method      string
	Path        string
	RawQuery    string
	ContentType string
	Accept      string
	Body        string
}

// fakeUpstream simula a Calculadora oficial por path. Os endpoints de XML
// não publicam X-CALC-*, exercitando o fallback de versão do cliente.
type fakeUpstream struct {
	mu       sync.Mutex
	requests []recordedRequest
	status   map[string]int // path -> status de erro simulado
}

func (f *fakeUpstream) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		f.mu.Lock()
		f.requests = append(f.requests, recordedRequest{
			Method:      r.Method,
			Path:        r.URL.Path,
			RawQuery:    r.URL.RawQuery,
			ContentType: r.Header.Get("Content-Type"),
			Accept:      r.Header.Get("Accept"),
			Body:        string(body),
		})
		statusOverride := f.status[r.URL.Path]
		f.mu.Unlock()

		if statusOverride != 0 {
			w.WriteHeader(statusOverride)
			io.WriteString(w, "erro simulado do upstream")
			return
		}

		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-DB-VERSION", "V0074")

		switch {
		case r.URL.Path == "/calculadora/dados-abertos/versao":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"versaoApp":"1.7.3","versaoDb":"V0074"}`)
		case r.URL.Path == "/calculadora/regime-geral":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"vBC":"1200.00","vCBS":"105.60"}`)
		case r.URL.Path == "/calculadora/observabilidade/regime-geral":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"objetos":[{"numero":1,"estado":"OK"}]}`)
		case r.URL.Path == "/calculadora/observabilidade/erros":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"codigo":"REG-011","descricao":"erro simulado"}`)
		case r.URL.Path == "/calculadora/base-calculo/base-calculo-unificada":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"baseRG":100}`)
		case r.URL.Path == "/calculadora/base-calculo/base-calculo-unificada-nfse":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"baseRG":200}`)
		case r.URL.Path == "/calculadora/xml/generate":
			w.Header().Del("X-CALC-APP-VERSION")
			w.Header().Del("X-CALC-DB-VERSION")
			w.Header().Set("Content-Type", "application/xml")
			io.WriteString(w, `<infNFe><vNF>249.30</vNF></infNFe>`)
		case r.URL.Path == "/calculadora/xml/validate":
			w.Header().Del("X-CALC-APP-VERSION")
			w.Header().Del("X-CALC-DB-VERSION")
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `true`)
		case r.URL.Path == "/calculadora/nfse/base-calculo":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"baseCalculo":250.00}`)
		case r.URL.Path == "/calculadora/nfse/local-operacao":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"cIndOp":"100301","dataOcorrenciaFatoGerador":"2027-03-15","codigoLocalFornecimento":11,"localFornecimento":"Local do domicílio principal do adquirente","codigoLocalIncidencia":2,"localIncidencia":"Endereço do Tomador/Adquirente"}`)
		case r.URL.Path == "/calculadora/nfse/indicador-operacao":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `[{"cIndOp":"100301","tipoOperacao":"Demais serviços, em operações onerosas"}]`)
		case r.URL.Path == "/calculadora/nfse/indicador-operacao/validate":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"cIndOp":"100301","valido":true}`)
		case r.URL.Path == "/calculadora/nfse/situacoes-classificacoes-tributarias":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `[{"codigoClassificacaoTributaria":"200045","codigoSituacaoTributaria":"200"}]`)
		case r.URL.Path == "/calculadora/pedagio":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"baseCalculo":"200.00","totalTributos":"17.90"}`)
		case r.URL.Path == "/calculadora/base-calculo/base-calculo-unificada":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"baseCalculoRG":"1000.00","baseCalculoIS":"0.00","baseCalculoSN":"0.00"}`)
		case strings.HasPrefix(r.URL.Path, "/calculadora/dados-abertos/"):
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"dados":[]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, "path não simulado: "+r.URL.Path)
		}
	}
}

func (f *fakeUpstream) snapshot() []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedRequest, len(f.requests))
	copy(out, f.requests)
	return out
}

func (f *fakeUpstream) last() recordedRequest {
	reqs := f.snapshot()
	if len(reqs) == 0 {
		return recordedRequest{}
	}
	return reqs[len(reqs)-1]
}

func (f *fakeUpstream) countPath(path string) int {
	n := 0
	for _, r := range f.snapshot() {
		if r.Path == path {
			n++
		}
	}
	return n
}

func newProviderFor(baseURL string) *rtcprovider.Provider {
	return rtcprovider.New(rtcclient.Config{
		BaseURL:         baseURL,
		Timeout:         2 * time.Second,
		CacheTTL:        time.Minute,
		CacheMaxEntries: 500,
	}, nil)
}

func startFake(t *testing.T) (*fakeUpstream, *httptest.Server, *rtcprovider.Provider) {
	t.Helper()
	fake := &fakeUpstream{status: map[string]int{}}
	server := httptest.NewServer(fake.handler())
	t.Cleanup(server.Close)
	return fake, server, newProviderFor(server.URL)
}

func toolHandler(t *testing.T, p *rtcprovider.Provider, name string) func(context.Context, json.RawMessage) (any, error) {
	t.Helper()
	for _, tool := range p.Tools() {
		if tool.Name == name {
			return tool.Handler
		}
	}
	t.Fatalf("tool %s ausente", name)
	return nil
}

func callOK(t *testing.T, handler func(context.Context, json.RawMessage) (any, error), args string) map[string]any {
	t.Helper()
	out, err := handler(context.Background(), json.RawMessage(args))
	if err != nil {
		t.Fatalf("handler(%s): %v", args, err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("envelope não é JSON: %v (%s)", err, body)
	}
	return envelope
}

func procedencia(t *testing.T, envelope map[string]any) map[string]any {
	t.Helper()
	proc, ok := envelope["procedencia"].(map[string]any)
	if !ok {
		t.Fatalf("procedencia ausente ou inválida: %v", envelope["procedencia"])
	}
	return proc
}

func callErr(t *testing.T, handler func(context.Context, json.RawMessage) (any, error), args, wantCode string) *rtcclient.Error {
	t.Helper()
	out, err := handler(context.Background(), json.RawMessage(args))
	if err == nil {
		t.Fatalf("handler(%s) = %v, quer erro %s", args, out, wantCode)
	}
	var rtcErr *rtcclient.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("handler(%s): erro = %T %v, quer *rtc.Error", args, err, err)
	}
	if rtcErr.Codigo != wantCode {
		t.Fatalf("handler(%s): codigo = %s, quer %s (detalhe: %s)", args, rtcErr.Codigo, wantCode, rtcErr.Detalhe)
	}
	return rtcErr
}

func TestProviderRegistroNoCatalogo(t *testing.T) {
	fake := &fakeUpstream{status: map[string]int{}}
	server := httptest.NewServer(fake.handler())
	defer server.Close()

	p := newProviderFor(server.URL + "/")
	if p.ID() != "rtc" {
		t.Errorf("ID = %q, quer rtc", p.ID())
	}
	if !strings.Contains(p.Title(), "regime regular") {
		t.Errorf("Title = %q", p.Title())
	}
	if p.BaseURL() != server.URL {
		t.Errorf("BaseURL = %q, quer %q (sem barra final)", p.BaseURL(), server.URL)
	}
	if !p.Configured() {
		t.Error("Configured deveria ser true")
	}

	tools := p.Tools()
	want := []string{
		"rtc_calcular",
		"rtc_calcular_observabilidade",
		"rtc_explicar_erro",
		"rtc_base_calculo",
		"rtc_xml_gerar",
		"rtc_xml_validar",
		"rtc_referencia",
		"rtc_comparar_regimes",
		"rtc_aliquota_ente",
		"rtc_fundamentacao_legal",
		"rtc_ncm_vigente",
		"rtc_nbs_aplicavel",
		"rtc_dominios",
		"rtc_base_unificada",
		"rtc_pedagio",
		"rtc_operacao_completa",
		"rtc_nfse_base_calculo",
		"rtc_nfse_local_operacao",
		"rtc_nfse_indicadores",
		"rtc_nfse_situacoes_por_nbs",
	}
	if len(tools) != len(want) {
		t.Fatalf("tools = %d, quer %d", len(tools), len(want))
	}
	for i, tool := range tools {
		if tool.Name != want[i] {
			t.Errorf("tools[%d] = %s, quer %s", i, tool.Name, want[i])
		}
		if tool.Handler == nil {
			t.Errorf("%s sem handler", tool.Name)
		}
		if !strings.Contains(tool.Description, "Endpoint oficial:") {
			t.Errorf("%s.description não cita o endpoint oficial: %q", tool.Name, tool.Description)
		}
		var schema map[string]any
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Errorf("%s.inputSchema inválido: %v", tool.Name, err)
		} else if schema["type"] != "object" {
			t.Errorf("%s.inputSchema.type = %v, quer object", tool.Name, schema["type"])
		}
	}

	registry := provider.NewRegistry(p)
	if got := registry.Providers(); len(got) != 1 || got[0].ID() != "rtc" {
		t.Fatalf("registry.Providers = %v, quer [rtc]", got)
	}
	if got := len(registry.Tools()); got != 20 {
		t.Errorf("registry.Tools = %d, quer 20", got)
	}
	foundProv, foundTool, ok := registry.FindTool("rtc_calcular")
	if !ok || foundProv == nil || foundProv.ID() != "rtc" || foundTool.Name != "rtc_calcular" {
		t.Fatalf("FindTool(rtc_calcular) = %v, %q, %v", foundProv, foundTool.Name, ok)
	}
	if _, _, ok := registry.FindTool("inexistente"); ok {
		t.Error("FindTool(inexistente) deveria não encontrar")
	}
}

func TestCalcularSucesso(t *testing.T) {
	fake, server, p := startFake(t)

	payload := `{"id":"x","valor":"1200.00"}`
	envelope := callOK(t, toolHandler(t, p, "rtc_calcular"), `{"payload":`+payload+`}`)

	resultado, _ := envelope["resultado"].(map[string]any)
	if resultado == nil {
		t.Fatalf("resultado não é objeto: %v", envelope["resultado"])
	}
	if resultado["vBC"] != "1200.00" {
		t.Errorf("vBC = %v, quer string \"1200.00\" preservada", resultado["vBC"])
	}

	proc := procedencia(t, envelope)
	if proc["endpoint"] != "/calculadora/regime-geral" {
		t.Errorf("procedencia.endpoint = %v", proc["endpoint"])
	}
	if proc["engine"] != "calculadora-rtc 1.7.3" {
		t.Errorf("procedencia.engine = %v", proc["engine"])
	}
	if proc["upstream"] != server.URL {
		t.Errorf("procedencia.upstream = %v, quer %s", proc["upstream"], server.URL)
	}
	if proc["cache"] != false {
		t.Errorf("procedencia.cache = %v, quer false", proc["cache"])
	}
	sum := sha256.Sum256([]byte(payload))
	if proc["requestSha256"] != hex.EncodeToString(sum[:]) {
		t.Errorf("procedencia.requestSha256 = %v, quer sha256 do payload", proc["requestSha256"])
	}
	if _, ok := proc["executadoEm"].(string); !ok {
		t.Errorf("procedencia.executadoEm ausente: %v", proc["executadoEm"])
	}
	if _, ok := proc["duracaoMs"]; !ok {
		t.Error("procedencia.duracaoMs ausente")
	}

	last := fake.last()
	if last.Method != http.MethodPost || last.Path != "/calculadora/regime-geral" {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
	if last.Body != payload {
		t.Errorf("upstream recebeu body %s, quer payload literal %s", last.Body, payload)
	}
	if last.ContentType != "application/json" {
		t.Errorf("Content-Type = %q", last.ContentType)
	}
}

func TestCalcularObservabilidadeSucesso(t *testing.T) {
	fake, _, p := startFake(t)

	envelope := callOK(t, toolHandler(t, p, "rtc_calcular_observabilidade"), `{"payload":{"id":"x"}}`)
	if proc := procedencia(t, envelope); proc["endpoint"] != "/calculadora/observabilidade/regime-geral" {
		t.Errorf("endpoint = %v", proc["endpoint"])
	}
	resultado, _ := envelope["resultado"].(map[string]any)
	if resultado == nil || resultado["objetos"] == nil {
		t.Errorf("resultado = %v", envelope["resultado"])
	}
	if last := fake.last(); last.Path != "/calculadora/observabilidade/regime-geral" || last.Method != http.MethodPost {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
}

func TestExplicarErroSucesso(t *testing.T) {
	fake, _, p := startFake(t)

	envelope := callOK(t, toolHandler(t, p, "rtc_explicar_erro"), `{"codigo":" REG-011 "}`)

	last := fake.last()
	if last.Method != http.MethodGet || last.Path != "/calculadora/observabilidade/erros" {
		t.Errorf("upstream recebeu %s %s", last.Method, last.Path)
	}
	if !strings.Contains(last.RawQuery, "codigo=REG-011") {
		t.Errorf("query = %q, quer codigo=REG-011 (com trim)", last.RawQuery)
	}
	resultado, _ := envelope["resultado"].(map[string]any)
	if resultado == nil || resultado["codigo"] != "REG-011" {
		t.Errorf("resultado = %v", envelope["resultado"])
	}
	if proc := procedencia(t, envelope); proc["endpoint"] != "/calculadora/observabilidade/erros?codigo=REG-011" {
		t.Errorf("endpoint = %v", proc["endpoint"])
	}
}

func TestBaseCalculoSucesso(t *testing.T) {
	casos := []struct {
		nome     string
		args     string
		wantPath string
		wantBase float64
	}{
		{"default nfe", `{"payload":{"vProd":100}}`, "/calculadora/base-calculo/base-calculo-unificada", 100},
		{"nfe explícito", `{"documento":"nfe","payload":{"vProd":100}}`, "/calculadora/base-calculo/base-calculo-unificada", 100},
		{"nfse", `{"documento":"nfse","payload":{"vProd":200}}`, "/calculadora/base-calculo/base-calculo-unificada-nfse", 200},
		{"NFE maiúsculo", `{"documento":"NFE","payload":{"vProd":100}}`, "/calculadora/base-calculo/base-calculo-unificada", 100},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake, _, p := startFake(t)
			envelope := callOK(t, toolHandler(t, p, "rtc_base_calculo"), tc.args)

			if last := fake.last(); last.Path != tc.wantPath || last.Method != http.MethodPost {
				t.Errorf("upstream recebeu %s %s, quer POST %s", last.Method, last.Path, tc.wantPath)
			}
			resultado, _ := envelope["resultado"].(map[string]any)
			if resultado == nil || resultado["baseRG"] != tc.wantBase {
				t.Errorf("resultado = %v, quer baseRG %v", envelope["resultado"], tc.wantBase)
			}
			if proc := procedencia(t, envelope); proc["endpoint"] != tc.wantPath {
				t.Errorf("endpoint = %v", proc["endpoint"])
			}
		})
	}
}

func TestXMLGerarSucesso(t *testing.T) {
	fake, _, p := startFake(t)

	envelope := callOK(t, toolHandler(t, p, "rtc_xml_gerar"), `{"tipo":"nfe","payload":{"oper":{}}}`)

	resultado, ok := envelope["resultado"].(string)
	if !ok || resultado != `<infNFe><vNF>249.30</vNF></infNFe>` {
		t.Fatalf("resultado = %v (%T), quer o XML como string", envelope["resultado"], envelope["resultado"])
	}
	// Sem X-CALC-* na resposta de XML, a versão vem do endpoint de versão.
	if proc := procedencia(t, envelope); proc["engine"] != "calculadora-rtc 1.7.3" {
		t.Errorf("engine = %v, quer calculadora-rtc 1.7.3 (fallback de versão)", proc["engine"])
	}

	last := fake.last()
	// A última pode ser a consulta de versão; procura a de generate.
	found := false
	for _, r := range fake.snapshot() {
		if r.Path == "/calculadora/xml/generate" {
			found = true
			if r.Method != http.MethodPost {
				t.Errorf("generate método = %s", r.Method)
			}
			if !strings.Contains(r.RawQuery, "tipo=nfe") {
				t.Errorf("generate query = %q", r.RawQuery)
			}
			if r.ContentType != "application/json" || r.Accept != "application/xml" {
				t.Errorf("generate headers Content-Type=%q Accept=%q", r.ContentType, r.Accept)
			}
			if r.Body != `{"oper":{}}` {
				t.Errorf("generate body = %s", r.Body)
			}
		}
	}
	if !found {
		t.Error("generate não foi chamado no upstream")
	}
	_ = last
}

func TestXMLValidarSucesso(t *testing.T) {
	fake, _, p := startFake(t)

	envelope := callOK(t, toolHandler(t, p, "rtc_xml_validar"), `{"tipo":"nfe","subtipo":"grupo","xml":"<infNFe/>"}`)

	if valido, _ := envelope["resultado"].(bool); !valido {
		t.Fatalf("resultado = %v, quer true", envelope["resultado"])
	}
	if proc := procedencia(t, envelope); proc["engine"] != "calculadora-rtc 1.7.3" {
		t.Errorf("engine = %v, quer calculadora-rtc 1.7.3 (fallback de versão)", proc["engine"])
	}

	found := false
	for _, r := range fake.snapshot() {
		if r.Path == "/calculadora/xml/validate" {
			found = true
			if r.Method != http.MethodPost {
				t.Errorf("validate método = %s", r.Method)
			}
			if !strings.Contains(r.RawQuery, "tipo=nfe") || !strings.Contains(r.RawQuery, "subtipo=grupo") {
				t.Errorf("validate query = %q", r.RawQuery)
			}
			if r.ContentType != "application/xml" {
				t.Errorf("validate Content-Type = %q", r.ContentType)
			}
			if r.Body != "<infNFe/>" {
				t.Errorf("validate body = %q, quer o XML literal", r.Body)
			}
		}
	}
	if !found {
		t.Error("validate não foi chamado no upstream")
	}
}

func TestReferenciaSucessoConjuntos(t *testing.T) {
	fake, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_referencia")

	casos := []struct {
		nome       string
		args       string
		wantPath   string
		wantQuery  []string
		notInQuery string
	}{
		{"ncm vigentes", `{"conjunto":"ncm"}`, "/calculadora/dados-abertos/ncm/vigentes", []string{"data="}, ""},
		{"ncm com filtro", `{"conjunto":"ncm","filtros":{"ncm":"22030000"}}`, "/calculadora/dados-abertos/ncm", []string{"ncm=22030000"}, ""},
		{"nbs lista", `{"conjunto":"nbs"}`, "/calculadora/dados-abertos/nbs/lista", nil, ""},
		{"nbs com filtro", `{"conjunto":"NBS","filtros":{"nbs":"123"}}`, "/calculadora/dados-abertos/nbs", []string{"nbs=123"}, ""},
		{"cst-cclasstrib", `{"conjunto":"cst-cclasstrib"}`, "/calculadora/dados-abertos/situacoes-tributarias/cbs-ibs", nil, ""},
		{"fundamentacoes", `{"conjunto":"fundamentacoes"}`, "/calculadora/dados-abertos/fundamentacoes-legais", nil, ""},
		{"aliquota-uniao", `{"conjunto":"aliquota-uniao"}`, "/calculadora/dados-abertos/aliquota-uniao", nil, ""},
		{"aliquota-uf", `{"conjunto":"aliquota-uf","filtros":{"codigoUf":"43"}}`, "/calculadora/dados-abertos/aliquota-uf", []string{"codigoUf=43"}, ""},
		{"aliquota-municipio", `{"conjunto":"aliquota-municipio","filtros":{"codigoMunicipio":"4314902"}}`, "/calculadora/dados-abertos/aliquota-municipio", []string{"codigoMunicipio=4314902"}, ""},
		{"data explícita", `{"conjunto":"ncm","data":"2027-03-15"}`, "/calculadora/dados-abertos/ncm/vigentes", []string{"data=2027-03-15"}, ""},
		{"filtro com chave vazia ignorado", `{"conjunto":"ncm","filtros":{"":"x"," ":"y","ncm":"10063021"}}`, "/calculadora/dados-abertos/ncm", []string{"ncm=10063021"}, "=x"},
	}

	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			antes := len(fake.snapshot())
			envelope := callOK(t, handler, tc.args)

			depois := fake.snapshot()
			if len(depois) <= antes {
				t.Fatal("upstream não foi chamado")
			}
			req := depois[antes]
			if req.Method != http.MethodGet || req.Path != tc.wantPath {
				t.Errorf("upstream recebeu %s %s, quer GET %s", req.Method, req.Path, tc.wantPath)
			}
			for _, q := range tc.wantQuery {
				if !strings.Contains(req.RawQuery, q) {
					t.Errorf("query = %q, quer conter %q", req.RawQuery, q)
				}
			}
			if tc.notInQuery != "" && strings.Contains(req.RawQuery, tc.notInQuery) {
				t.Errorf("query = %q não deveria conter %q", req.RawQuery, tc.notInQuery)
			}
			if proc := procedencia(t, envelope); proc["endpoint"] == "" || proc["cache"] == true {
				// cache=true só é esperado na repetição; aqui cada caso é único.
				if proc["cache"] == true {
					t.Errorf("cache deveria ser false na primeira chamada do conjunto")
				}
			}
			if resultado, _ := envelope["resultado"].(map[string]any); resultado == nil {
				t.Errorf("resultado = %v", envelope["resultado"])
			}
		})
	}
}

func TestReferenciaUsaCache(t *testing.T) {
	fake, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_referencia")

	primeira := callOK(t, handler, `{"conjunto":"ncm"}`)
	segunda := callOK(t, handler, `{"conjunto":"ncm"}`)

	if proc := procedencia(t, primeira); proc["cache"] != false {
		t.Errorf("primeira cache = %v, quer false", proc["cache"])
	}
	if proc := procedencia(t, segunda); proc["cache"] != true {
		t.Errorf("segunda cache = %v, quer true", proc["cache"])
	}
	if got := fake.countPath("/calculadora/dados-abertos/ncm/vigentes"); got != 1 {
		t.Fatalf("chamadas ao upstream = %d, quer 1 (cache)", got)
	}
}

func TestCalcularErros(t *testing.T) {
	casos := []struct {
		nome string
		args string
	}{
		{"sem payload", `{}`},
		{"args vazio", ``},
		{"payload não objeto", `{"payload":[1,2]}`},
		{"payload string", `{"payload":"x"}`},
		{"argumentos inválidos", `{"payload":`},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			_, _, p := startFake(t)
			callErr(t, toolHandler(t, p, "rtc_calcular"), tc.args, rtcclient.CodeEntradaInvalida)
		})
	}

	t.Run("upstream 400", func(t *testing.T) {
		fake, _, p := startFake(t)
		fake.mu.Lock()
		fake.status["/calculadora/regime-geral"] = http.StatusBadRequest
		fake.mu.Unlock()
		callErr(t, toolHandler(t, p, "rtc_calcular"), `{"payload":{"id":"x"}}`, "UPSTREAM_HTTP_400")
	})

	t.Run("upstream fora do ar", func(t *testing.T) {
		p := newProviderFor("http://127.0.0.1:1")
		callErr(t, toolHandler(t, p, "rtc_calcular"), `{"payload":{"id":"x"}}`, rtcclient.CodeUpstreamUnavailable)
	})
}

func TestCalcularObservabilidadeErros(t *testing.T) {
	_, _, p := startFake(t)
	callErr(t, toolHandler(t, p, "rtc_calcular_observabilidade"), `{}`, rtcclient.CodeEntradaInvalida)

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/observabilidade/regime-geral"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_calcular_observabilidade"), `{"payload":{"id":"x"}}`, "UPSTREAM_HTTP_400")
}

func TestExplicarErroErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_explicar_erro")
	callErr(t, handler, `{}`, rtcclient.CodeEntradaInvalida)
	callErr(t, handler, `{"codigo":"   "}`, rtcclient.CodeEntradaInvalida)

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/observabilidade/erros"] = http.StatusNotFound
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_explicar_erro"), `{"codigo":"REG-999"}`, "UPSTREAM_HTTP_404")
}

func TestBaseCalculoErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_base_calculo")
	callErr(t, handler, `{"documento":"cte","payload":{"vProd":1}}`, rtcclient.CodeEntradaInvalida)
	callErr(t, handler, `{"documento":"nfe"}`, rtcclient.CodeEntradaInvalida)

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/base-calculo/base-calculo-unificada"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_base_calculo"), `{"payload":{"vProd":1}}`, "UPSTREAM_HTTP_400")
}

func TestXMLGerarErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_xml_gerar")
	callErr(t, handler, `{"payload":{"oper":{}}}`, rtcclient.CodeEntradaInvalida)
	callErr(t, handler, `{"tipo":"nfe"}`, rtcclient.CodeEntradaInvalida)

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/xml/generate"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_xml_gerar"), `{"tipo":"nfe","payload":{"oper":{}}}`, "UPSTREAM_HTTP_400")
}

func TestXMLValidarErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_xml_validar")
	for _, args := range []string{
		`{"subtipo":"grupo","xml":"<x/>"}`,
		`{"tipo":"nfe","xml":"<x/>"}`,
		`{"tipo":"nfe","subtipo":"grupo"}`,
		`{"tipo":"nfe","subtipo":"grupo","xml":"  "}`,
	} {
		callErr(t, handler, args, rtcclient.CodeEntradaInvalida)
	}

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/xml/validate"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_xml_validar"), `{"tipo":"nfe","subtipo":"grupo","xml":"<x/>"}`, "UPSTREAM_HTTP_400")
}

func TestReferenciaErros(t *testing.T) {
	_, _, p := startFake(t)
	handler := toolHandler(t, p, "rtc_referencia")
	callErr(t, handler, `{}`, rtcclient.CodeEntradaInvalida)
	callErr(t, handler, `{"conjunto":"inexistente"}`, rtcclient.CodeEntradaInvalida)
	callErr(t, handler, `{"conjunto":"aliquota-uf"}`, rtcclient.CodeEntradaInvalida)
	callErr(t, handler, `{"conjunto":"aliquota-municipio","filtros":{"codigoUf":"43"}}`, rtcclient.CodeEntradaInvalida)

	fake, _, p2 := startFake(t)
	fake.mu.Lock()
	fake.status["/calculadora/dados-abertos/ncm/vigentes"] = http.StatusBadRequest
	fake.mu.Unlock()
	callErr(t, toolHandler(t, p2, "rtc_referencia"), `{"conjunto":"ncm"}`, "UPSTREAM_HTTP_400")
}
