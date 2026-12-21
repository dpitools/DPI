package laboratory

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type helperFixture struct {
	dir, scripts, bin, python, bash, state, mounts, model string
	env                                                   []string
}

func shellPath(p string) string {
	p = filepath.ToSlash(p)
	if len(p) > 2 && p[1] == ':' {
		return "/" + strings.ToLower(p[:1]) + p[2:]
	}
	return p
}
func quoteShell(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func newHelperFixture(t *testing.T) *helperFixture {
	t.Helper()
	bash, e := exec.LookPath("bash")
	if runtime.GOOS == "windows" {
		bash = `C:\Program Files\Git\bin\bash.exe`
		if _, e = os.Stat(bash); e != nil {
			t.Skip("Git Bash is unavailable")
		}
	} else if e != nil {
		t.Skip("bash unavailable")
	}
	python := ""
	for _, candidate := range []string{"python", "python3"} {
		if path, err := exec.LookPath(candidate); err == nil {
			if _, err = exec.Command(path, "-c", "import sys;print(sys.executable)").Output(); err == nil {
				python = path
				break
			}
		}
	}
	if python == "" {
		t.Skip("usable Python unavailable")
	}
	root, e := filepath.Abs(filepath.Join("..", "..", "lab"))
	if e != nil {
		t.Fatal(e)
	}
	f := &helperFixture{dir: t.TempDir(), python: python, bash: bash}
	f.scripts = filepath.Join(f.dir, "lab")
	f.bin = filepath.Join(f.dir, "fakebin")
	f.state = filepath.Join(f.dir, "state")
	f.mounts = filepath.Join(f.dir, "mounts")
	f.model = filepath.Join(f.dir, "ip.json")
	for _, d := range []string{f.scripts, f.bin, f.mounts} {
		if e = os.MkdirAll(d, 0700); e != nil {
			t.Fatal(e)
		}
	}
	for _, name := range []string{"setup.sh", "verify.sh", "cleanup.sh", "common.sh", "verify_topology.py"} {
		b, e := os.ReadFile(filepath.Join(root, name))
		if e != nil {
			t.Fatal(e)
		}
		s := string(b)
		if name == "common.sh" {
			s = strings.ReplaceAll(s, "/run/medodpi-lab", shellPath(f.state))
			s = strings.ReplaceAll(s, "[[ $EUID -eq 0 ]]", "[[ 1 -eq 1 ]]")
		}
		if strings.HasSuffix(name, ".sh") {
			s = strings.ReplaceAll(s, "/var/run/netns", shellPath(f.mounts))
		} else {
			s = strings.ReplaceAll(s, "/var/run/netns", filepath.ToSlash(f.mounts))
			if runtime.GOOS == "windows" {
				command := fmt.Sprintf("value = subprocess.run((r'%s',r'%s',*args[1:]) if args[0]=='ip' else args,", filepath.ToSlash(f.bash), filepath.ToSlash(filepath.Join(f.bin, "ip")))
				s = strings.ReplaceAll(s, "value = subprocess.run(args,", command)
				s = strings.ReplaceAll(s, "mount.stat().st_ino == manifest[namespace]", "{\"mdpi-client\": 101, \"mdpi-dpi\": 102, \"mdpi-server\": 103}[namespace] == manifest[namespace]")
			}
		}
		if e = os.WriteFile(filepath.Join(f.scripts, name), []byte(s), 0700); e != nil {
			t.Fatal(e)
		}
	}
	fake, e := os.ReadFile(filepath.Join(root, "testdata", "fake_ip.py"))
	if e != nil {
		t.Fatal(e)
	}
	fakepath := filepath.Join(f.scripts, "fake_ip.py")
	if e = os.WriteFile(fakepath, fake, 0600); e != nil {
		t.Fatal(e)
	}
	wrapper := "#!/usr/bin/env bash\nexec " + quoteShell(shellPath(python)) + " " + quoteShell(shellPath(fakepath)) + " \"$@\"\n"
	if e = os.WriteFile(filepath.Join(f.bin, "ip"), []byte(wrapper), 0700); e != nil {
		t.Fatal(e)
	}
	pywrapper := "#!/usr/bin/env bash\nexec " + quoteShell(shellPath(python)) + " \"$@\"\n"
	if e = os.WriteFile(filepath.Join(f.bin, "python3"), []byte(pywrapper), 0700); e != nil {
		t.Fatal(e)
	}
	if runtime.GOOS == "windows" {
		// Git Bash cannot chmod sandbox-managed NTFS temp files. Only this fake
		// harness substitutes POSIX permission metadata; production files are untouched.
		mkdir := `#!/usr/bin/env bash
if [[ ${1:-} == -m ]]; then shift 2; fi
exec /usr/bin/mkdir "$@"
`
		stat := `#!/usr/bin/env bash
if [[ ${1:-} == -Lc && ${2:-} == %i ]]; then
 case ${@: -1} in */mdpi-client) echo 101;; */mdpi-dpi) echo 102;; */mdpi-server) echo 103;; *) exit 1;; esac
 exit 0
fi
if [[ ${1:-} == -c && ${2:-} == %a ]]; then if [[ -d ${@: -1} ]]; then echo 700; else echo 600; fi; exit 0; fi
if [[ ${1:-} == -c && ${2:-} == %u ]]; then echo "$EUID"; exit 0; fi
exec /usr/bin/stat "$@"
`
		if e = os.WriteFile(filepath.Join(f.bin, "mkdir"), []byte(mkdir), 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(f.bin, "stat"), []byte(stat), 0700); e != nil {
			t.Fatal(e)
		}
	}
	f.env = append(os.Environ(), "MEDODPI_FAKE_STATE="+f.model, "MEDODPI_FAKE_MOUNTS="+f.mounts, "MEDODPI_TEST_BIN="+f.bin)
	f.save(t, map[string]any{"namespaces": map[string]any{}, "host": map[string]any{"unrelated0": map[string]any{"ifname": "unrelated0", "ifindex": 2}}, "nextindex": 10, "calls": []any{}})
	return f
}
func (f *helperFixture) save(t *testing.T, value map[string]any) {
	t.Helper()
	b, e := json.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(f.model, b, 0600); e != nil {
		t.Fatal(e)
	}
}
func (f *helperFixture) load(t *testing.T) map[string]any {
	t.Helper()
	b, e := os.ReadFile(f.model)
	if e != nil {
		t.Fatal(e)
	}
	var value map[string]any
	if e = json.Unmarshal(b, &value); e != nil {
		t.Fatal(e)
	}
	return value
}
func (f *helperFixture) run(t *testing.T, name string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	script := filepath.Join(f.scripts, name)
	command := "export PATH=\"$(cygpath -u \"$MEDODPI_TEST_BIN\"):$PATH\"; exec bash " + quoteShell(shellPath(script))
	if runtime.GOOS != "windows" {
		command = "export PATH=\"$MEDODPI_TEST_BIN:$PATH\"; exec bash " + quoteShell(script)
	}
	cmd := exec.CommandContext(ctx, f.bash, "-c", command)
	cmd.Env = f.env
	b, e := cmd.CombinedOutput()
	return string(b), e
}
func TestLabHelpersSyntaxAndRollbackPreservesUnrelatedResources(t *testing.T) {
	for _, fail := range [][]string{{"link", "add", "mdpi-mr", "type", "veth", "peer", "name", "mdpi-s"}, {"link", "set", "mdpi-c", "netns", "mdpi-client"}} {
		f := newHelperFixture(t)
		v := f.load(t)
		v["fail_match"] = fail
		f.save(t, v)
		output, e := f.run(t, "setup.sh")
		if e == nil || !strings.Contains(output, "injected ip failure") {
			t.Fatalf("failure injection was not reached: %v %s", e, output)
		}
		v = f.load(t)
		if len(v["namespaces"].(map[string]any)) != 0 || len(v["host"].(map[string]any)) != 1 {
			t.Fatalf("partial setup leaked or deleted unrelated resources: %s\n%s", e, output)
		}
		if _, e = os.Stat(f.state); !os.IsNotExist(e) {
			t.Fatalf("completed rollback left ownership state: %v\n%s", e, output)
		}
	}
}
func TestLabCleanupPreflightsAllNamespacesBeforeDeleting(t *testing.T) {
	f := newHelperFixture(t)
	if output, e := f.run(t, "setup.sh"); e != nil {
		t.Fatalf("fake setup failed: %v\n%s", e, output)
	}
	v := f.load(t)
	v["pids"] = map[string]any{"mdpi-server": "12345"}
	f.save(t, v)
	output, e := f.run(t, "cleanup.sh")
	if e == nil {
		t.Fatal("busy last namespace accepted")
	}
	v = f.load(t)
	if len(v["namespaces"].(map[string]any)) != 3 {
		t.Fatalf("cleanup partly deleted before busy preflight: %s", output)
	}
	delete(v, "pids")
	f.save(t, v)
	if output, e = f.run(t, "cleanup.sh"); e != nil {
		t.Fatalf("cleanup failed: %v %s", e, output)
	}
	v = f.load(t)
	if len(v["namespaces"].(map[string]any)) != 0 || len(v["host"].(map[string]any)) != 1 {
		t.Fatal("cleanup resource mismatch")
	}
}
func TestLabSetupRefusesExistingHostNamesAndVerificationRejectsTopologyChanges(t *testing.T) {
	f := newHelperFixture(t)
	v := f.load(t)
	v["host"].(map[string]any)["mdpi-c"] = map[string]any{"ifname": "mdpi-c", "ifindex": 20}
	f.save(t, v)
	if output, e := f.run(t, "setup.sh"); e == nil {
		t.Fatalf("existing temporary name was overwritten: %s", output)
	}
	v = f.load(t)
	if len(v["namespaces"].(map[string]any)) != 0 || len(v["host"].(map[string]any)) != 2 {
		t.Fatal("preflight changed resources")
	}
	f = newHelperFixture(t)
	if output, e := f.run(t, "setup.sh"); e != nil {
		t.Fatalf("setup: %v %s", e, output)
	}
	if output, e := f.run(t, "verify.sh"); e != nil {
		t.Fatalf("verify: %v %s", e, output)
	}
	v = f.load(t)
	client := v["namespaces"].(map[string]any)["mdpi-client"].(map[string]any)
	client["routes6"] = []any{map[string]any{"dst": "default", "dev": "c0"}}
	f.save(t, v)
	if output, e := f.run(t, "verify.sh"); e == nil {
		t.Fatalf("IPv6 escape route accepted: %s", output)
	}
	delete(client, "routes6")
	client["links"].(map[string]any)["c0"].(map[string]any)["link_index"] = 9999
	f.save(t, v)
	if output, e := f.run(t, "verify.sh"); e == nil {
		t.Fatalf("wrong veth peer accepted: %s", output)
	}
}
func TestLabScriptsHaveValidBashSyntax(t *testing.T) {
	f := newHelperFixture(t)
	for _, name := range []string{"setup.sh", "verify.sh", "cleanup.sh", "common.sh"} {
		cmd := exec.Command(f.bash, "-n", shellPath(filepath.Join(f.scripts, name)))
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s: %v %s", name, e, b)
		}
	}
}

func TestLabCleanupRefusesChangedNamespaceIdentity(t *testing.T) {
	f := newHelperFixture(t)
	if output, e := f.run(t, "setup.sh"); e != nil {
		t.Fatalf("setup: %v %s", e, output)
	}
	path := filepath.Join(f.state, "namespaces")
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	parts := strings.Split(lines[2], "|")
	lines[2] = parts[0] + "|999999999"
	if e = os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if output, e := f.run(t, "cleanup.sh"); e == nil {
		t.Fatalf("changed inode cleanup accepted: %s", output)
	}
	if len(f.load(t)["namespaces"].(map[string]any)) != 3 {
		t.Fatal("identity rejection deleted resources")
	}
}
