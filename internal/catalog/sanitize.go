package catalog

import (
	"html"
	"regexp"
	"strings"
)

var tagHTML = regexp.MustCompile(`<[^>]*>`)

// sanitizarTexto remove tags HTML, decodifica entidades e normaliza os espaços
// das descrições oficiais. O texto é apenas apresentação; nenhum valor
// tributário passa por aqui.
func sanitizarTexto(s string) string {
	if s == "" {
		return s
	}
	s = tagHTML.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

func sanitizarValor(v any) any {
	switch valor := v.(type) {
	case string:
		return sanitizarTexto(valor)
	case []any:
		for i := range valor {
			valor[i] = sanitizarValor(valor[i])
		}
		return valor
	case map[string]any:
		return sanitizarExtras(valor)
	default:
		return v
	}
}

func sanitizarExtras(extras map[string]any) map[string]any {
	for chave, valor := range extras {
		extras[chave] = sanitizarValor(valor)
	}
	return extras
}
