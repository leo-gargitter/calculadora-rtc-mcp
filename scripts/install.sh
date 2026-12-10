#!/bin/sh
set -eu

REPO="${RTC_MCP_REPO:-leo-gargitter/calculadora-rtc-mcp}"
VERSION="${VERSION:-}"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
BIN_NAME="rtc-mcp"

err() {
  printf 'erro: %s\n' "$*" >&2
  exit 1
}

command -v curl >/dev/null 2>&1 || err "curl é necessário"
command -v uname >/dev/null 2>&1 || err "uname é necessário"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux | darwin) ;;
  *) err "sistema não suportado: $(uname -s) (suportado: Linux, Darwin)" ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64 | amd64) arch="amd64" ;;
  aarch64 | arm64) arch="arm64" ;;
  *) err "arquitetura não suportada: $arch (suportado: amd64, arm64)" ;;
esac

if [ -z "$VERSION" ] || [ "$VERSION" = "latest" ]; then
  VERSION=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" |
    sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)
  [ -n "$VERSION" ] || err "não foi possível descobrir a última release de ${REPO}"
else
  case "$VERSION" in
    v*) ;;
    *) VERSION="v${VERSION}" ;;
  esac
fi

asset="rtc-mcp_${VERSION#v}_${os}_${arch}.tar.gz"
base="https://github.com/${REPO}/releases/download/${VERSION}"

tmp=$(mktemp -d 2>/dev/null || mktemp -d -t rtc-mcp)
trap 'rm -rf "$tmp"' EXIT INT TERM

printf 'baixando %s %s (%s/%s)...\n' "$BIN_NAME" "$VERSION" "$os" "$arch" >&2
curl -fsSL "${base}/${asset}" -o "${tmp}/${asset}" || err "falha ao baixar ${base}/${asset}"
curl -fsSL "${base}/SHA256SUMS" -o "${tmp}/SHA256SUMS" || err "falha ao baixar ${base}/SHA256SUMS"

expected=$(awk -v a="$asset" '$2 == a { print $1 }' "${tmp}/SHA256SUMS" | head -n1)
[ -n "$expected" ] || err "checksum de ${asset} ausente em SHA256SUMS"

if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "${tmp}/${asset}" | awk '{ print $1 }')
else
  actual=$(shasum -a 256 "${tmp}/${asset}" | awk '{ print $1 }')
fi
[ "$expected" = "$actual" ] || err "checksum inválido para ${asset}: esperado ${expected}, obtido ${actual}"

tar -xzf "${tmp}/${asset}" -C "${tmp}" || err "falha ao extrair ${asset}"
[ -f "${tmp}/${BIN_NAME}" ] || err "binário ${BIN_NAME} não encontrado em ${asset}"

mkdir -p "$INSTALL_DIR"
mv "${tmp}/${BIN_NAME}" "${INSTALL_DIR}/${BIN_NAME}"
chmod +x "${INSTALL_DIR}/${BIN_NAME}"

printf 'instalado %s %s em %s\n' "$BIN_NAME" "$VERSION" "${INSTALL_DIR}/${BIN_NAME}" >&2
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *) printf 'atenção: %s não está no PATH\n' "$INSTALL_DIR" >&2 ;;
esac
