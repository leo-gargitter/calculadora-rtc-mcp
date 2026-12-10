package doctor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// Item é uma verificação individual do diagnóstico.
type Item struct {
	Nome     string `json:"nome"`
	OK       bool   `json:"ok"`
	Detalhe  string `json:"detalhe"`
	Faltando string `json:"faltando,omitempty"`
}

// Relatorio é o resultado completo do rtc-mcp doctor.
type Relatorio struct {
	OK     bool   `json:"ok"`
	Engine string `json:"engine,omitempty"`
	Itens  []Item `json:"itens"`
}

var javaVersionRE = regexp.MustCompile(`version "([^"]+)"`)

// Executar verifica Java, banco Flyway e upstream respondendo em RTC_API_URL.
func Executar(ctx context.Context, client *rtc.Client, dir string) Relatorio {
	relatorio := Relatorio{}
	relatorio.Itens = append(relatorio.Itens, verificarJava(ctx))
	relatorio.Itens = append(relatorio.Itens, verificarBanco(dir))

	upstream, engine := verificarUpstream(ctx, client)
	relatorio.Itens = append(relatorio.Itens, upstream)

	relatorio.Engine = engine
	relatorio.OK = true
	for _, item := range relatorio.Itens {
		if !item.OK {
			relatorio.OK = false
		}
	}
	return relatorio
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

func verificarUpstream(ctx context.Context, client *rtc.Client) (Item, string) {
	item := Item{Nome: "upstream"}

	result, err := client.GetJSON(ctx, "/calculadora/dados-abertos/versao")
	if err != nil {
		item.Detalhe = fmt.Sprintf("%s não respondeu: %v", client.BaseURL(), err)
		item.Faltando = "suba a Calculadora oficial e aponte RTC_API_URL para a base da API (default http://127.0.0.1:8080/api)"
		return item, ""
	}

	appVersion, dbVersion := result.AppVersion, result.DBVersion
	if appVersion == "" || dbVersion == "" {
		var versao struct {
			VersaoApp string `json:"versaoApp"`
			VersaoDb  string `json:"versaoDb"`
		}
		if json.Unmarshal(result.Body, &versao) == nil {
			if appVersion == "" {
				appVersion = versao.VersaoApp
			}
			if dbVersion == "" {
				dbVersion = versao.VersaoDb
			}
		}
	}

	engine := rtc.EngineLabel(appVersion)
	item.OK = true
	if dbVersion != "" {
		item.Detalhe = fmt.Sprintf("%s respondeu (%s, db %s)", client.BaseURL(), engine, dbVersion)
	} else {
		item.Detalhe = fmt.Sprintf("%s respondeu (%s)", client.BaseURL(), engine)
	}
	return item, engine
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
