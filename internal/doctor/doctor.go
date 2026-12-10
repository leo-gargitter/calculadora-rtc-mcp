package doctor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
)

// Item é uma verificação individual do diagnóstico.
type Item struct {
	Nome     string `json:"nome"`
	OK       bool   `json:"ok"`
	Detalhe  string `json:"detalhe"`
	Faltando string `json:"faltando,omitempty"`
}

// ProviderReport é o bloco de diagnóstico de um provedor.
type ProviderReport struct {
	ID         string           `json:"id"`
	Title      string           `json:"titulo"`
	BaseURL    string           `json:"baseUrl"`
	Configured bool             `json:"configurado"`
	Usable     bool             `json:"utilizavel"`
	Checks     []provider.Check `json:"checks"`
}

// Relatorio é o resultado completo do rtc-mcp doctor.
type Relatorio struct {
	OK        bool             `json:"ok"`
	Engine    string           `json:"engine,omitempty"`
	Providers []ProviderReport `json:"provedores"`
	Ambiente  []Item           `json:"ambiente,omitempty"`
}

var javaVersionRE = regexp.MustCompile(`version "([^"]+)"`)
var engineRE = regexp.MustCompile(`(calculadora-rtc(?:-simples-nacional)? [^),]+)`)

// Executar verifica o ambiente e cada provedor registrado. O relatório é
// considerado OK quando pelo menos um provedor está utilizável.
func Executar(ctx context.Context, providers []provider.Provider, dir string) Relatorio {
	relatorio := Relatorio{
		Ambiente: []Item{verificarJava(ctx)},
	}

	for _, p := range providers {
		report := ProviderReport{
			ID:         p.ID(),
			Title:      p.Title(),
			BaseURL:    p.BaseURL(),
			Configured: p.Configured(),
		}

		if !p.Configured() {
			report.Checks = []provider.Check{{
				Nome:     "configuracao",
				Detalhe:  "provedor não configurado",
				Faltando: "defina " + strings.Join(provider.MissingEnvNames(p), ", "),
			}}
		} else {
			report.Checks = p.Check(ctx)
			report.Usable = provedorUtilizavel(report.Checks)
		}

		if relatorio.Engine == "" {
			if engine := extrairEngine(report.Checks); engine != "" {
				relatorio.Engine = engine
			}
		}
		relatorio.Providers = append(relatorio.Providers, report)
		if report.Usable {
			relatorio.OK = true
		}
	}

	return relatorio
}

func provedorUtilizavel(checks []provider.Check) bool {
	temUpstream := false
	utilizavel := true
	for _, check := range checks {
		if check.Nome == "upstream" {
			temUpstream = true
			utilizavel = utilizavel && check.OK
		}
	}
	if temUpstream {
		return utilizavel
	}
	for _, check := range checks {
		if !check.OK {
			return false
		}
	}
	return true
}

func extrairEngine(checks []provider.Check) string {
	for _, check := range checks {
		if match := engineRE.FindStringSubmatch(check.Detalhe); len(match) == 2 {
			return match[1]
		}
	}
	return ""
}

func verificarJava(ctx context.Context) Item {
	item := Item{Nome: "java"}

	path, err := exec.LookPath("java")
	if err != nil {
		item.Detalhe = "não encontrado no PATH"
		item.Faltando = "instale o Java 25 (ex.: Eclipse Temurin) e garanta que 'java' esteja no PATH"
		return item
	}

	out, err := exec.CommandContext(ctx, path, "-version").CombinedOutput()
	if err != nil {
		item.Detalhe = fmt.Sprintf("encontrado em %s, mas 'java -version' falhou: %v", path, err)
		item.Faltando = "reinstale o Java 25 e confira o PATH"
		return item
	}

	version := parseJavaVersion(string(out))
	if version == "" {
		item.Detalhe = fmt.Sprintf("encontrado em %s; versão não reconhecida", path)
		item.Faltando = "use Java 25, exigido pela Calculadora oficial"
		return item
	}

	if majorVersion(version) < 25 {
		item.Detalhe = fmt.Sprintf("versão %s (< 25) em %s", version, path)
		item.Faltando = "instale o Java 25, exigido pela Calculadora oficial"
		return item
	}

	item.OK = true
	item.Detalhe = fmt.Sprintf("versão %s em %s", version, path)
	return item
}

func verificarBanco(dir string) Item {
	item := Item{Nome: "banco"}
	path := filepath.Join(dir, "calculadora", "db", "calculadora-pro.db")

	info, err := os.Stat(path)
	if err != nil {
		item.Detalhe = fmt.Sprintf("%s não encontrado", path)
		item.Faltando = "na raiz da Calculadora oficial, rode ./mvnw flyway:migrate -Dflyway.configFiles=./flyway/flyway-pro.conf"
		return item
	}
	if info.IsDir() {
		item.Detalhe = fmt.Sprintf("%s é um diretório, não o banco", path)
		item.Faltando = "regenere o banco com ./mvnw flyway:migrate -Dflyway.configFiles=./flyway/flyway-pro.conf"
		return item
	}

	item.OK = true
	item.Detalhe = fmt.Sprintf("%s (%d bytes)", path, info.Size())
	return item
}

func parseJavaVersion(output string) string {
	if match := javaVersionRE.FindStringSubmatch(output); len(match) == 2 {
		return match[1]
	}
	return ""
}

func majorVersion(version string) int {
	parts := strings.Split(version, ".")
	if len(parts) == 0 {
		return 0
	}
	major := parts[0]
	if major == "1" && len(parts) > 1 {
		major = parts[1]
	}
	for i, ch := range major {
		if ch < '0' || ch > '9' {
			major = major[:i]
			break
		}
	}
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n
}
