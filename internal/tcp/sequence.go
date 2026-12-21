package tcp

func Before(a, b uint32) bool { return int32(a-b) < 0 }
func After(a, b uint32) bool  { return Before(b, a) }
func Next(s uint32, n int, syn, fin bool) uint32 {
	s += uint32(n)
	if syn {
		s++
	}
	if fin {
		s++
	}
	return s
}
func Stale(a, b uint32) bool { return Before(a, b) }
func Acceptable(s, n, next, window uint32) bool {
	if window == 0 {
		return n == 0 && s == next
	}
	inside := func(x uint32) bool { return !Before(x, next) && Before(x, next+window) }
	if n == 0 {
		return inside(s)
	}
	return inside(s) || inside(s+n-1)
}
