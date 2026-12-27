# iosdiff

Semantic diff, remediation and query for Cisco IOS / IOS-XE style
configurations, as a Go library and a single static binary.

```text
$ iosdiff running.cfg intended.cfg
--- running.cfg
+++ intended.cfg
  interface GigabitEthernet0/0/1
-  shutdown
  router bgp 64512
+  neighbor 198.51.100.5 remote-as 64514
   address-family ipv4
+   neighbor 198.51.100.5 activate
  ip access-list extended EDGE-IN
-  20 permit icmp any any
+  20 permit icmp any any echo
```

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
iosdiff is a dependency-free Go alternative that fits in CI pipelines and
Go tooling.

## Install

Download a binary from the
[releases page](https://github.com/thanhan92f1/iosdiff/releases) and check it
against `SHA256SUMS`, or:

```sh
go install github.com/thanhan92f1/iosdiff/cmd/iosdiff@latest
```

## Usage

```text
iosdiff [diff] [flags] RUNNING INTENDED   show what differs
iosdiff remediate [flags] RUNNING INTENDED
iosdiff query [-format text|json] [-f FILE] PATTERN...
iosdiff parse [-format text|json] FILE
iosdiff version

  -format text|json|remediation   output format (diff only, default text)
  -ignore FILE                    file with one regular expression per line to ignore (repeatable)
  -ignore-re REGEX                ignore lines matching REGEX (repeatable)
  -ordered REGEX                  treat sections matching REGEX as order-sensitive (repeatable)
  -no-default-ignores             do not drop the built-in volatile lines
  -ignore-certificates            compare certificate headers but not their hex bodies
```

`-` reads standard input. Exit status follows `diff(1)`: `0` no
differences, `1` differences, `2` error.

### Diff

Lines start with `-` (only in running), `+` (only in intended) or a space
(an unchanged parent shown for context), then the line indented one space
per level. `-format json` returns the same tree:

```json
{"equal": false, "added": 6, "removed": 2, "changes": [
  {"op": "context", "text": "interface GigabitEthernet0/0/1",
   "children": [{"op": "remove", "text": "shutdown"}]}
]}
```

### Remediation

```text
$ iosdiff remediate running.cfg intended.cfg
no interface Loopback99
interface GigabitEthernet0/0/1
 no shutdown
router bgp 64512
 neighbor 198.51.100.5 remote-as 64514
 address-family ipv4
  neighbor 198.51.100.5 activate
ip access-list extended EDGE-IN
 no 20
 20 permit icmp any any echo
no access-list 10
access-list 10 permit 192.0.2.0 0.0.0.255
access-list 10 permit 198.51.100.0 0.0.0.255
access-list 10 deny any
```

Rules, per section:

1. Negations first (`no ...`), then additions and subsection changes in the
   intended order, so a BGP neighbor exists before it is activated.
2. Single-value commands (`hostname`, `description`, primary `ip address`,
   `switchport access vlan`, `exec-timeout`, ...) are replaced without a
   preceding `no`.
3. A `no ...` line that should disappear is negated by removing `no `.
4. Logical interfaces are deleted with `no interface`; physical ones are
   reset with `default interface`.
5. Order-sensitive sections: entries with sequence numbers are edited by
   number (`no 20`, `20 permit ...`); unnumbered entries are appended or
   removed in place when that preserves the order (a new class may go before
   `class class-default`), and otherwise the section is removed and
   re-created. Numbered lists (`access-list 10`, `ip as-path access-list`,
   community lists) can only be appended to in place; anything else
   re-creates the list.
6. Banners are rewritten with a delimiter that does not occur in the text.

### Query

```text
$ iosdiff query -f running.cfg 'interface .*' 'ip address'
interface Loopback0
 ip address 192.0.2.1 255.255.255.255
interface GigabitEthernet0/0/0
 ip address 198.51.100.2 255.255.255.252
```

Each pattern is a regular expression anchored at the start of the line and
matched one level deeper than the previous one. The last pattern's matches
are printed with their subtrees.

## What the parser understands

1. Indentation-based sections (any depth, irregular indentation, tabs).
2. Comments (`!`), blank lines and the final `end`.
3. `exit`, `exit-address-family` and similar mode terminators (dropped).
4. Banners with any delimiter, including `^C`, on one or many lines.
5. `crypto pki certificate chain` blocks: hex lines up to `quit` become the
   certificate body, which `-ignore-certificates` excludes from comparison.

Built-in ignore rules drop `Building configuration...`,
`Current configuration : N bytes`, `ntp clock-period` and the timestamp
lines some terminals add.

## Library

```go
running, err := iosdiff.Parse(runningFile)
intended, err := iosdiff.Parse(intendedFile)
res := iosdiff.Diff(running, intended, iosdiff.DefaultOptions())
if !res.Equal() {
	_ = res.WriteText(os.Stdout)
	lines, _ := res.Remediation()
	_ = lines
}
```

`Options` holds the ignore rules, ordered sections, ordered list groups and
single-value commands as regular expressions, so you can extend or replace
the built-in IOS knowledge.

## Limitations

* The remediation is a **candidate** for review, not a change script to
  paste blindly. iosdiff does not know platform defaults, dependencies
  between sections (removing an ACL still referenced by an interface),
  commands that disconnect your session, or features where IOS hides
  default values.
* Re-creating an order-sensitive list briefly removes it; on a live
  interface ACL that can drop or permit traffic for a moment.
* Only IOS / IOS-XE style syntax is modelled. NX-OS and IOS-XR mostly
  parse, but their remediation rules differ.
* Multi-line constructs other than banners and certificates (for example
  `macro` bodies) are parsed as ordinary indented lines.

## License

MIT, see [LICENSE](LICENSE).

iosdiff is an independent project and is not affiliated with, endorsed by or
sponsored by Cisco Systems, Inc. Cisco and Cisco IOS are trademarks or
registered trademarks of Cisco Systems, Inc. All sample configurations use
documentation addresses (RFC 5737, RFC 3849) and private AS numbers
(RFC 6996).
