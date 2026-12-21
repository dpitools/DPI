package experiment

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"medodpi/internal/packet"
	"medodpi/internal/storage"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
)

func TestExactly57MethodFilesAndExecutableMappings(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Dir(file)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`^method[0-9]+\.go$`)
	files := map[string]bool{}
	for _, entry := range entries {
		if pattern.MatchString(entry.Name()) {
			files[entry.Name()] = true
		}
	}
	if len(files) != MethodCount {
		t.Fatalf("expected exactly %d numbered implementation files, found %d", MethodCount, len(files))
	}
	for id := 1; id <= MethodCount; id++ {
		name := fmt.Sprintf("method%02d.go", id)
		if !files[name] {
			t.Fatal("missing", name)
		}
		syntax, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		implemented := false
		for _, decl := range syntax.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == fmt.Sprintf("method%02d", id) && fn.Body != nil && len(fn.Body.List) > 0 {
				implemented = true
			}
		}
		if !implemented {
			t.Fatal("missing method function in", name)
		}
		if id <= 23 && id != 12 && builders[id] == nil {
			t.Fatal("packet method unregistered", id)
		}
		if id >= 24 && id != 42 && advancedBuilders[id] == nil {
			t.Fatal("protocol method unregistered", id)
		}
	}
	if len(builders) != 22 || len(advancedBuilders) != MethodCount-24 {
		t.Fatalf("unexpected implementation counts: packet=%d advanced=%d", len(builders), len(advancedBuilders))
	}
}

func TestEveryOriginalMethodBehaviorAndScheduledState(t *testing.T) {
	for id := 1; id <= 23; id++ {
		if id == 12 {
			continue
		} // Dedicated adaptive history/selection tests cover method12.
		t.Run(fmt.Sprintf("method%02d", id), func(t *testing.T) {
			c := defaults(Config{Method: id, Trials: 1, Scale: 2})
			frames, err := Build(c)
			if err != nil {
				t.Fatal(err)
			}
			baseline, err := Baseline(c)
			if err != nil {
				t.Fatal(err)
			}
			if b := Simulate(baseline, "strict"); b.Accepted != 4 {
				t.Fatal("normal control rejected")
			}
			packets := make([]*packet.Packet, len(frames))
			for i, f := range frames {
				packets[i] = packet.Decode(f.Bytes, f.Info, layers.LinkTypeEthernet, uint64(i+1))
			}
			p := packets[0]
			scenario, err := AnalyzeScenario(c, baseline, frames)
			if err != nil || len(scenario.Steps) == 0 {
				t.Fatalf("scenario: %v", err)
			}
			check := func(ok bool, detail string) {
				t.Helper()
				if !ok {
					t.Fatal(detail)
				}
			}
			switch id {
			case 1:
				check(p.Seq == c.Seq+(uint32(c.Window)<<c.Scale), "wrong window boundary")
				check(scenario.Steps[3].WindowCheck == "OUTSIDE_OBSERVED_WINDOW", "shared TCP window state not used")
			case 2:
				check(p.TTL == 1 && Simulate(frames, "strict").Rejected == 1, "TTL expiry hypothesis missing")
			case 3:
				check(p.Checksum != "valid" && Simulate(frames, "strict").Rejected == 1, "bad checksum accepted")
			case 4:
				decoded := gopacket.NewPacket(frames[0].Bytes, layers.LinkTypeEthernet, gopacket.Default)
				tcp := decoded.Layer(layers.LayerTypeTCP).(*layers.TCP)
				check(len(tcp.Options) > 0 && tcp.Options[0].OptionType == 19 && tcp.Options[0].OptionLength == 18 && bytes.Equal(tcp.Options[0].OptionData, make([]byte, 16)), "placeholder MD5 specimen malformed")
			case 5:
				check(p.TSval != nil && *p.TSval == c.TSval-10000, "timestamp not encoded")
				check(scenario.Steps[3].TimestampCheck == "OLDER_THAN_REFERENCE", "negotiated timestamp history missing")
			case 6:
				check(Simulate(frames, "permissive").StreamHash != Simulate(frames, "last-arrival").StreamHash, "overlap policies did not diverge")
			case 7:
				check(scenario.TLS != nil && scenario.TLS.Complete && len(scenario.TLS.Handshakes) > 0, "fragmented TLS handshake not reconstructed")
			case 8:
				check(p.Flags == "S" && p.Seq != c.Seq-1 && strings.Contains(scenario.Steps[0].Phase, "pre-handshake"), "false SYN scheduled incorrectly")
			case 9:
				check(p.Seq == c.Seq+(uint32(c.Window)<<c.Scale)+1 && scenario.Steps[3].WindowCheck == "OUTSIDE_OBSERVED_WINDOW", "resync insertion lacks window analysis")
			case 10:
				check(p.Flags == "R" && p.Checksum != "valid" && len(scenario.TCP.Responses) > 0, "RST teardown observations missing")
			case 11:
				check(len(packets) == 2 && p.Flags == "SA" && packets[1].Flags == "R" && strings.Contains(scenario.Steps[0].Phase, "reversal") && strings.Contains(scenario.Steps[4].Phase, "reset"), "reversal/reset ordering wrong")
			case 13:
				check(p.Source == "10.10.2.2" && p.Flags == "R" && packets[1].Flags == "S", "simultaneous-open transform wrong")
			case 14:
				check(p.Flags == "S" && packets[1].Flags == "S" && packets[1].PayloadLength == 1, "SYN load not separate event")
			case 15:
				check(p.Flags == "SA" && p.Ack != c.Seq, "bad-ACK control not corrupted")
			case 16:
				check(p.Ack != c.Seq && packets[1].Ack == c.Seq && packets[1].PayloadLength == 1, "bad-ACK/load ordering wrong")
			case 17:
				check(p.Window == 10 && p.Scale == nil && p.HeaderLength > 20, "window editing discarded preserved MSS")
			case 18:
				check(len(packets) == 3 && p.PayloadLength == 3 && bytes.Equal(p.Payload, packets[2].Payload), "triple-load packets differ")
			case 19:
				check(p.Flags == "" && packets[1].Flags == "SA", "null flags/control missing")
			case 20:
				check(bytes.HasPrefix(p.Payload, []byte("GET ")) && p.Checksum != "valid" && scenario.Recognition != nil, "fingerprint and checksum observations missing")
			case 21:
				check(len(packets) == 2 && p.Flags == "F" && strings.Contains(scenario.Steps[0].Phase, "pre-handshake"), "FINs scheduled after handshake")
			case 22:
				check(len(packets) == 9 && p.Flags == "A" && p.PayloadLength == 0 && scenario.Steps[2].Phase == "handshake ACK repetitions", "ACK budget sequence missing")
			case 23:
				check(len(packets) == 10 && p.Ack != c.Seq && packets[9].Ack == c.Seq && packets[9].Flags == "SA", "nine induced-reset stimuli lack valid recovery control")
			}
			if _, err := Build(Config{Method: id, Scale: 15}); err == nil {
				t.Fatal("invalid scale accepted")
			}
		})
	}
}

func TestEveryRegisteredMethodExecutesThroughOneManager(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	for id := 1; id <= MethodCount; id++ {
		t.Run(fmt.Sprintf("method%02d", id), func(t *testing.T) {
			c := Config{Method: id, Trials: 1}
			if id == 42 {
				c.Execution = "local-endpoint"
				c.Confirmed = true
			}
			r, err := m.Run(c)
			if err != nil {
				t.Fatal(err)
			}
			if r.Method != id || r.ID == "" || r.Ended.IsZero() || r.Assessment.Level == "" {
				t.Fatalf("invalid result: %+v", r)
			}
			if id >= 24 && id != 42 && r.MethodObservations == nil {
				t.Fatal("method-specific interpretation missing")
			}
			if _, err := db.Get("experiment", r.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Run(Config{Method: id, Trials: 101}); err == nil {
				t.Fatal("invalid repetition count accepted")
			}
		})
	}
}
