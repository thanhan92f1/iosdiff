# Contributing

Thanks for helping. Bug reports with a minimal configuration snippet are the
most useful contribution.

## Ground rules

* **Never paste real device configurations.** Replace addresses with
  documentation ranges (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`,
  `2001:db8::/32`), AS numbers with private ones (64512-65534), and remove
  secrets, hashes, community strings and certificate bodies.
* No third-party dependencies in the library.
* Remediation rules must stay conservative: when in doubt, re-create a
  section rather than emit a command that may be rejected or wrong.

## Development

```sh
go vet ./...
go test -race ./...
go test -run '^$' -fuzz FuzzParse -fuzztime 30s .
golangci-lint run
```

Golden files live in `testdata/golden/<case>/`: `running.cfg`,
`intended.cfg`, and the expected `diff.txt` and `remediation.txt`. After an
intentional output change, regenerate them with `go test -run TestGolden
-update .` and review the diff carefully before committing.

## Pull requests

Small, focused pull requests with a test that fails before the change are
easiest to review. CI (lint, vet, tests on Linux, macOS and Windows, fuzzing)
must be green before merge.
