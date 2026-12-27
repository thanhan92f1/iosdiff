# iosdiff

Semantic diff, remediation and query for Cisco IOS / IOS-XE style
configurations, as a Go library and a single static binary.

Work in progress: this release contains the Go library; the command-line
tool follows in the next pull request.

## Why

A plain `diff` of two `show running-config` outputs is noisy: lines move
between sections, `! Last configuration change` and `ntp clock-period`
change on their own, and a changed interface shows up as a hunk without the
`interface` line it belongs to. What network engineers want is a diff that
understands parent/child blocks, ignores order where IOS does not care, keeps
it where it does (ACL entries, policy-map classes), and ideally prints the
commands needed to get from running to intended.

The existing tools for this are mostly Python libraries
([hier_config](https://github.com/netdevops/hier_config),
[ciscoconfparse2](https://pypi.org/project/ciscoconfparse2/),
[diffios](https://github.com/robphoenix/diffios)); Cisco's own contextual
diff tool was retired, and the built-in IOS-XE contextual diff is
[known to ignore order-sensitive commands](https://blog.ipspace.net/kb/internet/configdiff/30-complex/).
iosdiff aims to be a dependency-free Go alternative that fits in CI
pipelines and Go tooling.

## License

MIT, see [LICENSE](LICENSE).

iosdiff is an independent project and is not affiliated with, endorsed by or
sponsored by Cisco Systems, Inc. Cisco and Cisco IOS are trademarks or
registered trademarks of Cisco Systems, Inc.
