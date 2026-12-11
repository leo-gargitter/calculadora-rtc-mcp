package mcpserver_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc"
	simplesprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connect(t *testing.T, baseURL string) (*mcp.ClientSession, func()) {
	t.Helper()

	rtcProv := rtcprovider.New(rtc.Config{BaseURL: baseURL, Timeout: time.Second, CacheTTL: time.Minute}, nil)
	return connectWithRegistry(t, provider.NewRegistry(rtcProv))
}

func connectWithRegistry(t *testing.T, registry *provider.Registry) (*mcp.ClientSession, func()) {
	t.Helper()

	server := mcpserver.New(registry, nil, "test")

	clientTransport, serverTransport := mcp.NewInMemoryTransports()

	ctx := context.Background()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server.Connect: %v", err)
	}

	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	clientSession, err := mcpClient.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}

	cleanup := func() {
		clientSession.Close()
		serverSession.Close()
	}
	return clientSession, cleanup
}

func TestCatalogoTemOitoTools(t *testing.T) {
	session, cleanup := connect(t, "http://127.0.0.1:1")
	defer cleanup()

	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(result.Tools) != 8 {
		t.Fatalf("tools = %d, quer 8", len(result.Tools))
	}

	esperadas := []string{
		"rtc_calcular",
		"rtc_calcular_observabilidade",
		"rtc_explicar_erro",
		"rtc_base_calculo",
		"rtc_xml_gerar",
		"rtc_xml_validar",
		"rtc_referencia",
		"rtc_comparar_regimes",
	}
	encontradas := map[string]bool{}
	for _, tool := range result.Tools {
		encontradas[tool.Name] = true
		if !strings.Contains(tool.Description, "Endpoint oficial:") {
			t.Errorf("%s.description não cita o endpoint oficial: %q", tool.Name, tool.Description)
		}
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s.inputSchema não é objeto: %T", tool.Name, tool.InputSchema)
		}
		if schema["type"] != "object" {
			t.Errorf("%s.inputSchema.type = %v, quer object", tool.Name, schema["type"])
		}
	}
	for _, nome := range esperadas {
		if !encontradas[nome] {
			t.Errorf("tool %s ausente", nome)
		}
	}
}

func TestCalcRepassaPayloadLiteralmente(t *testing.T) {
	var recebido []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recebido, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-DB-VERSION", "V0074")
		io.WriteString(w, `{"vBC":"1200.00","numero":1200.00}`)
	}))
	defer server.Close()

	session, cleanup := connect(t, server.URL)
	defer cleanup()

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "rtc_calcular",
		Arguments: map[string]any{
			"payload": map[string]any{
				"id":    "x",
				"valor": "1200.00",
			},
		},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if result.IsError {
		t.Fatalf("resultado inesperado de erro: %v", result.Content)
	}

	var payload map[string]any
	if err := json.Unmarshal(recebido, &payload); err != nil {
		t.Fatalf("upstream recebeu JSON inválido: %v (%s)", err, recebido)
	}
	if payload["valor"] != "1200.00" {
		t.Errorf("upstream recebeu valor = %v", payload["valor"])
	}

	text := result.Content[0].(*mcp.TextContent).Text
	var envelope struct {
		Resultado   json.RawMessage `json:"resultado"`
		Procedencia rtc.Procedencia `json:"procedencia"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("envelope inválido: %v (%s)", err, text)
	}
	if !strings.Contains(string(envelope.Resultado), `"1200.00"`) {
		t.Errorf("resultado não preservou o valor string: %s", envelope.Resultado)
	}
	if envelope.Procedencia.Cache {
		t.Error("procedencia.cache deveria ser false")
	}
	if envelope.Procedencia.Engine != "calculadora-rtc 1.7.3" {
		t.Errorf("engine = %q", envelope.Procedencia.Engine)
	}
}

func TestUpstreamForaDoArNaoDerrubaSessao(t *testing.T) {
	session, cleanup := connect(t, "http://127.0.0.1:1")
	defer cleanup()

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "rtc_calcular",
		Arguments: map[string]any{"payload": map[string]any{"id": "x"}},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !result.IsError {
		t.Fatal("esperava isError=true")
	}

	text := result.Content[0].(*mcp.TextContent).Text
	var envelope struct {
		Erro struct {
			Codigo string `json:"codigo"`
		} `json:"erro"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("erro estruturado inválido: %v (%s)", err, text)
	}
	if envelope.Erro.Codigo != rtc.CodeUpstreamUnavailable {
		t.Errorf("codigo = %q", envelope.Erro.Codigo)
	}

	// A sessão deve continuar viva e aceitar a próxima chamada.
	if _, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "rtc_referencia", Arguments: map[string]any{"conjunto": "ncm"}}); err != nil {
		t.Fatalf("sessão morreu após erro: %v", err)
	}
}

func TestReferenciaUsaCache(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		io.WriteString(w, `[{"ncm":"22030000"}]`)
	}))
	defer server.Close()

	session, cleanup := connect(t, server.URL)
	defer cleanup()

	call := func() rtc.Procedencia {
		t.Helper()
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "rtc_referencia",
			Arguments: map[string]any{"conjunto": "ncm"},
		})
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if result.IsError {
			t.Fatalf("resultado de erro: %v", result.Content)
		}
		text := result.Content[0].(*mcp.TextContent).Text
		var envelope struct {
			Procedencia rtc.Procedencia `json:"procedencia"`
		}
		if err := json.Unmarshal([]byte(text), &envelope); err != nil {
			t.Fatalf("envelope inválido: %v", err)
		}
		return envelope.Procedencia
	}

	primeira := call()
	segunda := call()

	if primeira.Cache {
		t.Error("primeira chamada não deve ser cache")
	}
	if !segunda.Cache {
		t.Error("segunda chamada deve marcar cache=true")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requisições HTTP = %d, quer 1", got)
	}
}

func TestEntradaInvalida(t *testing.T) {
	session, cleanup := connect(t, "http://127.0.0.1:1")
	defer cleanup()

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "rtc_calcular",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !result.IsError {
		t.Fatal("esperava isError=true")
	}
	text := result.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, rtc.CodeEntradaInvalida) {
		t.Errorf("erro = %s", text)
	}
}

func TestCatalogoCompostoTemQuatorzeTools(t *testing.T) {
	rtcProv := rtcprovider.New(rtc.Config{BaseURL: "http://127.0.0.1:1", Timeout: time.Second, CacheTTL: time.Minute}, nil)
	simplesProv := simplesprovider.New(simplesprovider.Config{BaseURL: "http://127.0.0.1:1", Timeout: time.Second}, nil)
	session, cleanup := connectWithRegistry(t, provider.NewRegistry(rtcProv, simplesProv))
	defer cleanup()

	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(result.Tools) != 14 {
		t.Fatalf("tools = %d, quer 14", len(result.Tools))
	}
	for _, tool := range result.Tools {
		if !strings.HasPrefix(tool.Name, "rtc_") && !strings.HasPrefix(tool.Name, "simples_") {
			t.Errorf("tool sem prefixo de provedor: %s", tool.Name)
		}
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s.inputSchema não é objeto: %T", tool.Name, tool.InputSchema)
		}
		if schema["type"] != "object" {
			t.Errorf("%s.inputSchema.type = %v, quer object", tool.Name, schema["type"])
		}
	}
}

func TestProvedorDesligadoNaoAfetaOutro(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		io.WriteString(w, `{"vBC":"1200.00"}`)
	}))
	defer server.Close()

	rtcProv := rtcprovider.New(rtc.Config{BaseURL: server.URL, Timeout: time.Second, CacheTTL: time.Minute}, nil)
	simplesProv := simplesprovider.New(simplesprovider.Config{BaseURL: "http://127.0.0.1:1", Timeout: 100 * time.Millisecond}, nil)
	session, cleanup := connectWithRegistry(t, provider.NewRegistry(rtcProv, simplesProv))
	defer cleanup()

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "simples_calcular_observabilidade",
		Arguments: map[string]any{
			"payload": map[string]any{"data": "2027-03-15", "tpDoc": "55"},
		},
	})
	if err != nil {
		t.Fatalf("CallTool simples: %v", err)
	}
	if !result.IsError {
		t.Fatal("esperava isError=true no Simples desligado")
	}
	text := result.Content[0].(*mcp.TextContent).Text
	var envelope struct {
		Erro struct {
			Codigo string `json:"codigo"`
		} `json:"erro"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("erro estruturado inválido: %v (%s)", err, text)
	}
	if envelope.Erro.Codigo != rtc.CodeUpstreamUnavailable {
		t.Errorf("codigo = %q, quer %q", envelope.Erro.Codigo, rtc.CodeUpstreamUnavailable)
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "rtc_calcular",
		Arguments: map[string]any{"payload": map[string]any{"id": "x"}},
	})
	if err != nil {
		t.Fatalf("CallTool rtc: %v", err)
	}
	if result.IsError {
		t.Fatalf("rtc deveria continuar funcionando: %v", result.Content)
	}
	if !strings.Contains(result.Content[0].(*mcp.TextContent).Text, `"1200.00"`) {
		t.Errorf("resultado do rtc não preservou valor: %s", result.Content[0].(*mcp.TextContent).Text)
	}
}

func TestErroDeComparacaoCarregaProcedencia(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, "falha simulada")
	}))
	defer upstream.Close()

	rtcProv := rtcprovider.NewWithCompare(
		rtc.Config{BaseURL: upstream.URL, Timeout: time.Second, CacheTTL: time.Minute},
		rtcprovider.CompareConfig{SimplesBaseURL: "http://127.0.0.1:1", SimplesTimeout: 100 * time.Millisecond},
		nil,
	)
	session, cleanup := connectWithRegistry(t, provider.NewRegistry(rtcProv))
	defer cleanup()

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "rtc_comparar_regimes",
		Arguments: map[string]any{
			"baseCalculo": 250,
			"data":        "2027-03-15",
			"municipio":   4314902,
			"uf":          "RS",
			"natureza":    "SERVICO",
			"nbs":         "101061100",
			"aliquotasNominais": map[string]any{
				"cbs": "8.8", "ibsEstadual": "8.85", "ibsMunicipal": "8.85",
			},
			"aliquotasEfetivasSimples": map[string]any{
				"anexo": "anexoIII", "pCBSSN": "2.3874", "pIBSSN": "0.0263",
			},
		},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !result.IsError {
		t.Fatal("esperava isError=true")
	}

	text := result.Content[0].(*mcp.TextContent).Text
	var envelope struct {
		Erro struct {
			Codigo string `json:"codigo"`
		} `json:"erro"`
		Procedencia *rtc.Procedencia `json:"procedencia"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("erro estruturado inválido: %v (%s)", err, text)
	}
	if envelope.Erro.Codigo != "UPSTREAM_HTTP_500" {
		t.Errorf("codigo = %q, quer UPSTREAM_HTTP_500", envelope.Erro.Codigo)
	}
	if envelope.Procedencia == nil {
		t.Fatal("erro sem procedência")
	}
	if envelope.Procedencia.Endpoint != "/calculadora/observabilidade/regime-geral" {
		t.Errorf("endpoint = %q", envelope.Procedencia.Endpoint)
	}
	if envelope.Procedencia.RequestSha256 == "" || envelope.Procedencia.ExecutadoEm == "" {
		t.Errorf("procedência incompleta: %+v", envelope.Procedencia)
	}
}
