package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Benchmarks do servidor MCP completo por stdio, usando o binário construído
// pelo TestMain. Sem rede: as URLs de upstream apontam para endereço morto
// de propósito e a tool exercitada é a de catálogo local (rtc_buscar), que
// não chama HTTP. RTC_DB_PATH é removido do ambiente para o processo usar o
// banco embutido, como no uso real.
//
// Limitação conhecida: -benchmem/b.ReportAllocs medem apenas o processo de
// teste (cliente MCP + transporte stdio). As alocações do servidor rodam em
// outro processo e não entram no B/op — aqui o número que importa é o
// ns/op, que inclui os dois lados e o custo de processo.

var sinkMCPResult *mcp.CallToolResult

func benchEnv() []string {
	env := []string{}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "RTC_DB_PATH=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"RTC_API_URL=http://127.0.0.1:1",
		"SIMPLES_API_URL=http://127.0.0.1:1",
	)
}

// benchConnect sobe um processo novo e faz o initialize (Connect). O cancel
// devolvido encerra o contexto do handshake e deve ser chamado após Close.
func benchConnect(b *testing.B) (*mcp.ClientSession, context.CancelFunc) {
	b.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)

	cmd := exec.Command(binario)
	cmd.Env = benchEnv()
	client := mcp.NewClient(&mcp.Implementation{Name: "bench", Version: "0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		cancel()
		b.Fatalf("Connect (initialize): %v", err)
	}
	return session, cancel
}

func benchCallBuscar(b *testing.B, ctx context.Context, session *mcp.ClientSession) {
	b.Helper()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "rtc_buscar",
		Arguments: map[string]any{"dominio": "ncm", "termo": "cerveja", "data": "2027-03-15"},
	})
	if err != nil {
		b.Fatalf("CallTool rtc_buscar: %v", err)
	}
	if res.IsError {
		b.Fatalf("rtc_buscar retornou isError: %v", res.Content)
	}
	sinkMCPResult = res
}

// BenchmarkMCPStdioInitialize mede o cold start: abrir o processo, extrair/
// abrir o catálogo embutido e completar o handshake initialize a cada
// operação. Um aquecimento prévio paga a extração do banco embutido na
// primeira vez (cache morno, como num cliente real após o primeiro uso).

func BenchmarkMCPStdioInitialize(b *testing.B) {
	aquecimento, cancelAquecimento := benchConnect(b)
	_ = aquecimento.Close()
	cancelAquecimento()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		session, cancel := benchConnect(b)
		_ = session.Close()
		cancel()
	}
}

// BenchmarkMCPStdioProcessoPorChamada é o custo total de abrir um processo
// por consulta: initialize + 1 tools/call + encerramento, por operação.

func BenchmarkMCPStdioProcessoPorChamada(b *testing.B) {
	aquecimento, cancelAquecimento := benchConnect(b)
	benchCallBuscar(b, context.Background(), aquecimento)
	_ = aquecimento.Close()
	cancelAquecimento()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		session, cancel := benchConnect(b)
		benchCallBuscar(b, context.Background(), session)
		_ = session.Close()
		cancel()
	}
}

// BenchmarkMCPStdioSessaoQuente mede N tools/call na mesma sessão já
// inicializada: é o overhead do protocolo por chamada, sem cold start.
// A busca em si custa ~7 ms (ver BenchmarkBuscar/cerveja); a diferença
// para esse número é JSON-RPC/stdio/cliente MCP.

func BenchmarkMCPStdioSessaoQuente(b *testing.B) {
	ctx := context.Background()
	cmd := exec.Command(binario)
	cmd.Env = benchEnv()
	client := mcp.NewClient(&mcp.Implementation{Name: "bench", Version: "0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		b.Fatalf("Connect (initialize): %v", err)
	}
	defer session.Close()

	benchCallBuscar(b, ctx, session) // aquecimento

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchCallBuscar(b, ctx, session)
	}
}
