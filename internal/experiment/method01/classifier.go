package method01

import "medodpi/internal/tcp"

func Classify(s Segment, w *Window) Analysis {
	a := Analysis{Sequence: s.Sequence, Length: s.PayloadLength, Window: w, Confidence: "INFERRED"}
	if s.SYN {
		a.Length++
	}
	if s.FIN {
		a.Length++
	}
	if w == nil {
		a.Classification = "INSUFFICIENT_STATE"
		a.Confidence = "UNKNOWN"
		a.Explanation = "No direction-specific peer ACK/window with known scaling was captured."
		return a
	}
	if w.Size >= 1<<31 || a.Length >= 1<<31 || uint32(s.Sequence-w.Next) == 1<<31 {
		a.Classification = "AMBIGUOUS"
		a.Explanation = "Serial-number distance is ambiguous at half the 32-bit sequence space."
		return a
	}
	accepted := tcp.Acceptable(s.Sequence, a.Length, w.Next, w.Size)
	a.Acceptable = &accepted
	if w.Size == 0 {
		a.Classification = "ZERO_WINDOW"
		a.Explanation = "With a zero receive window, only a zero-length segment exactly at the next expected sequence is acceptable."
		return a
	}
	inside := func(x uint32) bool { return uint32(x-w.Next) < w.Size }
	if !accepted {
		a.Classification = "OUTSIDE_WINDOW"
		a.Explanation = "Neither the first nor last sequence-space byte is in the half-open observed receive window; the RFC acceptability test rejects the segment."
		return a
	}
	if a.Length > 0 && (!inside(s.Sequence) || !inside(s.Sequence+a.Length-1)) {
		a.Classification = "OVERLAPPING_WINDOW"
		a.Explanation = "An endpoint byte overlaps the observed window; only overlapping sequence space may be accepted."
		return a
	}
	a.Classification = "INSIDE_WINDOW"
	a.Explanation = "The segment passes the RFC 9293 receive-window acceptability test. This estimates TCP acceptability, not application delivery or DPI behavior."
	return a
}
