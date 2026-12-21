package laboratory

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func ownedState(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		t.Skip("root ownership fixture requires root on native Unix")
	}
	root := t.TempDir()
	if e := os.Chmod(root, 0700); e != nil && runtime.GOOS != "windows" {
		t.Fatal(e)
	}
	token := strings.Repeat("a", 32)
	values := map[string]string{"owner": "medodpi-v1\n", "token": token, "ready": "ready", "namespaces": "mdpi-client|1\nmdpi-dpi|2\nmdpi-server|3\n", "host-links": "mdpi-c|10|medodpi:" + token + ":mdpi-c\nmdpi-ml|11|medodpi:" + token + ":mdpi-ml\nmdpi-mr|12|medodpi:" + token + ":mdpi-mr\nmdpi-s|13|medodpi:" + token + ":mdpi-s\n"}
	for name, value := range values {
		if e := os.WriteFile(filepath.Join(root, name), []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return root
}
func TestOwnershipRequiresCompletedConsistentManifests(t *testing.T) {
	for _, mutate := range []func(string){
		func(root string) { _ = os.WriteFile(filepath.Join(root, "owner"), []byte("not-owned"), 0600) },
		func(root string) { _ = os.Remove(filepath.Join(root, "ready")) },
		func(root string) { _ = os.WriteFile(filepath.Join(root, "token"), []byte("x"), 0600) },
		func(root string) {
			_ = os.WriteFile(filepath.Join(root, "namespaces"), []byte("mdpi-client|1\nmdpi-client|2\nmdpi-server|3"), 0600)
		},
		func(root string) {
			_ = os.WriteFile(filepath.Join(root, "host-links"), []byte("unrelated|1|bad"), 0600)
		},
	} {
		root := ownedState(t)
		if _, e := readOwnedLab(root); e != nil {
			t.Fatal("valid ownership rejected", e)
		}
		mutate(root)
		if _, e := readOwnedLab(root); e == nil {
			t.Fatal("invalid ownership accepted")
		}
	}
}
func TestLabSnapshotRejectsIPv6DefaultAndRemainsUnverified(t *testing.T) {
	root := ownedState(t)
	commands := []string{}
	badIPv6 := false
	run := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		command := strings.Join(args, " ")
		commands = append(commands, command)
		if strings.Contains(command, "route show default") {
			if badIPv6 && strings.Contains(command, "-6") {
				return []byte("default via fe80::1 dev c0"), nil
			}
			return nil, nil
		}
		names := map[string]map[string]string{"mdpi-client": {"c0": "mdpi-c"}, "mdpi-dpi": {"m0": "mdpi-ml", "m1": "mdpi-mr"}, "mdpi-server": {"s0": "mdpi-s"}}
		links := []map[string]any{{"ifname": "lo"}}
		for name, alias := range names[args[1]] {
			links = append(links, map[string]any{"ifname": name, "ifalias": "medodpi:" + strings.Repeat("a", 32) + ":" + alias, "linkinfo": map[string]any{"info_kind": "veth"}})
		}
		return json.Marshal(links)
	}
	status := verifyWith("linux", root, "fake-ip", run)
	if !status.Available || status.Verified || len(status.Checks) != 3 {
		t.Fatalf("quick snapshot mislabeled or failed: %+v", status)
	}
	for _, namespace := range namespaceNames {
		for _, family := range []string{"-4", "-6"} {
			want := fmt.Sprintf("-n %s %s route show default", namespace, family)
			found := false
			for _, command := range commands {
				found = found || command == want
			}
			if !found {
				t.Fatal("missing route validation", want)
			}
		}
	}
	badIPv6 = true
	status = verifyWith("linux", root, "fake-ip", run)
	if status.Verified || !strings.Contains(status.Reason, "-6 default route") {
		t.Fatalf("IPv6 escape not rejected %+v", status)
	}
	status = verifyWith("windows", root, "", run)
	if status.Available || status.Verified {
		t.Fatal("native Windows lab claimed")
	}
}
func TestAgentRoleFailsOnUnsupportedPlatformOrRole(t *testing.T) {
	if runtime.GOOS != "linux" {
		if VerifyAgentRole("server") == nil {
			t.Fatal("Windows agent accepted namespace role")
		}
	} else if VerifyAgentRole("unrelated") == nil {
		t.Fatal("invalid role")
	}
}
