#!/bin/bash
#
# disk-knife - Disk usage analyzer and cleanup assistant
# Authors: Chen Su
# License: MIT
#

set -euo pipefail

# Resolve script directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BINARY="${SCRIPT_DIR}/disk-knife"

# Check if binary exists
if [[ ! -f "$BINARY" ]]; then
    echo "Error: disk-knife binary not found at $BINARY" >&2
    echo "Please run: go build -o bin/disk-knife ./cmd/disk-knife" >&2
    exit 1
fi

# Run the actual tool
exec "$BINARY" "$@"
