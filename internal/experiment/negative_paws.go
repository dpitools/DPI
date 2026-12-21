package experiment

import "medodpi/internal/tcp"

func negativePAWS() map[string]any {
	m := negativeResult("Universal 0xFFFFFFFF PAWS failure claim", "0xFFFFFFFF is newer than 0xFFFFFFFE by one; 90000 is older than 100000 under TCP serial arithmetic.", !tcp.Stale(0xffffffff, 0xfffffffe) && tcp.Stale(90000, 100000))
	m["ObservedStale"] = tcp.Stale(0xffffffff, 0xfffffffe)
	m["ExpectedStale"] = false
	return m
}
