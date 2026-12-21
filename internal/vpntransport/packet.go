package vpntransport

import (
	"encoding/binary"
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
	"net"
)

func method3Candidate(raw []byte, variant int) ([]byte, bool, error) {
	return method3Decoy(raw, variant, "")
}
func method3Decoy(raw []byte, variant int, decoy string) ([]byte, bool, error) {
	if len(raw) < 40 || raw[0]>>4 != 4 {
		return nil, false, nil
	}
	ihl := int(raw[0]&0x0f) * 4
	if ihl < 20 || len(raw) < ihl+20 {
		return nil, false, nil
	}
	fragment := binary.BigEndian.Uint16(raw[6:8])
	if fragment&0x3fff != 0 {
		return nil, false, nil
	}
	if raw[9] != 6 {
		return nil, false, nil
	}
	if variant != 0 && variant != 1 {
		return nil, false, fmt.Errorf("unsupported outer Method 3 variant")
	}
	tcpLen := int(binary.BigEndian.Uint16(raw[2:4]))
	if tcpLen < ihl+20 || tcpLen > len(raw) {
		return nil, false, fmt.Errorf("queued IPv4 packet has invalid length")
	}
	p := gopacket.NewPacket(raw[:tcpLen], layers.LayerTypeIPv4, gopacket.Default)
	if p.ErrorLayer() != nil || p.Layer(layers.LayerTypeTCP) == nil {
		return nil, false, fmt.Errorf("queued packet is not a complete TCP packet")
	}
	tcp := p.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if tcp.SYN || tcp.FIN || tcp.RST || len(tcp.Payload) == 0 {
		return nil, false, nil
	}
	if variant == 1 {
		return append([]byte(nil), raw[:tcpLen]...), true, nil
	}
	out := append([]byte(nil), raw[:tcpLen]...)
	if decoy != "" {
		hello, err := packet.BuildClientHello(decoy, 0)
		if err != nil {
			return nil, false, err
		}
		record := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
		headerLen := int(raw[ihl+12]>>4) * 4
		out = append(out[:ihl+headerLen], record...)
		binary.BigEndian.PutUint16(out[2:4], uint16(len(out)))
	}
	out[ihl+16], out[ihl+17] = 0, 0
	checksum := packet.TCPChecksum(net.IP(out[12:16]), net.IP(out[16:20]), out[ihl:])
	binary.BigEndian.PutUint16(out[ihl+16:ihl+18], checksum^1)
	out[10], out[11] = 0, 0
	binary.BigEndian.PutUint16(out[10:12], packet.Sum(out[:ihl]))
	return out, true, nil
}

func destinationMatches(raw []byte, target net.IP, port uint16) bool {
	if len(raw) < 20 || raw[0]>>4 != 4 {
		return false
	}
	ihl := int(raw[0]&0x0f) * 4
	if ihl < 20 || len(raw) < ihl+4 || raw[9] != 6 || !net.IP(raw[16:20]).Equal(target.To4()) {
		return false
	}
	return binary.BigEndian.Uint16(raw[ihl+2:ihl+4]) == port
}
