package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	catalogoprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo"
	rtcprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc"
	simplesprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version é sobrescrita no build de release por -ldflags "-X main.version=<tag>".
var version = "dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, logger))
}

// newHTTPServer monta o http.Server do transporte streamable HTTP.
func newHTTPServer(addr string, server *mcp.Server) *http.Server {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
}

// listenHTTP abre o listener do transporte streamable HTTP. Com addr
// 127.0.0.1:0 o sistema escolhe uma porta efêmera, devolvida em
// listener.Addr(). Um endereço inválido vira erro claro (nunca panic).
func listenHTTP(addr string, server *mcp.Server) (*http.Server, net.Listener, error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("endereço HTTP inválido %q: %w (use --http 127.0.0.1:8089 ou --http :8089)", addr, err)
	}
	return newHTTPServer(addr, server), listener, nil
}

// serveHTTP sobe o transporte streamable HTTP e bloqueia até o encerramento.
func serveHTTP(addr string, server *mcp.Server, logger *slog.Logger, providers string) error {
	httpServer, listener, err := listenHTTP(addr, server)
	if err != nil {
		return err
	}
	logger.Info("rtc-mcp em streamable HTTP", "addr", listener.Addr().String(), "addrConfigurado", addr, "versao", version, "provedores", providers)
	if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func buildRegistry(logger *slog.Logger) (*provider.Registry, *rtcprovider.Provider) {
	return buildRegistryComAPIURL(logger, "")
}

// buildRegistryComAPIURL é buildRegistry com override opcional de upstream
// para uma única chamada CLI (--api-url de `call`): quando informado, vale
// para os dois provedores HTTP (rtc_* e simples_*), porque uma chamada
// `call` usa um só provedor; sem a flag, valem as variáveis de ambiente.
func buildRegistryComAPIURL(logger *slog.Logger, apiURL string) (*provider.Registry, *rtcprovider.Provider) {
	rtcCfg := rtc.ConfigFromEnv()
	simplesCfg := simplesprovider.ConfigFromEnv()
	if apiURL = strings.TrimRight(strings.TrimSpace(apiURL), "/"); apiURL != "" {
		rtcCfg.BaseURL = apiURL
		simplesCfg.BaseURL = apiURL
	}

	rtcProv := rtcprovider.NewWithCompare(rtcCfg, rtcprovider.CompareConfig{
		SimplesBaseURL: simplesCfg.BaseURL,
		SimplesTimeout: simplesCfg.Timeout,
	}, logger)

	simplesProv := simplesprovider.New(simplesCfg, logger)
	catalogoProv := catalogoprovider.New(catalog.ConfigFromEnv(), logger)

	registry := provider.NewRegistry(rtcProv, simplesProv, catalogoProv)
	return registry, rtcProv
}

func providerSummary(registry *provider.Registry) string {
	resumo := ""
	for _, p := range registry.Providers() {
		if resumo != "" {
			resumo += ", "
		}
		resumo += p.ID() + "=" + p.BaseURL()
	}
	return resumo
}

func currentDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return dir
}
