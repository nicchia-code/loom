package loom

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// UncoveredOptions configures Project.Uncovered.
type UncoveredOptions struct {
	Paths   []string // optional project-relative path prefixes to restrict the scan
	Exclude []string // additional glob patterns to ignore
}

// UncoveredResult reports project files not covered by any node's files globs.
type UncoveredResult struct {
	Uncovered []string `json:"uncovered"`
	Total     int      `json:"total"`
	Covered   int      `json:"covered"`
}

// Uncovered returns project files (respecting .gitignore when inside a git
// repo, excluding loom-managed files, config.yaml ignore patterns and
// opts.Exclude) that are not matched by any node's files patterns.
func (p *Project) Uncovered(opts UncoveredOptions) (UncoveredResult, error) {
	excludes, err := p.ignorePatterns(opts.Exclude)
	if err != nil {
		return UncoveredResult{}, err
	}
	filters := make([]string, 0, len(opts.Paths))
	for _, raw := range opts.Paths {
		clean := path.Clean(strings.TrimPrefix(filepath.ToSlash(raw), "./"))
		if clean != "." && clean != "" {
			filters = append(filters, strings.TrimSuffix(clean, "/"))
		}
	}

	files, err := p.projectFiles()
	if err != nil {
		return UncoveredResult{}, err
	}

	nodePats := p.allNodePatterns()
	res := UncoveredResult{Uncovered: []string{}}
	for _, rel := range files {
		if len(filters) > 0 && !matchesAnyPrefix(rel, filters) {
			continue
		}
		if matchesAny(rel, excludes) {
			continue
		}
		res.Total++
		if matchesAny(rel, nodePats) {
			res.Covered++
			continue
		}
		res.Uncovered = append(res.Uncovered, rel)
	}
	slices.Sort(res.Uncovered)
	return res, nil
}

func (p *Project) ignorePatterns(extra []string) ([]string, error) {
	pats := []string{Dir, "CLAUDE.md"}
	if af := normPattern(p.Config.AgentsFile); af != "" {
		pats = append(pats, af)
	}
	for _, d := range p.Config.SkillDirs {
		if norm := normPattern(filepath.ToSlash(d)); norm != "" {
			pats = append(pats, norm)
		}
	}
	for _, raw := range p.Config.Ignore {
		norm := normPattern(filepath.ToSlash(raw))
		if norm == "" {
			continue
		}
		if !doublestar.ValidatePattern(norm) {
			return nil, fmt.Errorf("invalid ignore pattern %q in %s/%s", raw, Dir, ConfigFile)
		}
		pats = append(pats, norm)
	}
	for _, raw := range extra {
		norm := normPattern(filepath.ToSlash(raw))
		if norm == "" {
			continue
		}
		if !doublestar.ValidatePattern(norm) {
			return nil, fmt.Errorf("invalid exclude pattern %q", raw)
		}
		pats = append(pats, norm)
	}
	return pats, nil
}

func (p *Project) allNodePatterns() []string {
	var pats []string
	for _, n := range p.Nodes {
		for _, pat := range n.Files {
			if norm := normPattern(filepath.ToSlash(pat)); norm != "" {
				pats = append(pats, norm)
			}
		}
	}
	return pats
}

func matchesAny(rel string, pats []string) bool {
	for _, pat := range pats {
		if covers(pat, rel) {
			return true
		}
	}
	return false
}

func matchesAnyPrefix(rel string, prefixes []string) bool {
	for _, pref := range prefixes {
		if rel == pref || strings.HasPrefix(rel, pref+"/") {
			return true
		}
	}
	return false
}

// projectFiles lists files under p.Root. Inside a git worktree it uses
// git ls-files so .gitignore rules are respected; otherwise it walks the tree.
func (p *Project) projectFiles() ([]string, error) {
	if files, ok := gitProjectFiles(p.Root); ok {
		return files, nil
	}
	return walkProjectFiles(p.Root)
}

func gitProjectFiles(root string) ([]string, bool) {
	cmd := exec.Command("git", "-C", root, "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", ".")
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	var files []string
	for _, entry := range bytes.Split(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		rel := path.Clean(strings.TrimPrefix(filepath.ToSlash(string(entry)), "./"))
		if rel == "." || strings.HasPrefix(rel, "../") {
			continue
		}
		// Skip unstaged deletions and gitlink/submodule directories.
		fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || fi.IsDir() {
			continue
		}
		files = append(files, rel)
	}
	return files, true
}

func walkProjectFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, err
}
