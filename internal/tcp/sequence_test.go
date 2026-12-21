package tcp

import "testing"

func TestSerialWrapAndPAWS(t *testing.T) {
	if !Before(0xfffffffe, 2) || Before(2, 0xfffffffe) {
		t.Fatal("serial ordering across wrap")
	}
	if Next(0xffffffff, 2, true, true) != 3 {
		t.Fatal("sequence consumption")
	}
	if Stale(0xffffffff, 0xfffffffe) {
		t.Fatal("0xFFFFFFFF is newer, not a magic PAWS rejection value")
	}
	if !Stale(90000, 100000) {
		t.Fatal("stale timestamp")
	}
}
func TestAcceptabilityBoundary(t *testing.T) {
	for _, c := range []struct {
		s, n, next, w uint32
		want          bool
	}{{1000, 1, 1000, 10, true}, {1009, 1, 1000, 10, true}, {1010, 1, 1000, 10, false}, {1000, 0, 1000, 0, true}, {1000, 1, 1000, 0, false}, {0, 1, 0xfffffffe, 4, true}, {2, 1, 0xfffffffe, 4, false}} {
		if got := Acceptable(c.s, c.n, c.next, c.w); got != c.want {
			t.Errorf("%+v got %v", c, got)
		}
	}
}
