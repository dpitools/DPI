#!/usr/bin/env python3
"""Opt-in, root-only disposable local fixtures; never tests a public server.
Builds the Method 1 test binary, creates isolated veth + WireGuard namespaces,
and runs client profiles A/B/C. The echo socket exists only as a QA fixture.
"""
import json
import os
import pathlib
import subprocess
import tempfile
import uuid

ROOT = pathlib.Path(__file__).resolve().parents[1]
if os.geteuid() != 0:
    raise SystemExit("This isolated namespace QA helper requires root, not the browser app.")


def run(args, **kwargs):
    return subprocess.run(args, check=True, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE, text=True, **kwargs)


def main():
    created = []
    fixture = None
    with tempfile.TemporaryDirectory(prefix="medodpi-method01-qa-") as temporary:
        temporary = pathlib.Path(temporary)
        binary = temporary / "client.test"
        run(["go", "test", "-c", "-o", str(binary), "./internal/experiment/method01"], cwd=ROOT)
        tag = uuid.uuid4().hex[:6]
        client, peer = "m1qa-c-" + tag, "m1qa-p-" + tag
        try:
            for ns in (client, peer):
                run(["ip", "netns", "add", ns])
                created.append(ns)
            # Create the pair entirely inside the new owned namespaces.
            run(["ip", "-n", client, "link", "add", "m1qa0", "type", "veth",
                 "peer", "name", "m1qa0", "netns", peer])
            for ns, address in ((client, "10.231.47.1/24"), (peer, "10.231.47.2/24")):
                run(["ip", "-n", ns, "addr", "add", address, "dev", "m1qa0"])
                run(["ip", "-n", ns, "link", "set", "m1qa0", "up"])
                run(["ip", "-n", ns, "link", "set", "lo", "up"])
            program = '''import socket,threading
s=socket.socket();s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
s.bind(("0.0.0.0",18080));s.listen()
def echo(c):
 try:
  c.settimeout(8);data=b""
  while True:
   b=c.recv(2048)
   if not b:break
   data+=b
  c.sendall(data)
 finally:c.close()
while True:
 c,_=s.accept();threading.Thread(target=echo,args=(c,),daemon=True).start()
'''
            fixture = subprocess.Popen(["ip", "netns", "exec", peer, "python3", "-u", "-c", program],
                                       stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
            verify(binary, client, "DIRECT", "10.231.47.2", "m1qa0")
            # Keys and interfaces exist only for these disposable namespaces.
            public = {}
            for ns, address in ((client, "10.232.47.1/24"), (peer, "10.232.47.2/24")):
                key = run(["wg", "genkey"]).stdout
                keyfile = temporary / ns
                keyfile.write_text(key)
                keyfile.chmod(0o600)
                public[ns] = run(["wg", "pubkey"], input=key).stdout.strip()
                run(["ip", "-n", ns, "link", "add", "wgqa0", "type", "wireguard"])
                run(["ip", "netns", "exec", ns, "wg", "set", "wgqa0", "listen-port", "51820",
                     "private-key", str(keyfile)])
                run(["ip", "-n", ns, "addr", "add", address, "dev", "wgqa0"])
                run(["ip", "-n", ns, "link", "set", "wgqa0", "up"])
            for ns, other, endpoint in ((client, peer, "10.231.47.2:51820"),
                                        (peer, client, "10.231.47.1:51820")):
                run(["ip", "netns", "exec", ns, "wg", "set", "wgqa0", "peer", public[other],
                     "allowed-ips", "10.232.47.0/24", "endpoint", endpoint])
            verify(binary, client, "VPN", "10.232.47.2", "wgqa0")
        finally:
            if fixture:
                fixture.terminate()
                try:
                    fixture.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    fixture.kill()
                    fixture.wait()
            for ns in reversed(created):
                run(["ip", "netns", "delete", ns])


def verify(binary, client, mode, ip, iface):
    output = ROOT / "data" / "method01-verification" / mode
    output.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, MEDODPI_METHOD01_TEST_IP=ip,
               MEDODPI_METHOD01_TEST_INTERFACE=iface,
               MEDODPI_METHOD01_TEST_PHYSICAL="m1qa0",
               MEDODPI_METHOD01_TEST_MODE=mode,
               MEDODPI_METHOD01_TEST_VPN_PEER="10.231.47.2",
               MEDODPI_METHOD01_TEST_RESULTS=str(output))
    result = subprocess.run(["ip", "netns", "exec", client, str(binary),
                             "-test.run", "^TestLiveProfilesOnOwnedFixture$", "-test.v"],
                            env=env, text=True, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, timeout=55)
    (output / "test-output.txt").write_text(result.stdout)
    print(result.stdout, flush=True)
    if result.returncode:
        raise SystemExit(result.returncode)
    for profile in ("A", "B", "C"):
        r = json.loads((output / profile / "report.json").read_text())
        print(mode, profile, r["Status"], [(c["Location"], c["Direction"], c["Packets"])
                                           for c in r["Captures"]], flush=True)


if __name__ == "__main__":
    main()
