#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mkdir -p "$root/bin"
go build -o "$root/bin/lab" "$root/cmd/lab"
echo "Built $root/bin/lab"
