package experiment

func init() { registerBuilder(6, method06) }
func method06(c Config) []Spec {
	p := common(c)
	q := p
	q.Seq += 4
	q.Payload = []byte("OVERLAP")
	if c.Variant == 1 {
		q.Seq = p.Seq
		q.Payload = append([]byte(nil), p.Payload...)
	}
	if c.Variant == 2 {
		q.Seq = p.Seq + uint32(len(p.Payload))
		q.Payload = []byte("ADJACENT")
	}
	if c.Variant == 3 {
		return []Spec{q, p}
	}
	if c.Variant == 4 {
		q.Seq = p.Seq + uint32(len(p.Payload)) + 4
		q.Payload = []byte("AFTER_GAP")
		return []Spec{q, p}
	}
	if c.Variant == 5 {
		q.Seq = p.Seq
		q.Payload = []byte("SYNTHETIC_DECOY")
		return []Spec{q, p}
	}
	return []Spec{p, q}
}
