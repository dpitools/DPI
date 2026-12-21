#!/usr/bin/env bash
set -euo pipefail
source "$(dirname -- "$0")/common.sh"
require_root
acquire_lock
server_pid=""
server_log=""
finish(){
 local code=$?
 trap - EXIT INT TERM
 if [[ -n $server_pid ]]; then
  kill "$server_pid" 2>/dev/null || true
  wait "$server_pid" 2>/dev/null || true
 fi
 if [[ -n $server_log && -f $server_log ]]; then
  printf '%s\n' 'Controlled endpoint observations:'
  cat -- "$server_log"
  rm -f -- "$server_log"
 fi
 release_lock
 exit "$code"
}
trap finish EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
validate_owner
python3 "$script_dir/verify_topology.py" "$state"
cd "$script_dir/.."
[[ -x ./bin/client-agent && -x ./bin/server-agent ]] || fail 'Build bin/client-agent and bin/server-agent first.'
for namespace in mdpi-client mdpi-server; do
 pids=$(ip netns pids "$namespace") || fail "Cannot inspect namespace processes: $namespace"
 [[ -z $pids ]] || fail "Stop existing processes in $namespace before this controlled test; nothing was stopped."
done
server_log=$(mktemp /tmp/medodpi-method1-server.XXXXXX)
chmod 600 -- "$server_log"
MEDODPI_LAB_TOKEN="$token" ip netns exec mdpi-server ./bin/server-agent >>"$server_log" 2>&1 &
server_pid=$!
ready=false
for _ in {1..30}; do
 if ip netns exec mdpi-client python3 -c 'import socket; s=socket.create_connection(("10.10.2.2",8080),timeout=.2); s.close()' >/dev/null 2>&1; then
  ready=true
  break
 fi
 sleep .1
done
[[ $ready == true ]] || fail 'Controlled server did not become ready.'
export MEDODPI_LAB_TOKEN="$token"
printf '%s\n' 'Baseline endpoint control:'
ip netns exec mdpi-client ./bin/client-agent --method=0
printf '%s\n' 'Live Method 1 controlled-lab result:'
ip netns exec mdpi-client ./bin/client-agent --method=1
