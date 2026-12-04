#!/usr/bin/env bash
# Demo de aceptación: curvas causales de los ejemplos y comparación de la ganancia predicha con la real.
set -euo pipefail
bin="$(realpath "${1:?uso: demo.sh BIN}")"
cd "$(dirname "$0")/.."
echo "## causalprof run ./examples/..."
"$bin" run -reps 3 ./examples/...
echo
echo "## predicho (aceleración virtual) vs real (la región de verdad más rápida)"
go test -count=1 -v -run 'PredictionsMatchRealGains' ./internal/acceptance/ | tee /tmp/causal-acceptance.txt | grep -E 'predicho|^(--- |ok|FAIL)'
grep -q '^ok' /tmp/causal-acceptance.txt
