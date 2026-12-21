#!/usr/bin/env python3
"""Read-only verification of the exact owned three-namespace lab topology."""
import json
import pathlib
import re
import subprocess
import sys

NAMES = ("mdpi-client", "mdpi-dpi", "mdpi-server")
IDS = {name: i + 1 for i, name in enumerate(NAMES)}
EXPECTED = {
    "mdpi-client": {"c0": ("10.10.1.2", 24, "mdpi-c", "mdpi-dpi", "m0")},
    "mdpi-dpi": {
        "m0": ("10.10.1.1", 24, "mdpi-ml", "mdpi-client", "c0"),
        "m1": ("10.10.2.1", 24, "mdpi-mr", "mdpi-server", "s0"),
    },
    "mdpi-server": {"s0": ("10.10.2.2", 24, "mdpi-s", "mdpi-dpi", "m1")},
}
ROUTES = {
    "mdpi-client": {("10.10.1.0/24", "c0", ""), ("10.10.2.0/24", "c0", "10.10.1.1")},
    "mdpi-dpi": {("10.10.1.0/24", "m0", ""), ("10.10.2.0/24", "m1", "")},
    "mdpi-server": {("10.10.2.0/24", "s0", ""), ("10.10.1.0/24", "s0", "10.10.2.1")},
}

def run(*args):
    value = subprocess.run(args, check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=5, text=True)
    return value.stdout.strip()

def ipjson(namespace, *args):
    value = json.loads(run("ip", "-n", namespace, "-j", *args))
    if not isinstance(value, list):
        raise ValueError("iproute2 did not return an array")
    return value

def require(condition, message):
    if not condition:
        raise ValueError(message)

def verify(state):
    state = pathlib.Path(state)
    require(not state.is_symlink() and state.is_dir(), "invalid state directory")
    for name in ("owner", "token", "namespaces", "host-links"):
        require((state / name).is_file() and not (state / name).is_symlink(), "missing/linked manifest " + name)
    require((state / "owner").read_text().strip() == "medodpi-v1", "ownership marker mismatch")
    token = (state / "token").read_text().strip()
    require(re.fullmatch(r"[a-f0-9]{32}", token), "invalid ownership token")
    manifest = {}
    for line in (state / "namespaces").read_text().splitlines():
        name, inode = line.split("|")
        require(name in NAMES and name not in manifest and inode.isdigit(), "invalid namespace manifest")
        manifest[name] = int(inode)
    require(set(manifest) == set(NAMES), "namespace manifest is incomplete")
    all_links = {}
    for namespace in NAMES:
        mount = pathlib.Path("/var/run/netns") / namespace
        require(mount.exists() and mount.stat().st_ino == manifest[namespace], "namespace ownership inode mismatch: " + namespace)
        links = {link["ifname"].split("@", 1)[0]: link for link in ipjson(namespace, "-d", "link", "show")}
        require(set(links) == set(EXPECTED[namespace]) | {"lo"}, "unexpected/missing interface in " + namespace)
        for interface, spec in EXPECTED[namespace].items():
            link = links[interface]
            require(link.get("linkinfo", {}).get("info_kind") == "veth", "interface is not veth: " + interface)
            require(link.get("ifalias") == "medodpi:" + token + ":" + spec[2], "ownership alias mismatch: " + interface)
            require("UP" in link.get("flags", []), "interface is down: " + interface)
            require(not link.get("master"), "unexpected bridge/master on " + interface)
        all_links[namespace] = links
        addresses = ipjson(namespace, "addr", "show")
        actual = set()
        for interface in addresses:
            name = interface["ifname"].split("@", 1)[0]
            for address in interface.get("addr_info", []):
                if address.get("family") == "inet6":
                    raise ValueError("unexpected IPv6 address/path in " + namespace)
                if address.get("family") == "inet" and name != "lo":
                    actual.add((name, address.get("local"), address.get("prefixlen")))
                elif address.get("family") == "inet" and name == "lo":
                    require(address.get("local") == "127.0.0.1" and address.get("prefixlen") == 8, "unexpected loopback address")
        expected = {(name, spec[0], spec[1]) for name, spec in EXPECTED[namespace].items()}
        require(actual == expected, "unexpected/missing IPv4 addresses in " + namespace)
        routes = ipjson(namespace, "-4", "route", "show", "table", "main")
        actual = set()
        for route in routes:
            require(not route.get("nexthops") and route.get("type", "unicast") == "unicast", "unexpected route type")
            actual.add((route.get("dst", "default"), route.get("dev", ""), route.get("gateway", "")))
        require(actual == ROUTES[namespace] and len(routes) == len(actual), "unexpected/missing route in " + namespace)
        for family in ("-4", "-6"):
            require(not ipjson(namespace, family, "route", "show", "default"), "unexpected default route in " + namespace)
            for route in ipjson(namespace, family, "route", "show", "table", "all"):
                require(route.get("table", "main") in ("main", "local", 254, 255), "unexpected policy route table in " + namespace)
                if family == "-6":
                    raise ValueError("unexpected IPv6 route in " + namespace)
            rules = ipjson(namespace, family, "rule", "show")
            priorities = {0, 32766, 32767} if family == "-4" else {0, 32766}
            actual_rules = set()
            for rule in rules:
                table = rule.get("table")
                table = {253: "default", 254: "main", 255: "local"}.get(table, table)
                actual_rules.add((rule.get("priority"), table))
                require(rule.get("priority") in priorities and rule.get("src", "all") == "all" and rule.get("dst", "all") == "all" and not rule.get("fwmark") and not rule.get("iif") and not rule.get("oif"), "unexpected policy routing rule in " + namespace)
                require(rule.get("table") in ("local", "main", "default", 253, 254, 255), "unexpected routing rule table")
            expected_rules = {(0, "local"), (32766, "main")}
            if family == "-4":
                expected_rules.add((32767, "default"))
            require(actual_rules == expected_rules and len(rules) == len(actual_rules), "missing, duplicated or modified policy routing rules")
        require(run("ip", "netns", "exec", namespace, "sysctl", "-n", "net.ipv6.conf.all.disable_ipv6") == "1", "IPv6 is enabled in " + namespace)
    for namespace in NAMES:
        for interface, spec in EXPECTED[namespace].items():
            peer_namespace, peer_name = spec[3], spec[4]
            link, peer = all_links[namespace][interface], all_links[peer_namespace][peer_name]
            require(link.get("link_index") == peer.get("ifindex"), "veth peer index mismatch: " + interface)
            require(link.get("link_netnsid") == IDS[peer_namespace], "veth peer namespace mismatch: " + interface)
    require(run("ip", "netns", "exec", "mdpi-dpi", "sysctl", "-n", "net.ipv4.ip_forward") == "1", "DPI/router IPv4 forwarding disabled")
    print("Owned namespaces, interface aliases, reciprocal veth peers, addresses, routes and IPv6 isolation verified.")
    print("Firewall/NFQUEUE and actual endpoint connectivity require separate runtime validation.")

if __name__ == "__main__":
    try:
        require(len(sys.argv) == 2, "state directory argument required")
        verify(sys.argv[1])
    except (OSError, ValueError, KeyError, subprocess.SubprocessError, json.JSONDecodeError) as error:
        print("Lab verification failed: " + str(error), file=sys.stderr)
        raise SystemExit(1)
