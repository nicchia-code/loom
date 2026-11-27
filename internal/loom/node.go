// Package loom implements the .loom/ data model: architecture nodes,
// requirements, project loading, validation and graph queries.
package loom

import (
	"regexp"
	"slices"
	"strings"
)

// Kinds lists the valid node kinds.
var Kinds = []string{"module", "component", "flow", "data", "external"}

// Edge types between nodes.
const (
	EdgeDependsOn = "depends_on"
	EdgeCalls     = "calls"
	EdgePartOf    = "part_of"
)

// EdgeTypes lists the edge types accepted by link/unlink.
var EdgeTypes = []string{EdgeDependsOn, EdgeCalls, EdgePartOf}

// MaxDescription is the Agent Skills limit for a skill description.
const MaxDescription = 1024

// maxReqID keeps "loom-req-<id>" within the 64-char skill name limit.
const maxReqID = 55

var segmentRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidKind reports whether k is a known node kind.
func ValidKind(k string) bool { return slices.Contains(Kinds, k) }

// ValidNodeID reports whether id is a slash-separated list of kebab-case segments.
func ValidNodeID(id string) bool {
	if id == "" {
		return false
	}
	for _, seg := range strings.Split(id, "/") {
		if !segmentRe.MatchString(seg) {
			return false
		}
	}
	return true
}

// ValidReqID reports whether id is a valid requirement id.
func ValidReqID(id string) bool {
	return len(id) <= maxReqID && segmentRe.MatchString(id)
}

// Node is one element of the architecture graph, stored in .loom/nodes/<id>.md.
// Field order defines the canonical frontmatter order.
type Node struct {
	ID           string   `yaml:"-" json:"id"`
	Kind         string   `yaml:"kind,omitempty" json:"kind"`
	Title        string   `yaml:"title,omitempty" json:"title,omitempty"`
	Summary      string   `yaml:"summary,omitempty" json:"summary,omitempty"`
	Files        []string `yaml:"files,omitempty" json:"files,omitempty"`
	PartOf       string   `yaml:"part_of,omitempty" json:"part_of,omitempty"`
	DependsOn    []string `yaml:"depends_on,omitempty" json:"depends_on,omitempty"`
	Calls        []string `yaml:"calls,omitempty" json:"calls,omitempty"`
	Requirements []string `yaml:"requirements,omitempty" json:"requirements,omitempty"`
	Tags         []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	Body         string   `yaml:"-" json:"body,omitempty"`
	// Path is the node file path relative to the project root, slash-separated.
	Path string `yaml:"-" json:"path"`
}

// Ref is an outgoing edge of a node.
type Ref struct {
	Type string `json:"type"`
	To   string `json:"to"`
}

// Refs returns all outgoing node edges (part_of, depends_on, calls).
func (n *Node) Refs() []Ref {
	var refs []Ref
	if n.PartOf != "" {
		refs = append(refs, Ref{EdgePartOf, n.PartOf})
	}
	for _, to := range n.DependsOn {
		refs = append(refs, Ref{EdgeDependsOn, to})
	}
	for _, to := range n.Calls {
		refs = append(refs, Ref{EdgeCalls, to})
	}
	return refs
}

// AddEdge adds an edge; it reports false if the edge already existed.
// For part_of the previous parent is replaced.
func (n *Node) AddEdge(typ, to string) bool {
	switch typ {
	case EdgePartOf:
		if n.PartOf == to {
			return false
		}
		n.PartOf = to
		return true
	case EdgeDependsOn:
		return AddUnique(&n.DependsOn, to)
	case EdgeCalls:
		return AddUnique(&n.Calls, to)
	}
	return false
}

// RemoveEdge removes an edge; it reports false if the edge did not exist.
func (n *Node) RemoveEdge(typ, to string) bool {
	switch typ {
	case EdgePartOf:
		if n.PartOf != to {
			return false
		}
		n.PartOf = ""
		return true
	case EdgeDependsOn:
		return RemoveValue(&n.DependsOn, to)
	case EdgeCalls:
		return RemoveValue(&n.Calls, to)
	}
	return false
}

// ReplaceRef rewrites every edge pointing to old so it points to new.
// It reports whether anything changed.
func (n *Node) ReplaceRef(old, new string) bool {
	changed := false
	if n.PartOf == old {
		n.PartOf = new
		changed = true
	}
	for _, list := range []*[]string{&n.DependsOn, &n.Calls} {
		if RemoveValue(list, old) {
			AddUnique(list, new)
			changed = true
		}
	}
	return changed
}

// DropRef removes every edge pointing to id. It reports whether anything changed.
func (n *Node) DropRef(id string) bool {
	changed := false
	if n.PartOf == id {
		n.PartOf = ""
		changed = true
	}
	for _, list := range []*[]string{&n.DependsOn, &n.Calls} {
		if RemoveValue(list, id) {
			changed = true
		}
	}
	return changed
}

// AddUnique appends v to list unless present; it reports whether it was added.
func AddUnique(list *[]string, v string) bool {
	if slices.Contains(*list, v) {
		return false
	}
	*list = append(*list, v)
	return true
}

// RemoveValue removes every occurrence of v; it reports whether anything was removed.
func RemoveValue(list *[]string, v string) bool {
	before := len(*list)
	*list = slices.DeleteFunc(*list, func(s string) bool { return s == v })
	return len(*list) != before
}

// Requirement is a project-wide constraint stored in .loom/requirements/<id>.md
// and published as an injected skill.
type Requirement struct {
	ID          string `yaml:"-" json:"id"`
	Description string `yaml:"description" json:"description"`
	Body        string `yaml:"-" json:"body,omitempty"`
	Path        string `yaml:"-" json:"path"`
}
