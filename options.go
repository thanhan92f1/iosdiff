package iosdiff

import (
	"fmt"
	"regexp"
)

// Options control normalization, comparison and remediation. The zero value
// compares lines literally with no ignore rules and no ordered sections; use
// DefaultOptions for the built-in IOS knowledge.
type Options struct {
	// Ignore drops lines whose text matches, together with their children.
	Ignore []*regexp.Regexp
	// IgnoreCertificates compares certificate header lines only and
	// ignores the hex bodies.
	IgnoreCertificates bool
	// OrderedSections lists sections whose children are order-sensitive
	// (access lists, policy maps). Children that all start with a sequence
	// number are matched by that number instead.
	OrderedSections []*regexp.Regexp
	// OrderedGroups lists top-level lines that form an order-sensitive
	// list, such as numbered access lists. The first capture group is the
	// list name, for example "access-list 10".
	OrderedGroups []*regexp.Regexp
	// Replaceable lists commands that IOS overwrites in place. When a
	// removed and an added sibling produce the same key (the concatenated
	// capture groups), remediation emits only the new line instead of
	// negating the old one first.
	Replaceable []*regexp.Regexp
}

// DefaultIgnore matches volatile lines that "show running-config" output
// contains but that do not describe configuration.
var DefaultIgnore = []string{
	`^Building configuration`,
	`^Current configuration\s*:`,
	`^Load for five secs:`,
	`^Time source is `,
	`^ntp clock-period\s`,
}

// DefaultOrderedSections matches sections whose child order matters.
var DefaultOrderedSections = []string{
	`^ip access-list\s`,
	`^ipv6 access-list\s`,
	`^mac access-list\s`,
	`^policy-map\s`,
}

// DefaultOrderedGroups matches top-level list entries whose order matters.
var DefaultOrderedGroups = []string{
	`^(access-list \d+)\s`,
	`^(ip as-path access-list \d+)\s`,
	`^(ip (?:ext)?community-list (?:(?:standard|expanded) )?\S+)\s+(?:permit|deny)\b`,
}

// DefaultReplaceable matches commands that take a single value, so that
// setting a new value replaces the old one.
var DefaultReplaceable = []string{
	`^(hostname)\s`,
	`^(description)\s`,
	`^(ip address)\s+\S+\s+\S+$`,
	`^(ip domain[ -]name)\s`,
	`^(ip default-gateway)\s`,
	`^(clock timezone)\s`,
	`^(snmp-server (?:location|contact))\s`,
	`^(logging (?:buffered|source-interface|trap))\s`,
	`^(ntp source)\s`,
	`^(exec-timeout)\s`,
	`^(transport (?:input|output))\s`,
	`^(switchport mode)\s`,
	`^(switchport access vlan)\s`,
	`^(switchport trunk native vlan)\s`,
	`^(switchport trunk allowed vlan)\s`,
	`^(mtu)\s`,
	`^(ip mtu)\s`,
	`^(ipv6 mtu)\s`,
	`^(bandwidth)\s`,
	`^(delay)\s`,
	`^(speed)\s`,
	`^(duplex)\s`,
	`^(encapsulation dot1Q)\s`,
	`^(vrf forwarding)\s`,
	`^(ip ospf (?:cost|priority|network))\s`,
	`^(standby \d+ (?:ip|priority))\s`,
	`^(service-policy (?:input|output))\s`,
	`^(ip access-group)\s+\S+\s+(in|out)$`,
	`^(ipv6 traffic-filter)\s+\S+\s+(in|out)$`,
	`^(bgp router-id)\s`,
	`^(router-id)\s`,
	`^(neighbor \S+ (?:remote-as|description|update-source|timers))\s`,
	`^(neighbor \S+ (?:route-map|prefix-list))\s+\S+\s+(in|out)$`,
	`^(set (?:local-preference|metric|weight|origin))\s`,
	`^(ip ssh version)\s`,
	`^(spanning-tree mode)\s`,
	`^(vtp mode)\s`,
}

// DefaultOptions returns Options with the built-in rules above.
func DefaultOptions() Options {
	return Options{
		Ignore:          mustCompile(DefaultIgnore),
		OrderedSections: mustCompile(DefaultOrderedSections),
		OrderedGroups:   mustCompile(DefaultOrderedGroups),
		Replaceable:     mustCompile(DefaultReplaceable),
	}
}

// CompilePatterns compiles regular expressions, reporting the first invalid
// one.
func CompilePatterns(patterns []string) ([]*regexp.Regexp, error) {
	out := make([]*regexp.Regexp, 0, len(patterns))
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("invalid pattern %q: %w", p, err)
		}
		out = append(out, re)
	}
	return out, nil
}

func mustCompile(patterns []string) []*regexp.Regexp {
	res, err := CompilePatterns(patterns)
	if err != nil {
		panic(err)
	}
	return res
}

func matchAny(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}
