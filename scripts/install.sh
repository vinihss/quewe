#!/usr/bin/env bash
set -euo pipefail

# Instalação interativa do quewe (binário + serviços opcionais).
# Uso:
#   ./scripts/install.sh [--prefix DIR] [--yes]
#   PREFIX=/usr/local/bin ./scripts/install.sh

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PREFIX="${PREFIX:-$HOME/.local/bin}"
ASSUME_YES=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --prefix) PREFIX="$2"; shift 2;;
    --yes|-y) ASSUME_YES=1; shift;;
    -h|--help)
      echo "Uso: $0 [--prefix DIR] [--yes]"
      echo "  --prefix DIR  diretório de instalação (default: ~/.local/bin)"
      echo "  --yes         aceita padrões sem perguntar (quando não interativo)"
      exit 0;;
    *) echo "arg desconhecido: $1" >&2; exit 1;;
  esac
done

is_tty() { [[ -t 0 && -t 1 ]]; }

prompt_yn() {
  local msg="$1" def="${2:-y}" ans
  local hint="Y/n"; [[ "$def" == "n" ]] && hint="y/N"
  if ! is_tty; then
    [[ "$def" == "y" ]] && return 0 || return 1
  fi
  while true; do
    read -r -p "$msg [$hint]: " ans || ans=""
    ans="${ans:-$def}"
    case "${ans,,}" in
      y|yes|s|sim) return 0;;
      n|no|nao|não) return 1;;
      *) echo "  responda y/n";;
    esac
  done
}

prompt_default() {
  local msg="$1" def="$2" ans
  if ! is_tty; then
    echo "$def"; return 0
  fi
  read -r -p "$msg [$def]: " ans || ans=""
  echo "${ans:-$def}"
}

echo "==> Build binário unificado (quewe)"
(cd "$ROOT" && go build -o bin/quewe ./cmd/quewe)

echo "==> Instalando em $PREFIX"
mkdir -p "$PREFIX"
install -m 0755 "$ROOT/bin/quewe" "$PREFIX/quewe"
ln -sf quewe "$PREFIX/quewe-cli"
ln -sf quewe "$PREFIX/quewe-worker"

echo "Instalados: $PREFIX/quewe (unificado) + symlinks quewe-cli, quewe-worker"
echo "Uso: quewe server | quewe worker [flags] | quewe web serve | quewe <comando-cli>"
echo

# --- Worker local como serviço (padrão: sim) ---
if prompt_yn "Instalar worker local como serviço systemd?" "y"; then
  echo
  echo "-- Configuração do serviço do worker --"
  MODE="$(prompt_default "Modo do serviço (user/system)" "user")"
  if [[ "$MODE" != "user" && "$MODE" != "system" ]]; then
    echo "  modo inválido '$MODE', usando user"
    MODE="user"
  fi
  WID="$(prompt_default "Worker ID (QUEWE_WORKER_ID)" "${QUEWE_WORKER_ID:-worker-demo-1}")"
  WCAPS="$(prompt_default "Capabilities (vírgula)" "${QUEWE_CAPABILITIES:-system.command,system.maintenance}")"
  WURL="$(prompt_default "URL do quewe (QUEWE_URL)" "${QUEWE_URL:-http://localhost:8080}")"
  WNAME="$(prompt_default "Nome do serviço" "quewe-worker")"

  if [[ "$MODE" == "system" ]]; then
    echo "==> Serviço system (requer sudo para -write -enable)"
    "$PREFIX/quewe-worker" install -system -name "$WNAME" -id "$WID" -capabilities "$WCAPS" -url "$WURL" -bin "$PREFIX/quewe-worker" -print
    echo
    if prompt_yn "Aplicar instalação system agora com sudo (write + enable)?" "n"; then
      sudo "$PREFIX/quewe-worker" install -system -name "$WNAME" -id "$WID" -capabilities "$WCAPS" -url "$WURL" -bin "$PREFIX/quewe-worker" -write -enable
    else
      echo "Para instalar depois:"
      echo "  sudo $PREFIX/quewe-worker install -system -name $WNAME -id $WID -capabilities '$WCAPS' -url $WURL -bin $PREFIX/quewe-worker -write -enable"
    fi
  else
    echo "==> Instalando serviço de usuário do worker"
    "$PREFIX/quewe-worker" install -user -name "$WNAME" -id "$WID" -capabilities "$WCAPS" -url "$WURL" -bin "$PREFIX/quewe-worker" -write -enable
  fi
  echo
else
  echo "Worker não instalado como serviço. Para instalar depois:"
  echo "  $PREFIX/quewe-worker install -user -write -enable -id worker-demo-1 -capabilities 'system.command,system.maintenance' -url http://localhost:8080"
  echo
fi

# --- Painel web ---
if prompt_yn "Configurar painel web (serviço systemd para web/dist)?" "n"; then
  echo
  echo "-- Configuração do painel web --"
  WMODE="$(prompt_default "Modo do serviço web (user/system)" "user")"
  if [[ "$WMODE" != "user" && "$WMODE" != "system" ]]; then
    echo "  modo inválido '$WMODE', usando user"
    WMODE="user"
  fi
  WADDR="$(prompt_default "Endereço do painel (QUEWE_WEB_ADDR)" ":8088")"
  WDIR_DEFAULT="$ROOT/web/dist"
  WDIR="$(prompt_default "Diretório estático (build do painel)" "$WDIR_DEFAULT")"
  WWEBNAME="$(prompt_default "Nome do serviço web" "quewe-web")"

  if [[ ! -d "$WDIR" ]]; then
    echo "Aviso: diretório '$WDIR' não existe."
    if [[ -d "$ROOT/web" ]] && prompt_yn "Gerar build do painel agora (npm ci && npm run build em web/)?" "y"; then
      (cd "$ROOT/web" && (npm ci || npm install) && npm run build)
    else
      echo "  você pode gerar depois com: (cd web && npm ci && npm run build)"
    fi
  fi

  if [[ "$WMODE" == "system" ]]; then
    echo "==> Serviço web system (requer sudo para -write -enable)"
    "$PREFIX/quewe" web install -system -name "$WWEBNAME" -addr "$WADDR" -dir "$WDIR" -bin "$PREFIX/quewe" -print
    echo
    if prompt_yn "Aplicar instalação web system agora com sudo (write + enable)?" "n"; then
      sudo "$PREFIX/quewe" web install -system -name "$WWEBNAME" -addr "$WADDR" -dir "$WDIR" -bin "$PREFIX/quewe" -write -enable
    else
      echo "Para instalar depois:"
      echo "  sudo $PREFIX/quewe web install -system -name $WWEBNAME -addr $WADDR -dir '$WDIR' -bin $PREFIX/quewe -write -enable"
    fi
  else
    echo "==> Instalando serviço de usuário do painel web"
    "$PREFIX/quewe" web install -user -name "$WWEBNAME" -addr "$WADDR" -dir "$WDIR" -bin "$PREFIX/quewe" -write -enable
  fi
  echo "Comandos: $PREFIX/quewe web status|stop|restart|start [-user] [-name $WWEBNAME]"
  echo
fi

echo "Concluído."
