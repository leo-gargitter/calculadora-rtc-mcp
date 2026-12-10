package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver"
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

	flags := flag.NewFlagSet("rtc-mcp", flag.ExitOnError)
	httpAddr := flags.String("http", "", "sobe o servidor em streamable HTTP neste endereço (ex.: :8089); vazio usa stdio")
	flags.Parse(os.Args[1:])

	registry, _ := buildRegistry(logger)
	server := mcpserver.New(registry, logger, version)

	if *httpAddr != "" {
		handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
			return server
		}, nil)
		httpServer := &http.Server{
			Addr:              *httpAddr,
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
		}
		logger.Info("rtc-mcp em streamable HTTP", "addr", *httpAddr, "versao", version, "provedores", providerSummary(registry))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("servidor HTTP encerrado", "erro", err)
			os.Exit(1)
		}
		return
	}

	logger.Info("rtc-mcp em stdio", "versao", version, "provedores", providerSummary(registry))
	transport := &mcp.IOTransport{
		Reader: &gracefulEOFReader{reader: os.Stdin, grace: 250 * time.Millisecond},
		Writer: os.Stdout,
	}
	if err := server.Run(context.Background(), transport); err != nil {
		logger.Error("servidor stdio encerrado", "erro", err)
		os.Exit(1)
	}
}

func buildRegistry(logger *slog.Logger) (*provider.Registry, *rtcprovider.Provider) {
	rtcProv := rtcprovider.New(rtc.ConfigFromEnv(), logger)
	simplesProv := simplesprovider.New(simplesprovider.ConfigFromEnv(), logger)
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
