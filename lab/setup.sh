#!/usr/bin/env bash
set -euo pipefail
source "$(dirname -- "$0")/common.sh"
require_root
command -v ip >/dev/null
command -v python3 >/dev/null
acquire_lock
created_state=false
finish(){
 local code=$?
 trap - EXIT INT TERM
 if [[ $code -ne 0 && $created_state == true ]]; then
  cleanup_owned || printf '%s\n' 'Rollback could not finish; ownership manifests are preserved for inspection.' >&2
 fi
 release_lock
 exit "$code"
}
trap finish EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
[[ ! -e "$state" && ! -L "$state" ]] || fail 'Existing lab ownership state: verify/clean up before setup.'
namespace_inventory=$(ip netns list)
refresh_host_inventory
for n in mdpi-client mdpi-dpi mdpi-server; do
 if namespace_exists "$n"; then fail "Refusing to replace existing namespace $n"; fi
 [[ ! -e /var/run/netns/"$n" ]] || fail "Existing namespace mount path $n"
done
for name in mdpi-c mdpi-ml mdpi-mr mdpi-s; do
 [[ -z $(link_identity "$name") ]] || fail "Refusing to replace existing host link $name"
done
umask 077
mkdir -m 700 -- "$state"
printf 'medodpi-v1\n' > "$state/owner"
token=$(python3 -c 'import secrets; print(secrets.token_hex(16))')
printf '%s\n' "$token" > "$state/token"
: > "$state/namespaces"
: > "$state/host-links"
created_state=true
create_namespace(){
 local n=$1 inode
 ip netns add "$n"
 if ! inode=$(stat -Lc %i -- /var/run/netns/"$n"); then ip netns delete "$n"; return 1; fi
 if ! printf '%s|%s\n' "$n" "$inode" >> "$state/namespaces"; then ip netns delete "$n"; return 1; fi
}
create_pair(){
 local first=$1 second=$2 name index tag
 ip link add "$first" type veth peer name "$second"
 if ! refresh_host_inventory; then ip link delete dev "$first"; return 1; fi
 for name in "$first" "$second"; do
  tag="medodpi:$token:$name"
  if ! ip link set dev "$name" alias "$tag"; then ip link delete dev "$first"; return 1; fi
  index=$(link_identity "$name")
  if ! [[ $index =~ ^[0-9]+$ ]] || ! printf '%s|%s|%s\n' "$name" "$index" "$tag" >> "$state/host-links"; then ip link delete dev "$first"; return 1; fi
 done
}
for n in mdpi-client mdpi-dpi mdpi-server; do create_namespace "$n"; done
create_pair mdpi-c mdpi-ml
create_pair mdpi-mr mdpi-s
ip link set mdpi-c netns mdpi-client
ip -n mdpi-client link set mdpi-c name c0
ip link set mdpi-ml netns mdpi-dpi
ip -n mdpi-dpi link set mdpi-ml name m0
ip link set mdpi-mr netns mdpi-dpi
ip -n mdpi-dpi link set mdpi-mr name m1
ip link set mdpi-s netns mdpi-server
ip -n mdpi-server link set mdpi-s name s0
# Assign peer namespace IDs only inside our freshly created namespaces.
for n in mdpi-client mdpi-dpi mdpi-server; do
 number=0
 for peer in mdpi-client mdpi-dpi mdpi-server; do
  number=$((number+1))
  if [[ $n != "$peer" ]]; then ip -n "$n" netns set "$peer" "$number"; fi
 done
done
ip -n mdpi-client addr add 10.10.1.2/24 dev c0
ip -n mdpi-dpi addr add 10.10.1.1/24 dev m0
ip -n mdpi-dpi addr add 10.10.2.1/24 dev m1
ip -n mdpi-server addr add 10.10.2.2/24 dev s0
for n in mdpi-client mdpi-dpi mdpi-server; do
 ip -n "$n" link set lo up
 # Only freshly created namespaces are changed. No host IPv6/offload setting is touched.
 ip netns exec "$n" sysctl -qw net.ipv6.conf.all.disable_ipv6=1
 ip netns exec "$n" sysctl -qw net.ipv6.conf.default.disable_ipv6=1
done
for entry in mdpi-client:c0 mdpi-dpi:m0 mdpi-dpi:m1 mdpi-server:s0; do
 n=${entry%:*}; dev=${entry#*:}
 ip -n "$n" link set "$dev" up
 ip netns exec "$n" ethtool -K "$dev" tso off gso off gro off tx off rx off 2>/dev/null || true
done
ip -n mdpi-client route add 10.10.2.0/24 via 10.10.1.1
ip -n mdpi-server route add 10.10.1.0/24 via 10.10.2.1
ip netns exec mdpi-dpi sysctl -qw net.ipv4.ip_forward=1
# Full structural verification remains inside the same setup lock and rollback scope.
validate_owner
python3 "$script_dir/verify_topology.py" "$state"
printf 'ready\n' > "$state/ready"
printf 'Owned isolated laboratory provisioned and structurally verified.\n'
