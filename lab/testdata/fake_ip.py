#!/usr/bin/env python3
"""Deterministic iproute2 substitute for copied-helper tests; never calls the OS network stack."""
import json
import os
import pathlib
import sys

statefile = pathlib.Path(os.environ["MEDODPI_FAKE_STATE"])
data = json.loads(statefile.read_text())
args = sys.argv[1:]
data.setdefault("calls", []).append(args)
if data.get("fail_match") == args:
    statefile.write_text(json.dumps(data))
    print("injected ip failure", file=sys.stderr)
    raise SystemExit(1)
namespace = None
json_mode = "-j" in args
args = [a for a in args if a not in ("-j", "-d", "-o")]
if args[:1] == ["-n"]:
    namespace = args[1]
    args = args[2:]
store = data["host"] if namespace is None else data["namespaces"].get(namespace, {}).get("links", {})
result = None
code = 0

def save():
    statefile.write_text(json.dumps(data))

def link_for(name):
    if name not in store:
        raise ValueError("link missing: " + name)
    return store[name]

try:
    if args == ["netns", "list"]:
        result = "\n".join(data["namespaces"])
    elif args[:2] == ["netns", "add"]:
        name = args[2]
        if name in data["namespaces"]:
            raise ValueError("namespace exists")
        data["namespaces"][name] = {"links": {"lo": {"ifname": "lo", "ifindex": 1, "flags": ["UP"]}}, "addresses": [], "routes": [], "sysctl": {}}
        mount = pathlib.Path(os.environ["MEDODPI_FAKE_MOUNTS"]) / name
        mount.parent.mkdir(parents=True, exist_ok=True)
        mount.write_text("owned namespace")
    elif args[:2] == ["netns", "pids"]:
        result = data.get("pids", {}).get(args[2], "")
    elif args[:2] == ["netns", "delete"]:
        name = args[2]
        if name not in data["namespaces"]:
            raise ValueError("namespace absent")
        del data["namespaces"][name]
        (pathlib.Path(os.environ["MEDODPI_FAKE_MOUNTS"]) / name).unlink()
    elif args[:2] == ["netns", "set"] and namespace:
        data["namespaces"][namespace].setdefault("ids", {})[args[2]] = int(args[3])
    elif args[:2] == ["netns", "exec"]:
        name, command = args[2], args[3:]
        if command[:1] == ["ethtool"]:
            pass
        elif command[:2] == ["sysctl", "-qw"]:
            key, value = command[2].split("=", 1)
            data["namespaces"][name]["sysctl"][key] = value
        elif command[:2] == ["sysctl", "-n"]:
            result = data["namespaces"][name]["sysctl"].get(command[2], "0")
        else:
            raise ValueError("unsupported exec " + repr(command))
    elif args[:2] == ["link", "add"]:
        first, second = args[2], args[-1]
        if first in store or second in store:
            raise ValueError("existing link")
        index = data["nextindex"]
        data["nextindex"] += 2
        for name, n, peer in ((first, index, index + 1), (second, index + 1, index)):
            store[name] = {"ifname": name, "ifindex": n, "link_index": peer, "flags": [], "linkinfo": {"info_kind": "veth"}}
    elif args[:2] == ["link", "set"]:
        parts = args[2:]
        if parts[0] == "dev":
            parts = parts[1:]
        name, operation = parts[:2]
        link = link_for(name)
        if operation == "alias":
            link["ifalias"] = parts[2]
        elif operation == "up":
            link["flags"] = ["UP"]
        elif operation == "name":
            new = parts[2]
            store[new] = store.pop(name)
            store[new]["ifname"] = new
        elif operation == "netns":
            dest = parts[2]
            data["namespaces"][dest]["links"][name] = store.pop(name)
        else:
            raise ValueError("unsupported link operation")
    elif args[:2] == ["link", "delete"]:
        name = args[-1]
        link = link_for(name)
        del store[name]
        # Deleting one veth endpoint deletes its peer, including across netns.
        for links in [data["host"]] + [n["links"] for n in data["namespaces"].values()]:
            for other in list(links):
                if links[other].get("ifindex") == link.get("link_index"):
                    del links[other]
    elif args[:2] == ["link", "show"]:
        selected = list(store.values())
        if "dev" in args:
            selected = [link_for(args[args.index("dev") + 1])]
        if json_mode:
            selected = json.loads(json.dumps(selected))
            for link in selected:
                for n, ns in data["namespaces"].items():
                    if any(v.get("ifindex") == link.get("link_index") for v in ns["links"].values()):
                        link["link_netnsid"] = data["namespaces"].get(namespace, {}).get("ids", {}).get(n, -1)
            result = selected
        else:
            result = "\n".join(str(link["ifindex"]) + ": " + link["ifname"] + ": <UP> alias " + link.get("ifalias", "") for link in selected)
    elif args[:2] == ["addr", "add"]:
        address = args[2]
        dev = args[-1]
        host, prefix = address.split("/")
        data["namespaces"][namespace]["addresses"].append({"ifname": dev, "addr_info": [{"family": "inet", "local": host, "prefixlen": int(prefix)}]})
        subnet = ".".join(host.split(".")[:3]) + ".0/" + prefix
        data["namespaces"][namespace]["routes"].append({"dst": subnet, "dev": dev})
    elif args == ["addr", "show"]:
        result = data["namespaces"][namespace]["addresses"]
    elif args[:2] == ["route", "add"]:
        dst, gateway = args[2], args[4]
        dev = "c0" if namespace == "mdpi-client" else "s0"
        data["namespaces"][namespace]["routes"].append({"dst": dst, "gateway": gateway, "dev": dev})
    elif args[:1] in (["-4"], ["-6"]):
        family, rest = args[0], args[1:]
        if rest[:2] == ["rule", "show"]:
            result = [{"priority": 0, "src": "all", "table": "local"}, {"priority": 32766, "src": "all", "table": "main"}]
            if family == "-4":
                result.append({"priority": 32767, "src": "all", "table": "default"})
        elif rest[:2] == ["route", "show"]:
            routes = data["namespaces"][namespace]["routes"] if family == "-4" else data["namespaces"][namespace].get("routes6", [])
            result = [r for r in routes if r["dst"] == "default"] if rest[-1] == "default" else routes
        else:
            raise ValueError("unsupported family command")
    else:
        raise ValueError("unsupported fake ip invocation " + repr(args))
except (ValueError, KeyError) as error:
    print(str(error), file=sys.stderr)
    code = 1
save()
if result is not None:
    if isinstance(result, (list, dict)):
        print(json.dumps(result))
    else:
        print(result)
raise SystemExit(code)
