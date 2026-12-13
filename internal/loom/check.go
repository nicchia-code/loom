package loom

import (
	"errors"
	"os"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// Check validates the loaded graph and requirements. Load issues are not
// repeated here; callers combine both.
func (p *Project) Check() []Issue {
	var issues []Issue
	for _, pat := range p.Config.Ignore {
		if !doublestar.ValidatePattern(normPattern(pat)) {
			issues = append(issues, errIssue(Dir+"/"+ConfigFile, "invalid ignore pattern %q", pat))
		}
	}
	for _, id := range p.NodeIDs() {
		issues = append(issues, p.checkNode(p.Nodes[id])...)
	}
	issues = append(issues, p.checkPartOfCycles()...)
	for _, id := range p.ReqIDs() {
		r := p.Reqs[id]
		if !ValidReqID(id) {
			issues = append(issues, errIssue(r.Path, "invalid requirement id %q: use kebab-case, at most %d chars", id, maxReqID))
		}
		switch d := strings.TrimSpace(r.Description); {
		case d == "":
			issues = append(issues, errIssue(r.Path, "missing description"))
		case len(d) > MaxDescription:
			issues = append(issues, errIssue(r.Path, "description is %d chars; max %d", len(d), MaxDescription))
		}
	}
	return issues
}

func (p *Project) checkNode(n *Node) []Issue {
	var issues []Issue
	if !ValidNodeID(n.ID) {
		issues = append(issues, errIssue(n.Path, "invalid node id %q: use kebab-case segments separated by '/'", n.ID))
	}
	if n.Kind == "" {
		issues = append(issues, errIssue(n.Path, "missing kind (one of %s)", strings.Join(Kinds, ", ")))
	} else if !ValidKind(n.Kind) {
		issues = append(issues, errIssue(n.Path, "invalid kind %q (one of %s)", n.Kind, strings.Join(Kinds, ", ")))
	}
	for _, r := range n.Refs() {
		switch {
		case r.To == n.ID:
			issues = append(issues, errIssue(n.Path, "%s references itself", r.Type))
		case p.Nodes[r.To] == nil:
			issues = append(issues, errIssue(n.Path, "%s references missing node %q", r.Type, r.To))
		}
	}
	for _, req := range n.Requirements {
		if p.Reqs[req] == nil {
			issues = append(issues, errIssue(n.Path, "references missing requirement %q", req))
		}
	}
	for _, pat := range n.Files {
		norm := normPattern(pat)
		if !doublestar.ValidatePattern(norm) {
			issues = append(issues, errIssue(n.Path, "invalid files pattern %q", pat))
			continue
		}
		if !p.patternMatchesAny(norm) {
			issues = append(issues, warnIssue(n.Path, "files pattern %q matches nothing", pat))
		}
	}
	if len(n.Files) == 0 && len(p.Children[n.ID]) == 0 && n.Kind != "external" {
		issues = append(issues, warnIssue(n.Path, "no files and no children: node is not anchored to code"))
	}
	return issues
}

var errFound = errors.New("found")

func (p *Project) patternMatchesAny(pat string) bool {
	if !hasMeta(pat) {
		_, err := os.Stat(p.Abs(pat))
		return err == nil
	}
	err := doublestar.GlobWalk(os.DirFS(p.Root), pat, func(string, os.DirEntry) error { return errFound })
	return errors.Is(err, errFound)
}

// checkPartOfCycles reports each part_of cycle once. Every node has at most
// one parent, so following parents from each node finds every cycle.
func (p *Project) checkPartOfCycles() []Issue {
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var issues []Issue
	for _, id := range p.NodeIDs() {
		var chain []string
		cur := id
		for p.Nodes[cur] != nil && state[cur] == 0 {
			state[cur] = visiting
			chain = append(chain, cur)
			cur = p.Nodes[cur].PartOf
		}
		if p.Nodes[cur] != nil && state[cur] == visiting {
			start := 0
			for chain[start] != cur {
				start++
			}
			if len(chain)-start > 1 { // self-loops are reported by checkNode
				cycle := append(chain[start:len(chain):len(chain)], cur)
				issues = append(issues, errIssue(p.Nodes[cur].Path, "part_of cycle: %s", strings.Join(cycle, " -> ")))
			}
		}
		for _, c := range chain {
			state[c] = done
		}
	}
	return issues
}

// normPattern makes a files entry comparable with slash-separated project paths.
func normPattern(pat string) string {
	pat = strings.TrimPrefix(pat, "./")
	return strings.TrimSuffix(pat, "/")
}

func hasMeta(pat string) bool { return strings.ContainsAny(pat, "*?[{\\") }
