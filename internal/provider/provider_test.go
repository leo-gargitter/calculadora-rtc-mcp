package provider_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeProvider struct {
	tools      []provider.Tool
	configured bool
	missing    []string
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{configured: true, tools: []provider.Tool{{
		Name:        "fake_echo",
		Description: "Endpoint oficial: POST /fake/echo de um provedor de teste.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"valor":{"type":"string"}},"additionalProperties":false}`),
		Handler: func(_ context.Context, args json.RawMessage) (any, error) {
			return map[string]any{"ok": true, "recebido": json.RawMessage(args)}, nil
		},
	}}}
}

func (f *fakeProvider) ID() string             { return "fake" }
func (f *fakeProvider) Title() string          { return "Provedor falso" }
func (f *fakeProvider) BaseURL() string        { return "http://127.0.0.1:1/fake" }
func (f *fakeProvider) Configured() bool       { return f.configured }
func (f *fakeProvider) Tools() []provider.Tool { return f.tools }
func (f *fakeProvider) MissingEnv() []string   { return f.missing }

func connect(t *testing.T, registry *provider.Registry) (*mcp.ClientSession, func()) {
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
	return clientSession, func() {
		clientSession.Close()
		serverSession.Close()
	}
}

func TestProvedorExtensivelEntraNoCatalogoEResponde(t *testing.T) {
	session, cleanup := connect(t, provider.NewRegistry(newFakeProvider()))
	defer cleanup()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	encontrado := false
	for _, tool := range tools.Tools {
		if tool.Name == "fake_echo" {
			encontrado = true
		}
	}
	if !encontrado {
		t.Fatal("fake_echo não apareceu em tools/list")
	}

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "fake_echo",
		Arguments: map[string]any{"valor": "x"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if result.IsError {
		t.Fatalf("fake_echo respondeu erro: %v", result.Content)
	}
	text := result.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"valor":"x"`) {
		t.Fatalf("resposta inesperada do fake_echo: %s", text)
	}
}

func TestProvedorForaDoRegistryDesaparece(t *testing.T) {
	session, cleanup := connect(t, provider.NewRegistry())
	defer cleanup()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "fake_echo" {
			t.Fatal("fake_echo não deveria existir sem registro")
		}
	}
}

func TestProvedorNaoConfiguradoRespondeCodigoEstavel(t *testing.T) {
	p := newFakeProvider()
	p.configured = false
	p.missing = []string{"FAKE_API_URL"}

	session, cleanup := connect(t, provider.NewRegistry(p))
	defer cleanup()

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "fake_echo",
		Arguments: map[string]any{"valor": "x"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !result.IsError {
		t.Fatal("esperava isError=true")
	}
	text := result.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "UPSTREAM_NAO_CONFIGURADO") || !strings.Contains(text, "FAKE_API_URL") {
		t.Fatalf("erro inesperado: %s", text)
	}
}

type fakeCloser struct {
	*fakeProvider
	closed bool
	err    error
}

func (f *fakeCloser) Close() error {
	f.closed = true
	return f.err
}

func TestRegistryCloseLiberaProvedoresQueImplementamCloser(t *testing.T) {
	falha := errors.New("falha ao fechar")
	fechadoComErro := &fakeCloser{fakeProvider: newFakeProvider(), err: falha}
	fechado := &fakeCloser{fakeProvider: newFakeProvider()}
	registry := provider.NewRegistry(newFakeProvider(), fechadoComErro, fechado)

	if err := registry.Close(); !errors.Is(err, falha) {
		t.Fatalf("Close = %v, quer agregar %v", err, falha)
	}
	if !fechadoComErro.closed || !fechado.closed {
		t.Fatalf("Close não fechou todos: comErro=%v semErro=%v", fechadoComErro.closed, fechado.closed)
	}
}
