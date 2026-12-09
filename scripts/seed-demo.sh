#!/usr/bin/env bash
set -euo pipefail

# Script direto para criar alguns workers e tasks de tipos/capacidades diferentes.
# Uso:
#   QUEWE_URL=http://localhost:8087 ./scripts/seed-demo.sh
#
# Requer: bin/quewe-cli (make build-cli) e serviço no ar.

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CLI="${CLI:-$ROOT/bin/quewe-cli}"
export QUEWE_URL="${QUEWE_URL:-http://localhost:8087}"
export QUEWE_PRINCIPAL="${QUEWE_PRINCIPAL:-owner-1}"

if [[ ! -x "$CLI" ]]; then
  echo "CLI não encontrada em $CLI. Rode: make build-cli" >&2
  exit 1
fi

# run_at no futuro (1h a partir de agora, UTC) para tasks 'once'
RUN_AT="$(date -u -d '+1 hour' +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || python3 - <<'PY'
import datetime
print((datetime.datetime.utcnow()+datetime.timedelta(hours=1)).strftime('%Y-%m-%dT%H:%M:%SZ'))
PY
)"

echo "==> Health check ($QUEWE_URL)"
"$CLI" health
echo

echo "==> Registrando workers de tipos/capacidades diferentes"
"$CLI" workers register "worker-maint-01" "1.0.0" 2 "system.maintenance,system.cleanup" || true
echo
"$CLI" workers register "worker-research-01" "1.0.0" 2 "research.web,research.summarize" || true
echo
"$CLI" workers register "worker-http-01" "1.0.0" 4 "http.check,integration.webhook" || true
echo

echo "==> Criando tasks de tipos diferentes (once, run_at=$RUN_AT)"
"$CLI" tasks create "maintenance-cleanup" "system.maintenance" "system.maintenance" "$RUN_AT"
echo
"$CLI" tasks create "research-topic" "research.web" "research.web" "$RUN_AT"
echo
"$CLI" tasks create "http-healthcheck" "http.check" "http.check" "$RUN_AT"
echo
"$CLI" tasks create "integration-webhook" "integration.webhook" "integration.webhook" "$RUN_AT"
echo

echo "==> Listagem"
echo "-- workers --"
"$CLI" workers
echo
echo "-- tasks --"
"$CLI" tasks
echo
echo "Concluído."
