package laboratory

import (
	"context"
	"encoding/json"
	"fmt"
	"medodpi/internal/platform"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const labState = "/run/medodpi-lab"

var namespaceNames = []string{"mdpi-client", "mdpi-dpi", "mdpi-server"}
var ownerToken = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Status struct {
	Available, Verified bool
	Reason              string
	Checks, Namespaces  []string
}
type ownedLab struct {
	Token      string
	Namespaces map[string]string
}

func readOwnedLab(root string) (ownedLab, error) {
	out := ownedLab{Namespaces: map[string]string{}}
	info, e := os.Lstat(root)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return out, fmt.Errorf("owned laboratory state directory is missing or linked")
	}
	if e = validateStateOwner(info); e != nil {
		return out, e
	}
	values := map[string]string{}
	for _, name := range []string{"owner", "token", "namespaces", "host-links", "ready"} {
		path := filepath.Join(root, name)
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 || st.Size() > 16384 {
			return out, fmt.Errorf("laboratory ownership manifest %s is missing, linked, or invalid", name)
		}
		if err = validateManifestOwner(st); err != nil {
			return out, err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return out, err
		}
		values[name] = strings.TrimSpace(string(b))
	}
	if values["owner"] != "medodpi-v1" || values["ready"] != "ready" || !ownerToken.MatchString(values["token"]) {
		return out, fmt.Errorf("laboratory ownership marker/token or completed setup marker is invalid")
	}
	out.Token = values["token"]
	for _, line := range strings.Split(values["namespaces"], "\n") {
		fields := strings.Split(line, "|")
		if len(fields) != 2 || out.Namespaces[fields[0]] != "" {
			return out, fmt.Errorf("invalid namespace ownership manifest")
		}
		valid := false
		for _, name := range namespaceNames {
			valid = valid || fields[0] == name
		}
		if !valid {
			return out, fmt.Errorf("unexpected namespace in ownership manifest")
		}
		inode, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil || inode == 0 {
			return out, fmt.Errorf("invalid namespace identity")
		}
		out.Namespaces[fields[0]] = fields[1]
	}
	if len(out.Namespaces) != 3 {
		return out, fmt.Errorf("namespace ownership manifest is incomplete")
	}
	links := map[string]bool{}
	for _, line := range strings.Split(values["host-links"], "\n") {
		fields := strings.Split(line, "|")
		if len(fields) != 3 {
			return out, fmt.Errorf("invalid link ownership manifest")
		}
		name := fields[0]
		if links[name] || name != "mdpi-c" && name != "mdpi-ml" && name != "mdpi-mr" && name != "mdpi-s" {
			return out, fmt.Errorf("unexpected or duplicate owned link")
		}
		index, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil || index == 0 || fields[2] != "medodpi:"+out.Token+":"+name {
			return out, fmt.Errorf("invalid link identity")
		}
		links[name] = true
	}
	if len(links) != 4 {
		return out, fmt.Errorf("link ownership manifest is incomplete")
	}
	return out, nil
}

type labCommand func(context.Context, string, ...string) ([]byte, error)

func Verify() Status {
	return verifyWith(runtime.GOOS, labState, platform.Find("ip"), func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return platform.Command(ctx, name, args...).Output()
	})
}
func verifyWith(goos, root, ip string, run labCommand) Status {
	s := Status{Available: goos == "linux", Checks: []string{}, Namespaces: append([]string{}, namespaceNames...)}
	if !s.Available {
		s.Reason = "Linux network namespaces and NFQUEUE are unavailable on this OS. Use native Ubuntu or a Linux VM."
		return s
	}
	owner, e := readOwnedLab(root)
	if e != nil {
		s.Reason = e.Error() + ". Run the separate lab helper; the browser service never elevates itself."
		return s
	}
	if ip == "" {
		s.Reason = "iproute2 is not installed"
		return s
	}
	expected := map[string]map[string]string{"mdpi-client": {"c0": "mdpi-c"}, "mdpi-dpi": {"m0": "mdpi-ml", "m1": "mdpi-mr"}, "mdpi-server": {"s0": "mdpi-s"}}
	command := func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return run(ctx, ip, args...)
	}
	for _, n := range s.Namespaces {
		for _, family := range []string{"-4", "-6"} {
			b, e := command("-n", n, family, "route", "show", "default")
			if e != nil || len(strings.TrimSpace(string(b))) > 0 {
				s.Reason = fmt.Sprintf("Namespace %s is unavailable or has an unexpected %s default route", n, family)
				return s
			}
		}
		b, e := command("-n", n, "-j", "-d", "link", "show")
		if e != nil {
			s.Reason = "Namespace link discovery failed: " + n
			return s
		}
		var links []struct {
			IfName   string `json:"ifname"`
			IfAlias  string `json:"ifalias"`
			LinkInfo struct {
				Kind string `json:"info_kind"`
			} `json:"linkinfo"`
		}
		if json.Unmarshal(b, &links) != nil || len(links) != len(expected[n])+1 {
			s.Reason = "Unexpected or missing namespace interfaces: " + n
			return s
		}
		seen := map[string]bool{}
		for _, link := range links {
			if seen[link.IfName] {
				s.Reason = "Duplicate interface discovery: " + n
				return s
			}
			seen[link.IfName] = true
			if link.IfName == "lo" {
				continue
			}
			alias, ok := expected[n][link.IfName]
			if !ok || link.LinkInfo.Kind != "veth" || link.IfAlias != "medodpi:"+owner.Token+":"+alias {
				s.Reason = "Interface ownership/type mismatch: " + n + "/" + link.IfName
				return s
			}
		}
		if !seen["lo"] {
			s.Reason = "Namespace loopback interface is missing: " + n
			return s
		}
		s.Checks = append(s.Checks, n+": owned veth names/types; no IPv4/IPv6 default routes")
	}
	s.Reason = "Ownership, interface identities and IPv4/IPv6 default-route checks passed. Full reciprocal peer/address/policy-route validation requires sudo bash lab/verify.sh; firewall/NFQUEUE and actual endpoint connectivity remain unvalidated. Active method execution remains disabled."
	// A quick, unprivileged browser snapshot cannot establish complete lab readiness.
	s.Verified = false
	return s
}
