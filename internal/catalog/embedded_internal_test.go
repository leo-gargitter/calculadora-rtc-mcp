package catalog

import (
	"context"
	"strings"
	"testing"
)

// A abertura do embutido é somente leitura (mode=ro&immutable=1): escrita
// pela conexão deve ser recusada pelo SQLite. Teste interno porque acessa
// a conexão privada do DB.
func TestAbrirEmbutidoSomenteLeitura(t *testing.T) {
	cacheRoot := t.TempDir()
	db, err := OpenConfig(Config{
		UserCacheDir: func() (string, error) { return cacheRoot, nil },
	})
	if err != nil {
		t.Fatalf("OpenConfig embutido: %v", err)
	}
	defer db.Close()

	if _, err := db.conn.ExecContext(context.Background(), "DELETE FROM NCM"); err == nil {
		t.Fatal("escrita no banco embutido deveria ser recusada (read-only)")
	} else if !strings.Contains(strings.ToLower(err.Error()), "readonly") &&
		!strings.Contains(strings.ToLower(err.Error()), "read-only") &&
		!strings.Contains(strings.ToLower(err.Error()), "read only") {
		t.Fatalf("erro de escrita = %v, quer recusa de escrita em banco read-only", err)
	}

	// E leitura continua funcionando na mesma conexão.
	result, err := db.Buscar(context.Background(), "ncm", "cerveja", "2026-12-10", 8)
	if err != nil {
		t.Fatalf("Buscar após tentativa de escrita: %v", err)
	}
	if len(result.Itens) == 0 || result.Itens[0].Codigo != "22030000" {
		t.Fatalf("primeiro item = %+v, quer 22030000", result.Itens)
	}
}
