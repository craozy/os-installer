#!/usr/bin/env bash
# Instalador de una línea:
#   curl -fsSL https://raw.githubusercontent.com/craozy/os-installer/main/install.sh | bash
set -euo pipefail

REPO="craozy/os-installer"

case "$(uname -m)" in
  x86_64) arch="amd64" ;;
  *)
    echo "Arquitectura no soportada: $(uname -m)" >&2
    exit 1
    ;;
esac

url="https://github.com/${REPO}/releases/latest/download/os-installer-linux-${arch}"
bin="$(mktemp /tmp/os-installer.XXXXXX)"

echo "Descargando os-installer…"
if ! curl -fL --progress-bar -o "$bin" "$url"; then
  echo "No se pudo descargar os-installer. Revisá tu conexión a internet." >&2
  exit 1
fi
chmod +x "$bin"

echo "Iniciando os-installer…"

# Este script llega por un pipe (curl ... | bash), así que su stdin es el pipe
# y no el teclado. Por eso le pasamos /dev/tty al instalador: así puede leer
# lo que escribís.
if [[ $EUID -ne 0 ]]; then
  echo "Hace falta ser root, te va a pedir la contraseña de sudo."
  exec sudo "$bin" "$@" </dev/tty
fi
exec "$bin" "$@" </dev/tty
