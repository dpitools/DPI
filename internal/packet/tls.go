package packet

import "fmt"

func TLS(b []byte, base int) ([]Field, []string) {
	report := AnalyzeTLS(b, base)
	fields := []Field{}
	for _, r := range report.Records {
		fields = append(fields, F("Record type", r.Type, r.Offset, 1), F("Record version", fmt.Sprintf("0x%04x", r.Version), r.Offset+1, 2), F("Record length", r.ContentLength, r.Offset+3, 2))
	}
	for _, h := range report.Handshakes {
		if h.PacketOffset != nil {
			fields = append(fields, h.Fields...)
		}
	}
	return fields, append(report.Warnings, report.Errors...)
}
