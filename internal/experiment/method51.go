package experiment

func init() { registerAdvanced(51, method51) }

// injectTLSRecords is also applied to a real loopback client's ClientHello;
// endpoint handshake success is measured independently of structural parsing.
func injectTLSRecords(hello []byte, variant int) []byte {
	ordinary := tlsRecords(hello, 0, false)
	alert := []byte{21, 3, 3, 0, 2, 1, 90}
	ccs := []byte{20, 3, 3, 0, 1, 1}
	switch variant {
	case 0:
		return ordinary
	case 1:
		return append(alert, ordinary...)
	case 2:
		split := min(16, len(hello))
		first := tlsRecords(hello[:split], 0, false)
		first = append(first, alert...)
		return append(first, tlsRecords(hello[split:], 0, false)...)
	case 3:
		return append(ccs, ordinary...)
	case 4:
		return append(ordinary, alert...)
	case 5:
		return ordinary[:len(ordinary)-1]
	case 6:
		ordinary[3] = 0xff
		ordinary[4] = 0xff
		return ordinary
	case 7:
		return append([]byte{23, 3, 3, 0, 1, 0}, ordinary...)
	}
	return ordinary
}
func method51(c Config) (advancedArtifacts, error) {
	a, hello, err := tlsArtifact(c, 0)
	if err != nil {
		return a, err
	}
	a.Input = injectTLSRecords(hello, c.Variant)
	a.Observe = tlsSequenceObservation
	return a, nil
}
