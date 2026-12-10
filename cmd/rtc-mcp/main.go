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

	cfg := rtc.ConfigFromEnv()
	client := rtc.NewClient(cfg)
	server := mcpserver.New(client, logger)

	if *httpAddr != "" {
		handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
			return server
		}, nil)
		httpServer := &http.Server{
			Addr:              *httpAddr,
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
		}
		logger.Info("rtc-mcp em streamable HTTP", "addr", *httpAddr, "upstream", cfg.BaseURL)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("servidor HTTP encerrado", "erro", err)
			os.Exit(1)
		}
		return
	}

	logger.Info("rtc-mcp em stdio", "upstream", cfg.BaseURL)
	transport := &mcp.IOTransport{
		Reader: &gracefulEOFReader{reader: os.Stdin, grace: 250 * time.Millisecond},
		Writer: os.Stdout,
	}
	if err := server.Run(context.Background(), transport); err != nil {
		logger.Error("servidor stdio encerrado", "erro", err)
		os.Exit(1)
	}
}

func runDoctor(logger *slog.Logger) int {
	cfg := rtc.ConfigFromEnv()
	client := rtc.NewClient(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout+5*time.Second)
	defer cancel()

	relatorio := doctor.Executar(ctx, client, currentDir())

	fmt.Println("rtc-mcp doctor")
	fmt.Printf("upstream: %s\n\n", cfg.BaseURL)
	for _, item := range relatorio.Itens {
		status := "OK"
		if !item.OK {
			status = "FALTA"
		}
		fmt.Printf("[%s] %s: %s\n", status, item.Nome, item.Detalhe)
		if item.Faltando != "" {
			fmt.Printf("        faltando: %s\n", item.Faltando)
		}
	}

	if relatorio.OK {
		fmt.Println("\ntudo pronto para calcular.")
		return 0
	}
	logger.Warn("doctor encontrou pendências")
	fmt.Println("\nresolva as pendências acima antes de calcular.")
	return 1
}

func currentDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return dir
}
