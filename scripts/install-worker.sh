#!/usr/bin/env bash
set -euo pipefail

# Instala o quewe-worker (binário) e, opcionalmente, configura serviço systemd.
# Uso:
#   ./scripts/install-worker.sh [--prefix DIR] [--user|--system] [--service] [--id ID] [--capabilities CAPS] [--url URL]
# Exemplos:
#   ./scripts/install-worker.sh --prefix "$HOME/.local/bin"
#   ./scripts/install-worker.sh --user --service --id worker-01 --capabilities system.command,system.maintenance --url http://localhost:8087

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PREFIX="${PREFIX:-$HOME/.local/bin}"
MODE="user"          # user|system
SETUP_SERVICE=0
WORKER_ID="${QUEWE_WORKER_ID:-worker-demo-1}"
CAPS="${QUEWE_CAPABILITIES:-system.command,system.maintenance}"
URL="${QUEWE_URL:-http://localhost:8087}"
SERVICE_NAME="${QUEWE_SERVICE_NAME:-quewe-worker}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --prefix) PREFIX="$2"; shift 2;;
    --user) MODE="user"; shift;;
    --system) MODE="system"; shift;;
    --service) SETUP_SERVICE=1; shift;;
    --id) WORKER_ID="$2"; shift 2;;
    --capabilities) CAPS="$2"; shift 2;;
    --url) URL="$2"; shift 2;;
    --name) SERVICE_NAME="$2"; shift 2;;
    -h|--help)
      sed -n '1,20p' "$0"; exit 0;;
    *) echo "arg desconhecido: $1" >&2; exit 1;;
  esac
done

echo "==> Build quewe (binário unificado)"
(cd "$ROOT" && go build -o bin/quewe ./cmd/quewe)

echo "==> Instalando binário em $PREFIX"
mkdir -p "$PREFIX"
install -m 0755 "$ROOT/bin/quewe" "$PREFIX/quewe"
ln -sf quewe "$PREFIX/quewe-worker"
ln -sf quewe "$PREFIX/quewe-cli"

echo "==> Binário instalado: $PREFIX/quewe (symlink: $PREFIX/quewe-worker)"
"$PREFIX/quewe" worker --help 2>/dev/null | head -5 || "$PREFIX/quewe-worker" --help 2>/dev/null | head -5 || true

if [[ $SETUP_SERVICE -eq 1 ]]; then
  echo "==> Configurando serviço systemd ($MODE)"
  if [[ "$MODE" == "user" ]]; then
    "$PREFIX/quewe-worker" install -user -name "$SERVICE_NAME" -id "$WORKER_ID" -capabilities "$CAPS" -url "$URL" -bin "$PREFIX/quewe-worker" -write -enable
  else
    echo "Instalação system requer privilégios para escrever em /etc/systemd/system e habilitar serviço."
    echo "Gerando unit (use sudo para aplicar):"
    "$PREFIX/quewe-worker" install -system -name "$SERVICE_NAME" -id "$WORKER_ID" -capabilities "$CAPS" -url "$URL" -bin "$PREFIX/quewe-worker" -print
    echo
    echo "Para instalar como root:"
    echo "  sudo $PREFIX/quewe-worker install -system -name $SERVICE_NAME -id $WORKER_ID -capabilities '$CAPS' -url $URL -bin $PREFIX/quewe-worker -write -enable"
  fi
else
  echo "==> Para instalar como serviço, rode com --service [--user|--system]"
  echo "    ou: $PREFIX/quewe-worker install -user -write -enable -id $WORKER_ID -capabilities '$CAPS' -url $URL"
fi

echo "Concluído."
