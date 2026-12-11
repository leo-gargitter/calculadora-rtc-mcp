package contrato_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/contrato"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func exemploMap(t *testing.T, perfil string) map[string]any {
	t.Helper()
	raw, err := contrato.Exemplo(perfil)
	if err != nil {
		t.Fatalf("Exemplo(%s): %v", perfil, err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("exemplo inválido: %v", err)
	}
	return obj
}

func validarMap(t *testing.T, perfil string, obj map[string]any) contrato.ResultadoValidacao {
	t.Helper()
	raw, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	result, err := contrato.Validar(perfil, raw)
	if err != nil {
		t.Fatalf("Validar: %v", err)
	}
	return result
}

func codigos(result contrato.ResultadoValidacao) []string {
	var out []string
	for _, erro := range result.Erros {
		out = append(out, erro.Code)
	}
	return out
}

func TestSchemaEEExemploValidoPorPerfil(t *testing.T) {
	for _, perfil := range contrato.Perfis {
		t.Run(perfil, func(t *testing.T) {
			raw, err := contrato.Schema(perfil)
			if err != nil {
				t.Fatalf("Schema: %v", err)
			}
			var schema map[string]any
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatalf("schema não é JSON: %v", err)
			}
			required, _ := schema["required"].([]any)
			if len(required) == 0 {
				t.Fatalf("required vazio: %s", raw)
			}
			if _, ok := schema["properties"].(map[string]any); !ok {
				t.Fatalf("schema sem properties: %s", raw)
			}

			exemplo, err := contrato.Exemplo(perfil)
			if err != nil {
				t.Fatalf("Exemplo: %v", err)
			}
			result, err := contrato.Validar(perfil, exemplo)
			if err != nil {
				t.Fatalf("Validar exemplo: %v", err)
			}
			if !result.Valido {
				t.Fatalf("exemplo não valida: %+v", result.Erros)
			}
		})
	}
}

func TestValidarDevolveTodosOsObrigatorios(t *testing.T) {
	result, err := contrato.Validar(contrato.PerfilSimplesAssistido, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Validar: %v", err)
	}
	if result.Valido {
		t.Fatal("payload vazio deveria ser inválido")
	}
	if len(result.Erros) < 4 {
		t.Fatalf("erros = %d, quer >= 4: %+v", len(result.Erros), result.Erros)
	}
	for _, erro := range result.Erros {
		if !strings.HasPrefix(erro.Code, "LOCAL-") || erro.Pointer == "" || erro.Detail == "" {
			t.Errorf("erro fora do formato: %+v", erro)
		}
	}
}

func TestValidarDecimal13v2(t *testing.T) {
	obj := exemploMap(t, contrato.PerfilSimplesAssistido)
	item := obj["itens"].([]any)[0].(map[string]any)
	item["baseCalculo"] = "100.000"
	result := validarMap(t, contrato.PerfilSimplesAssistido, obj)
	if result.Valido || !contemCodigo(result, contrato.CodeFormato) {
		t.Fatalf("esperava LOCAL-004: %+v", result.Erros)
	}
	if result.Erros[0].Pointer != "/itens/0/baseCalculo" {
		t.Errorf("pointer = %q", result.Erros[0].Pointer)
	}
}

func TestValidarEnumsECoerencia(t *testing.T) {
	obj := exemploMap(t, contrato.PerfilSimplesAssistido)
	obj["CRT"] = "9"
	result := validarMap(t, contrato.PerfilSimplesAssistido, obj)
	if !contemCodigo(result, contrato.CodeEnum) {
		t.Fatalf("esperava LOCAL-003: %+v", result.Erros)
	}

	obj = exemploMap(t, contrato.PerfilSimplesAssistido)
	obj["CRT"] = "3"
	result = validarMap(t, contrato.PerfilSimplesAssistido, obj)
	if !contemCodigo(result, contrato.CodeIncoerencia) {
		t.Fatalf("CRT=3 sem tpRegimeIBSCBS esperava LOCAL-005: %+v", result.Erros)
	}

	obj = exemploMap(t, contrato.PerfilSimplesAssistido)
	obj["tpRegimeIBSCBS"] = "1"
	result = validarMap(t, contrato.PerfilSimplesAssistido, obj)
	if !contemCodigo(result, contrato.CodeIncoerencia) {
		t.Fatalf("tpRegimeIBSCBS=1 esperava LOCAL-005: %+v", result.Erros)
	}
}

func TestValidarItemComNCMOuNBS(t *testing.T) {
	obj := exemploMap(t, contrato.PerfilSimplesAssistido)
	item := obj["itens"].([]any)[0].(map[string]any)
	delete(item, "ncm")
	result := validarMap(t, contrato.PerfilSimplesAssistido, obj)
	if !contemCodigo(result, contrato.CodeItemSemNCMNBS) {
		t.Fatalf("esperava LOCAL-006: %+v", result.Erros)
	}

	obj = exemploMap(t, contrato.PerfilSimplesAssistido)
	item = obj["itens"].([]any)[0].(map[string]any)
	item["nbs"] = "115021000"
	result = validarMap(t, contrato.PerfilSimplesAssistido, obj)
	if !contemCodigo(result, contrato.CodeItemNCMeNBS) {
		t.Fatalf("esperava LOCAL-007: %+v", result.Erros)
	}
}

func TestValidarBaseCalculoImpostoSeletivoRegimeGeral(t *testing.T) {
	comIS := func(baseItem, baseIS, imposto float64) map[string]any {
		obj := exemploMap(t, contrato.PerfilRegimeGeral)
		item := obj["itens"].([]any)[0].(map[string]any)
		item["baseCalculo"] = baseItem
		item["impostoSeletivo"] = map[string]any{
			"cst":              "000",
			"cClassTrib":       "000001",
			"baseCalculo":      baseIS,
			"impostoInformado": imposto,
		}
		return obj
	}

	obj := comIS(165, 150, 15)
	result := validarMap(t, contrato.PerfilRegimeGeral, obj)
	if !result.Valido {
		t.Fatalf("baseCalculo 165 = 150 + 15 deveria validar: %+v", result.Erros)
	}

	obj = comIS(150, 150, 15)
	result = validarMap(t, contrato.PerfilRegimeGeral, obj)
	if result.Valido || !contemCodigo(result, contrato.CodeBaseCalculoIS) {
		t.Fatalf("esperava LOCAL-009 para baseCalculo 150 != 150 + 15: %+v", result.Erros)
	}
	erro := result.Erros[0]
	if erro.Pointer != "/itens/0/baseCalculo" {
		t.Errorf("pointer = %q, quer /itens/0/baseCalculo", erro.Pointer)
	}
	for _, trecho := range []string{"150.00", "15.00", "165.00"} {
		if !strings.Contains(erro.Detail, trecho) {
			t.Errorf("detail sem %q: %s", trecho, erro.Detail)
		}
	}
}

func TestValidarPerfilInvalido(t *testing.T) {
	_, err := contrato.Validar("nao-existe", json.RawMessage(`{}`))
	var rtcErr *rtcclient.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %T, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtcclient.CodeEntradaInvalida {
		t.Errorf("codigo = %q", rtcErr.Codigo)
	}
}

func contemCodigo(result contrato.ResultadoValidacao, code string) bool {
	for _, erro := range result.Erros {
		if erro.Code == code {
			return true
		}
	}
	return false
}
