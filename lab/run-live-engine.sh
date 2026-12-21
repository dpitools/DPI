#!/usr/bin/env bash
set -euo pipefail
source "$(dirname -- "$0")/common.sh"
require_root
acquire_lock
trap release_lock EXIT
validate_owner
python3 "$script_dir/verify_topology.py" "$state"
cd "$script_dir/.."
[[ -x ./bin/live-engine-lab.test ]] || fail 'Compile first as your normal user: go test -c -o bin/live-engine-lab.test ./internal/server'
[[ -z $(ip netns pids mdpi-client) ]] || fail 'Stop existing owned client namespace processes before testing; nothing was stopped.'
results=$(mktemp -d "$PWD/exports/live-engine-lab.XXXXXXXX")
chmod 700 -- "$results"
export MEDODPI_LIVE_ENGINE_LAB=1
export MEDODPI_LIVE_RESULTS="$results"
printf 'Evidence directory: %s\n' "$results"
ip netns exec mdpi-client ./bin/live-engine-lab.test -test.run '^TestLiveEngineOwnedNamespaceLaboratory$' -test.v -test.timeout 30m
