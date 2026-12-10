package catalog

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

//go:embed embedded/calculadora-pro.db
var embeddedDB []byte

// embeddedHash é o SHA-256 (hex) do banco embutido, calculado uma vez no
// carregamento do pacote. O nome do arquivo extraído usa os 12 primeiros
// caracteres desse hash: conteúdo igual reaproveita o mesmo arquivo, conteúdo
// novo (release nova) ganha arquivo novo, sem estado velho acumulado.
var embeddedHash = func() string {
	sum := sha256.Sum256(embeddedDB)
	return hex.EncodeToString(sum[:])
}()

// EmbeddedSHA256 devolve o SHA-256 completo (hex) do banco embutido.
func EmbeddedSHA256() string { return embeddedHash }

// EmbeddedFileName devolve o nome do arquivo extraído no cache do usuário,
// ex.: calculadora-pro-07fbf5e0c37a.db.
func EmbeddedFileName() string {
	return "calculadora-pro-" + embeddedHash[:12] + ".db"
}

// EmbeddedDBPath devolve o caminho onde o banco embutido é (ou seria)
// extraído a partir da raiz de cache do usuário (os.UserCacheDir()).
func EmbeddedDBPath(cacheRoot string) string {
	return filepath.Join(cacheRoot, "rtc-mcp", EmbeddedFileName())
}

// ExtractEmbeddedDB garante o banco embutido extraído em
// <cacheRoot>/rtc-mcp/calculadora-pro-<12 chars do sha256>.db e devolve o
// caminho. A extração é atômica (arquivo temporário no mesmo diretório +
// rename) e idempotente: se um arquivo já existir com o nome derivado do
// hash, ele é reaproveitado sem ser sobrescrito. Nenhuma rede é usada.
//
// Falhas de escrita/permissão viram CATALOGO_INDISPONIVEL com o caminho
// pretendido no detalhe e a ação a tomar — é o único caminho, além do
// RTC_DB_PATH inválido, em que esse erro ainda existe.
func ExtractEmbeddedDB(cacheRoot string) (string, error) {
	cacheRoot = strings.TrimSpace(cacheRoot)
	if cacheRoot == "" {
		return "", erroExtracao("", fmt.Errorf("raiz de cache do usuário vazia (os.UserCacheDir não resolveu)"))
	}
	dir := filepath.Join(cacheRoot, "rtc-mcp")
	dest := filepath.Join(dir, EmbeddedFileName())

	if info, err := os.Stat(dest); err == nil {
		if info.IsDir() {
			return "", erroExtracao(dest, fmt.Errorf("o destino da extração é um diretório, não o arquivo SQLite"))
		}
		return dest, nil // mesmo nome (mesmo hash): reaproveita, nunca sobrescreve
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", erroExtracao(dest, err)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", erroExtracao(dir, err)
	}
	// Outro processo pode ter extraído entre o Stat acima e o MkdirAll.
	if _, err := os.Stat(dest); err == nil {
		return dest, nil
	}

	tmp, err := os.CreateTemp(dir, ".calculadora-pro-*.tmp")
	if err != nil {
		return "", erroExtracao(dir, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // sem efeito depois do rename bem-sucedido

	if _, err := tmp.Write(embeddedDB); err != nil {
		tmp.Close()
		return "", erroExtracao(dest, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", erroExtracao(dest, err)
	}
	if err := tmp.Close(); err != nil {
		return "", erroExtracao(dest, err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return "", erroExtracao(dest, err)
	}
	// Sem sobrescrever: se o destino apareceu entretanto, descarta o tmp.
	if _, err := os.Stat(dest); err == nil {
		return dest, nil
	}
	if err := os.Rename(tmpName, dest); err != nil {
		if _, statErr := os.Stat(dest); statErr == nil {
			return dest, nil // outro rename venceu a corrida; conteúdo é o mesmo
		}
		return "", erroExtracao(dest, err)
	}
	return dest, nil
}

func erroExtracao(destino string, err error) error {
	detalhe := "falha ao extrair o banco embutido para o cache do usuário"
	if destino != "" {
		detalhe += fmt.Sprintf(" (%s)", destino)
	}
	detalhe += ": " + err.Error()
	return rtcclient.NewError(
		rtcclient.CodeCatalogoIndisponivel,
		detalhe,
		"Verifique a permissão de escrita no diretório de cache do usuário; alternativamente, defina RTC_DB_PATH para o arquivo calculadora-pro.db do motor oficial. O MCP não baixa o banco pela rede.",
	)
}
