package loom

import (
	"path"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// EdgeAll selects every dependency edge (depends_on and calls) in Deps.
const EdgeAll = "all"

// DepNode is one entry of a dependency traversal.
type DepNode struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind,omitempty"`
	Summary  string     `json:"summary,omitempty"`
	Edge     string     `json:"edge,omitempty"`    // edge type leading here from the parent
	Missing  bool       `json:"missing,omitempty"` // edge target does not exist
	Seen     bool       `json:"seen,omitempty"`    // already expanded elsewhere in this traversal
	Children []*DepNode `json:"children,omitempty"`
}

// Deps walks depends_on/calls edges from id. depth <= 0 means unlimited.
// reverse follows incoming edges (dependents/callers). edge is
// EdgeDependsOn, EdgeCalls or EdgeAll. Each node is expanded once.
func (p *Project) Deps(id string, depth int, reverse bool, edge string) *DepNode {
	root := p.depNode(id, "")
	visited := map[string]bool{id: true}
	var expand func(n *DepNode, level int)
	expand = func(n *DepNode, level int) {
		if depth > 0 && level >= depth {
			return
		}
		for _, r := range p.depEdges(n.ID, reverse, edge) {
			c := p.depNode(r.To, r.Type)
			switch {
			case c.Missing:
			case visited[r.To]:
				c.Seen = true
			default:
				visited[r.To] = true
				expand(c, level+1)
			}
			n.Children = append(n.Children, c)
		}
	}
	if !root.Missing {
		expand(root, 0)
	}
	return root
}

func (p *Project) depNode(id, edge string) *DepNode {
	n := p.Nodes[id]
	if n == nil {
		return &DepNode{ID: id, Edge: edge, Missing: true}
	}
	return &DepNode{ID: id, Kind: n.Kind, Summary: n.Summary, Edge: edge}
}

func (p *Project) depEdges(id string, reverse bool, edge string) []Ref {
	var refs []Ref
	add := func(typ string, ids []string) {
		if edge != EdgeAll && edge != typ {
			return
		}
		for _, to := range ids {
			refs = append(refs, Ref{typ, to})
		}
	}
	if reverse {
		add(EdgeDependsOn, p.Dependents[id])
		add(EdgeCalls, p.Callers[id])
		return refs
	}
	if n := p.Nodes[id]; n != nil {
		add(EdgeDependsOn, n.DependsOn)
		add(EdgeCalls, n.Calls)
	}
	return refs
}

// Descendants returns all nodes below id via part_of, depth-first, sorted per level.
func (p *Project) Descendants(id string) []string {
	var out []string
	seen := map[string]bool{id: true}
	var walk func(string)
	walk = func(cur string) {
		for _, c := range p.Children[cur] {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
				walk(c)
			}
		}
	}
	walk(id)
	return out
}

// Roots returns nodes without an existing parent, sorted.
func (p *Project) Roots() []string {
	var out []string
	for _, id := range p.NodeIDs() {
		if p.Nodes[p.Nodes[id].PartOf] == nil {
			out = append(out, id)
		}
	}
	return out
}

// WhereResult tells which nodes cover a path.
type WhereResult struct {
	Path  string   `json:"path"`
	Nodes []string `json:"nodes"`
	// Near is set when no files pattern matches the path itself and Nodes are
	// the nodes whose patterns are rooted in this ancestor directory.
	Near string `json:"near,omitempty"`
}

// Where finds the nodes whose files cover rel (slash-separated, relative to
// the root). Without a direct match it walks up the directory tree and
// returns the nodes whose patterns are rooted in the closest ancestor.
func (p *Project) Where(rel string) WhereResult {
	rel = path.Clean(strings.TrimPrefix(rel, "./"))
	res := WhereResult{Path: rel}
	ids := p.NodeIDs()
	for _, id := range ids {
		if slices.ContainsFunc(p.Nodes[id].Files, func(pat string) bool { return covers(normPattern(pat), rel) }) {
			res.Nodes = append(res.Nodes, id)
		}
	}
	if len(res.Nodes) > 0 {
		return res
	}
	for dir := rel; dir != "." && dir != "/"; dir = path.Dir(dir) {
		for _, id := range ids {
			if slices.ContainsFunc(p.Nodes[id].Files, func(pat string) bool { return patternBase(normPattern(pat)) == dir }) {
				res.Nodes = append(res.Nodes, id)
			}
		}
		if len(res.Nodes) > 0 {
			res.Near = dir
			return res
		}
	}
	return res
}

// covers reports whether pattern matches rel; a literal directory pattern
// covers everything below it.
func covers(pat, rel string) bool {
	if ok, _ := doublestar.Match(pat, rel); ok {
		return true
	}
	return !hasMeta(pat) && strings.HasPrefix(rel, pat+"/")
}

// patternBase is the directory a pattern is rooted in: its static prefix for
// globs, the parent directory for literal files.
func patternBase(pat string) string {
	base, _ := doublestar.SplitPattern(pat)
	return base
}

// SearchHit is a node matching a search query.
type SearchHit struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Summary string `json:"summary,omitempty"`
	Snippet string `json:"snippet,omitempty"` // body line containing the match, if the match is in the body
}

// Search finds nodes whose id, title, summary, tags or body contain q (case-insensitive).
func (p *Project) Search(q string) []SearchHit {
	q = strings.ToLower(q)
	var hits []SearchHit
	for _, id := range p.NodeIDs() {
		n := p.Nodes[id]
		hit := SearchHit{ID: id, Kind: n.Kind, Summary: n.Summary}
		meta := strings.ToLower(strings.Join(append([]string{id, n.Title, n.Summary}, n.Tags...), "\n"))
		if strings.Contains(meta, q) {
			hits = append(hits, hit)
			continue
		}
		for _, line := range strings.Split(n.Body, "\n") {
			if strings.Contains(strings.ToLower(line), q) {
				hit.Snippet = strings.TrimSpace(line)
				hits = append(hits, hit)
				break
			}
		}
	}
	return hits
}

// Suggest returns existing node ids containing the last segment of an unknown id.
func (p *Project) Suggest(id string) []string {
	needle := id
	if i := strings.LastIndexByte(id, '/'); i >= 0 {
		needle = id[i+1:]
	}
	var out []string
	for _, other := range p.NodeIDs() {
		if needle != "" && strings.Contains(other, needle) {
			out = append(out, other)
		}
	}
	return out
}
