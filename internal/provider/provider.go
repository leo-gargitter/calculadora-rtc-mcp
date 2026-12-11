// Package provider define o contrato de um provedor de APIs oficiais da
// Receita Federal e o registry que compõe o catálogo do servidor MCP.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// Tool é uma tool MCP exposta por um provedor. O nome deve ser prefixado pelo
// ID do provedor para evitar colisão no catálogo.
type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	Handler     func(ctx context.Context, args json.RawMessage) (any, error)
}

// Provider descreve uma API oficial agregada ao servidor. Provedores não
// configurados continuam no catálogo: as tools respondem
// UPSTREAM_NAO_CONFIGURADO.
type Provider interface {
	ID() string
	Title() string
	BaseURL() string
	Configured() bool
	Tools() []Tool
}

// MissingEnv é implementado opcionalmente por provedores que sabem quais
// variáveis de ambiente faltam quando Configured() é false.
type MissingEnv interface {
	MissingEnv() []string
}

// ProviderLookupSetter é implementado opcionalmente por provedores que
// precisam enxergar os demais provedores do registry (por exemplo, a tool
// composta que consulta as tools de catálogo).
type ProviderLookupSetter interface {
	SetProviderLookup(func() []Provider)
}

// Closer é implementado opcionalmente por provedores que seguram recursos
// externos (por exemplo, a conexão SQLite do catálogo local).
type Closer interface {
	Close() error
}

// Registry mantém os provedores em ordem determinística e monta o catálogo.
type Registry struct {
	providers []Provider
}

// NewRegistry cria um registry com os provedores na ordem informada.
func NewRegistry(providers ...Provider) *Registry {
	registry := &Registry{}
	for _, p := range providers {
		registry.Register(p)
	}
	return registry
}

// Register adiciona um provedor ao catálogo. Provedores nulos são ignorados.
func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	r.providers = append(r.providers, p)
	if setter, ok := p.(ProviderLookupSetter); ok {
		setter.SetProviderLookup(func() []Provider { return r.Providers() })
	}
}

// Providers devolve os provedores em ordem determinística (por ID).
func (r *Registry) Providers() []Provider {
	if r == nil {
		return nil
	}
	providers := make([]Provider, len(r.providers))
	copy(providers, r.providers)
	sort.SliceStable(providers, func(i, j int) bool {
		return providers[i].ID() < providers[j].ID()
	})
	return providers
}

// Tools monta o catálogo completo, provedor a provedor, em ordem determinística.
func (r *Registry) Tools() []Tool {
	if r == nil {
		return nil
	}
	var tools []Tool
	for _, p := range r.Providers() {
		tools = append(tools, p.Tools()...)
	}
	return tools
}

// Close libera os recursos dos provedores que implementam Closer. É
// idempotente quando os provedores também são; erros são agregados para que um
// provedor não impeça o fechamento dos demais.
func (r *Registry) Close() error {
	if r == nil {
		return nil
	}
	var errs []error
	for _, p := range r.Providers() {
		if closer, ok := p.(Closer); ok {
			if err := closer.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// FindTool localiza a tool e o provedor que a declara.
func (r *Registry) FindTool(name string) (Provider, Tool, bool) {
	for _, p := range r.Providers() {
		for _, tool := range p.Tools() {
			if tool.Name == name {
				return p, tool, true
			}
		}
	}
	return nil, Tool{}, false
}

// MissingEnvNames devolve as variáveis que faltam para configurar o provedor.
func MissingEnvNames(p Provider) []string {
	if missing, ok := p.(MissingEnv); ok {
		if envs := missing.MissingEnv(); len(envs) > 0 {
			return envs
		}
	}
	return []string{"(variável de ambiente do provedor " + p.ID() + ")"}
}

// DescriptionPrefix ajuda provedores a manterem a citação do endpoint oficial.
func DescriptionPrefix(endpoint string) string {
	return "Endpoint oficial: " + strings.TrimSpace(endpoint)
}
