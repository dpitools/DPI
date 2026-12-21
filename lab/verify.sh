#!/usr/bin/env bash
set -euo pipefail
source "$(dirname -- "$0")/common.sh"
require_root
acquire_lock
trap release_lock EXIT
validate_owner
python3 "$script_dir/verify_topology.py" "$state"
printf 'Topology checks passed: client <-> DPI/router <-> server; no host/default/IPv6 path.\n'
