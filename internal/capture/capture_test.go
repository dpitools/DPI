package capture_test

import (
	"bytes"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"medodpi/internal/capture"
	"medodpi/internal/experiment"
	"os"
	"path/filepath"
	"testing"
)

func TestPCAPAndPCAPNGImport(t *testing.T) {
	frames, _ := experiment.Baseline(experiment.Config{})
	for _, ng := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "test.pcap")
		if ng {
			var b bytes.Buffer
			w, e := pcapgo.NewNgWriter(&b, layers.LinkTypeEthernet)
			if e != nil {
				t.Fatal(e)
			}
			for _, f := range frames {
				if e = w.WritePacket(f.Info, f.Bytes); e != nil {
					t.Fatal(e)
				}
			}
			w.Flush()
			os.WriteFile(path, b.Bytes(), 0600)
		} else if e := experiment.WriteCapture(path, frames); e != nil {
			t.Fatal(e)
		}
		m := capture.New(dir)
		if e := m.Import(path, "test.pcap"); e != nil {
			t.Fatal(e)
		}
		if m.Status().Packets != 4 {
			t.Fatal("capture packets not decoded")
		}
		rows, n, e := m.Packets("tcp.flags.syn == 1", 0, 0, 100)
		if e != nil || n != 2 || len(rows) != 2 {
			t.Fatal("display-filter import query", n, e)
		}
		if len(m.Flows()) != 1 || !m.Flows()[0].Handshake {
			t.Fatal("shared TCP engine did not see imported handshake")
		}
		f, ok := m.File(m.Status().FileID)
		if !ok || f.Size == 0 {
			t.Fatal("archive metadata missing")
		}
	}
}
func TestNewManagerQueriesAreSafe(t *testing.T) {
	m := capture.New(t.TempDir())
	rows, count, e := m.Packets("", 0, 0, 500)
	if e != nil || count != 0 || len(rows) != 0 {
		t.Fatal("empty session query")
	}
}
func TestMalformedPCAPNGIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.pcapng")
	os.WriteFile(path, []byte{10, 13, 13, 10, 255, 255, 255, 127, 77, 60, 43, 26}, 0600)
	if capture.ValidateFile(path) == nil {
		t.Fatal("enormous malformed block accepted")
	}
}

func TestRetainedExportRoundTrip(t *testing.T) {
	frames, _ := experiment.Baseline(experiment.Config{})
	dir := t.TempDir()
	path := filepath.Join(dir, "source.pcap")
	experiment.WriteCapture(path, frames)
	m := capture.New(dir)
	if e := m.Import(path, "source.pcap"); e != nil {
		t.Fatal(e)
	}
	rows, e := m.Snapshot("tcp.flags.syn == 1", nil)
	if e != nil || len(rows) != 2 {
		t.Fatal("selection")
	}
	for _, format := range []string{"pcap", "pcapng"} {
		var b bytes.Buffer
		if e = capture.Export(&b, rows, format); e != nil {
			t.Fatal(e)
		}
		reader, e := capture.NewReader(bytes.NewReader(b.Bytes()))
		if e != nil {
			t.Fatal(e)
		}
		for i := 0; i < 2; i++ {
			_, _, _, e = reader.Read()
			if e != nil {
				t.Fatal("export was not readable", e)
			}
		}
	}
}

func TestCaptureContextSurvivesImportMetadata(t *testing.T) {
	frames, _ := experiment.Baseline(experiment.Config{})
	dir := t.TempDir()
	path := filepath.Join(dir, "context.pcap")
	experiment.WriteCapture(path, frames)
	m := capture.New(dir)
	if e := m.SetContext("inner", "group-test", "instance-test"); e != nil {
		t.Fatal(e)
	}
	if e := m.Import(path, "context.pcap"); e != nil {
		t.Fatal(e)
	}
	if m.Status().Channel != "inner" || m.Status().CorrelationID != "group-test" {
		t.Fatal("capture channel metadata lost")
	}
	f, _ := m.File(m.Status().FileID)
	if f.Channel != "inner" || f.VPNSessionID != "instance-test" {
		t.Fatal("archive VPN correlation missing")
	}
}
