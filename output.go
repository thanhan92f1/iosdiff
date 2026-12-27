package iosdiff

import (
	"encoding/json"
	"io"
	"strings"
)

func opPrefix(o Op) string {
	switch o {
	case Add:
		return "+"
	case Remove:
		return "-"
	}
	return " "
}

// WriteText writes the difference as an indented tree. Lines start with
// "+" (only in intended), "-" (only in running) or " " (unchanged parent
// shown for context), followed by a space and the line indented one space
// per level.
func (r *Result) WriteText(w io.Writer) error {
	var sb strings.Builder
	writeChanges(&sb, r.Changes, 0)
	_, err := io.WriteString(w, sb.String())
	return err
}

func writeChanges(sb *strings.Builder, changes []*Change, depth int) {
	for _, c := range changes {
		if c.Kind == KindGroup {
			writeChanges(sb, c.Children, depth)
			continue
		}
		p := opPrefix(c.Op) + " " + strings.Repeat(" ", depth)
		sb.WriteString(p + c.Text + "\n")
		for _, b := range c.Body {
			sb.WriteString(p + " " + b + "\n")
		}
		writeChanges(sb, c.Children, depth+1)
	}
}

// WriteJSON writes the difference as JSON:
//
//	{"equal": false, "added": 3, "removed": 2, "changes": [{"op": "context", "text": "...", "children": [...]}]}
func (r *Result) WriteJSON(w io.Writer) error {
	added, removed := r.Stats()
	out := struct {
		Equal   bool      `json:"equal"`
		Added   int       `json:"added"`
		Removed int       `json:"removed"`
		Changes []*Change `json:"changes"`
	}{r.Equal(), added, removed, r.Changes}
	if out.Changes == nil {
		out.Changes = []*Change{}
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
