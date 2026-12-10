package rtc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Result é a resposta bruta do upstream acompanhada dos metadados usados na
// procedência. Body nunca é reinterpretado nem tipado: strings de valor
// continuam strings.
type Result struct {
	Body          []byte
	ContentType   string
	AppVersion    string
	DBVersion     string
	Endpoint      string
	RequestSha256 string
	ExecutadoEm   time.Time
	Duracao       time.Duration
	Cache         bool
}

// Procedencia é o envelope de auditoria anexado a toda resposta de cálculo.
type Procedencia struct {
	Engine        string `json:"engine"`
	Upstream      string `json:"upstream"`
	Endpoint      string `json:"endpoint"`
	RequestSha256 string `json:"requestSha256"`
	ExecutadoEm   string `json:"executadoEm"`
	DuracaoMs     int64  `json:"duracaoMs"`
	Cache         bool   `json:"cache"`
}

// EngineLabel monta o rótulo da versão do motor oficial.
func EngineLabel(appVersion string) string {
	if appVersion == "" {
		return "calculadora-rtc (versão desconhecida)"
	}
	return "calculadora-rtc " + appVersion
}

// Provenance devolve os metadados de auditoria da resposta.
func (r *Result) Provenance(upstream string) Procedencia {
	return r.ProvenanceWithEngine(upstream, EngineLabel(r.AppVersion))
}

// ProvenanceWithEngine devolve a procedência usando o rótulo de motor do
// provedor (ex.: "calculadora-rtc-simples-nacional 1.0.2").
func (r *Result) ProvenanceWithEngine(upstream, engine string) Procedencia {
	if engine == "" {
		engine = EngineLabel(r.AppVersion)
	}
	return Procedencia{
		Engine:        engine,
		Upstream:      upstream,
		Endpoint:      r.Endpoint,
		RequestSha256: r.RequestSha256,
		ExecutadoEm:   r.ExecutadoEm.UTC().Format(time.RFC3339),
		DuracaoMs:     r.Duracao.Milliseconds(),
		Cache:         r.Cache,
	}
}

type cacheEntry struct {
	result  Result
	expires time.Time
}

// Client fala HTTP com a API oficial e mantém o cache em memória dos dados
// abertos.
type Client struct {
	baseURL  string
	http     *http.Client
	cacheTTL time.Duration
	now      func() time.Time

	// versionEndpoint aponta para o endpoint de versão do motor. Cada
	// calculadora publica o mesmo JSON em caminho diferente.
	versionEndpoint string

	mu         sync.Mutex
	cache      map[string]cacheEntry
	version    engineVersion
	versionExp time.Time
}

// engineVersion é a versão do motor e da base, lida do próprio upstream quando
// a resposta não traz os cabeçalhos X-CALC-*.
type engineVersion struct {
	App  string
	DB   string
	when time.Time
}

// NewClient cria o cliente com o http.Client padrão.
func NewClient(cfg Config) *Client {
	return NewClientWithHTTP(cfg, &http.Client{Timeout: cfg.Timeout})
}

// NewClientWithHTTP permite injetar um http.Client (usado nos testes).
func NewClientWithHTTP(cfg Config, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: cfg.Timeout}
	}
	if httpClient.Timeout == 0 {
		httpClient.Timeout = cfg.Timeout
	}
	return &Client{
		baseURL:         strings.TrimRight(cfg.BaseURL, "/"),
		http:            httpClient,
		cacheTTL:        cfg.CacheTTL,
		now:             time.Now,
		versionEndpoint: "/calculadora/dados-abertos/versao",
		cache:           make(map[string]cacheEntry),
	}
}

// BaseURL devolve a base configurada da API oficial.
func (c *Client) BaseURL() string { return c.baseURL }

// CloseIdleConnections libera conexões ociosas do transporte HTTP.
func (c *Client) CloseIdleConnections() { c.http.CloseIdleConnections() }

// PostJSON envia um payload JSON literal e exige resposta JSON válida.
func (c *Client) PostJSON(ctx context.Context, endpoint string, payload json.RawMessage) (*Result, error) {
	if len(bytes.TrimSpace(payload)) == 0 {
		return nil, NewError(CodeEntradaInvalida, "payload obrigatório", "Envie a operação no campo 'payload' como objeto JSON.")
	}
	if !json.Valid(payload) {
		return nil, NewError(CodeEntradaInvalida, "payload não é JSON válido", "Envie a operação no campo 'payload' como objeto JSON.")
	}
	return c.do(ctx, http.MethodPost, endpoint, payload, "application/json", "application/json", true)
}

// GetJSON executa um GET e exige resposta JSON válida.
func (c *Client) GetJSON(ctx context.Context, endpoint string) (*Result, error) {
	return c.do(ctx, http.MethodGet, endpoint, nil, "", "application/json", true)
}

// GetCachedJSON executa um GET de dados abertos usando o cache em memória.
func (c *Client) GetCachedJSON(ctx context.Context, endpoint string) (*Result, error) {
	key := "GET " + endpoint
	now := c.now()

	if c.cacheTTL > 0 {
		c.mu.Lock()
		if entry, ok := c.cache[key]; ok {
			if now.Before(entry.expires) {
				cached := entry.result
				cached.Cache = true
				cached.ExecutadoEm = now
				cached.Duracao = 0
				c.mu.Unlock()
				return &cached, nil
			}
			delete(c.cache, key)
		}
		c.mu.Unlock()
	}

	result, err := c.do(ctx, http.MethodGet, endpoint, nil, "", "application/json", true)
	if err != nil {
		return nil, err
	}

	if c.cacheTTL > 0 {
		c.mu.Lock()
		c.cache[key] = cacheEntry{result: *result, expires: now.Add(c.cacheTTL)}
		c.mu.Unlock()
	}

	return result, nil
}

// PostRaw envia um corpo cru (por exemplo XML) e devolve a resposta crua.
func (c *Client) PostRaw(ctx context.Context, endpoint string, body []byte, contentType, accept string) (*Result, error) {
	return c.do(ctx, http.MethodPost, endpoint, body, contentType, accept, accept == "application/json")
}

func (c *Client) do(ctx context.Context, method, endpoint string, body []byte, contentType, accept string, expectJSON bool) (*Result, error) {
	fullURL, err := c.resolve(endpoint)
	if err != nil {
		return nil, NewError(CodeEntradaInvalida, err.Error(), "Confira RTC_API_URL e o endpoint informado.")
	}

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
	if err != nil {
		return nil, NewError(CodeEntradaInvalida, err.Error(), "Confira o endpoint informado.")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}

	started := c.now()
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, classifyTransportError(err)
	}
	defer resp.Body.Close()

	respBody, readErr := io.ReadAll(resp.Body)
	duration := c.now().Sub(started)
	if readErr != nil {
		return nil, classifyTransportError(readErr)
	}

	result := &Result{
		Body:          respBody,
		ContentType:   resp.Header.Get("Content-Type"),
		AppVersion:    resp.Header.Get("X-CALC-APP-VERSION"),
		DBVersion:     resp.Header.Get("X-CALC-DB-VERSION"),
		Endpoint:      endpoint,
		RequestSha256: requestHash(method, fullURL, body),
		ExecutadoEm:   started,
		Duracao:       duration,
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, upstreamHTTPError(resp.StatusCode, httpDetail(resp.StatusCode, respBody))
	}

	// Nem todo endpoint publica os cabeçalhos de versão (o de validação de XML,
	// por exemplo, não publica). Nesse caso a versão vem do endpoint de versão
	// do motor, com cache — a procedência não pode ficar órfã.
	if result.AppVersion == "" {
		app, db := c.engineVersion(ctx)
		result.AppVersion = app
		if result.DBVersion == "" {
			result.DBVersion = db
		}
	}
	if expectJSON && !json.Valid(respBody) {
		return nil, NewError(
			CodeUpstreamUnavailable,
			"resposta do upstream não é JSON válido",
			"Verifique a versão e o contrato da Calculadora oficial (docs/upstream).",
		)
	}

	return result, nil
}

// SetVersionEndpoint troca o caminho do endpoint de versão do motor.
func (c *Client) SetVersionEndpoint(endpoint string) {
	if endpoint != "" {
		c.versionEndpoint = endpoint
	}
}

// engineVersion devolve a versão do motor e da base, em cache por 10 minutos.
// Falha silenciosa: sem versão, a procedência sai como "desconhecida" em vez de
// derrubar a chamada.
func (c *Client) engineVersion(ctx context.Context) (string, string) {
	c.mu.Lock()
	if !c.version.when.IsZero() && c.now().Before(c.versionExp) {
		app, db := c.version.App, c.version.DB
		c.mu.Unlock()
		return app, db
	}
	c.mu.Unlock()

	full := c.baseURL + "/" + strings.TrimLeft(c.versionEndpoint, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", ""
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		return "", ""
	}
	var payload struct {
		VersaoApp string `json:"versaoApp"`
		VersaoDB  string `json:"versaoDb"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", ""
	}
	ttl := c.cacheTTL
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	c.mu.Lock()
	c.version = engineVersion{App: payload.VersaoApp, DB: payload.VersaoDB, when: c.now()}
	c.versionExp = c.now().Add(ttl)
	c.mu.Unlock()
	return payload.VersaoApp, payload.VersaoDB
}

func (c *Client) resolve(endpoint string) (string, error) {
	if strings.TrimSpace(endpoint) == "" {
		return "", fmt.Errorf("endpoint vazio")
	}
	full := c.baseURL + "/" + strings.TrimLeft(endpoint, "/")
	parsed, err := url.Parse(full)
	if err != nil {
		return "", fmt.Errorf("URL do upstream inválida: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("URL do upstream inválida: %q", full)
	}
	return parsed.String(), nil
}

func requestHash(method, fullURL string, body []byte) string {
	sum := sha256.New()
	if body != nil {
		sum.Write(body)
	} else {
		sum.Write([]byte(method))
		sum.Write([]byte(" "))
		sum.Write([]byte(fullURL))
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func httpDetail(status int, body []byte) string {
	detail := strings.TrimSpace(string(body))
	if detail == "" {
		return fmt.Sprintf("upstream respondeu HTTP %d", status)
	}
	const max = 500
	if len(detail) > max {
		detail = detail[:max] + "..."
	}
	return fmt.Sprintf("upstream respondeu HTTP %d: %s", status, detail)
}
