package loom

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Layout of the .loom directory.
const (
	Dir        = ".loom"
	NodesDir   = "nodes"
	ReqDir     = "requirements"
	ConfigFile = "config.yaml"
)

// Config is .loom/config.yaml.
type Config struct {
	Version    int      `yaml:"version"`
	SkillDirs  []string `yaml:"skill_dirs"`
	AgentsFile string   `yaml:"agents_file"`
	Ignore     []string `yaml:"ignore,omitempty"`
}

// DefaultConfig returns the configuration written by `loom init`.
func DefaultConfig() Config {
	return Config{
		Version:    1,
		SkillDirs:  []string{".claude/skills", ".agents/skills"},
		AgentsFile: "AGENTS.md",
	}
}

// Severity of an Issue.
type Severity string

const (
	SevError Severity = "error"
	SevWarn  Severity = "warn"
)

// Issue is a problem found while loading or checking a project.
type Issue struct {
	Severity Severity `json:"severity"`
	Path     string   `json:"path"`
	Msg      string   `json:"message"`
}

func errIssue(path, format string, args ...any) Issue {
	return Issue{SevError, path, fmt.Sprintf(format, args...)}
}

func warnIssue(path, format string, args ...any) Issue {
	return Issue{SevWarn, path, fmt.Sprintf(format, args...)}
}

// Project is a loaded .loom directory with derived reverse indexes.
type Project struct {
	Root   string
	Config Config
	Nodes  map[string]*Node
	Reqs   map[string]*Requirement
	// ReqFiles holds every requirement id with a file on disk, including
	// files that failed to parse, so generated skills are never pruned
	// because of a transient syntax error.
	ReqFiles map[string]bool

	Children   map[string][]string // part_of reversed
	Dependents map[string][]string // depends_on reversed
	Callers    map[string][]string // calls reversed
}

// ErrNoProject is returned by FindRoot when no .loom directory is found.
var ErrNoProject = errors.New("not a loom project (no .loom/ found); run 'loom init'")

// FindRoot walks up from start to the first directory containing .loom/.
func FindRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if fi, err := os.Stat(filepath.Join(dir, Dir)); err == nil && fi.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoProject
		}
		dir = parent
	}
}

// Load reads the project rooted at root. Unreadable files are reported as
// issues and skipped; everything else is still loaded.
func Load(root string) (*Project, []Issue) {
	p := &Project{
		Root:     root,
		Config:   DefaultConfig(),
		Nodes:    map[string]*Node{},
		Reqs:     map[string]*Requirement{},
		ReqFiles: map[string]bool{},
	}
	var issues []Issue
	issues = append(issues, p.loadConfig()...)
	issues = append(issues, p.loadNodes()...)
	issues = append(issues, p.loadReqs()...)
	p.Reindex()
	return p, issues
}

func (p *Project) loadConfig() []Issue {
	rel := Dir + "/" + ConfigFile
	data, err := os.ReadFile(filepath.Join(p.Root, Dir, ConfigFile))
	if errors.Is(err, fs.ErrNotExist) {
		return []Issue{warnIssue(rel, "missing; using defaults")}
	}
	if err != nil {
		return []Issue{errIssue(rel, "%v", err)}
	}
	var c Config
	if err := decodeStrict(string(data), &c); err != nil {
		return []Issue{errIssue(rel, "invalid config: %v; using defaults", err)}
	}
	def := DefaultConfig()
	if c.Version == 0 {
		c.Version = def.Version
	}
	if c.SkillDirs == nil {
		c.SkillDirs = def.SkillDirs
	}
	if c.AgentsFile == "" {
		c.AgentsFile = def.AgentsFile
	}
	p.Config = c
	return nil
}

func (p *Project) loadNodes() []Issue {
	var issues []Issue
	base := filepath.Join(p.Root, Dir, NodesDir)
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && path == base {
				return fs.SkipAll
			}
			issues = append(issues, errIssue(p.Rel(path), "%v", err))
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel := p.Rel(path)
		if filepath.Ext(path) != ".md" {
			issues = append(issues, warnIssue(rel, "not a .md file; ignored"))
			return nil
		}
		relToBase, _ := filepath.Rel(base, path)
		id := strings.TrimSuffix(filepath.ToSlash(relToBase), ".md")
		data, err := os.ReadFile(path)
		if err != nil {
			issues = append(issues, errIssue(rel, "%v", err))
			return nil
		}
		n, err := ParseNode(id, rel, data)
		if err != nil {
			issues = append(issues, errIssue(rel, "%v", err))
			return nil
		}
		p.Nodes[id] = n
		return nil
	})
	if err != nil {
		issues = append(issues, errIssue(Dir+"/"+NodesDir, "%v", err))
	}
	return issues
}

func (p *Project) loadReqs() []Issue {
	dir := filepath.Join(p.Root, Dir, ReqDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return []Issue{errIssue(Dir+"/"+ReqDir, "%v", err)}
	}
	var issues []Issue
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		rel := p.Rel(path)
		if e.IsDir() || filepath.Ext(e.Name()) != ".md" {
			issues = append(issues, warnIssue(rel, "not a .md file; ignored"))
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".md")
		p.ReqFiles[id] = true
		data, err := os.ReadFile(path)
		if err != nil {
			issues = append(issues, errIssue(rel, "%v", err))
			continue
		}
		r, err := ParseRequirement(id, rel, data)
		if err != nil {
			issues = append(issues, errIssue(rel, "%v", err))
			continue
		}
		p.Reqs[id] = r
	}
	return issues
}

// Reindex rebuilds the reverse edge indexes. Call it after mutating nodes.
func (p *Project) Reindex() {
	p.Children = map[string][]string{}
	p.Dependents = map[string][]string{}
	p.Callers = map[string][]string{}
	for _, id := range p.NodeIDs() {
		for _, r := range p.Nodes[id].Refs() {
			switch r.Type {
			case EdgePartOf:
				p.Children[r.To] = append(p.Children[r.To], id)
			case EdgeDependsOn:
				p.Dependents[r.To] = append(p.Dependents[r.To], id)
			case EdgeCalls:
				p.Callers[r.To] = append(p.Callers[r.To], id)
			}
		}
	}
}

// NodeIDs returns all node ids sorted.
func (p *Project) NodeIDs() []string {
	ids := make([]string, 0, len(p.Nodes))
	for id := range p.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// ReqIDs returns all requirement ids sorted.
func (p *Project) ReqIDs() []string {
	ids := make([]string, 0, len(p.Reqs))
	for id := range p.Reqs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// Rel returns path relative to the project root, slash-separated.
func (p *Project) Rel(path string) string {
	rel, err := filepath.Rel(p.Root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

// Abs resolves a slash-separated project-relative path (absolute paths pass through).
func (p *Project) Abs(rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(p.Root, filepath.FromSlash(rel))
}

// NodeFile returns the absolute path of the file for node id.
func (p *Project) NodeFile(id string) string {
	return filepath.Join(p.Root, Dir, NodesDir, filepath.FromSlash(id)+".md")
}

// ReqFile returns the absolute path of the file for requirement id.
func (p *Project) ReqFile(id string) string {
	return filepath.Join(p.Root, Dir, ReqDir, id+".md")
}

// SaveNode writes n to its file and registers it in the project.
// Call Reindex afterwards if edges changed.
func (p *Project) SaveNode(n *Node) error {
	data, err := n.Marshal()
	if err != nil {
		return err
	}
	path := p.NodeFile(n.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	n.Path = p.Rel(path)
	p.Nodes[n.ID] = n
	return nil
}

// DeleteNode removes the node file, prunes now-empty directories below
// .loom/nodes and unregisters the node. Call Reindex afterwards.
func (p *Project) DeleteNode(id string) error {
	path := p.NodeFile(id)
	if err := os.Remove(path); err != nil {
		return err
	}
	base := filepath.Join(p.Root, Dir, NodesDir)
	for dir := filepath.Dir(path); dir != base && strings.HasPrefix(dir, base); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil { // fails when not empty
			break
		}
	}
	delete(p.Nodes, id)
	return nil
}

// SaveRequirement writes r to its file and registers it in the project.
func (p *Project) SaveRequirement(r *Requirement) error {
	data, err := r.Marshal()
	if err != nil {
		return err
	}
	path := p.ReqFile(r.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	r.Path = p.Rel(path)
	p.Reqs[r.ID] = r
	p.ReqFiles[r.ID] = true
	return nil
}

// ReferencedBy returns the ids of nodes with an edge to id, sorted.
func (p *Project) ReferencedBy(id string) []string {
	var out []string
	for _, other := range p.NodeIDs() {
		for _, r := range p.Nodes[other].Refs() {
			if r.To == id {
				out = append(out, other)
				break
			}
		}
	}
	return out
}

// NodesWithRequirement returns the ids of nodes referencing requirement id, sorted.
func (p *Project) NodesWithRequirement(id string) []string {
	var out []string
	for _, nid := range p.NodeIDs() {
		if slices.Contains(p.Nodes[nid].Requirements, id) {
			out = append(out, nid)
		}
	}
	return out
}
