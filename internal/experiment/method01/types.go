// Package method01 adds passive and controlled live analysis using the shared
// capture decoder and TCP flow tracker. It never intercepts unrelated flows.
package method01

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

func Hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

type Segment struct {
	Sequence      uint32
	PayloadLength uint32
	SYN, FIN      bool
}
type Window struct {
	Next, Size uint32
	Scale      *uint8
	Evidence   string
}
type Analysis struct {
	Classification, Explanation, Confidence string
	Acceptable                              *bool
	Sequence, Length                        uint32
	Window                                  *Window
}
type Row struct {
	Packet                                       uint64
	Timestamp                                    time.Time
	FlowID, Source, Destination, Flags, Checksum string
	Sequence, Acknowledgment                     uint32
	AdvertisedWindow                             uint16
	Analysis                                     Analysis
	Annotations                                  []string
}
type CaptureReport struct {
	Packets, TCPPackets, Resets, Retransmissions, OutOfOrder uint64
	Classes                                                  map[string]uint64
	Rows                                                     []Row
	RowsTruncated                                            bool
	FlowEvictions                                            uint64
	Warnings                                                 []string
}
type Simulation struct {
	Scenario, Evidence     string
	Original, Experimental Analysis
	PayloadSHA256          string
	Frames                 [][]byte `json:"-"`
}
type Target struct {
	Name, IP          string
	Port              int
	Interfaces        []string
	Modes             []string
	PhysicalInterface string
	VPNPeerIP         string
	VPNPeerPort       int
	VPNTransport      string
}
type Settings struct {
	Enabled bool
	Targets []Target
}
type LiveRequest struct {
	TargetName, Profile, Interface, Mode, Payload string
	Activated                                     bool
}
type LiveReport struct {
	Construction                                                     ConstructionEvidence
	Transmission                                                     TransmissionEvidence
	Captures                                                         []CaptureEvidence
	IncomingResponsePackets, IncomingACKPackets, IncomingDataPackets uint64
	ID, Execution, Status, Profile, Interface, Mode, Target, Client  string
	Started, Ended                                                   time.Time
	ConnectMS, DurationMS                                            float64
	Connected                                                        bool
	PayloadSHA256                                                    string
	PayloadBytes                                                     int
	OriginalSequence, ExperimentalSequence, Acknowledgment           uint32
	AdvertisedWindow                                                 uint16
	WindowScale                                                      *uint8
	Analysis                                                         *Analysis
	ProbeTransmitted, LegitimateTransmitted                          bool
	ProbeCaptured, LegitimateCaptured                                bool
	ClientPacketCount, Resets, Retransmissions                       uint64
	ServerPacketCount                                                *uint64
	ServerObserved, TCPAccepted, ApplicationDelivered                string
	ResponseBytes                                                    int
	ResponseSHA256                                                   string
	Error, CaptureError, ClientCaptureID, ClientCaptureSHA256        string
	DPIConclusion, Assumptions                                       string
	Events                                                           []string
}

type ConstructionEvidence struct {
	Validated bool
	Bytes     int
	SHA256    string
}
type TransmissionEvidence struct {
	Attempted             bool
	At                    time.Time
	SocketReturnedSuccess bool
	Error                 string
}
type CaptureEvidence struct {
	FileID, SHA256, Interface, Direction, Location, Filter, Backend string
	Packets                                                         uint64
	Started, Ended                                                  time.Time
	Error, OffloadSnapshot                                          string
	BackendDrops                                                    *uint64
	Limitations                                                     string
}
