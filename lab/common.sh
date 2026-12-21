#!/usr/bin/env bash
# Shared only by the narrowly scoped Linux lab helpers. Never sourced by the UI.
set -euo pipefail
state=/run/medodpi-lab
lock=/run/medodpi-lab.lock
script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
fail(){ printf '%s\n' "$*" >&2; return 1; }
require_root(){ [[ $EUID -eq 0 ]] || fail 'Use sudo for the lab helper only; never run the browser service as root.'; }
acquire_lock(){ mkdir -m 700 -- "$lock" || fail 'Another lab helper is active, or a stale operation lock needs inspection.'; }
release_lock(){ rmdir -- "$lock" 2>/dev/null || true; }
validate_owner(){
 [[ -d "$state" && ! -L "$state" ]] || fail 'Owned lab state directory is missing or linked.' || return
 [[ $(stat -c %u -- "$state") == "$EUID" && $(stat -c %a -- "$state") == 700 ]] || fail 'Lab state must be owned by the current privileged helper user with mode 700.' || return
 for file in owner token namespaces host-links; do
  [[ -f "$state/$file" && ! -L "$state/$file" ]] || fail "Missing or linked ownership manifest: $file" || return
  [[ $(stat -c %u -- "$state/$file") == "$EUID" ]] || fail 'Lab manifest owner does not match helper user.' || return
 done
 [[ $(cat -- "$state/owner") == medodpi-v1 ]] || fail 'Ownership marker does not match.' || return
 token=$(cat -- "$state/token")
 [[ $token =~ ^[a-f0-9]{32}$ ]] || fail 'Invalid resource ownership token.' || return
 while IFS='|' read -r n inode extra; do
  [[ -z ${extra:-} && $n =~ ^mdpi-(client|dpi|server)$ && $inode =~ ^[0-9]+$ ]] || fail 'Invalid namespace ownership entry.' || return
 done < "$state/namespaces"
 [[ $(cut -d'|' -f1 "$state/namespaces" | sort | uniq -d | wc -l) -eq 0 ]] || fail 'Duplicate namespace ownership entry.' || return
 while IFS='|' read -r name index tag extra; do
  [[ -z ${extra:-} && $name =~ ^mdpi-(c|ml|mr|s)$ && $index =~ ^[0-9]+$ && $tag == "medodpi:$token:$name" ]] || fail 'Invalid host-link ownership entry.' || return
 done < "$state/host-links"
 [[ $(cut -d'|' -f1 "$state/host-links" | sort | uniq -d | wc -l) -eq 0 ]] || fail 'Duplicate host-link ownership entry.' || return
}
namespace_exists(){ awk -v name="$1" '$1==name{found=1}END{exit !found}' <<< "$namespace_inventory"; }
refresh_host_inventory(){ host_inventory=$(ip -o link show) || fail 'Host link discovery failed.'; }
link_identity(){
 local name=$1
 printf '%s\n' "$host_inventory" | awk -F: -v name="$name" '{n=$2;gsub(/^ +| +$/,"",n);sub(/@.*/,"",n);if(n==name){gsub(/ /,"",$1);print $1}}'
}

verify_namespace_identity(){
 local n=$1 inode=$2
 [[ -e /var/run/netns/"$n" && $(stat -Lc %i -- /var/run/netns/"$n") == "$inode" ]] || fail "Namespace $n ownership changed; refusing cleanup."
}
verify_host_identity(){
 local name=$1 index=$2 tag=$3 current
 current=$(link_identity "$name") || return
 [[ $current == "$index" ]] || fail "Host link $name was replaced; refusing cleanup." || return
 ip -d link show dev "$name" | grep -Fq -- "alias $tag" || fail "Host link $name lacks its ownership alias."
}
cleanup_owned(){
 validate_owner || return
 namespace_inventory=$(ip netns list) || return
 refresh_host_inventory || return
 # Preflight every existing owned resource before making any deletion.
 while IFS='|' read -r n inode; do
  if namespace_exists "$n"; then
   verify_namespace_identity "$n" "$inode" || return
   local pids
   pids=$(ip netns pids "$n") || return
   [[ -z $pids ]] || fail "Stop lab agents/captures in $n before cleanup; nothing has been deleted." || return
  fi
 done < "$state/namespaces"
 while IFS='|' read -r name index tag; do
  if [[ -n $(link_identity "$name") ]]; then verify_host_identity "$name" "$index" "$tag" || return; fi
 done < "$state/host-links"
 # Host-side veths can survive a setup failure before either end was moved.
 while IFS='|' read -r name index tag; do
  refresh_host_inventory || return
  if [[ -n $(link_identity "$name") ]]; then
   verify_host_identity "$name" "$index" "$tag" || return
   ip link delete dev "$name" || return
  fi
 done < "$state/host-links"
 while IFS='|' read -r n inode; do
  if namespace_exists "$n"; then
   verify_namespace_identity "$n" "$inode" || return
   [[ -z $(ip netns pids "$n") ]] || fail "Namespace $n became busy; cleanup stopped." || return
   ip netns delete "$n" || return
  fi
 done < "$state/namespaces"
 rm -f -- "$state/ready"
 rm -- "$state/owner" "$state/token" "$state/namespaces" "$state/host-links"
 rmdir -- "$state"
}
