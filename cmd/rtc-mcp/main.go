package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/doctor"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/mcpserver"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	rtcprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc"
	simplesprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if len(os.Args) > 1 && os.Args[1] == "doctor" {
		os.Exit(runDoctor(logger))
	}

	flags := flag.NewFlagSet("rtc-mcp", flag.ExitOnError)
	httpAddr := flags.String("http", "", "sobe o servidor em streamable HTTP neste endereço (ex.: :8089); vazio usa stdio")
	flags.Parse(os.Args[1:])

	registry, _ := buildRegistry(logger)
	server := mcpserver.New(registry, logger)

	if *httpAddr != "" {
		handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
			return server
		}, nil)
		httpServer := &http.Server{
			Addr:              *httpAddr,
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
		}
		logger.Info("rtc-mcp em streamable HTTP", "addr", *httpAddr, "provedores", providerSummary(registry))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("servidor HTTP encerrado", "erro", err)
			os.Exit(1)
		}
		return
	}

	logger.Info("rtc-mcp em stdio", "provedores", providerSummary(registry))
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

	registry := provider.NewRegistry(rtcProv, simplesProv)
	rtcProv.SetProviders(registry.Providers)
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

func runDoctor(logger *slog.Logger) int {
	registry, _ := buildRegistry(logger)

	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()

	relatorio := doctor.Executar(ctx, registry.Providers(), currentDir())

	fmt.Println("rtc-mcp doctor")
	for _, p := range relatorio.Providers {
		status := "INDISPONIVEL"
		if p.Usable {
			status = "OK"
		}
		fmt.Printf("\n[%s] %s — %s\n", status, p.ID, p.Title)
		fmt.Printf("        base URL: %s\n", p.BaseURL)
		for _, item := range p.Checks {
			itemStatus := "OK"
			if !item.OK {
				itemStatus = "FALTA"
			}
			fmt.Printf("        [%s] %s: %s\n", itemStatus, item.Nome, item.Detalhe)
			if item.Faltando != "" {
				fmt.Printf("                faltando: %s\n", item.Faltando)
			}
		}
	}

	for _, item := range relatorio.Ambiente {
		status := "OK"
		if !item.OK {
			status = "FALTA"
		}
		fmt.Printf("\n[%s] ambiente/%s: %s\n", status, item.Nome, item.Detalhe)
		if item.Faltando != "" {
			fmt.Printf("        faltando: %s\n", item.Faltando)
		}
	}

	if relatorio.OK {
		fmt.Println("\ntudo pronto: pelo menos um provedor está utilizável.")
		return 0
	}
	logger.Warn("nenhum provedor utilizável")
	fmt.Println("\nnenhum provedor está utilizável; resolva as pendências acima.")
	return 1
}

func currentDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return dir
}
