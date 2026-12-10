package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseJavaVersion(t *testing.T) {
	casos := []struct {
		saida string
		quer  string
	}{
		{"openjdk version \"25.0.1\" 2025-10-21", "25.0.1"},
		{"java version \"1.8.0_402\"", "1.8.0_402"},
		{"sem versao", ""},
	}
	for _, caso := range casos {
		if got := parseJavaVersion(caso.saida); got != caso.quer {
			t.Errorf("parseJavaVersion(%q) = %q, quer %q", caso.saida, got, caso.quer)
		}
	}
}

func TestMajorVersion(t *testing.T) {
	casos := map[string]int{
		"25":        25,
		"25.0.1":    25,
		"25-ea":     25,
		"1.8.0_402": 8,
		"":          0,
	}
	for versao, quer := range casos {
		if got := majorVersion(versao); got != quer {
			t.Errorf("majorVersion(%q) = %d, quer %d", versao, got, quer)
		}
	}
}

func TestVerificarBanco(t *testing.T) {
	dir := t.TempDir()

	if item := verificarBanco(dir); item.OK {
		t.Fatal("banco ausente deveria falhar")
	}

	caminho := filepath.Join(dir, "calculadora", "db")
	if err := os.MkdirAll(caminho, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caminho, "calculadora-pro.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if item := verificarBanco(dir); !item.OK {
		t.Fatalf("banco presente deveria passar: %+v", item)
	}
}
