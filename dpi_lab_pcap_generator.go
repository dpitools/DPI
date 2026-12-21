package main

import (
    "encoding/binary"
    "fmt"
    "net"
    "os"
    "time"
)

func checksum(data []byte) uint16 {
    var sum uint32
    for i := 0; i+1 < len(data); i += 2 {
        sum += uint32(binary.BigEndian.Uint16(data[i:i+2]))
    }
    if len(data)%2 == 1 { sum += uint32(data[len(data)-1]) << 8 }
    for (sum >> 16) != 0 { sum = (sum & 0xffff) + (sum >> 16) }
    return ^uint16(sum)
}

func buildFrame(corrupt bool) []byte {
    payload := []byte("GET /lab HTTP/1.1\r\nHost: example.test\r\n\r\n")
    srcIP := net.IPv4(10, 0, 1, 2).To4()
    dstIP := net.IPv4(10, 0, 2, 2).To4()
    frame := make([]byte, 14+20+20+len(payload))
    // Ethernet header.
    copy(frame[0:6], []byte{0x02, 0, 0, 0, 0, 2})
    copy(frame[6:12], []byte{0x02, 0, 0, 0, 0, 1})
    binary.BigEndian.PutUint16(frame[12:14], 0x0800)
    // IPv4 header.
    ip := frame[14:34]
    ip[0] = 0x45
    binary.BigEndian.PutUint16(ip[2:4], uint16(20+20+len(payload)))
    binary.BigEndian.PutUint16(ip[4:6], 1)
    ip[8] = 64
    ip[9] = 6
    copy(ip[12:16], srcIP)
    copy(ip[16:20], dstIP)
    binary.BigEndian.PutUint16(ip[10:12], checksum(ip))
    // TCP header.
    tcp := frame[34:54]
    binary.BigEndian.PutUint16(tcp[0:2], 40000)
    binary.BigEndian.PutUint16(tcp[2:4], 8080)
    binary.BigEndian.PutUint32(tcp[4:8], 1001)
    binary.BigEndian.PutUint32(tcp[8:12], 5001)
    tcp[12] = 5 << 4
    tcp[13] = 0x18 // PSH + ACK
    binary.BigEndian.PutUint16(tcp[14:16], 65535)
    copy(frame[54:], payload)
    // TCP pseudo-header + TCP header + payload.
    pseudo := make([]byte, 12+len(tcp)+len(payload))
    copy(pseudo[0:4], srcIP)
    copy(pseudo[4:8], dstIP)
    pseudo[9] = 6
    binary.BigEndian.PutUint16(pseudo[10:12], uint16(len(tcp)+len(payload)))
    copy(pseudo[12:], tcp)
    copy(pseudo[12+len(tcp):], payload)
    binary.BigEndian.PutUint16(tcp[16:18], checksum(pseudo))
    if corrupt { tcp[16] ^= 0x01 }
    return frame
}

func writePCAP(path string, packets [][]byte) error {
    f, err := os.Create(path); if err != nil { return err }; defer f.Close()
    // Classic PCAP global header, little-endian, Ethernet link type.
    h := make([]byte, 24)
    binary.LittleEndian.PutUint32(h[0:4], 0xa1b2c3d4)
    binary.LittleEndian.PutUint16(h[4:6], 2)
    binary.LittleEndian.PutUint16(h[6:8], 4)
    binary.LittleEndian.PutUint32(h[16:20], 65535)
    binary.LittleEndian.PutUint32(h[20:24], 1)
    if _, err := f.Write(h); err != nil { return err }
    for _, p := range packets {
        now := time.Now()
        rh := make([]byte, 16)
        binary.LittleEndian.PutUint32(rh[0:4], uint32(now.Unix()))
        binary.LittleEndian.PutUint32(rh[4:8], uint32(now.Nanosecond()/1000))
        binary.LittleEndian.PutUint32(rh[8:12], uint32(len(p)))
        binary.LittleEndian.PutUint32(rh[12:16], uint32(len(p)))
        if _, err := f.Write(rh); err != nil { return err }
        if _, err := f.Write(p); err != nil { return err }
    }
    return nil
}

func main() {
    packets := [][]byte{buildFrame(false), buildFrame(true)}
    if err := writePCAP("lab.pcap", packets); err != nil { panic(err) }
    fmt.Printf("wrote lab.pcap: %d frames (one valid, one intentionally bad TCP checksum)\n", len(packets))
}
