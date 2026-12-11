package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var binario string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "rtc-mcp-build-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "MkdirTemp: %v\n", err)
		os.Exit(1)
	}
	binario = filepath.Join(dir, "rtc-mcp")
	if runtime.GOOS == "windows" {
		binario += ".exe"
	}

	build := exec.Command("go", "build", "-o", binario, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n", err)
		os.RemoveAll(dir)
		os.Exit(1)
	}

	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestHandshakeStdio(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cmd := exec.Command(binario)
	cmd.Env = append(os.Environ(), "RTC_API_URL=http://127.0.0.1:1", "SIMPLES_API_URL=http://127.0.0.1:1")

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer session.Close()

	init := session.InitializeResult()
	if init == nil {
		t.Fatal("initialize sem resultado")
	}
	if init.ServerInfo == nil || init.ServerInfo.Name != "rtc-mcp" {
		t.Fatalf("serverInfo = %+v", init.ServerInfo)
	}
	if init.Capabilities == nil || init.Capabilities.Tools == nil {
		t.Fatal("capabilities.tools ausente")
	}

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools.Tools) != 31 {
		t.Fatalf("tools = %d, quer 31", len(tools.Tools))
	}
	for _, nome := range []string{
		"rtc_buscar",
		"rtc_classificar_operacao",
		"rtc_aliquotas",
		"rtc_schema_operacao",
		"rtc_validar_operacao",
	} {
		encontrada := false
		for _, tool := range tools.Tools {
			if tool.Name == nome {
				encontrada = true
			}
		}
		if !encontrada {
			t.Errorf("tool %s ausente", nome)
		}
	}
}

func TestStdoutLimpo(t *testing.T) {
	cmd := exec.Command(binario)
	cmd.Env = append(os.Environ(), "RTC_API_URL=http://127.0.0.1:1", "SIMPLES_API_URL=http://127.0.0.1:1")
	cmd.Stdin = bytes.NewReader(nil)

	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &bytes.Buffer{}

	if err := cmd.Run(); err != nil {
		t.Fatalf("processo: %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q (%d bytes), quer vazio", stdout.String(), stdout.Len())
	}
}
