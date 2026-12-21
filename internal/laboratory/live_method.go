package laboratory

// LiveMethodResult separates the controlled lab endpoint result from any
// unmeasured censorship or bypass conclusion.
type LiveMethodResult struct {
	Method                          int
	Execution                       string
	Outcome                         string
	Target                          string
	Interface                       string
	ProbeSequence                   uint32
	ReceiverNextSequence            uint32
	ReceiverWindowBytes             uint32
	ProbePayloadSHA256              string
	PeerAcknowledgmentObserved      bool
	ApplicationStatus               int
	ApplicationBytesSHA256          string
	ApplicationResponseMatched      bool
	CensorshipOrBypassEffectiveness string
	Evidence                        string
}
