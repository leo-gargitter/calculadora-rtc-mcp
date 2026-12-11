package rtc_test

import (
	"context"
	"encoding/json"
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

type fakeCatalogo struct {
	mu            sync.Mutex
	candidatos    []map[string]any
	classificacao map[string]any
	validacao     map[string]any
	chamadas      []string
}

func newFakeCatalogo() *fakeCatalogo {
	return &fakeCatalogo{
		candidatos: []map[string]any{
			{"codigo": "09012100", "descricao": "Café torrado, não descafeinado"},
		},
		classificacao: map[string]any{
			"perfil": "regime-geral",
			"itens": []any{map[string]any{
				"cst":        "200",
				"cclassTrib": "200003",
				"descricao":  "Café torrado",
			}},
			"total": 1,
		},
		validacao: map[string]any{
			"perfil": "regime-geral",
			"valido": true,
			"erros":  []any{},
		},
	}
}

func (f *fakeCatalogo) ID() string             { return "catalogo-fake" }
func (f *fakeCatalogo) Title() string          { return "Catálogo falso" }
func (f *fakeCatalogo) BaseURL() string        { return "fake://catalogo" }
func (f *fakeCatalogo) Configured() bool       { return true }
func (f *fakeCatalogo) Tools() []provider.Tool { return f.tools() }

func (f *fakeCatalogo) tools() []provider.Tool {
	return []provider.Tool{
		{
			Name:        "rtc_buscar",
			Description: "busca fake",
			InputSchema: json.RawMessage(`{"type":"object"}`),
			Handler: func(_ context.Context, raw json.RawMessage) (any, error) {
				f.registrar("rtc_buscar")
				f.mu.Lock()
				itens := append([]map[string]any(nil), f.candidatos...)
				f.mu.Unlock()
				return map[string]any{"itens": itens, "total": len(itens)}, nil
			},
		},
		{
			Name:        "rtc_classificar_operacao",
			Description: "classificação fake",
			InputSchema: json.RawMessage(`{"type":"object"}`),
			Handler: func(_ context.Context, _ json.RawMessage) (any, error) {
				f.registrar("rtc_classificar_operacao")
				f.mu.Lock()
				defer f.mu.Unlock()
				return f.classificacao, nil
			},
		},
		{
			Name:        "rtc_validar_operacao",
			Description: "validação fake",
			InputSchema: json.RawMessage(`{"type":"object"}`),
			Handler: func(_ context.Context, _ json.RawMessage) (any, error) {
				f.registrar("rtc_validar_operacao")
				f.mu.Lock()
				defer f.mu.Unlock()
				return f.validacao, nil
			},
		},
	}
}

func (f *fakeCatalogo) registrar(nome string) {
	f.mu.Lock()
	f.chamadas = append(f.chamadas, nome)
	f.mu.Unlock()
}

func (f *fakeCatalogo) chamou(nome string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, chamada := range f.chamadas {
		if chamada == nome {
			return true
		}
	}
	return false
}

type upstreamCompleto struct {
	mu       sync.Mutex
	requests []string
	bodies   []string
}

func (u *upstreamCompleto) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		u.mu.Lock()
		u.requests = append(u.requests, r.Method+" "+r.URL.Path)
		u.bodies = append(u.bodies, string(body))
		u.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-DB-VERSION", "V0074")

		switch r.URL.Path {
		case "/calculadora/regime-geral":
			io.WriteString(w, `{
				"objetos":[{
					"nObj":1,
					"tribCalc":{
						"IS":{"vIS":0.00},
						"IBSCBS":{
							"CST":"200",
							"cClassTrib":"200003",
							"gIBSCBS":{"vBC":12.00,"vIBS":0.01,"gCBS":{"vCBS":1.06}}
						}
					}
				}],
				"total":{
					"tribCalc":{
						"ISTot":{"vIS":0.00},
						"IBSCBSTot":{"vBCIBSCBS":12.00,"gIBS":{"vIBS":0.01},"gCBS":{"vCBS":1.06}}
					}
				}
			}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, "path não simulado: "+r.URL.Path)
		}
	}
}

func (u *upstreamCompleto) snapshot() ([]string, []string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.requests...), append([]string(nil), u.bodies...)
}

func TestOperacaoCompleta(t *testing.T) {
	upstream := &upstreamCompleto{}
	server := httptest.NewServer(upstream.handler())
	defer server.Close()

	catalogo := newFakeCatalogo()
	p := rtcprovider.New(rtcclient.Config{
		BaseURL:      server.URL,
		Timeout:      2 * time.Second,
		CacheTTL:     time.Minute,
		PostCacheTTL: time.Minute,
	}, nil)
	p.SetProviders(catalogo)

	out, err := toolHandler(t, p, "rtc_operacao_completa")(context.Background(), json.RawMessage(
		`{"descricao":"café torrado","baseCalculo":12.00,"data":"2027-03-15"}`,
	))
	if err != nil {
		t.Fatalf("rtc_operacao_completa: %v", err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("resposta inválida: %v (%s)", err, body)
	}

	if envelope["status"] != "CALCULADO" {
		t.Fatalf("status = %v, quer CALCULADO (%s)", envelope["status"], body)
	}
	if envelope["codigo"] != "09012100" {
		t.Errorf("codigo = %v, quer 09012100", envelope["codigo"])
	}
	if envelope["cst"] != "200" || envelope["cClassTrib"] != "200003" {
		t.Errorf("cst/cClassTrib = %v/%v", envelope["cst"], envelope["cClassTrib"])
	}
	tributos, ok := envelope["tributos"].(map[string]any)
	if !ok {
		t.Fatalf("tributos ausente: %v", envelope["tributos"])
	}
	if tributos["vCBS"] == nil || tributos["vIBS"] == nil {
		t.Errorf("tributos deve trazer vCBS e vIBS: %v", tributos)
	}
	if envelope["total"] == nil {
		t.Error("total ausente")
	}

	proc, ok := envelope["procedencia"].(map[string]any)
	if !ok {
		t.Fatalf("procedencia ausente: %v", envelope["procedencia"])
	}
	if proc["engine"] != "calculadora-rtc 1.7.3" {
		t.Errorf("engine = %v", proc["engine"])
	}
	if proc["upstream"] != server.URL {
		t.Errorf("upstream = %v, quer %s", proc["upstream"], server.URL)
	}
	if proc["endpoint"] != "/calculadora/regime-geral" {
		t.Errorf("endpoint = %v", proc["endpoint"])
	}
	if prova, _ := proc["requestSha256"].(string); prova == "" {
		t.Error("requestSha256 vazio")
	}
	if proc["cache"] != false {
		t.Errorf("cache = %v, quer false", proc["cache"])
	}

	for _, nome := range []string{"rtc_buscar", "rtc_classificar_operacao", "rtc_validar_operacao"} {
		if !catalogo.chamou(nome) {
			t.Errorf("%s não foi chamada", nome)
		}
	}
	requests, bodies := upstream.snapshot()
	if len(requests) != 1 || requests[0] != "POST /calculadora/regime-geral" {
		t.Fatalf("upstream recebeu %v, quer um POST /calculadora/regime-geral", requests)
	}
	if !strings.Contains(bodies[0], `"ncm":"09012100"`) ||
		!strings.Contains(bodies[0], `"cClassTrib":"200003"`) ||
		!strings.Contains(bodies[0], `"baseCalculo":12.00`) {
		t.Errorf("payload do motor inesperado: %s", bodies[0])
	}
}

func TestOperacaoCompletaClassificacaoAmbiguaUsaPadrao000001(t *testing.T) {
	upstream := &upstreamCompleto{}
	server := httptest.NewServer(upstream.handler())
	defer server.Close()

	p := rtcprovider.New(rtcclient.Config{
		BaseURL:      server.URL,
		Timeout:      2 * time.Second,
		CacheTTL:     time.Minute,
		PostCacheTTL: time.Minute,
	}, nil)
	p.SetProviders(fakeCatalogoClassificacaoAmbigua())

	out, err := toolHandler(t, p, "rtc_operacao_completa")(context.Background(), json.RawMessage(
		`{"nbs":"101061100","baseCalculo":250,"data":"2027-03-15"}`,
	))
	if err != nil {
		t.Fatalf("rtc_operacao_completa: %v", err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("resposta inválida: %v (%s)", err, body)
	}
	if envelope["status"] != "CALCULADO" {
		t.Fatalf("status = %v, quer CALCULADO (%s)", envelope["status"], body)
	}
	_, bodies := upstream.snapshot()
	if len(bodies) != 1 {
		t.Fatalf("motor recebeu %d chamadas, quer 1", len(bodies))
	}
	if !strings.Contains(bodies[0], `"cst":"000"`) ||
		!strings.Contains(bodies[0], `"cClassTrib":"000001"`) {
		t.Errorf("payload do motor não usou o par padrão 000/000001: %s", bodies[0])
	}
	premissas, _ := envelope["premissas"].([]any)
	encontrou := false
	for _, premissa := range premissas {
		if texto, ok := premissa.(string); ok && strings.Contains(texto, "classificação padrão 000001") &&
			strings.Contains(texto, "2 candidatos") {
			encontrou = true
		}
	}
	if !encontrou {
		t.Errorf("premissas sem registro da classificação padrão: %v", premissas)
	}
}

func TestOperacaoCompletaClassificacaoAmbiguaComExigenciaDevolveCandidatos(t *testing.T) {
	upstream := &upstreamCompleto{}
	server := httptest.NewServer(upstream.handler())
	defer server.Close()

	p := rtcprovider.New(rtcclient.Config{
		BaseURL:      server.URL,
		Timeout:      2 * time.Second,
		CacheTTL:     time.Minute,
		PostCacheTTL: time.Minute,
	}, nil)
	p.SetProviders(fakeCatalogoClassificacaoAmbigua())

	out, err := toolHandler(t, p, "rtc_operacao_completa")(context.Background(), json.RawMessage(
		`{"nbs":"101061100","baseCalculo":250,"data":"2027-03-15","exigirClassificacaoExplicita":true}`,
	))
	if err != nil {
		t.Fatalf("rtc_operacao_completa: %v", err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("resposta inválida: %v (%s)", err, body)
	}
	if envelope["status"] != "AMBIGUO" {
		t.Fatalf("status = %v, quer AMBIGUO (%s)", envelope["status"], body)
	}
	candidatos, ok := envelope["candidatos"].([]any)
	if !ok || len(candidatos) != 2 {
		t.Fatalf("candidatos = %v, quer 2 classificações", envelope["candidatos"])
	}
	primeiro, _ := candidatos[0].(map[string]any)
	if primeiro["cst"] != "200" || primeiro["cClassTrib"] != "200045" {
		t.Errorf("primeiro candidato = %v", primeiro)
	}
	if requests, _ := upstream.snapshot(); len(requests) != 0 {
		t.Errorf("motor não deveria ser chamado em AMBIGUO, mas recebeu %v", requests)
	}
}

func TestOperacaoCompletaAmbiguo(t *testing.T) {
	upstream := &upstreamCompleto{}
	server := httptest.NewServer(upstream.handler())
	defer server.Close()

	catalogo := newFakeCatalogo()
	catalogo.candidatos = []map[string]any{
		{"codigo": "22030000", "descricao": "Cerveja de malte"},
		{"codigo": "22029100", "descricao": "Cerveja sem álcool"},
		{"codigo": "22041000", "descricao": "Vinho espumante"},
		{"codigo": "22042100", "descricao": "Vinho em recipientes pequenos"},
		{"codigo": "22042900", "descricao": "Vinho em outros recipientes"},
		{"codigo": "22051000", "descricao": "Vermute"},
		{"codigo": "22060000", "descricao": "Outras bebidas fermentadas"},
	}

	p := rtcprovider.New(rtcclient.Config{
		BaseURL:      server.URL,
		Timeout:      2 * time.Second,
		CacheTTL:     time.Minute,
		PostCacheTTL: time.Minute,
	}, nil)
	p.SetProviders(catalogo)

	out, err := toolHandler(t, p, "rtc_operacao_completa")(context.Background(), json.RawMessage(
		`{"descricao":"bebida genérica","baseCalculo":100.00,"data":"2027-03-15"}`,
	))
	if err != nil {
		t.Fatalf("rtc_operacao_completa: %v", err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("resposta inválida: %v (%s)", err, body)
	}

	if envelope["status"] != "AMBIGUO" {
		t.Fatalf("status = %v, quer AMBIGUO (%s)", envelope["status"], body)
	}
	candidatos, ok := envelope["candidatos"].([]any)
	if !ok || len(candidatos) != 5 {
		t.Fatalf("candidatos = %v, quer os 5 primeiros", envelope["candidatos"])
	}
	if catalogo.chamou("rtc_classificar_operacao") {
		t.Error("não deveria classificar quando a busca é ambígua")
	}
	if requests, _ := upstream.snapshot(); len(requests) != 0 {
		t.Errorf("motor não deveria ser chamado, mas recebeu %v", requests)
	}
}

func TestOperacaoCompletaInvalidoNaoChamaMotor(t *testing.T) {
	upstream := &upstreamCompleto{}
	server := httptest.NewServer(upstream.handler())
	defer server.Close()

	catalogo := newFakeCatalogo()
	catalogo.validacao = map[string]any{
		"perfil": "regime-geral",
		"valido": false,
		"erros": []any{map[string]any{
			"code":    "LOCAL-004",
			"pointer": "/itens/0/baseCalculo",
			"detail":  "baseCalculo deve ser decimal 13v2 não negativo",
		}},
	}

	p := rtcprovider.New(rtcclient.Config{
		BaseURL:      server.URL,
		Timeout:      2 * time.Second,
		CacheTTL:     time.Minute,
		PostCacheTTL: time.Minute,
	}, nil)
	p.SetProviders(catalogo)

	out, err := toolHandler(t, p, "rtc_operacao_completa")(context.Background(), json.RawMessage(
		`{"ncm":"09012100","descricao":"café torrado","baseCalculo":-1,"data":"2027-03-15"}`,
	))
	if err != nil {
		t.Fatalf("rtc_operacao_completa: %v", err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("resposta inválida: %v (%s)", err, body)
	}
	if envelope["status"] != "INVALIDO" {
		t.Fatalf("status = %v, quer INVALIDO (%s)", envelope["status"], body)
	}
	erros, ok := envelope["erros"].([]any)
	if !ok || len(erros) == 0 {
		t.Fatalf("erros ausentes: %v", envelope["erros"])
	}
	if requests, _ := upstream.snapshot(); len(requests) != 0 {
		t.Errorf("motor não deveria ser chamado, mas recebeu %v", requests)
	}
}
