package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var expectedToolNames = []string{
	"rtc_aliquota_ente",
	"rtc_aliquotas",
	"rtc_base_calculo",
	"rtc_base_unificada",
	"rtc_buscar",
	"rtc_calcular",
	"rtc_calcular_observabilidade",
	"rtc_classificar_operacao",
	"rtc_comparar_regimes",
	"rtc_dominios",
	"rtc_explicar_erro",
	"rtc_fundamentacao_legal",
	"rtc_nbs_aplicavel",
	"rtc_ncm_vigente",
	"rtc_nfse_base_calculo",
	"rtc_nfse_indicadores",
	"rtc_nfse_local_operacao",
	"rtc_nfse_situacoes_por_nbs",
	"rtc_operacao_completa",
	"rtc_pedagio",
	"rtc_referencia",
	"rtc_schema_operacao",
	"rtc_validar_operacao",
	"rtc_xml_gerar",
	"rtc_xml_validar",
	"simples_atividade",
	"simples_atividades",
	"simples_calcular_nao_assistido",
	"simples_calcular_observabilidade",
	"simples_explicar_erro",
	"simples_versao",
}

// upstreamFakeHTTP simula a Calculadora oficial para as tools rtc_*.
func upstreamFakeHTTP() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-DB-VERSION", "V0074")
		io.WriteString(w, `{"vBC":"1200.00"}`)
	}))
}

func checkCatalog(t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	ctx := context.Background()

	init := session.InitializeResult()
	if init == nil || init.ServerInfo == nil || init.ServerInfo.Name != "rtc-mcp" {
		t.Fatalf("initialize = %+v", init)
	}

	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(result.Tools) != len(expectedToolNames) {
		t.Fatalf("tools = %d, quer %d", len(result.Tools), len(expectedToolNames))
	}
	encontradas := map[string]bool{}
	for _, tool := range result.Tools {
		encontradas[tool.Name] = true
	}
	for _, nome := range expectedToolNames {
		if !encontradas[nome] {
			t.Errorf("tool %s ausente no catálogo HTTP", nome)
		}
	}
}

func checkCallTool(t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	ctx := context.Background()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "rtc_calcular",
		Arguments: map[string]any{
			"payload": map[string]any{"id": "x", "valor": "1200.00"},
		},
	})
	if err != nil {
		t.Fatalf("CallTool rtc_calcular: %v", err)
	}
	if result.IsError {
		t.Fatalf("rtc_calcular via HTTP retornou erro: %v", result.Content)
	}
	text := result.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, `"1200.00"`) {
		t.Errorf("resultado via HTTP não preservou o valor string: %s", text)
	}
	if !strings.Contains(text, `"/calculadora/regime-geral"`) {
		t.Errorf("procedencia.endpoint ausente no resultado via HTTP: %s", text)
	}

	erroResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "rtc_explicar_erro",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("CallTool rtc_explicar_erro (erro esperado): %v", err)
	}
	if !erroResult.IsError {
		t.Fatal("rtc_explicar_erro sem codigo deveria ser isError")
	}
	if text := erroResult.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, "ENTRADA_INVALIDA") {
		t.Errorf("erro = %s, quer ENTRADA_INVALIDA", text)
	}
}

// TestHTTPStreamablePortaEfemera sobe o servidor em 127.0.0.1:0 (porta
// efêmera escolhida pelo sistema), faz initialize + tools/list via
// streamable HTTP, valida o catálogo completo e chama uma tool de verdade.
func TestHTTPStreamablePortaEfemera(t *testing.T) {
	upstream := upstreamFakeHTTP()
	defer upstream.Close()

	t.Setenv("RTC_API_URL", upstream.URL)
	t.Setenv("SIMPLES_API_URL", "http://127.0.0.1:1")
	t.Setenv("RTC_DB_PATH", filepath.Join(t.TempDir(), "ausente.db"))

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	registry, _ := buildRegistry(logger)
	t.Cleanup(func() { _ = registry.Close() })
	server := mcpserver.New(registry, logger, "test")

	httpServer, listener, err := listenHTTP("127.0.0.1:0", server)
	if err != nil {
		t.Fatalf("listenHTTP(127.0.0.1:0): %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()
	go func() { _ = httpServer.Serve(listener) }()

	endpoint := "http://" + listener.Addr().String()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-http", Version: "0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("Connect HTTP (%s): %v", endpoint, err)
	}
	defer session.Close()

	checkCatalog(t, session)
	checkCallTool(t, session)
}

// TestHTTPStreamableBinario exerce a flag --http do binário de ponta a ponta:
// sobe o processo, conecta via streamable HTTP e faz tools/call real.
func TestHTTPStreamableBinario(t *testing.T) {
	upstream := upstreamFakeHTTP()
	defer upstream.Close()

	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("porta livre: %v", err)
	}
	addr := probe.Addr().String()
	_ = probe.Close()

	cmd := exec.Command(binario, "--http", addr)
	cmd.Env = append(os.Environ(),
		"RTC_API_URL="+upstream.URL,
		"SIMPLES_API_URL=http://127.0.0.1:1",
		"RTC_DB_PATH="+filepath.Join(t.TempDir(), "ausente.db"),
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &bytes.Buffer{}

	if err := cmd.Start(); err != nil {
		t.Fatalf("iniciar binário --http: %v", err)
	}

	var mu sync.Mutex
	var exitErr error
	exited := make(chan struct{})
	go func() {
		err := cmd.Wait()
		mu.Lock()
		exitErr = err
		mu.Unlock()
		close(exited)
	}()
	defer func() {
		_ = cmd.Process.Kill()
		<-exited
	}()

	deadline := time.Now().Add(15 * time.Second)
	for {
		select {
		case <-exited:
			mu.Lock()
			t.Fatalf("binário encerrou antes de ouvir em %s: %v\nstderr:\n%s", addr, exitErr, stderr.String())
			mu.Unlock()
		default:
		}
		conn, dialErr := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout esperando %s", addr)
		}
		time.Sleep(100 * time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-http-bin", Version: "0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             "http://" + addr,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("Connect HTTP ao binário (%s): %v", addr, err)
	}
	defer session.Close()

	checkCatalog(t, session)
	checkCallTool(t, session)
}

// TestHTTPAddrInvalido: --http com endereço inválido falha com mensagem
// clara e exit != 0 — nunca panic.
func TestHTTPAddrInvalido(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:99999", "256.256.256.256:8089"} {
		t.Run(addr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			cmd := exec.CommandContext(ctx, binario, "--http", addr)
			cmd.Env = append(os.Environ(), "RTC_API_URL=http://127.0.0.1:1", "SIMPLES_API_URL=http://127.0.0.1:1")
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("--http %s deveria falhar; output:\n%s", addr, out)
			}
			text := string(out)
			if strings.Contains(text, "panic") {
				t.Fatalf("--http %s entrou em panic:\n%s", addr, text)
			}
			if !strings.Contains(text, addr) {
				t.Errorf("output não cita o endereço %q:\n%s", addr, text)
			}
			if !strings.Contains(text, "inválido") {
				t.Errorf("output sem mensagem clara de endereço inválido:\n%s", text)
			}
		})
	}
}

// TestListenHTTPAddrInvalido cobre o helper diretamente: erro claro com o
// endereço, sem servidor/listener e sem panic.
func TestListenHTTPAddrInvalido(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)

	httpServer, listener, err := listenHTTP("127.0.0.1:99999", server)
	if err == nil {
		t.Fatal("listenHTTP com porta inválida deveria retornar erro")
	}
	if httpServer != nil || listener != nil {
		t.Fatalf("listenHTTP inválido = (%v, %v), quer (nil, nil)", httpServer, listener)
	}
	if !strings.Contains(err.Error(), "127.0.0.1:99999") || !strings.Contains(err.Error(), "inválido") {
		t.Errorf("erro = %v, quer mensagem clara com o endereço", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := serveHTTP("127.0.0.1:99999", server, logger, ""); err == nil ||
		!strings.Contains(err.Error(), "inválido") {
		t.Errorf("serveHTTP inválido = %v, quer erro claro", err)
	}
}

func TestGracefulEOFReaderAtrasaSoUmaVez(t *testing.T) {
	reader := &gracefulEOFReader{
		reader: io.NopCloser(strings.NewReader("")),
		grace:  20 * time.Millisecond,
	}

	inicio := time.Now()
	if _, err := reader.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("primeira leitura err = %v, quer EOF", err)
	}
	if elapsed := time.Since(inicio); elapsed < 20*time.Millisecond {
		t.Errorf("primeira leitura levou %v, quer >= 20ms (grace)", elapsed)
	}

	inicio = time.Now()
	if _, err := reader.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("segunda leitura err = %v, quer EOF", err)
	}
	if elapsed := time.Since(inicio); elapsed >= 20*time.Millisecond {
		t.Errorf("segunda leitura levou %v, quer < 20ms (sem novo grace)", elapsed)
	}

	if err := reader.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}

func TestProviderSummaryECurrentDir(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Setenv("RTC_API_URL", "http://127.0.0.1:1/")
	t.Setenv("SIMPLES_API_URL", "http://127.0.0.1:2")
	t.Setenv("RTC_DB_PATH", filepath.Join(t.TempDir(), "ausente.db"))

	registry, rtcProv := buildRegistry(logger)
	t.Cleanup(func() { _ = registry.Close() })
	if rtcProv == nil || rtcProv.ID() != "rtc" {
		t.Fatalf("buildRegistry rtcProv = %v", rtcProv)
	}
	resumo := providerSummary(registry)
	if !strings.Contains(resumo, "rtc=http://127.0.0.1:1") {
		t.Errorf("providerSummary = %q, quer conter rtc=http://127.0.0.1:1", resumo)
	}
	if got := providerSummary(nil); got != "" {
		t.Errorf("providerSummary(nil) = %q, quer vazio", got)
	}

	dir := currentDir()
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Errorf("currentDir = %q (err=%v), quer diretório existente", dir, err)
	}
}
