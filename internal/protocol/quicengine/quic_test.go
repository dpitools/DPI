package quicengine

import (
	"bytes"
	"context"
	"crypto/aes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"medodpi/internal/platform"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRFC9001InitialKeyAndHeaderProtectionVectors(t *testing.T) {
	// RFC 9001 Appendix A.1/A.2 values, independent of this implementation's
	// artifact builder. A successful self-roundtrip alone is not sufficient.
	k, e := deriveKeys(decodeHex("8394c8f03e515708"), false)
	if e != nil {
		t.Fatal(e)
	}
	if hexString(k.key) != "1f369613dd76d5467730efcbe3b1a22d" || hexString(k.iv) != "fa044b2f42a3fd3b46fb255c" || hexString(k.hp) != "9f50449e04a0e810283a1e9933adedd2" {
		t.Fatalf("RFC client keys differ: %+v", k)
	}
	server, e := deriveKeys(decodeHex("8394c8f03e515708"), true)
	if e != nil {
		t.Fatal(e)
	}
	if hexString(server.key) != "cf3a5331653c364c88f0f379b6067e37" || hexString(server.iv) != "0ac1493ca1905853b0bba03e" || hexString(server.hp) != "c206b8d9b9f0f37644430b490eeaa314" {
		t.Fatal("RFC server keys differ")
	}
	hp, _ := aes.NewCipher(k.hp)
	mask := make([]byte, 16)
	hp.Encrypt(mask, decodeHex("d1b1c98dd7689fb8ec11d242b123dc9b"))
	if hexString(mask[:5]) != "437b9aec36" {
		t.Fatalf("RFC header mask %x", mask)
	}
	header := decodeHex("c300000001088394c8f03e5157080000449e00000002")
	header[0] ^= mask[0] & 15
	for i := 0; i < 4; i++ {
		header[18+i] ^= mask[1+i]
	}
	if hexString(header) != "c000000001088394c8f03e5157080000449e7b9aec34" {
		t.Fatalf("RFC protected header %x", header)
	}
}
func TestAuthenticatedCasesAndArtifactIntegrity(t *testing.T) {
	for _, method := range []int{31, 32, 33, 34} {
		t.Run(fmt.Sprint(method), func(t *testing.T) {
			b, e := Case(method, 0)
			if e != nil {
				t.Fatal(e)
			}
			before := append([]byte(nil), b...)
			r := Analyze(b, "strict")
			if !r.Authenticated || len(r.Errors) > 0 || len(r.Headers) != 1 || *r.Headers[0].PacketNumber != 2 {
				t.Fatalf("analysis failed: %+v", r)
			}
			if len(b) < 1200 {
				t.Fatal("client Initial datagram below required minimum")
			}
			if len(r.Handshakes) == 0 || r.Handshakes[0].ClientHello == nil {
				t.Fatal("shared TLS parser did not reconstruct ClientHello")
			}
			if !bytes.Equal(b, before) {
				t.Fatal("analysis altered original artifact")
			}
			if method == 31 && (len(r.Frames) < 2 || r.Frames[0].Name != "ACK" || r.Frames[1].Name != "CRYPTO") {
				t.Fatal("ACK prefix order lost")
			}
			if method == 32 && (len(r.Crypto.Missing) != 1 || r.Crypto.ContiguousBytes == 0 || r.Complete) {
				t.Fatal("high-offset missing ranges were hidden")
			}
			if method == 33 && len(r.Handshakes) != 2 {
				t.Fatal("multiple ClientHello messages hidden")
			}
			if method == 34 && (!r.Handshakes[0].SNI[0].Valid || r.Handshakes[0].SNI[0].Unicode != "bücher.example") {
				t.Fatalf("IDNA interpretation %+v", r.Handshakes[0].SNI)
			}
			b[len(b)-1] ^= 1
			bad := Analyze(b, "strict")
			if bad.Authenticated || bad.Accepted || len(bad.Frames) > 0 || len(bad.Errors) == 0 {
				t.Fatal("altered authentication tag accepted")
			}
		})
	}
}
func TestCryptoGapsOverlapAndBounds(t *testing.T) {
	first, _ := CryptoFrame(0, []byte{1, 0, 0, 0})
	duplicate, _ := CryptoFrame(0, []byte{1, 0, 0, 0})
	conflict, _ := CryptoFrame(0, []byte{2, 0, 0, 0})
	b, _ := BuildInitial([]byte("dcid"), nil, 1, append(append(first, duplicate...), conflict...))
	strict, last := Analyze(b, "strict"), Analyze(b, "last-arrival")
	if strict.Crypto.DuplicateBytes != 7 || strict.Crypto.ConflictingBytes != 1 || strict.Accepted {
		t.Fatalf("conflicting stream was not identified: %+v", strict.Crypto)
	}
	if len(last.Handshakes) != 1 || last.Handshakes[0].Type != 2 {
		t.Fatal("last-arrival policy not applied")
	}
	huge, _ := Case(32, 2)
	r := Analyze(huge, "strict")
	if len(r.Warnings) == 0 || r.Crypto.Bytes > MaxCryptoBytes || r.Complete {
		t.Fatal("excessive sparse range accepted as complete")
	}
}
func TestFrameSafetyAndEncryptionLevelRules(t *testing.T) {
	for _, b := range [][]byte{{2, 0, 0, 0, 1}, {2, 10, 0, 1, 0, 63, 0}, {6, 0, 63, 1}, {0x18, 0, 1, 1, 0}, {0x1a, 1}, {0x40}} {
		if _, e := ParseFrames(b); e == nil {
			t.Fatalf("malformed frame accepted: %x", b)
		}
	}
	stream := []byte{0x0f, 1, 3, 2, 'a', 'b'}
	frames, e := ParseFrames(stream)
	if e != nil || len(frames) != 1 || frames[0].Name != "STREAM" || !frames[0].FIN || frames[0].DataOffset != 3 || frames[0].DataHex != "6162" {
		t.Fatalf("stream decode %+v %v", frames, e)
	}
	packet, _ := BuildInitial([]byte("cid"), nil, 1, stream)
	r := Analyze(packet, "strict")
	if !r.Authenticated || r.Accepted || len(r.Errors) == 0 {
		t.Fatal("STREAM frame accepted at Initial encryption level")
	}
	short := Analyze([]byte{0x40, 1, 2, 3, 4, 5}, "strict")
	if short.Authenticated || len(short.Frames) != 0 || len(short.Warnings) == 0 {
		t.Fatal("short header was presented as decrypted")
	}
	unsupported, _ := Case(31, 0)
	binary.BigEndian.PutUint32(unsupported[1:5], 0x12345678)
	r = Analyze(unsupported, "strict")
	if r.Authenticated || len(r.Warnings) == 0 {
		t.Fatal("unsupported version decrypted as v1")
	}
}
func TestCoalescedInitialAndServerKeyContext(t *testing.T) {
	a, _ := Case(31, 0)
	b, _ := Case(33, 0)
	r := Analyze(append(a, b...), "strict")
	if !r.Authenticated || len(r.Headers) != 2 {
		t.Fatalf("coalesced Initial packets not decoded: %v", r.Errors)
	}
	dcid := []byte("original")
	server, e := BuildInitialDirection(dcid, nil, 0, []byte{1}, true)
	if e != nil {
		t.Fatal(e)
	}
	if Analyze(server, "strict").Authenticated {
		t.Fatal("server ciphertext authenticated with client keys")
	}
	r = AnalyzeWithOptions(server, Options{Profile: "strict", Server: true, OriginalDCID: dcid})
	if !r.Authenticated || len(r.Errors) > 0 {
		t.Fatalf("server Initial context not supported: %v", r.Errors)
	}
	r = AnalyzeWithOptions(server, Options{Server: true})
	if len(r.Errors) == 0 {
		t.Fatal("server Initial guessed original DCID")
	}
}
func TestPacketNumberAndVarintBoundaries(t *testing.T) {
	for _, v := range []uint64{0, 63, 64, 16383, 16384, (1 << 30) - 1, 1 << 30, (1 << 62) - 1} {
		b, e := AppendVarint(nil, v)
		if e != nil {
			t.Fatal(e)
		}
		got, n, e := ReadVarint(b)
		if e != nil || n != len(b) || got != v {
			t.Fatalf("varint %d -> %d %v", v, got, e)
		}
	}
	if _, e := AppendVarint(nil, 1<<62); e == nil {
		t.Fatal("oversized integer accepted")
	}
	for _, v := range []struct {
		short, expected, want uint64
		length                int
	}{{0, 256, 256, 1}, {255, 256, 255, 1}, {1, 511, 513, 1}, {0x9b32, 0xa82f31, 0xa89b32, 2}} {
		got, e := ReconstructPacketNumber(v.short, v.length, v.expected)
		if e != nil || got != v.want {
			t.Fatalf("packet number got %x want %x: %v", got, v.want, e)
		}
	}
}
func TestHostnameNormalizationRejectsInvalidPunycode(t *testing.T) {
	for _, raw := range []string{"xn--.example", "xn--a.example", "example..test", "bad_host.test", "a/b.test", "-label.test"} {
		if h := NormalizeHostname(raw); h.Valid {
			t.Fatalf("invalid hostname accepted: %+v", h)
		}
	}
	for _, raw := range []string{"EXAMPLE.test", "bücher.example", "xn--bcher-kva.example"} {
		if h := NormalizeHostname(raw); !h.Valid || h.ASCII == "" {
			t.Fatalf("valid hostname rejected: %+v", h)
		}
	}
	b, e := Case(34, 1)
	if e != nil {
		t.Fatal(e)
	}
	r := Analyze(b, "strict")
	if len(r.Handshakes) != 1 || r.Handshakes[0].SNI[0].Valid {
		t.Fatal("invalid Punycode-style SNI claimed valid IDN")
	}
}
func TestPassiveAddressChangeIsNotValidatedMigration(t *testing.T) {
	tr := NewTracker()
	at := time.Unix(1700000000, 0)
	first, e := tr.Observe(PathObservation{DestinationCID: "010203", LocalAddress: "127.0.0.1:1000", PeerAddress: "127.0.0.1:2000", Time: at})
	if e != nil {
		t.Fatal(e)
	}
	later, e := tr.Observe(PathObservation{DestinationCID: "010203", LocalAddress: "127.0.0.1:1001", PeerAddress: "127.0.0.1:2000", Time: at.Add(time.Second)})
	if e != nil {
		t.Fatal(e)
	}
	if later.PathValidated || later.Events[len(later.Events)-1].Validation != "UNVALIDATED" {
		t.Fatal("address rewrite was treated as successful migration")
	}
	later.Events[0].Kind = "mutated"
	if tr.Connections()[0].Events[0].Kind == "mutated" || first.LocalAddress == "" {
		t.Fatal("snapshot aliases mutable tracker state")
	}
	result, e := RunMigration(context.Background(), MigrationConfig{}, nil)
	if e == nil || result.Capability.Status != "BLOCKED" || !strings.Contains(e.Error(), "transport adapter") {
		t.Fatal("missing live dependency hidden")
	}
}
func FuzzQUICDatagram(f *testing.F) {
	for _, id := range []int{31, 32, 33, 34} {
		b, _ := Case(id, 0)
		f.Add(b)
	}
	f.Add([]byte{0x40})
	f.Add([]byte{0xc0, 0, 0, 0, 1})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > MaxDatagramBytes {
			return
		}
		Analyze(b, "strict")
		ParseFrames(b)
	})
}

func TestRFC9001ProtectedClientInitialDecrypts(t *testing.T) {
	text, e := os.ReadFile("testdata/rfc9001-client-initial.hex")
	if e != nil {
		t.Fatal(e)
	}
	b, e := hex.DecodeString(strings.Join(strings.Fields(string(text)), ""))
	if e != nil {
		t.Fatal(e)
	}
	r := Analyze(b, "strict")
	if !r.Authenticated || !r.Accepted || !r.Complete || len(r.Errors) > 0 {
		t.Fatalf("RFC encrypted packet rejected: %+v", r)
	}
	if len(r.Headers) != 1 || *r.Headers[0].PacketNumber != 2 || r.Headers[0].DestinationCID != "8394c8f03e515708" {
		t.Fatal("RFC packet metadata differs")
	}
	if len(r.Handshakes) != 1 || len(r.Handshakes[0].SNI) != 1 || r.Handshakes[0].SNI[0].Raw != "example.com" {
		t.Fatalf("RFC ClientHello not reconstructed: %+v", r.Handshakes)
	}
}

func TestOptionalTSharkIndependentlyDecodesInitialFixture(t *testing.T) {
	binary := platform.Find("tshark")
	if binary == "" {
		t.Skip("optional TShark analyzer unavailable")
	}
	payload, e := Case(31, 0)
	if e != nil {
		t.Fatal(e)
	}
	ethernet := &layers.Ethernet{SrcMAC: net.HardwareAddr{2, 0, 0, 0, 0, 1}, DstMAC: net.HardwareAddr{2, 0, 0, 0, 0, 2}, EthernetType: layers.EthernetTypeIPv4}
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: 64, Protocol: layers.IPProtocolUDP, SrcIP: net.IPv4(10, 10, 1, 2), DstIP: net.IPv4(10, 10, 2, 2)}
	udp := &layers.UDP{SrcPort: 55000, DstPort: 443}
	if e = udp.SetNetworkLayerForChecksum(ip); e != nil {
		t.Fatal(e)
	}
	buffer := gopacket.NewSerializeBuffer()
	if e = gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, ethernet, ip, udp, gopacket.Payload(payload)); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "quic-fixture.pcap")
	file, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	writer := pcapgo.NewWriter(file)
	if e = writer.WriteFileHeader(65535, layers.LinkTypeEthernet); e != nil {
		file.Close()
		t.Fatal(e)
	}
	data := buffer.Bytes()
	e = writer.WritePacket(gopacket.CaptureInfo{Timestamp: time.Unix(1700000000, 0), CaptureLength: len(data), Length: len(data)}, data)
	ce := file.Close()
	if e != nil || ce != nil {
		t.Fatalf("write PCAP: %v %v", e, ce)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	output, e := platform.Command(ctx, binary, "-n", "-r", path, "-T", "fields", "-e", "quic.version", "-e", "quic.packet_number", "-e", "tls.handshake.extensions_server_name").CombinedOutput()
	if e != nil {
		t.Fatalf("TShark dissection: %v %s", e, output)
	}
	if !strings.Contains(string(output), "0x00000001") || !strings.Contains(string(output), "example.test") {
		t.Fatalf("independent analyzer failed to authenticate/decrypt QUIC Initial: %s", output)
	}
	t.Logf("independent TShark fields: %s", strings.TrimSpace(string(output)))
}
