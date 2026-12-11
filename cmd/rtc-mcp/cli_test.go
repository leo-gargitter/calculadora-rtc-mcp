package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// execRunCLI roda o dispatch em processo, com logger descartado para o
// stderr dos buffers conter só as mensagens da CLI sob teste.
func execRunCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return execRunCLIStdin(t, "", args...)
}

func execRunCLIStdin(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	code = run(args, io.NopCloser(strings.NewReader(stdin)), &outBuf, &errBuf, logger)
	return code, outBuf.String(), errBuf.String()
}

// semCatalogoLocal aponta RTC_DB_PATH para um arquivo inexistente: as tools
// de catálogo que não precisam do banco (schema/validação) seguem testáveis
// e as listagens não dependem de extração do banco embutido.
func semCatalogoLocal(t *testing.T) {
	t.Helper()
	t.Setenv("RTC_DB_PATH", filepath.Join(t.TempDir(), "ausente.db"))
	t.Setenv("RTC_API_URL", "http://127.0.0.1:1")
	t.Setenv("SIMPLES_API_URL", "http://127.0.0.1:1")
}

func parseErroEnvelope(t *testing.T, stdout string) map[string]any {
	t.Helper()
	var envelope struct {
		Erro struct {
			Codigo   string `json:"codigo"`
			Detalhe  string `json:"detalhe"`
			Acao     string `json:"acao"`
			Sugestao string `json:"sugestao"`
		} `json:"erro"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("stdout não é envelope de erro JSON: %v\nstdout:\n%s", err, stdout)
	}
	if envelope.Erro.Codigo == "" {
		t.Fatalf("envelope sem erro.codigo:\n%s", stdout)
	}
	return map[string]any{
		"codigo":   envelope.Erro.Codigo,
		"detalhe":  envelope.Erro.Detalhe,
		"acao":     envelope.Erro.Acao,
		"sugestao": envelope.Erro.Sugestao,
	}
}

func linhaCom(t *testing.T, texto, trecho string) string {
	t.Helper()
	for _, linha := range strings.Split(texto, "\n") {
		if strings.Contains(linha, trecho) {
			return linha
		}
	}
	t.Fatalf("nenhuma linha contém %q:\n%s", trecho, texto)
	return ""
}

func TestCLIHelpEVersion(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}} {
		code, stdout, _ := execRunCLI(t, args...)
		if code != 0 {
			t.Errorf("%v: exit = %d, quer 0", args, code)
		}
		for _, trecho := range []string{"rtc-mcp tools", "call <tool>", "serve", "--version", "--api-url", "--http"} {
			if !strings.Contains(stdout, trecho) {
				t.Errorf("%v: ajuda sem %q:\n%s", args, trecho, stdout)
			}
		}
	}

	querVersao := fmt.Sprintf("rtc-mcp %s\n", version)
	for _, args := range [][]string{{"-v"}, {"--version"}, {"version"}, {"serve", "--version"}, {"tools", "-v"}} {
		code, stdout, _ := execRunCLI(t, args...)
		if code != 0 || stdout != querVersao {
			t.Errorf("%v: exit=%d stdout=%q, quer 0 e %q", args, code, stdout, querVersao)
		}
	}

	for descricao, args := range map[string][]string{
		"tools -h":    {"tools", "-h"},
		"call --help": {"call", "--help"},
		"serve -h":    {"serve", "-h"},
	} {
		code, stdout, _ := execRunCLI(t, args...)
		if code != 0 {
			t.Errorf("%s: exit = %d, quer 0", descricao, code)
		}
		if !strings.Contains(stdout, "Uso: rtc-mcp") {
			t.Errorf("%s: stdout sem uso:\n%s", descricao, stdout)
		}
	}
}

func TestCLIToolsTabela(t *testing.T) {
	semCatalogoLocal(t)

	code, stdout, _ := execRunCLI(t, "tools")
	if code != 0 {
		t.Fatalf("tools: exit = %d, quer 0", code)
	}
	if !strings.Contains(stdout, "OBRIGATÓRIOS") {
		t.Errorf("tabela sem coluna de obrigatórios:\n%s", stdout)
	}
	for _, nome := range expectedToolNames {
		if !strings.Contains(stdout, nome) {
			t.Errorf("tabela sem a tool %s", nome)
		}
	}
	if linha := linhaCom(t, stdout, "rtc_buscar"); !strings.Contains(linha, "dominio, termo") {
		t.Errorf("linha rtc_buscar = %q, quer obrigatórios dominio, termo", linha)
	}
	if linha := linhaCom(t, stdout, "rtc_classificar_operacao"); !strings.Contains(linha, "ncm|nbs") {
		t.Errorf("linha rtc_classificar_operacao = %q, quer ncm|nbs", linha)
	}
	if linha := linhaCom(t, stdout, "simples_versao"); !strings.Contains(linha, "—") {
		t.Errorf("linha simples_versao = %q, quer travessão para sem obrigatórios", linha)
	}
}

func TestCLIToolsJSON(t *testing.T) {
	semCatalogoLocal(t)

	code, stdout, stderr := execRunCLI(t, "tools", "--json")
	if code != 0 {
		t.Fatalf("tools --json: exit = %d (stderr=%q)", code, stderr)
	}
	var infos []toolInfo
	if err := json.Unmarshal([]byte(stdout), &infos); err != nil {
		t.Fatalf("tools --json não emitiu array JSON: %v\nstdout:\n%s", err, stdout)
	}
	if len(infos) != len(expectedToolNames) {
		t.Fatalf("tools --json = %d itens, quer %d", len(infos), len(expectedToolNames))
	}
	for i := 1; i < len(infos); i++ {
		if infos[i-1].Name >= infos[i].Name {
			t.Errorf("tools --json fora de ordem alfabética: %s antes de %s", infos[i-1].Name, infos[i].Name)
		}
	}

	porNome := map[string]toolInfo{}
	for _, info := range infos {
		porNome[info.Name] = info
		if !json.Valid(info.InputSchema) {
			t.Errorf("%s: inputSchema inválido: %s", info.Name, info.InputSchema)
		}
		if info.Description == "" {
			t.Errorf("%s: description vazia", info.Name)
		}
		if info.Required == nil {
			t.Errorf("%s: required nil (quer [] em JSON)", info.Name)
		}
	}

	buscar := porNome["rtc_buscar"]
	if buscar.Provider != "catalogo" || strings.Join(buscar.Required, ",") != "dominio,termo" {
		t.Errorf("rtc_buscar = %+v, quer provider catalogo e required dominio,termo", buscar)
	}
	calcular := porNome["rtc_calcular"]
	if calcular.Description != "Calcula CBS, IBS e Imposto Seletivo no regime geral (tudo-ou-nada)" {
		t.Errorf("rtc_calcular description curta = %q", calcular.Description)
	}
	if strings.Join(calcular.Required, ",") != "payload" {
		t.Errorf("rtc_calcular required = %v, quer [payload]", calcular.Required)
	}
	classificar := porNome["rtc_classificar_operacao"]
	if len(classificar.Required) != 0 || len(classificar.RequiredAnyOf) != 2 ||
		classificar.RequiredAnyOf[0][0] != "ncm" || classificar.RequiredAnyOf[1][0] != "nbs" {
		t.Errorf("rtc_classificar_operacao = %+v, quer requiredAnyOf [[ncm][nbs]]", classificar)
	}
	if versao := porNome["simples_versao"]; len(versao.Required) != 0 {
		t.Errorf("simples_versao required = %v, quer vazio", versao.Required)
	}
}

func TestCLICallCatalogoSemRede(t *testing.T) {
	semCatalogoLocal(t)

	code, stdout, _ := execRunCLI(t, "call", "rtc_schema_operacao", "--json", `{"perfil":"regime-geral"}`)
	if code != 0 {
		t.Fatalf("call rtc_schema_operacao: exit = %d, stdout:\n%s", code, stdout)
	}
	var resposta struct {
		Perfil      string         `json:"perfil"`
		Schema      map[string]any `json:"schema"`
		Procedencia struct {
			Fonte string `json:"fonte"`
		} `json:"procedencia"`
	}
	if err := json.Unmarshal([]byte(stdout), &resposta); err != nil {
		t.Fatalf("resposta não é JSON: %v\n%s", err, stdout)
	}
	if resposta.Perfil != "regime-geral" || resposta.Schema == nil || resposta.Procedencia.Fonte != "catalogo-local" {
		t.Errorf("resposta = %+v, quer perfil regime-geral com schema e procedencia catalogo-local", resposta)
	}

	// Flags antes do nome da tool também são aceitas.
	code, stdout, _ = execRunCLI(t, "call", "--json", `{"perfil":"nfse"}`, "rtc_schema_operacao")
	if code != 0 || !strings.Contains(stdout, `"perfil":"nfse"`) {
		t.Errorf("call com flag antes da tool: exit=%d stdout=%s", code, stdout)
	}

	// rtc_validar_operacao é local: payload vazio volta valido=false com
	// erros, mas a chamada em si é sucesso (exit 0).
	code, stdout, _ = execRunCLI(t, "call", "rtc_validar_operacao", "--json", `{"perfil":"regime-geral","payload":{}}`)
	if code != 0 {
		t.Fatalf("call rtc_validar_operacao: exit = %d, stdout:\n%s", code, stdout)
	}
	var validacao struct {
		Valido bool `json:"valido"`
		Erros  []struct {
			Code string `json:"code"`
		} `json:"erros"`
	}
	if err := json.Unmarshal([]byte(stdout), &validacao); err != nil {
		t.Fatalf("validação não é JSON: %v\n%s", err, stdout)
	}
	if validacao.Valido || len(validacao.Erros) == 0 {
		t.Errorf("validação payload vazio = %+v, quer valido=false com erros", validacao)
	}
}

func TestCLICallBuscarEmbutido(t *testing.T) {
	// Banco embutido extraído para um cache temporário: nenhum RTC_DB_PATH
	// do ambiente vaza para o teste e nenhuma rede é usada.
	t.Setenv("RTC_DB_PATH", "")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	code, stdout, _ := execRunCLI(t, "call", "rtc_buscar", "--json", `{"dominio":"ncm","termo":"2203","limite":2}`)
	if code != 0 {
		t.Fatalf("call rtc_buscar: exit = %d, stdout:\n%s", code, stdout)
	}
	var resposta struct {
		Dominio string `json:"dominio"`
		Total   int    `json:"total"`
		Itens   []struct {
			Codigo string `json:"codigo"`
		} `json:"itens"`
		Procedencia struct {
			Origem    string `json:"origem"`
			DBVersion string `json:"dbVersion"`
		} `json:"procedencia"`
	}
	if err := json.Unmarshal([]byte(stdout), &resposta); err != nil {
		t.Fatalf("resposta não é JSON: %v\n%s", err, stdout)
	}
	if resposta.Dominio != "ncm" || resposta.Total < 1 || len(resposta.Itens) == 0 || resposta.Itens[0].Codigo != "22030000" {
		t.Errorf("resposta = %+v, quer NCM 22030000 no banco embutido", resposta)
	}
	if resposta.Procedencia.Origem != "embutido" || resposta.Procedencia.DBVersion == "" {
		t.Errorf("procedencia = %+v, quer origem embutido com dbVersion", resposta.Procedencia)
	}
}

func TestCLICallErroDaToolEnvelopeExit1(t *testing.T) {
	semCatalogoLocal(t)

	// rtc_explicar_erro sem codigo falha na validação local, antes de
	// qualquer HTTP: envelope ENTRADA_INVALIDA no stdout, exit 1.
	code, stdout, _ := execRunCLI(t, "call", "rtc_explicar_erro", "--json", `{}`)
	if code != 1 {
		t.Fatalf("exit = %d, quer 1 (stdout:\n%s)", code, stdout)
	}
	erro := parseErroEnvelope(t, stdout)
	if erro["codigo"] != "ENTRADA_INVALIDA" || !strings.Contains(erro["detalhe"].(string), "codigo") {
		t.Errorf("envelope = %v, quer ENTRADA_INVALIDA sobre codigo", erro)
	}
}

func TestCLICallErrosDeUso(t *testing.T) {
	semCatalogoLocal(t)

	casos := []struct {
		nome    string
		args    []string
		detalhe string
	}{
		{"sem tool", []string{"call"}, "nome da tool"},
		{"sem json", []string{"call", "rtc_buscar"}, "--json"},
		{"json invalido", []string{"call", "rtc_buscar", "--json", "not-json"}, "JSON"},
		{"json nao objeto", []string{"call", "rtc_buscar", "--json", "[1,2]"}, "JSON"},
		{"argumento extra", []string{"call", "rtc_buscar", "--json", "{}", "extra"}, "inesperado"},
		{"api-url invalida", []string{"call", "rtc_buscar", "--json", "{}", "--api-url", "://sem-esquema"}, "URL"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			code, stdout, _ := execRunCLI(t, caso.args...)
			if code != 1 {
				t.Fatalf("exit = %d, quer 1 (stdout:\n%s)", code, stdout)
			}
			erro := parseErroEnvelope(t, stdout)
			if erro["codigo"] != "ENTRADA_INVALIDA" {
				t.Errorf("codigo = %v, quer ENTRADA_INVALIDA", erro["codigo"])
			}
			if !strings.Contains(erro["detalhe"].(string), caso.detalhe) {
				t.Errorf("detalhe = %q, quer conter %q", erro["detalhe"], caso.detalhe)
			}
		})
	}

	code, stdout, stderr := execRunCLI(t, "call", "rtc_buscar", "--json", "{}", "--bogus")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "flag desconhecida") {
		t.Errorf("flag desconhecida: exit=%d stdout=%q stderr=%q, quer exit 1, stdout vazio, erro em stderr", code, stdout, stderr)
	}
}

func TestCLICallToolInexistenteSugereParecidas(t *testing.T) {
	semCatalogoLocal(t)

	code, stdout, _ := execRunCLI(t, "call", "rtc_calc", "--json", `{}`)
	if code != 1 {
		t.Fatalf("exit = %d, quer 1", code)
	}
	erro := parseErroEnvelope(t, stdout)
	if erro["codigo"] != "ENTRADA_INVALIDA" {
		t.Errorf("codigo = %v, quer ENTRADA_INVALIDA", erro["codigo"])
	}
	texto := erro["detalhe"].(string) + " " + erro["sugestao"].(string) + " " + erro["acao"].(string)
	if !strings.Contains(texto, "rtc_calcular") {
		t.Errorf("envelope sem sugestão de rtc_calcular: %v", erro)
	}
	if !strings.Contains(texto, "rtc-mcp tools") {
		t.Errorf("envelope sem ponteiro para rtc-mcp tools: %v", erro)
	}

	code, stdout, _ = execRunCLI(t, "call", "buscar", "--json", `{}`)
	if code != 1 {
		t.Fatalf("exit = %d, quer 1", code)
	}
	erro = parseErroEnvelope(t, stdout)
	if texto := erro["detalhe"].(string) + erro["sugestao"].(string); !strings.Contains(texto, "rtc_buscar") {
		t.Errorf("buscar sem sugestão de rtc_buscar: %v", erro)
	}
}

func TestCLIComandoDesconhecido(t *testing.T) {
	code, stdout, stderr := execRunCLI(t, "tool")
	if code != 1 {
		t.Fatalf("exit = %d, quer 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, quer vazio (erro vai para stderr)", stdout)
	}
	if !strings.Contains(stderr, `comando desconhecido "tool"`) || !strings.Contains(stderr, "tools") {
		t.Errorf("stderr sem erro claro com sugestão:\n%s", stderr)
	}
	if !strings.Contains(stderr, "Subcomandos:") {
		t.Errorf("stderr sem uso:\n%s", stderr)
	}
}

func TestCLICallAPIURLComUpstreamFake(t *testing.T) {
	upstream := upstreamFakeHTTP()
	defer upstream.Close()

	// RTC_API_URL aponta para um endereço morto de propósito: só o
	// --api-url pode fazer a chamada passar.
	semCatalogoLocal(t)

	code, stdout, _ := execRunCLI(t, "call", "rtc_calcular",
		"--json", `{"payload":{"id":"x","valor":"1200.00"}}`,
		"--api-url", upstream.URL)
	if code != 0 {
		t.Fatalf("call com --api-url: exit = %d, stdout:\n%s", code, stdout)
	}
	if !strings.Contains(stdout, `"vBC":"1200.00"`) {
		t.Errorf("stdout não preservou o valor string do upstream:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"/calculadora/regime-geral"`) {
		t.Errorf("stdout sem procedencia.endpoint do upstream:\n%s", stdout)
	}
}

func TestCLICallJSONViaArquivoEStdin(t *testing.T) {
	semCatalogoLocal(t)

	arquivo := filepath.Join(t.TempDir(), "args.json")
	if err := os.WriteFile(arquivo, []byte(`{"perfil":"regime-geral"}`), 0o600); err != nil {
		t.Fatalf("escrever args: %v", err)
	}
	code, stdout, _ := execRunCLI(t, "call", "rtc_schema_operacao", "--json", "@"+arquivo)
	if code != 0 || !strings.Contains(stdout, `"perfil":"regime-geral"`) {
		t.Errorf("@arquivo: exit=%d stdout=%s", code, stdout)
	}

	code, stdout, stderr := execRunCLI(t, "call", "rtc_schema_operacao", "--json", "@"+arquivo+"-ausente")
	if code != 1 {
		t.Errorf("@arquivo ausente: exit=%d, quer 1 (stderr=%q)", code, stderr)
	}
	parseErroEnvelope(t, stdout)

	code, stdout, _ = execRunCLIStdin(t, `{"perfil":"nfse"}`, "call", "rtc_schema_operacao", "--json", "-")
	if code != 0 || !strings.Contains(stdout, `"perfil":"nfse"`) {
		t.Errorf("stdin: exit=%d stdout=%s", code, stdout)
	}
}

func TestCLIBinario(t *testing.T) {
	env := append(os.Environ(),
		"RTC_DB_PATH="+filepath.Join(t.TempDir(), "ausente.db"),
		"RTC_API_URL=http://127.0.0.1:1",
		"SIMPLES_API_URL=http://127.0.0.1:1",
	)

	// tools --json pelo binário: saída parseável, sem chatter no stdout.
	cmd := exec.Command(binario, "tools", "--json")
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("binário tools --json: %v", err)
	}
	var infos []toolInfo
	if err := json.Unmarshal(out, &infos); err != nil || len(infos) != len(expectedToolNames) {
		t.Fatalf("tools --json pelo binário: err=%v itens=%d", err, len(infos))
	}

	// call com sucesso pelo binário.
	cmd = exec.Command(binario, "call", "rtc_schema_operacao", "--json", `{"perfil":"regime-geral"}`)
	cmd.Env = env
	out, err = cmd.Output()
	if err != nil {
		t.Fatalf("binário call: %v", err)
	}
	if !strings.Contains(string(out), `"perfil":"regime-geral"`) {
		t.Errorf("call pelo binário sem perfil:\n%s", out)
	}

	// call com erro da tool: exit 1, envelope no stdout.
	cmd = exec.Command(binario, "call", "rtc_explicar_erro", "--json", `{}`)
	cmd.Env = env
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	err = cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("call com erro: err=%v, quer exit 1", err)
	}
	if erro := parseErroEnvelope(t, stdoutBuf.String()); erro["codigo"] != "ENTRADA_INVALIDA" {
		t.Errorf("envelope pelo binário = %v, quer ENTRADA_INVALIDA", erro)
	}

	// --version pelo binário.
	cmd = exec.Command(binario, "--version")
	cmd.Env = env
	out, err = cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != fmt.Sprintf("rtc-mcp %s", version) {
		t.Errorf("--version pelo binário: err=%v out=%q", err, out)
	}

	// serve explícito com stdin vazio: sai 0 e stdout limpo (protocolo).
	cmd = exec.Command(binario, "serve")
	cmd.Env = env
	cmd.Stdin = bytes.NewReader(nil)
	stdoutBuf.Reset()
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &bytes.Buffer{}
	if err := cmd.Run(); err != nil {
		t.Fatalf("binário serve: %v", err)
	}
	if stdoutBuf.Len() != 0 {
		t.Errorf("serve stdout = %q, quer vazio", stdoutBuf.String())
	}
}

func TestSimilarNamesEShortDescription(t *testing.T) {
	nomes := append([]string{}, expectedToolNames...)
	if sug := similarNames("rtc_calc", nomes, 3); len(sug) == 0 || sug[0] != "rtc_calcular" {
		t.Errorf("similarNames(rtc_calc) = %v, quer rtc_calcular primeiro", sug)
	}
	if sug := similarNames("zzzzqq", nomes, 3); len(sug) != 0 {
		t.Errorf("similarNames(zzzzqq) = %v, quer vazio", sug)
	}
	if got := shortDescription("Calcula X. Endpoint oficial: POST /foo."); got != "Calcula X" {
		t.Errorf("shortDescription = %q, quer primeira frase", got)
	}
	if got := shortDescription("Frase única."); got != "Frase única" {
		t.Errorf("shortDescription frase única = %q", got)
	}
}
