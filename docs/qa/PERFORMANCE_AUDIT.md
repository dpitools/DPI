# Performance audit

Measured on Windows amd64, Go 1.27.4, Intel Core i7-13650HX:

```text
go test ./internal/packet -run '^$' -bench BenchmarkDecode -benchtime=1s -benchmem
BenchmarkDecode-20  252580  4501 ns/op  21.11 MB/s  5987 B/op  86 allocs/op
PASS (exit 0)
```

This is one existing fixture decode benchmark, not a sustained capture rate or
a regression comparison under controlled identical loads. Earlier project
benchmark files are historical measurements and were not used to claim speedup.
No optimization or removal of integrity checks was performed.

Browser suite completed six controlled workflows in roughly 26 seconds in the
first successful full run. Timing varies by concurrent test/compile workload.
Cancellation-while-waiting-for-storage regression completed 20 repetitions of
each of three runner branches successfully. Its extra cancelled-record save has
a five-second bound; this is a design limit, not a measured maximum latency.

Not measured: sustained packet throughput/drop rate, million-packet archives,
RSS/heap/goroutine profiles, long-running queue depth, real VPN overhead, every
flow-size distribution and slow-consumer stress. Performance status is
PARTIALLY VERIFIED; bounded parser fuzzing is correctness evidence, not a
throughput benchmark.
