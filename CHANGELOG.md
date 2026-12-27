# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-27

### Added

- Parser for IOS-style configurations: indentation-based sections, comments,
  `exit-*` lines, the final `end`, banners with any delimiter and
  certificate chains terminated by `quit`.
- Renderer that writes a tree back in IOS style, choosing a safe banner
  delimiter.
- Normalizer with regular-expression ignore rules, optional certificate body
  stripping and grouping of numbered access lists and community lists.
- Semantic diff that ignores sibling order except in order-sensitive sections
  (ACLs, policy maps, numbered lists), matching sequence-numbered entries by
  number and others with a longest common subsequence.
- Candidate remediation with in-section negations, replace-in-place commands,
  `default interface` for physical interfaces and re-creation of reordered
  lists.
- Text and JSON output, and hierarchical regular-expression queries.
- Golden-file, table-driven and fuzz tests; CI on Linux and Windows.
- `iosdiff` command with `diff`, `remediate`, `query`, `parse` and `version`
  subcommands, ignore files and patterns, extra ordered sections and
  `diff(1)`-style exit codes.
- Release workflow publishing static binaries for Linux, macOS and Windows
  (amd64 and arm64 where applicable) with SHA256SUMS.

[Unreleased]: https://github.com/thanhan92f1/iosdiff/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/thanhan92f1/iosdiff/releases/tag/v0.1.0
