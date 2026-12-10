// Package contrato deriva o schema compacto dos perfis de operação a partir
// dos OpenAPI oficiais versionados em docs/upstream e faz a pré-validação local.
package contrato

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

//go:embed schemas/openapi-regime-regular-1.7.3.json schemas/openapi-simples-nacional.json
var arquivos embed.FS

// Perfis aceitos por rtc_schema_operacao e rtc_validar_operacao.
const (
	PerfilRegimeGeral         = "regime-geral"
	PerfilSimplesAssistido    = "simples-assistido"
	PerfilSimplesNaoAssistido = "simples-nao-assistido"
	PerfilNFSe                = "nfse"
)

// Perfis lista os perfis na ordem da SPEC 0003.
var Perfis = []string{
	PerfilRegimeGeral,
	PerfilSimplesAssistido,
	PerfilSimplesNaoAssistido,
	PerfilNFSe,
}

type openAPI struct {
	Components struct {
		Schemas map[string]any `json:"schemas"`
	} `json:"components"`
}

type perfilDef struct {
	documento string
	root      string
	required  []string
	enums     map[string][]string
}

var perfis = map[string]perfilDef{
	PerfilRegimeGeral: {
		documento: "schemas/openapi-regime-regular-1.7.3.json",
		root:      "OperacaoInput",
		required:  []string{"id", "versao", "municipio", "itens"},
	},
	PerfilSimplesAssistido: {
		documento: "schemas/openapi-simples-nacional.json",
		root:      "OperacaoSimplesInput",
		required:  []string{"id", "versao", "data", "tpDoc", "CRT", "itens"},
		enums: map[string][]string{
			"tpDoc":          {"55", "65"},
			"CRT":            {"1", "2", "3", "4"},
			"tpRegimeIBSCBS": {"1", "2"},
		},
	},
	PerfilSimplesNaoAssistido: {
		documento: "schemas/openapi-simples-nacional.json",
		root:      "OperacaoSimplesNaoAssistidaInput",
		required:  []string{"id", "versao", "data", "tpDoc", "CRT", "aliquotasEfetivas", "itens"},
		enums: map[string][]string{
			"tpDoc":          {"55", "65", "57", "67", "63", "93", "62", "91"},
			"CRT":            {"1", "2", "3", "4"},
			"tpRegimeIBSCBS": {"1", "2"},
			"opSimpNac":      {"1", "2", "3", "4"},
			"regApIBSCBSSN":  {"1", "2", "3"},
			"regApTribSN":    {"1", "2", "3"},
		},
	},
	PerfilNFSe: {
		documento: "schemas/openapi-simples-nacional.json",
		root:      "OperacaoSimplesNaoAssistidaInput",
		required:  []string{"id", "versao", "data", "tpDoc", "opSimpNac", "itens"},
		enums: map[string][]string{
			"tpDoc":         {"91"},
			"opSimpNac":     {"1", "2", "3", "4"},
			"regApIBSCBSSN": {"1", "2", "3"},
			"regApTribSN":   {"1", "2", "3"},
		},
	},
}

var (
	docsOnce sync.Once
	docs     map[string]map[string]any
	docsErr  error
)

func carregarDocs() {
	docs = map[string]map[string]any{}
	for _, nome := range []string{"schemas/openapi-regime-regular-1.7.3.json", "schemas/openapi-simples-nacional.json"} {
		raw, err := arquivos.ReadFile(nome)
		if err != nil {
			docsErr = err
			return
		}
		var doc openAPI
		if err := json.Unmarshal(raw, &doc); err != nil {
			docsErr = err
			return
		}
		docs[nome] = doc.Components.Schemas
	}
}

// Schema devolve o JSON Schema compacto do perfil.
func Schema(perfil string) (json.RawMessage, error) {
	def, ok := perfis[perfil]
	if !ok {
		return nil, perfilInvalido(perfil)
	}
	docsOnce.Do(carregarDocs)
	if docsErr != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"não foi possível ler o contrato embarcado: "+docsErr.Error(),
			"Reconstrua o binário a partir do repositório.",
		)
	}
	schemas := docs[def.documento]
	root, err := resolverNode(schemas[def.root], schemas, map[string]bool{}, 0)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"contrato embarcado inválido: "+err.Error(),
			"Reconstrua o binário a partir do repositório.",
		)
	}
	rootMap, ok := root.(map[string]any)
	if !ok {
		return nil, rtcclient.NewError(rtcclient.CodeEntradaInvalida, "schema raiz do perfil não é objeto", "Verifique docs/upstream.")
	}

	// Perfis do Simples têm o mesmo schema raiz; nfse é o modo NFS-e do mesmo
	// contrato (tpDoc 91), então o exemplo e os enums são especializados aqui.
	rootMap["required"] = toAnySlice(def.required)
	if props, ok := rootMap["properties"].(map[string]any); ok {
		for nome, valores := range def.enums {
			if p, ok := props[nome].(map[string]any); ok {
				p["enum"] = toAnySlice(valores)
			}
		}
		aplicarFormatoItens(props)
	}

	out, err := json.Marshal(rootMap)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func aplicarFormatoItens(props map[string]any) {
	itens, ok := props["itens"].(map[string]any)
	if !ok {
		return
	}
	items, ok := itens["items"].(map[string]any)
	if !ok {
		return
	}
	itemProps, ok := items["properties"].(map[string]any)
	if !ok {
		return
	}
	padrao13v2 := `^\d{1,13}(\.\d{1,2})?$`
	for _, nome := range []string{"baseCalculo", "valorImpostoSeletivo"} {
		if p, ok := itemProps[nome].(map[string]any); ok {
			if tipoContem(p["type"], "string") {
				p["pattern"] = padrao13v2
			}
		}
	}
}

func tipoContem(tipo any, alvo string) bool {
	switch v := tipo.(type) {
	case string:
		return v == alvo
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == alvo {
				return true
			}
		}
	}
	return false
}

// Exemplo devolve um exemplo mínimo que passa em Validar para o perfil.
func Exemplo(perfil string) (json.RawMessage, error) {
	exemplos := map[string]map[string]any{
		PerfilRegimeGeral: {
			"id":            "exemplo",
			"versao":        "1.0.0",
			"dhFatoGerador": "2027-03-15T10:00:00-03:00",
			"municipio":     4314902,
			"uf":            "RS",
			"tpDoc":         55,
			"itens": []any{
				map[string]any{
					"numero":      1,
					"ncm":         "22030000",
					"cst":         "000",
					"cClassTrib":  "000001",
					"baseCalculo": 100.0,
					"quantidade":  1,
					"unidade":     "UN",
					"aliquotasNominais": map[string]any{
						"cbs":          8.8,
						"ibsEstadual":  8.85,
						"ibsMunicipal": 8.85,
					},
				},
			},
		},
		PerfilSimplesAssistido: {
			"id":     "exemplo",
			"versao": "2.0.0",
			"data":   "2027-03-15",
			"tpDoc":  "55",
			"CRT":    "1",
			"itens": []any{
				map[string]any{
					"numero":               1,
					"cAtivSN":              "01",
					"cClassTrib":           "000001",
					"ncm":                  "22030000",
					"baseCalculo":          "100.00",
					"valorImpostoSeletivo": "0.00",
					"pIBSSN":               "1.25",
					"pCBSSN":               "2.75",
				},
			},
		},
		PerfilSimplesNaoAssistido: {
			"id":     "exemplo",
			"versao": "3.0.0",
			"data":   "2027-03-15",
			"tpDoc":  "55",
			"CRT":    "1",
			"aliquotasEfetivas": map[string]any{
				"anexoI": map[string]any{
					"pCBSSN": "1.1612",
					"pIBSSN": "0.0129",
				},
			},
			"itens": []any{
				map[string]any{
					"numero":               1,
					"cAtivSN":              "01",
					"cClassTrib":           "000001",
					"ncm":                  "22030000",
					"baseCalculo":          "100.00",
					"valorImpostoSeletivo": "0.00",
				},
			},
		},
		PerfilNFSe: {
			"id":        "exemplo",
			"versao":    "3.0.0",
			"data":      "2027-03-15",
			"tpDoc":     "91",
			"opSimpNac": "1",
			"itens": []any{
				map[string]any{
					"numero":      1,
					"cAtivSN":     "07",
					"cClassTrib":  "000001",
					"nbs":         "115021000",
					"baseCalculo": "100.00",
					"tribISSQN":   "1",
					"tpRetISSQN":  "1",
				},
			},
		},
	}
	exemplo, ok := exemplos[perfil]
	if !ok {
		return nil, perfilInvalido(perfil)
	}
	return json.Marshal(exemplo)
}

func resolverNode(node any, schemas map[string]any, visitados map[string]bool, profundidade int) (any, error) {
	if profundidade > 24 {
		return nil, fmt.Errorf("referências profundas demais")
	}
	switch v := node.(type) {
	case map[string]any:
		if ref, ok := v["$ref"].(string); ok {
			nome := ref[strings.LastIndex(ref, "/")+1:]
			if visitados[nome] {
				return map[string]any{"type": "object"}, nil
			}
			alvo, ok := schemas[nome]
			if !ok {
				return nil, fmt.Errorf("referência não encontrada: %s", ref)
			}
			visitados[nome] = true
			resolvido, err := resolverNode(alvo, schemas, visitados, profundidade+1)
			delete(visitados, nome)
			if err != nil {
				return nil, err
			}
			base, _ := resolvido.(map[string]any)
			for k, valor := range v {
				if k == "$ref" || k == "description" || k == "example" || k == "deprecated" {
					continue
				}
				if k == "type" && valor == "null" {
					continue
				}
				base[k] = resolverSimples(valor, schemas, visitados, profundidade+1)
			}
			return base, nil
		}
		out := make(map[string]any, len(v))
		for k, valor := range v {
			switch k {
			case "description", "example", "deprecated", "title":
				continue
			}
			out[k] = resolverSimples(valor, schemas, visitados, profundidade+1)
		}
		return out, nil
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			resolvido, err := resolverNode(item, schemas, visitados, profundidade+1)
			if err != nil {
				return nil, err
			}
			out[i] = resolvido
		}
		return out, nil
	default:
		return v, nil
	}
}

func resolverSimples(node any, schemas map[string]any, visitados map[string]bool, profundidade int) any {
	resolvido, err := resolverNode(node, schemas, visitados, profundidade)
	if err != nil {
		return node
	}
	return resolvido
}

func toAnySlice(valores []string) []any {
	out := make([]any, len(valores))
	for i, v := range valores {
		out[i] = v
	}
	return out
}

func perfilInvalido(perfil string) *rtcclient.Error {
	return rtcclient.NewError(
		rtcclient.CodeEntradaInvalida,
		"perfil inválido: "+perfil,
		"Use um destes perfis: "+strings.Join(Perfis, ", ")+".",
	)
}
