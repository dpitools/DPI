package experiment

import (
	"encoding/binary"
	"github.com/google/gopacket/layers"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/tcpanalysis"
)

func init() { registerAdvanced(57, method57) }

func mssOption(value uint16) layers.TCPOption {
	b := make([]byte, 2)
	binary.BigEndian.PutUint16(b, value)
	return layers.TCPOption{OptionType: layers.TCPOptionKindMSS, OptionLength: 4, OptionData: b}
}

// method57 models peer-facing MSS advertisements independently of Window.
// Path MTU is an optional declared assumption; actual wire segmentation and
// kernel effective MSS remain unmeasured without an endpoint/capture adapter.
func method57(c Config) (advancedArtifacts, error) {
	c = defaults(c)
	if err := validateTCPResearch(c); err != nil {
		return advancedArtifacts{}, err
	}
	cfg := tcpResearchConfig(c)
	client, server := uint16(1460), uint16(1200)
	if cfg.ClientMSS != nil {
		client = *cfg.ClientMSS
	}
	if cfg.ServerMSS != nil {
		server = *cfg.ServerMSS
	}
	base := tcpControlSpecs(c)
	base[0].Options = []layers.TCPOption{mssOption(client)}
	base[1].Options = []layers.TCPOption{mssOption(server)}
	specs := append([]Spec(nil), base...)
	mtu := cfg.PathMTU
	offload := cfg.CaptureOffload
	switch c.Variant {
	case 1:
		cfg.IPVersion = 6
	case 2:
		specs[0].Options = nil
	case 3:
		specs[0].Options = nil
		specs[1].Options = nil
	case 4:
		specs[0].Options = []layers.TCPOption{mssOption(536)}
	case 5:
		specs[1].Options = []layers.TCPOption{mssOption(536)}
	case 7:
		specs[3].Options = []layers.TCPOption{{OptionType: 1}, {OptionType: 1}, {OptionType: 8, OptionLength: 10, OptionData: make([]byte, 8)}}
	case 8:
		specs[3].IPOptions = []layers.IPv4Option{{OptionType: 1}, {OptionType: 1}, {OptionType: 1}, {OptionType: 1}}
	case 9:
		specs[3].Payload = []byte("SMALL")
	case 10:
		specs[3].Payload = make([]byte, server)
	case 11:
		specs[3].Payload = make([]byte, server)
		q := specs[3]
		q.Payload = append([]byte(nil), q.Payload[:int(server)/2]...)
		z := q
		z.Seq += uint32(len(q.Payload))
		specs = append(specs, q, z)
	case 12:
		specs[3].Payload = make([]byte, 2000)
		if offload == "" {
			offload = "possible"
		}
	case 13:
		specs = append(specs[:1], specs[3])
	case 14:
		specs[0].Options = []layers.TCPOption{{OptionType: 2, OptionLength: 3, OptionData: []byte{1}}}
	case 15:
		specs[0].Options = []layers.TCPOption{mssOption(0)}
	case 16:
		if mtu == 0 {
			mtu = 576
		}
		specs[1].Options = []layers.TCPOption{mssOption(1460)}
		specs[3].Payload = make([]byte, 536)
	}
	if c.Variant == 6 {
		q := common(c)
		q.Server = true
		q.Seq = c.Ack
		q.Ack = c.Seq + uint32(len(specs[3].Payload))
		q.Payload = []byte("SERVER_DIRECTION")
		specs = append(specs, q)
	}
	if cfg.IPVersion == 6 {
		for i := range base {
			base[i].IPv6 = true
		}
		for i := range specs {
			specs[i].IPv6 = true
		}
	}
	a, err := tcpResearchArtifact(c, "TCP-MSS", base, specs)
	if err != nil {
		return a, err
	}
	observe := a.Observe
	a.Observe = func(r differential.Report) any {
		configured := []any{}
		for _, p := range r.Results {
			if v, ok := p.Fields["TCPState"].(tcpanalysis.Report); ok {
				ads, segments, complete := mssObservations(v, p.Profile, mtu, offload)
				configured = append(configured, map[string]any{"Profile": p.Profile, "Advertisements": ads, "Segments": segments, "CompleteObservation": complete, "MTUProvenance": "Configured/generated-fixture assumption, not path measurement"})
			}
		}
		return map[string]any{"Method": 57, "SharedObservations": observe(r), "ConfiguredMeasurements": configured}
	}
	return a, nil
}
