#!/usr/bin/env bash
# Run in a fresh Linux checkout, without deployment credentials.
set -euo pipefail
export NODE_OPTIONS=--max-old-space-size=6144
cd "$(dirname "$0")/.."
for file in custom/installer/{install.sh,1pctl,quick_start.sh,upgrade.sh} custom/edge/control.sh custom/services/control.sh; do bash -n "$file"; done
for file in custom/edge/{serve,security,lib/*}.mjs; do node --check "$file"; done
python3 custom/check.py
python3 custom/test_sync.py
(cd core && go test -count=1 ./custom/... ./init/migration/helper)
(cd frontend && npm ci --no-audit --no-fund && npm run build:pro && npm run type-check)
# Optional KVM software is installed by a local administrator, never embedded in the personal release.
mkdir -p build
(cd custom/services && go test -race -count=1 ./... && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=auto -trimpath -ldflags '-s -w' -o ../../build/1panel-personal .)
for component in core agent; do
    (cd "$component" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags personal_external_kvm -trimpath -ldflags '-s -w' -o "../build/1panel-$component" ./cmd/server)
done
