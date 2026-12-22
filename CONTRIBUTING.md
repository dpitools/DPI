# Contributing

Bug reports and pull requests are welcome. Include the commit or release,
operating system, relevant method or workflow, steps to reproduce, and
sanitized logs. Never include credentials, private keys, packet captures
containing personal data, or other sensitive material.

For code changes, run:

```sh
make test
make build-linux
```

`make test` runs Go tests, `go vet`, and frontend lint/tests. `make build-linux`
also builds the Linux and Windows binaries and verifies generated checksums.
Network, browser, capture, and VPN laboratory tests are opt-in or may be
skipped when their local requirements are unavailable; do not describe them as
passing unless they actually ran.

See [feature-status.md](docs/feature-status.md) and the dated QA reports before
making capability or platform-support claims.
