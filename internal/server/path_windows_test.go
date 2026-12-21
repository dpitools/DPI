package server

import "testing"

func TestWindowsCapturePathContainment(t *testing.T) {
	root := `C:\MedoDPI\data`
	for _, path := range []string{`C:\MedoDPI\data\capture.pcap`, `C:\MedoDPI\data\..captures\capture.pcap`} {
		if !pathWithinRoot(root, path) {
			t.Fatalf("valid capture rejected: %s", path)
		}
	}
	for _, path := range []string{`C:\MedoDPI\capture.pcap`, `C:\MedoDPI\data-other\capture.pcap`, `D:\capture.pcap`} {
		if pathWithinRoot(root, path) {
			t.Fatalf("capture outside the data directory accepted: %s", path)
		}
	}
}
