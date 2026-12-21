package packet

func TLSStream(b []byte) ([]Field, []string) {
	report := AnalyzeTLS(b, 0)
	fields := []Field{F("Reassembled TLS records", len(report.Records), 0, 0)}
	for _, h := range report.Handshakes {
		for _, f := range h.Fields {
			f.Offset = 0
			f.Length = 0
			fields = append(fields, f)
		}
	}
	return fields, append(report.Warnings, report.Errors...)
}
