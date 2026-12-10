package mcpserver_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	catalogoprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo"
	rtcprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A9: sem banco, as tools de catálogo falham com CATALOGO_INDISPONIVEL e a
// mesma sessão continua calculando.
func TestCatalogoIndisponivelNaoDerrubaCalculo(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		io.WriteString(w, `{"vBC":"1200.00"}`)
	}))
	defer upstream.Close()

	rtcProv := rtcprovider.New(rtc.Config{BaseURL: upstream.URL, Timeout: time.Second, CacheTTL: time.Minute}, nil)
	catalogoProv := catalogoprovider.New(catalog.Config{Path: filepath.Join(t.TempDir(), "ausente.db")}, nil)
	session, cleanup := connectWithRegistry(t, provider.NewRegistry(rtcProv, catalogoProv))
	defer cleanup()

	resultado, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "rtc_buscar",
		Arguments: map[string]any{"dominio": "ncm", "termo": "cerveja"},
	})
	if err != nil {
		t.Fatalf("CallTool catálogo: %v", err)
	}
	if !resultado.IsError {
		t.Fatal("esperava isError=true no catálogo sem banco")
	}
	texto := resultado.Content[0].(*mcp.TextContent).Text
	var envelope struct {
		Erro struct {
			Codigo string `json:"codigo"`
			Acao   string `json:"acao"`
		} `json:"erro"`
	}
	if err := json.Unmarshal([]byte(texto), &envelope); err != nil {
		t.Fatalf("erro inválido: %v (%s)", err, texto)
	}
	if envelope.Erro.Codigo != rtc.CodeCatalogoIndisponivel {
		t.Fatalf("codigo = %q", envelope.Erro.Codigo)
	}
	if envelope.Erro.Acao == "" {
		t.Error("erro sem ação explicando como gerar o banco")
	}

	resultado, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "rtc_calcular",
		Arguments: map[string]any{"payload": map[string]any{"id": "x"}},
	})
	if err != nil {
		t.Fatalf("CallTool cálculo: %v", err)
	}
	if resultado.IsError {
		t.Fatalf("cálculo deveria continuar funcionando: %v", resultado.Content)
	}
}
