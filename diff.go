package iosdiff

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
)

// Op is the kind of a Change.
type Op int

// Change operations.
const (
	// Context is an unchanged line shown because something below it
	// changed.
	Context Op = iota
	// Add is a line present only in the intended configuration.
	Add
	// Remove is a line present only in the running configuration.
	Remove
)

// String returns "context", "add" or "remove".
func (o Op) String() string {
	switch o {
	case Context:
		return "context"
	case Add:
		return "add"
	case Remove:
		return "remove"
	}
	return fmt.Sprintf("op(%d)", int(o))
}

// MarshalText implements encoding.TextMarshaler.
func (o Op) MarshalText() ([]byte, error) { return []byte(o.String()), nil }

// Change is one node of the difference tree. Added and removed nodes carry
// their whole subtree with the same Op.
type Change struct {
	Op       Op        `json:"op"`
	Text     string    `json:"text"`
	Kind     string    `json:"kind,omitempty"`
	Body     []string  `json:"body,omitempty"`
	Children []*Change `json:"children,omitempty"`

	// node is the running node (Remove, Context) or intended node (Add);
	// intended is the intended node of a Context change.
	node     *Node
	intended *Node
	// For Context changes of ordered nodes: whether the children changes
	// only append at the end, only remove, and whether children were
	// matched by sequence number.
	appendOnly bool
	removeOnly bool
	seqKeyed   bool
}

// Result is the difference between two configurations.
type Result struct {
	Changes []*Change `json:"changes"`
	opts    Options
}

// Equal reports whether the configurations are equivalent.
func (r *Result) Equal() bool { return len(r.Changes) == 0 }

// Stats returns the number of added and removed lines.
func (r *Result) Stats() (added, removed int) {
	var walk func([]*Change)
	walk = func(cs []*Change) {
		for _, c := range cs {
			switch {
			case c.Kind == KindGroup:
			case c.Op == Add:
				added++
			case c.Op == Remove:
				removed++
			}
			walk(c.Children)
		}
	}
	walk(r.Changes)
	return added, removed
}

// Diff compares running against intended after normalizing both with opts.
func Diff(running, intended *Config, opts Options) *Result {
	a := running.Normalize(opts)
	b := intended.Normalize(opts)
	d := diffList(a.Children, b.Children, false)
	return &Result{Changes: d.changes, opts: opts}
}

type listDiff struct {
	changes    []*Change
	appendOnly bool
	removeOnly bool
	seqKeyed   bool
}

func diffList(old, upd []*Node, ordered bool) listDiff {
	if ordered {
		if ko, ok := seqKeys(old); ok {
			if kn, ok := seqKeys(upd); ok {
				return diffBySeq(ko, kn)
			}
		}
		return diffOrdered(old, upd)
	}
	return listDiff{changes: diffUnordered(old, upd)}
}

func subtree(op Op, n *Node) *Change {
	c := &Change{Op: op, Text: n.Text, Kind: n.Kind, Body: n.Body, node: n}
	for _, child := range n.Children {
		c.Children = append(c.Children, subtree(op, child))
	}
	return c
}

// pairChange compares two nodes with the same content; it returns nil when
// their subtrees are equivalent.
func pairChange(o, n *Node) *Change {
	d := diffList(o.Children, n.Children, n.ordered)
	if len(d.changes) == 0 {
		return nil
	}
	return &Change{
		Op: Context, Text: n.Text, Kind: n.Kind, Children: d.changes,
		node: o, intended: n,
		appendOnly: d.appendOnly, removeOnly: d.removeOnly, seqKeyed: d.seqKeyed,
	}
}

// matchPair appends the changes for two matched nodes.
func matchPair(out []*Change, o, n *Node) []*Change {
	if !sameContent(o, n) {
		return append(out, subtree(Remove, o), subtree(Add, n))
	}
	if c := pairChange(o, n); c != nil {
		out = append(out, c)
	}
	return out
}

// diffUnordered matches siblings by kind and text, ignoring their order.
// The output follows the intended order; removed lines appear just before
// the next intended line, so that a replaced value reads "- old" "+ new".
func diffUnordered(old, upd []*Node) []*Change {
	key := func(n *Node) string { return n.Kind + "\x00" + n.Text }
	queue := map[string][]int{}
	for i, o := range old {
		queue[key(o)] = append(queue[key(o)], i)
	}
	matchOfNew := make([]int, len(upd))
	matchedOld := make([]bool, len(old))
	for j, n := range upd {
		matchOfNew[j] = -1
		if q := queue[key(n)]; len(q) > 0 {
			matchOfNew[j] = q[0]
			matchedOld[q[0]] = true
			queue[key(n)] = q[1:]
		}
	}

	var out []*Change
	ptr := 0
	flushUntil := func(limit int) {
		for ; ptr < limit && ptr < len(old); ptr++ {
			if !matchedOld[ptr] {
				out = append(out, subtree(Remove, old[ptr]))
			}
		}
	}
	nextMatched := func(from int) int {
		for k := from; k < len(old); k++ {
			if matchedOld[k] {
				return k
			}
		}
		return len(old)
	}
	for j, n := range upd {
		i := matchOfNew[j]
		if i < 0 {
			flushUntil(nextMatched(ptr))
			out = append(out, subtree(Add, n))
			continue
		}
		flushUntil(i)
		if ptr == i {
			ptr++
		}
		out = matchPair(out, old[i], n)
	}
	flushUntil(len(old))
	return out
}

var seqRe = regexp.MustCompile(`^(\d+)\s`)

// seqKeys maps sequence numbers to nodes if every node starts with a
// unique sequence number.
func seqKeys(nodes []*Node) (map[int]*Node, bool) {
	m := make(map[int]*Node, len(nodes))
	for _, n := range nodes {
		sm := seqRe.FindStringSubmatch(n.Text)
		if n.Kind != "" || sm == nil {
			return nil, false
		}
		v, err := strconv.Atoi(sm[1])
		if err != nil {
			return nil, false
		}
		if _, dup := m[v]; dup {
			return nil, false
		}
		m[v] = n
	}
	return m, true
}

func diffBySeq(ko, kn map[int]*Node) listDiff {
	seqs := make([]int, 0, len(ko)+len(kn))
	for s := range ko {
		seqs = append(seqs, s)
	}
	for s := range kn {
		if _, ok := ko[s]; !ok {
			seqs = append(seqs, s)
		}
	}
	sort.Ints(seqs)
	d := listDiff{seqKeyed: true, appendOnly: true, removeOnly: true}
	for _, s := range seqs {
		o, n := ko[s], kn[s]
		switch {
		case n == nil:
			d.changes = append(d.changes, subtree(Remove, o))
			d.appendOnly = false
		case o == nil:
			d.changes = append(d.changes, subtree(Add, n))
			d.removeOnly = false
		default:
			before := len(d.changes)
			d.changes = matchPair(d.changes, o, n)
			if len(d.changes)-before == 2 {
				d.appendOnly, d.removeOnly = false, false
			}
		}
	}
	return d
}

// maxLCSCells bounds the dynamic programming table for ordered sections.
const maxLCSCells = 16 << 20

type editOp struct {
	kind byte // 'k' keep, 'd' delete, 'i' insert
	i, j int
}

// diffOrdered compares order-sensitive siblings with a longest common
// subsequence.
func diffOrdered(old, upd []*Node) listDiff {
	script := lcsScript(old, upd)
	d := listDiff{appendOnly: true, removeOnly: true}
	lastKeep := -1
	for k, op := range script {
		if op.kind == 'k' && upd[op.j].Text != "class class-default" {
			lastKeep = k
		}
	}
	for k, op := range script {
		switch op.kind {
		case 'k':
			d.changes = matchPair(d.changes, old[op.i], upd[op.j])
		case 'd':
			d.changes = append(d.changes, subtree(Remove, old[op.i]))
			d.appendOnly = false
		case 'i':
			d.changes = append(d.changes, subtree(Add, upd[op.j]))
			d.removeOnly = false
			if k < lastKeep {
				d.appendOnly = false
			}
		}
	}
	return d
}

func lcsScript(old, upd []*Node) []editOp {
	// Common prefix and suffix need no table.
	pre := 0
	for pre < len(old) && pre < len(upd) && sameContent(old[pre], upd[pre]) {
		pre++
	}
	suf := 0
	for suf < len(old)-pre && suf < len(upd)-pre && sameContent(old[len(old)-1-suf], upd[len(upd)-1-suf]) {
		suf++
	}
	var script []editOp
	for k := 0; k < pre; k++ {
		script = append(script, editOp{'k', k, k})
	}
	a, b := old[pre:len(old)-suf], upd[pre:len(upd)-suf]
	n, m := len(a), len(b)
	if n > 0 && m > 0 && (n+1)*(m+1) <= maxLCSCells {
		dp := make([]int32, (n+1)*(m+1))
		at := func(i, j int) int32 { return dp[i*(m+1)+j] }
		for i := n - 1; i >= 0; i-- {
			for j := m - 1; j >= 0; j-- {
				v := at(i+1, j)
				if w := at(i, j+1); w > v {
					v = w
				}
				if sameContent(a[i], b[j]) {
					if w := at(i+1, j+1) + 1; w > v {
						v = w
					}
				}
				dp[i*(m+1)+j] = v
			}
		}
		i, j := 0, 0
		for i < n && j < m {
			switch {
			case sameContent(a[i], b[j]) && at(i, j) == at(i+1, j+1)+1:
				script = append(script, editOp{'k', pre + i, pre + j})
				i++
				j++
			case at(i+1, j) >= at(i, j+1):
				script = append(script, editOp{'d', pre + i, 0})
				i++
			default:
				script = append(script, editOp{'i', 0, pre + j})
				j++
			}
		}
		for ; i < n; i++ {
			script = append(script, editOp{'d', pre + i, 0})
		}
		for ; j < m; j++ {
			script = append(script, editOp{'i', 0, pre + j})
		}
	} else {
		for i := range a {
			script = append(script, editOp{'d', pre + i, 0})
		}
		for j := range b {
			script = append(script, editOp{'i', 0, pre + j})
		}
	}
	for k := 0; k < suf; k++ {
		script = append(script, editOp{'k', len(old) - suf + k, len(upd) - suf + k})
	}
	return script
}
