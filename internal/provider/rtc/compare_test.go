package rtc_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	rtcprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

type compareRecorder struct {
	mu     sync.Mutex
	bodies map[string][]string
}

func newCompareRecorder() *compareRecorder {
	return &compareRecorder{bodies: map[string][]string{}}
}

func (r *compareRecorder) add(path string, body []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bodies[path] = append(r.bodies[path], string(body))
}

func (r *compareRecorder) count(path string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.bodies[path])
}

func (r *compareRecorder) last(path string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.bodies[path]
	if len(list) == 0 {
		return ""
	}
	return list[len(list)-1]
}

type compareUpstream struct {
	recorder        *compareRecorder
	regularBody     string
	simplesBody     string
	regularCode     int
	aliquotas       map[string]string
	aliquotasStatus map[string]int
}

func (u *compareUpstream) count(path string) int   { return u.recorder.count(path) }
func (u *compareUpstream) last(path string) string { return u.recorder.last(path) }

func (u *compareUpstream) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		u.recorder.add(r.URL.Path, body)
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/calculadora/observabilidade/regime-geral":
			w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
			if u.regularCode != 0 {
				w.WriteHeader(u.regularCode)
				io.WriteString(w, "erro simulado do regime regular")
				return
			}
			io.WriteString(w, u.regularBody)
		case "/calculadora/observabilidade/simples-nacional/nao-assistido":
			w.Header().Set("X-CALC-APP-VERSION", "1.0.2")
			io.WriteString(w, u.simplesBody)
		case "/calculadora/dados-abertos/aliquota-uniao",
			"/calculadora/dados-abertos/aliquota-uf",
			"/calculadora/dados-abertos/aliquota-municipio":
			w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
			if status := u.aliquotasStatus[r.URL.Path]; status != 0 {
				w.WriteHeader(status)
				io.WriteString(w, `{"detail":"Alíquota de referencia ou padrão não encontrada","status":404,"title":"Alíquota não encontrada"}`)
				return
			}
			valor := u.aliquotas[r.URL.Path]
			if valor == "" {
				valor = "8.8"
			}
			io.WriteString(w, `{"aliquotaPropria":`+valor+`,"aliquotaReferencia":`+valor+`}`)
		case "/calculadora/dados-abertos/versao", "/versao":
			w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
			io.WriteString(w, `{"versaoApp":"1.7.3","versaoDb":"V0074"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, "path não simulado: "+r.URL.Path)
		}
	}
}

func startCompareUpstreams(t *testing.T) (*compareUpstream, *compareUpstream, *rtcprovider.Provider) {
	t.Helper()
	regular := &compareUpstream{
		recorder:    newCompareRecorder(),
		regularBody: `{"total":{"tribCalc":{"IBSCBSTot":{"gCBS":{"vCBS":"22.44"},"gIBS":{"vIBS":"0.66"}},"ISTot":{"vIS":"0.00"}}}}`,
		aliquotas: map[string]string{
			"/calculadora/dados-abertos/aliquota-uniao":     "8.8",
			"/calculadora/dados-abertos/aliquota-uf":        "8.85",
			"/calculadora/dados-abertos/aliquota-municipio": "8.85",
		},
	}
	simples := &compareUpstream{
		recorder:    newCompareRecorder(),
		simplesBody: `{"total":{"vCBSSNtot":"5.97","vIBSSNtot":"0.07","totalIs":"0.00","totalTributos":"6.04"}}`,
	}

	regularServer := httptest.NewServer(regular.handler())
	t.Cleanup(regularServer.Close)
	simplesServer := httptest.NewServer(simples.handler())
	t.Cleanup(simplesServer.Close)

	p := rtcprovider.NewWithCompare(
		rtcclient.Config{BaseURL: regularServer.URL, Timeout: 2 * time.Second, CacheTTL: time.Minute, CacheMaxEntries: 50},
		rtcprovider.CompareConfig{SimplesBaseURL: simplesServer.URL, SimplesTimeout: 2 * time.Second},
		nil,
	)
	return regular, simples, p
}

func compareHandler(t *testing.T, p *rtcprovider.Provider) func(context.Context, json.RawMessage) (any, error) {
	t.Helper()
	for _, tool := range p.Tools() {
		if tool.Name == "rtc_comparar_regimes" {
			return tool.Handler
		}
	}
	t.Fatal("tool rtc_comparar_regimes ausente")
	return nil
}

func callCompare(t *testing.T, handler func(context.Context, json.RawMessage) (any, error), args string) map[string]any {
	t.Helper()
	out, err := handler(context.Background(), json.RawMessage(args))
	if err != nil {
		t.Fatalf("handler(%s): %v", args, err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("resposta não é JSON: %v (%s)", err, body)
	}
	return envelope
}

const compararServicoArgs = `{
  "baseCalculo": 250,
  "data": "2027-03-15",
  "municipio": 4314902,
  "uf": "RS",
  "natureza": "SERVICO",
  "nbs": "101061100",
  "cClassTrib": "200003",
  "aliquotasEfetivasSimples": {"anexo": "anexoIII", "pCBSSN": "2.3874", "pIBSSN": "0.0263"},
  "aliquotasNominais": {"cbs": "8.8", "ibsEstadual": "8.85", "ibsMunicipal": "8.85"}
}`

func TestCompararRegimesCompleto(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)

	out := callCompare(t, compareHandler(t, p), compararServicoArgs)

	if out["status"] != "COMPLETO" {
		t.Fatalf("status = %v, quer COMPLETO", out["status"])
	}
	regularSide, ok := out["regular"].(map[string]any)
	if !ok {
		t.Fatalf("regular ausente: %v", out["regular"])
	}
	simplesSide, ok := out["simples"].(map[string]any)
	if !ok {
		t.Fatalf("simples ausente: %v", out["simples"])
	}
	if regularSide["vCBS"] != "22.44" || regularSide["vIBS"] != "0.66" || regularSide["vIS"] != "0.00" || regularSide["total"] != "23.10" {
		t.Errorf("regular = %v", regularSide)
	}
	if simplesSide["vCBS"] != "5.97" || simplesSide["vIBS"] != "0.07" || simplesSide["vIS"] != "0.00" || simplesSide["total"] != "6.04" {
		t.Errorf("simples = %v", simplesSide)
	}
	diferenca, ok := out["diferenca"].(map[string]any)
	if !ok {
		t.Fatalf("diferenca ausente: %v", out["diferenca"])
	}
	if diferenca["vCBS"] != "16.47" || diferenca["vIBS"] != "0.59" || diferenca["total"] != "17.06" {
		t.Errorf("diferenca = %v", diferenca)
	}
	if _, ok := regularSide["procedencia"].(map[string]any); !ok {
		t.Errorf("regular sem procedencia: %v", regularSide["procedencia"])
	}
	if _, ok := simplesSide["procedencia"].(map[string]any); !ok {
		t.Errorf("simples sem procedencia: %v", simplesSide["procedencia"])
	}

	var regularPayload map[string]any
	if err := json.Unmarshal([]byte(regular.last("/calculadora/observabilidade/regime-geral")), &regularPayload); err != nil {
		t.Fatalf("payload regular inválido: %v", err)
	}
	if regularPayload["tpDoc"] != float64(91) {
		t.Errorf("regular tpDoc = %v, quer 91", regularPayload["tpDoc"])
	}
	itens, _ := regularPayload["itens"].([]any)
	if len(itens) != 1 {
		t.Fatalf("regular itens = %v", regularPayload["itens"])
	}
	item, _ := itens[0].(map[string]any)
	if item["nbs"] != "101061100" {
		t.Errorf("regular item.nbs = %v", item["nbs"])
	}
	nominais, _ := item["aliquotasNominais"].(map[string]any)
	if nominais["cbs"] != float64(8.8) || nominais["ibsEstadual"] != float64(8.85) || nominais["ibsMunicipal"] != float64(8.85) {
		t.Errorf("aliquotasNominais = %v", nominais)
	}

	var simplesPayload map[string]any
	if err := json.Unmarshal([]byte(simples.last("/calculadora/observabilidade/simples-nacional/nao-assistido")), &simplesPayload); err != nil {
		t.Fatalf("payload simples inválido: %v", err)
	}
	if simplesPayload["tpDoc"] != "91" {
		t.Errorf("simples tpDoc = %v, quer 91", simplesPayload["tpDoc"])
	}
	itensSimples, _ := simplesPayload["itens"].([]any)
	if len(itensSimples) != 1 {
		t.Fatalf("simples itens = %v", simplesPayload["itens"])
	}
	itemSimples, _ := itensSimples[0].(map[string]any)
	if itemSimples["cAtivSN"] != "09" {
		t.Errorf("simples cAtivSN = %v, quer 09", itemSimples["cAtivSN"])
	}
	if itemSimples["baseCalculo"] != "250.00" {
		t.Errorf("simples baseCalculo = %v, quer 250.00", itemSimples["baseCalculo"])
	}
	efetivas, _ := simplesPayload["aliquotasEfetivas"].(map[string]any)
	anexo, _ := efetivas["anexoIII"].(map[string]any)
	if anexo["pCBSSN"] != "2.3874" || anexo["pIBSSN"] != "0.0263" {
		t.Errorf("aliquotasEfetivas = %v", efetivas)
	}

	if regular.count("/calculadora/observabilidade/regime-geral") != 1 {
		t.Errorf("chamadas ao regular = %d", regular.count("/calculadora/observabilidade/regime-geral"))
	}
	if simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido") != 1 {
		t.Errorf("chamadas ao Simples = %d", simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido"))
	}
}

func TestCompararRegimesParcialSemAliquotasEfetivas(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)

	args := strings.Replace(compararServicoArgs, `"aliquotasEfetivasSimples": {"anexo": "anexoIII", "pCBSSN": "2.3874", "pIBSSN": "0.0263"},`, "", 1)
	out := callCompare(t, compareHandler(t, p), args)

	if out["status"] != "PARCIAL" {
		t.Fatalf("status = %v, quer PARCIAL", out["status"])
	}
	if _, ok := out["regular"].(map[string]any); !ok {
		t.Fatalf("regular ausente: %v", out["regular"])
	}
	if _, ok := out["simples"]; ok {
		t.Errorf("simples deveria estar ausente no PARCIAL: %v", out["simples"])
	}
	if _, ok := out["diferenca"]; ok {
		t.Errorf("diferenca deveria estar ausente no PARCIAL: %v", out["diferenca"])
	}
	premissas, _ := out["premissas"].([]any)
	encontrou := false
	for _, premissa := range premissas {
		if texto, ok := premissa.(string); ok && strings.Contains(texto, "aliquotasEfetivasSimples") {
			encontrou = true
		}
	}
	if !encontrou {
		t.Errorf("premissas sem explicação da falta de alíquotas: %v", premissas)
	}
	if simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido") != 0 {
		t.Errorf("Simples não deveria ser chamado no PARCIAL")
	}
	if regular.count("/calculadora/observabilidade/regime-geral") != 1 {
		t.Errorf("chamadas ao regular = %d", regular.count("/calculadora/observabilidade/regime-geral"))
	}
}

func TestCompararRegimesErroNoRegularTemProcedencia(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)
	regular.regularCode = http.StatusInternalServerError

	out, err := compareHandler(t, p)(context.Background(), json.RawMessage(compararServicoArgs))
	if err == nil {
		t.Fatalf("esperava erro, veio %v", out)
	}
	rtcErr := rtcclient.AsError(err)
	if rtcErr.Codigo != "UPSTREAM_HTTP_500" {
		t.Errorf("codigo = %q, quer UPSTREAM_HTTP_500", rtcErr.Codigo)
	}
	type procedenciado interface {
		Procedencia() rtcclient.Procedencia
	}
	pe, ok := err.(procedenciado)
	if !ok {
		t.Fatalf("erro %T não carrega procedência", err)
	}
	proc := pe.Procedencia()
	if proc.Endpoint != "/calculadora/observabilidade/regime-geral" {
		t.Errorf("procedencia.endpoint = %q", proc.Endpoint)
	}
	if proc.RequestSha256 == "" || proc.ExecutadoEm == "" {
		t.Errorf("procedencia incompleta: %+v", proc)
	}
	if simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido") != 0 {
		t.Errorf("Simples não deveria ser chamado quando o regular falha")
	}
}

func TestCompararRegimesUsaCache(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)
	handler := compareHandler(t, p)

	primeira := callCompare(t, handler, compararServicoArgs)
	segunda := callCompare(t, handler, compararServicoArgs)

	if primeira["status"] != "COMPLETO" || segunda["status"] != "COMPLETO" {
		t.Fatalf("status = %v/%v", primeira["status"], segunda["status"])
	}
	procRegular := segunda["regular"].(map[string]any)["procedencia"].(map[string]any)
	procSimples := segunda["simples"].(map[string]any)["procedencia"].(map[string]any)
	if procRegular["cache"] != true {
		t.Errorf("regular.cache = %v, quer true", procRegular["cache"])
	}
	if procSimples["cache"] != true {
		t.Errorf("simples.cache = %v, quer true", procSimples["cache"])
	}
	if regular.count("/calculadora/observabilidade/regime-geral") != 1 {
		t.Errorf("chamadas ao regular = %d, quer 1 (cache)", regular.count("/calculadora/observabilidade/regime-geral"))
	}
	if simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido") != 1 {
		t.Errorf("chamadas ao Simples = %d, quer 1 (cache)", simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido"))
	}
}

func TestCompararRegimesResolveAliquotasNominais(t *testing.T) {
	regular, _, p := startCompareUpstreams(t)

	args := strings.Replace(compararServicoArgs, `,
  "aliquotasNominais": {"cbs": "8.8", "ibsEstadual": "8.85", "ibsMunicipal": "8.85"}`, "", 1)
	out := callCompare(t, compareHandler(t, p), args)
	if out["status"] != "COMPLETO" {
		t.Fatalf("status = %v, quer COMPLETO", out["status"])
	}

	if regular.count("/calculadora/dados-abertos/aliquota-uniao") != 1 {
		t.Errorf("aliquota-uniao chamado %d vezes", regular.count("/calculadora/dados-abertos/aliquota-uniao"))
	}
	if regular.count("/calculadora/dados-abertos/aliquota-uf") != 1 {
		t.Errorf("aliquota-uf chamado %d vezes", regular.count("/calculadora/dados-abertos/aliquota-uf"))
	}
	if regular.count("/calculadora/dados-abertos/aliquota-municipio") != 1 {
		t.Errorf("aliquota-municipio chamado %d vezes", regular.count("/calculadora/dados-abertos/aliquota-municipio"))
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(regular.last("/calculadora/observabilidade/regime-geral")), &payload); err != nil {
		t.Fatal(err)
	}
	item := payload["itens"].([]any)[0].(map[string]any)
	nominais := item["aliquotasNominais"].(map[string]any)
	if nominais["cbs"] != float64(8.8) || nominais["ibsEstadual"] != float64(8.85) || nominais["ibsMunicipal"] != float64(8.85) {
		t.Errorf("aliquotasNominais = %v", nominais)
	}
}

func TestCompararRegimesBemUsaNFe(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)
	args := `{
	  "baseCalculo": 100,
	  "data": "2027-03-15",
	  "municipio": 4314902,
	  "uf": "RS",
	  "natureza": "BEM",
	  "ncm": "10063021",
	  "cClassTrib": "200003",
	  "aliquotasEfetivasSimples": {"anexo": "anexoI", "pCBSSN": "0.90", "pIBSSN": "0.10", "fatorR": false},
	  "aliquotasNominais": {"cbs": "8.8", "ibsEstadual": "8.85", "ibsMunicipal": "8.85"}
	}`
	out := callCompare(t, compareHandler(t, p), args)
	if out["status"] != "COMPLETO" {
		t.Fatalf("status = %v", out["status"])
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(simples.last("/calculadora/observabilidade/simples-nacional/nao-assistido")), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["tpDoc"] != "55" || payload["CRT"] != "1" {
		t.Errorf("payload BEM = %v", payload)
	}
	item := payload["itens"].([]any)[0].(map[string]any)
	if item["cAtivSN"] != "01" || item["ncm"] != "10063021" {
		t.Errorf("item BEM = %v", item)
	}
	efetivas := payload["aliquotasEfetivas"].(map[string]any)
	if efetivas["fatorR"] != false {
		t.Errorf("fatorR = %v", efetivas["fatorR"])
	}
	if regular.count("/calculadora/observabilidade/regime-geral") != 1 {
		t.Errorf("regular chamado %d vezes", regular.count("/calculadora/observabilidade/regime-geral"))
	}
}

func TestCompararRegimesAliquotaNaoPublicadaTemProcedencia(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)
	regular.aliquotasStatus = map[string]int{
		"/calculadora/dados-abertos/aliquota-uf": http.StatusNotFound,
	}

	args := strings.Replace(compararServicoArgs, `,
  "aliquotasNominais": {"cbs": "8.8", "ibsEstadual": "8.85", "ibsMunicipal": "8.85"}`, "", 1)
	out, err := compareHandler(t, p)(context.Background(), json.RawMessage(args))
	if err == nil {
		t.Fatalf("esperava ALIQUOTA_NAO_PUBLICADA, veio %v", out)
	}
	rtcErr := rtcclient.AsError(err)
	if rtcErr.Codigo != rtcclient.CodeAliquotaNaoPublicada {
		t.Fatalf("codigo = %q, quer %q (%v)", rtcErr.Codigo, rtcclient.CodeAliquotaNaoPublicada, err)
	}
	if !strings.Contains(rtcErr.Acao, "aliquotasNominais.ibsEstadual") {
		t.Errorf("acao sem instrução para aliquotasNominais: %q", rtcErr.Acao)
	}
	if !strings.Contains(rtcErr.Detalhe, "/dados-abertos/aliquota-uf") {
		t.Errorf("detalhe sem endpoint que respondeu 404: %q", rtcErr.Detalhe)
	}

	type procedenciado interface {
		Procedencia() rtcclient.Procedencia
	}
	var pe procedenciado
	if !errors.As(err, &pe) {
		t.Fatalf("erro %T não carrega procedência", err)
	}
	proc := pe.Procedencia()
	if proc.Endpoint != "/calculadora/dados-abertos/aliquota-uf?codigoUf=43&data=2027-03-15" {
		t.Errorf("procedencia.endpoint = %q", proc.Endpoint)
	}
	if proc.Upstream == "" || proc.RequestSha256 == "" || proc.ExecutadoEm == "" {
		t.Errorf("procedencia incompleta: %+v", proc)
	}
	if regular.count("/calculadora/observabilidade/regime-geral") != 0 {
		t.Errorf("regime regular não deveria ser chamado sem alíquotas nominais")
	}
	if simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido") != 0 {
		t.Errorf("Simples não deveria ser chamado quando falta alíquota nominal")
	}
}

func TestCompararRegimesInconsistenciaPropagaErroDoMotor(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)
	regular.regularBody = `{"objetos":[{"nObj":1,"estadoItem":"INCONSISTENCIA_ENTRADA","erros":[{"code":"REG-029","pointer":"#/itens/0/cClassTrib","detail":"Classificação Tributária não vinculada ao tipo de documento fiscal"}]}]}`

	out, err := compareHandler(t, p)(context.Background(), json.RawMessage(compararServicoArgs))
	if err == nil {
		t.Fatalf("esperava erro do motor, veio %v", out)
	}
	rtcErr := rtcclient.AsError(err)
	if rtcErr.Codigo != "REG-029" {
		t.Errorf("codigo = %q, quer REG-029", rtcErr.Codigo)
	}
	if !strings.Contains(rtcErr.Detalhe, "#/itens/0/cClassTrib") {
		t.Errorf("detalhe sem pointer do motor: %q", rtcErr.Detalhe)
	}

	type procedenciado interface {
		Procedencia() rtcclient.Procedencia
	}
	var pe procedenciado
	if !errors.As(err, &pe) {
		t.Fatalf("erro %T não carrega procedência", err)
	}
	if proc := pe.Procedencia(); proc.Endpoint != "/calculadora/observabilidade/regime-geral" {
		t.Errorf("procedencia.endpoint = %q", proc.Endpoint)
	}
	if simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido") != 0 {
		t.Errorf("Simples não deveria ser chamado quando o regular rejeita o item")
	}
}

func TestCompararRegimesInconsistenciaDoSimplesTemProcedencia(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)
	simples.simplesBody = `{"objetos":[{"nObj":1,"estadoItem":"INCONSISTENCIA_ENTRADA","erros":[{"code":"VSN-020","pointer":"#/itens/0/cClassTrib","detail":"cClassTrib obrigatório"}]}],"total":{}}`

	out, err := compareHandler(t, p)(context.Background(), json.RawMessage(compararServicoArgs))
	if err == nil {
		t.Fatalf("esperava erro do Simples, veio %v", out)
	}
	rtcErr := rtcclient.AsError(err)
	if rtcErr.Codigo != "VSN-020" {
		t.Errorf("codigo = %q, quer VSN-020", rtcErr.Codigo)
	}
	if !strings.Contains(rtcErr.Detalhe, "#/itens/0/cClassTrib") {
		t.Errorf("detalhe sem pointer do motor: %q", rtcErr.Detalhe)
	}

	type procedenciado interface {
		Procedencia() rtcclient.Procedencia
	}
	var pe procedenciado
	if !errors.As(err, &pe) {
		t.Fatalf("erro %T não carrega procedência", err)
	}
	if proc := pe.Procedencia(); proc.Endpoint != "/calculadora/observabilidade/simples-nacional/nao-assistido" {
		t.Errorf("procedencia.endpoint = %q", proc.Endpoint)
	}
	if regular.count("/calculadora/observabilidade/regime-geral") != 1 {
		t.Errorf("regime regular deveria ter sido chamado uma vez")
	}
}

func TestCompararRegimesLeTotaisPorItemSemTotal(t *testing.T) {
	regular, _, p := startCompareUpstreams(t)
	regular.regularBody = `{"objetos":[{"nObj":1,"estadoItem":"CALCULO_SIMULADO","tribCalc":{"IS":{"vIS":"0.00"},"IBSCBS":{"gIBSCBS":{"vIBS":"0.24","gCBS":{"vCBS":"22.00"}}}}}]}`

	out := callCompare(t, compareHandler(t, p), compararServicoArgs)
	if out["status"] != "COMPLETO" {
		t.Fatalf("status = %v, quer COMPLETO", out["status"])
	}
	regularSide, _ := out["regular"].(map[string]any)
	if regularSide["vCBS"] != "22.00" || regularSide["vIBS"] != "0.24" || regularSide["vIS"] != "0.00" || regularSide["total"] != "22.24" {
		t.Errorf("regular = %v", regularSide)
	}
}

func compararArgsSemClassificacao() string {
	return strings.Replace(compararServicoArgs, `  "cClassTrib": "200003",`+"\n", "", 1)
}

func fakeCatalogoClassificacaoAmbigua() *fakeCatalogo {
	fake := newFakeCatalogo()
	fake.classificacao = map[string]any{
		"itens": []any{
			map[string]any{
				"cst": "200", "cclassTrib": "200045", "descricao": "Reabilitação urbana",
				"possuiReducao": true,
				"reducoes":      []any{map[string]any{"tributo": "CBS", "sigla": "CBS", "percentual": "60.0"}},
			},
			map[string]any{
				"cst": "200", "cclassTrib": "200046", "descricao": "Operações com bens imóveis",
				"possuiReducao": true,
				"reducoes":      []any{map[string]any{"tributo": "CBS", "sigla": "CBS", "percentual": "50.0"}},
			},
		},
		"total": 2,
	}
	return fake
}

func TestCompararRegimesClassificacaoAmbiguaUsaPadrao000001(t *testing.T) {
	regular, _, p := startCompareUpstreams(t)
	p.SetProviders(fakeCatalogoClassificacaoAmbigua())

	out := callCompare(t, compareHandler(t, p), compararArgsSemClassificacao())
	if out["status"] != "COMPLETO" {
		t.Fatalf("status = %v, quer COMPLETO (resposta: %v)", out["status"], out)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(regular.last("/calculadora/observabilidade/regime-geral")), &payload); err != nil {
		t.Fatal(err)
	}
	item := payload["itens"].([]any)[0].(map[string]any)
	if item["cst"] != "000" || item["cClassTrib"] != "000001" {
		t.Errorf("classificação escolhida = cst %v / cClassTrib %v, quer 000/000001", item["cst"], item["cClassTrib"])
	}

	premissas, _ := out["premissas"].([]any)
	encontrou := false
	for _, premissa := range premissas {
		if texto, ok := premissa.(string); ok && strings.Contains(texto, "classificação padrão 000001") &&
			strings.Contains(texto, "2 candidatos") {
			encontrou = true
		}
	}
	if !encontrou {
		t.Errorf("premissas sem registro da classificação padrão: %v", premissas)
	}
}

func TestCompararRegimesClassificacaoAmbiguaComExigenciaDevolveCandidatos(t *testing.T) {
	regular, simples, p := startCompareUpstreams(t)
	p.SetProviders(fakeCatalogoClassificacaoAmbigua())

	args := strings.Replace(compararArgsSemClassificacao(), `"nbs": "101061100",`, `"nbs": "101061100", "exigirClassificacaoExplicita": true,`, 1)
	out := callCompare(t, compareHandler(t, p), args)

	if out["status"] != "AMBIGUO" {
		t.Fatalf("status = %v, quer AMBIGUO (resposta: %v)", out["status"], out)
	}
	candidatos, ok := out["candidatos"].([]any)
	if !ok || len(candidatos) != 2 {
		t.Fatalf("candidatos = %v, quer 2 classificações", out["candidatos"])
	}
	primeiro, _ := candidatos[0].(map[string]any)
	if primeiro["cst"] != "200" || primeiro["cClassTrib"] != "200045" || primeiro["descricao"] != "Reabilitação urbana" {
		t.Errorf("primeiro candidato = %v", primeiro)
	}
	if primeiro["possuiReducao"] != true {
		t.Errorf("candidato sem a redução: %v", primeiro)
	}
	if regular.count("/calculadora/observabilidade/regime-geral") != 0 {
		t.Errorf("regime regular não deveria ser chamado em AMBIGUO")
	}
	if simples.count("/calculadora/observabilidade/simples-nacional/nao-assistido") != 0 {
		t.Errorf("Simples não deveria ser chamado em AMBIGUO")
	}
}

func TestCompararRegimesClassificacaoUnicaSemReducaoEhUsada(t *testing.T) {
	regular, _, p := startCompareUpstreams(t)
	fake := newFakeCatalogo()
	fake.classificacao = map[string]any{
		"itens": []any{
			map[string]any{"cst": "200", "cclassTrib": "200045", "descricao": "Reduzida", "possuiReducao": true},
			map[string]any{"cst": "000", "cclassTrib": "000001", "descricao": "Tratamento padrão", "possuiReducao": false},
		},
		"total": 2,
	}
	p.SetProviders(fake)

	out := callCompare(t, compareHandler(t, p), compararArgsSemClassificacao())
	if out["status"] != "COMPLETO" {
		t.Fatalf("status = %v, quer COMPLETO (resposta: %v)", out["status"], out)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(regular.last("/calculadora/observabilidade/regime-geral")), &payload); err != nil {
		t.Fatal(err)
	}
	item := payload["itens"].([]any)[0].(map[string]any)
	if item["cst"] != "000" || item["cClassTrib"] != "000001" {
		t.Errorf("classificação escolhida = cst %v / cClassTrib %v, quer 000/000001", item["cst"], item["cClassTrib"])
	}
	premissas, _ := out["premissas"].([]any)
	encontrou := false
	for _, premissa := range premissas {
		if texto, ok := premissa.(string); ok && strings.Contains(texto, "único par sem redução") {
			encontrou = true
		}
	}
	if !encontrou {
		t.Errorf("premissas sem registro da escolha: %v", premissas)
	}
}

func TestCompararRegimesClassificacaoAmbiguaSemParUnicoUsaPadrao000001(t *testing.T) {
	regular, _, p := startCompareUpstreams(t)
	fake := newFakeCatalogo()
	fake.classificacao = map[string]any{
		"itens": []any{
			map[string]any{"cst": "200", "cclassTrib": "200045", "descricao": "Reduzida", "possuiReducao": true},
			map[string]any{"cst": "000", "cclassTrib": "000001", "descricao": "Genérica", "possuiReducao": false},
			map[string]any{"cst": "200", "cclassTrib": "200099", "descricao": "Outra sem redução", "possuiReducao": false},
		},
		"total": 3,
	}
	p.SetProviders(fake)

	out := callCompare(t, compareHandler(t, p), compararArgsSemClassificacao())
	if out["status"] != "COMPLETO" {
		t.Fatalf("status = %v, quer COMPLETO (resposta: %v)", out["status"], out)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(regular.last("/calculadora/observabilidade/regime-geral")), &payload); err != nil {
		t.Fatal(err)
	}
	item := payload["itens"].([]any)[0].(map[string]any)
	if item["cst"] != "000" || item["cClassTrib"] != "000001" {
		t.Errorf("classificação escolhida = cst %v / cClassTrib %v, quer 000/000001", item["cst"], item["cClassTrib"])
	}
	premissas, _ := out["premissas"].([]any)
	encontrou := false
	for _, premissa := range premissas {
		if texto, ok := premissa.(string); ok && strings.Contains(texto, "classificação padrão 000001") &&
			strings.Contains(texto, "3 candidatos") {
			encontrou = true
		}
	}
	if !encontrou {
		t.Errorf("premissas sem registro da escolha: %v", premissas)
	}
}
