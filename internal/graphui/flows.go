package graphui

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nicchia-code/loom/internal/loom"
	"gopkg.in/yaml.v3"
)

// FlowsDir is the subdirectory inside .loom/ storing agent-synthesized flow specs.
const FlowsDir = "flows"

// ValidStepKinds lists the n8n-style step kinds supported in .loom/flows/*.yaml.
var ValidStepKinds = []string{
	"trigger",
	"ui",
	"auth",
	"validate",
	"logic",
	"db_read",
	"db_write",
	"external",
	"response",
	"error",
}

// ValidBranchTypes lists valid branch tags for FlowNext.
var ValidBranchTypes = []string{"", "ok", "error", "cond"}

// ValidTestKinds lists valid test kinds in FlowTest.
var ValidTestKinds = []string{"unit", "integration", "ui"}

// FlowSpec represents one end-to-end business flow in .loom/flows/<id>.yaml.
type FlowSpec struct {
	ID           string            `yaml:"id,omitempty" json:"id"`
	Title        string            `yaml:"title" json:"title"`
	Language     string            `yaml:"language,omitempty" json:"language,omitempty"`
	Summary      string            `yaml:"summary,omitempty" json:"summary,omitempty"`
	Trigger      string            `yaml:"trigger,omitempty" json:"trigger,omitempty"`
	Tags         []string          `yaml:"tags,omitempty" json:"tags"`
	SourceHashes map[string]string `yaml:"source_hashes,omitempty" json:"sourceHashes"`
	Steps        []FlowStep        `yaml:"steps" json:"steps"`
	Tests        []FlowTest        `yaml:"tests,omitempty" json:"tests"`
}

// FlowTest binds a deterministic test command to one enumerated flow path.
type FlowTest struct {
	ID            string   `yaml:"id" json:"id"`
	Name          string   `yaml:"name" json:"name"`
	Kind          string   `yaml:"kind" json:"kind"` // unit | integration | ui
	Path          []string `yaml:"path" json:"path"`
	File          string   `yaml:"file,omitempty" json:"file,omitempty"`
	Cwd           string   `yaml:"cwd,omitempty" json:"cwd,omitempty"`
	Command       string   `yaml:"command" json:"command"`
	RequiresEnv   []string `yaml:"requires_env,omitempty" json:"requiresEnv"`
	RequiresFiles []string `yaml:"requires_files,omitempty" json:"requiresFiles"`
	RequiresURL   string   `yaml:"requires_url,omitempty" json:"requiresUrl,omitempty"`
}

// FlowPath is a deterministically enumerated execution path from trigger to terminal step.
type FlowPath struct {
	ID          string   `json:"id"`
	Steps       []string `json:"steps"`
	Labels      []string `json:"labels"`
	Outcome     string   `json:"outcome"` // happy | unhappy
	Status      string   `json:"status"`  // pass | fail | blocked | untested
	TestIDs     []string `json:"testIds"`
	AgentPrompt string   `json:"agentPrompt"`
}

// FlowTestSummary aggregates path and test status counts for one flow.
type FlowTestSummary struct {
	TotalPaths    int `json:"totalPaths"`
	PassedPaths   int `json:"passedPaths"`
	FailedPaths   int `json:"failedPaths"`
	BlockedPaths  int `json:"blockedPaths"`
	UntestedPaths int `json:"untestedPaths"`
	TotalTests    int `json:"totalTests"`
}

// TestRunRecord persists the latest deterministic execution outcome for a FlowTest.
type TestRunRecord struct {
	FlowID         string   `json:"flowId"`
	TestID         string   `json:"testId"`
	Status         string   `json:"status"` // pass | fail | blocked
	DurationMs     int64    `json:"durationMs"`
	RanAt          string   `json:"ranAt"`
	Output         string   `json:"output,omitempty"`
	BlockedReasons []string `json:"blockedReasons,omitempty"`
}

// FlowStep is a single node inside a FlowSpec.
type FlowStep struct {
	ID      string     `yaml:"id" json:"id"`
	Kind    string     `yaml:"kind" json:"kind"`
	Label   string     `yaml:"label" json:"label"`
	Node    string     `yaml:"node,omitempty" json:"node,omitempty"`
	File    string     `yaml:"file,omitempty" json:"file,omitempty"`
	Lines   string     `yaml:"lines,omitempty" json:"lines,omitempty"`
	Summary string     `yaml:"summary,omitempty" json:"summary,omitempty"`
	Inputs  []string   `yaml:"inputs,omitempty" json:"inputs"`
	Outputs []string   `yaml:"outputs,omitempty" json:"outputs"`
	Next    []FlowNext `yaml:"next,omitempty" json:"next"`
	Risks   []StepRisk `yaml:"risks,omitempty" json:"risks"`
}

// FlowNext is a directed transition from one FlowStep to another.
type FlowNext struct {
	To     string `yaml:"to" json:"to"`
	Label  string `yaml:"label,omitempty" json:"label,omitempty"`
	Branch string `yaml:"branch,omitempty" json:"branch,omitempty"`
}

// StepRisk is a semantic risk discovered by an agent while analyzing a step.
type StepRisk struct {
	Severity string `yaml:"severity" json:"severity"` // error | warn | info
	Message  string `yaml:"message" json:"message"`
}

// LoadedFlow is a parsed FlowSpec enriched with file path, staleness status, paths and test results.
type LoadedFlow struct {
	FlowSpec
	Path         string                   `json:"path"`
	Status       string                   `json:"status"` // fresh | stale | unsealed
	StaleFiles   []string                 `json:"staleFiles"`
	MissingFiles []string                 `json:"missingFiles"`
	RiskCount    int                      `json:"riskCount"`
	Paths        []FlowPath               `json:"paths"`
	TestSummary  FlowTestSummary          `json:"testSummary"`
	TestRecords  map[string]TestRunRecord `json:"testRecords"`
}

// SealResult summarizes sealing one flow YAML with current file SHA-256 hashes.
type SealResult struct {
	ID        string            `json:"id"`
	Path      string            `json:"path"`
	FileCount int               `json:"fileCount"`
	Hashes    map[string]string `json:"hashes"`
}

// InitBlueprint gives an agent everything needed to author/update .loom/flows/*.yaml.
type InitBlueprint struct {
	ProjectRoot          string               `json:"projectRoot"`
	FlowsDir             string               `json:"flowsDir"`
	Language             string               `json:"language,omitempty"`
	ExistingFlows        []FlowStatusSummary  `json:"existingFlows"`
	CandidateEntrypoints []string             `json:"candidateEntrypoints"`
	NodesSummary         []NodeBlueprintEntry `json:"nodesSummary"`
	SchemaExample        string               `json:"schemaExample"`
	NextSteps            []string             `json:"nextSteps"`
}

// FlowStatusSummary is a compact status entry used by InitBlueprint and `loom graph status`.
type FlowStatusSummary struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Path         string   `json:"path"`
	Status       string   `json:"status"`
	StepCount    int      `json:"stepCount"`
	RiskCount    int      `json:"riskCount"`
	StaleFiles   []string `json:"staleFiles"`
	MissingFiles []string `json:"missingFiles"`
}

// NodeBlueprintEntry summarizes a Loom node and its detected routes/models/externals for an agent.
type NodeBlueprintEntry struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Title         string   `json:"title,omitempty"`
	ResolvedFiles []string `json:"resolvedFiles"`
	Routes        []string `json:"routes"`
	Models        []string `json:"models"`
	Externals     []string `json:"externals"`
}

// LoadFlows reads, validates, and checks SHA-256 staleness for all .loom/flows/*.yaml files.
func LoadFlows(root string) ([]LoadedFlow, []loom.Issue) {
	dir := filepath.Join(root, loom.Dir, FlowsDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []LoadedFlow{}, nil
	}
	if err != nil {
		return []LoadedFlow{}, []loom.Issue{{
			Severity: loom.SevError,
			Path:     loom.Dir + "/" + FlowsDir,
			Msg:      err.Error(),
		}}
	}

	var issues []loom.Issue
	flows := make([]LoadedFlow, 0, len(entries))

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		relPath := loom.Dir + "/" + FlowsDir + "/" + e.Name()
		if ext != ".yaml" && ext != ".yml" {
			issues = append(issues, loom.Issue{
				Severity: loom.SevWarn,
				Path:     relPath,
				Msg:      "not a .yaml file; ignored",
			})
			continue
		}

		absPath := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(absPath)
		if err != nil {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      err.Error(),
			})
			continue
		}

		var spec FlowSpec
		dec := yaml.NewDecoder(strings.NewReader(string(data)))
		dec.KnownFields(true)
		if err := dec.Decode(&spec); err != nil {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      fmt.Sprintf("invalid flow YAML: %v", err),
			})
			continue
		}

		fileID := strings.TrimSuffix(e.Name(), ext)
		if spec.ID == "" {
			spec.ID = fileID
		}
		normalizeFlowSpec(&spec)

		flowIssues := validateFlowSpec(&spec, relPath)
		issues = append(issues, flowIssues...)

		status, staleFiles, missingFiles := computeFlowStaleness(root, &spec)
		riskCount := 0
		for _, s := range spec.Steps {
			riskCount += len(s.Risks)
		}

		flows = append(flows, LoadedFlow{
			FlowSpec:     spec,
			Path:         relPath,
			Status:       status,
			StaleFiles:   staleFiles,
			MissingFiles: missingFiles,
			RiskCount:    riskCount,
			Paths:        []FlowPath{},
			TestRecords:  map[string]TestRunRecord{},
		})
	}

	slices.SortFunc(flows, func(a, b LoadedFlow) int {
		return strings.Compare(a.ID, b.ID)
	})

	return flows, issues
}

// SealFlows validates matching flows and writes current SHA-256 hashes into source_hashes.
func SealFlows(root string, filterIDs []string) ([]SealResult, error) {
	flows, issues := LoadFlows(root)

	want := make(map[string]bool, len(filterIDs))
	for _, id := range filterIDs {
		want[id] = true
	}

	if len(want) > 0 {
		found := make(map[string]bool, len(flows))
		for _, f := range flows {
			found[f.ID] = true
		}
		for _, id := range filterIDs {
			if !found[id] {
				return nil, fmt.Errorf("no flow %q in %s/%s/", id, loom.Dir, FlowsDir)
			}
		}
	}

	issueByPath := make(map[string][]loom.Issue)
	for _, is := range issues {
		if is.Severity == loom.SevError {
			issueByPath[is.Path] = append(issueByPath[is.Path], is)
		}
	}

	var results []SealResult
	for _, lf := range flows {
		if len(want) > 0 && !want[lf.ID] {
			continue
		}
		if errs := issueByPath[lf.Path]; len(errs) > 0 {
			return nil, fmt.Errorf("%s has %d error(s), first: %s", lf.Path, len(errs), errs[0].Msg)
		}

		hashes := make(map[string]string)
		for _, f := range collectFlowFiles(&lf.FlowSpec) {
			h, err := hashProjectFile(root, f)
			if err != nil {
				return nil, fmt.Errorf("flow %q references unreadable file %q: %w", lf.ID, f, err)
			}
			hashes[f] = h
		}

		spec := lf.FlowSpec
		spec.SourceHashes = hashes
		encoded, err := loom.EncodeYAML(spec)
		if err != nil {
			return nil, err
		}

		absPath := filepath.Join(root, filepath.FromSlash(lf.Path))
		if err := os.WriteFile(absPath, encoded, 0o644); err != nil {
			return nil, err
		}

		results = append(results, SealResult{
			ID:        spec.ID,
			Path:      lf.Path,
			FileCount: len(hashes),
			Hashes:    hashes,
		})
	}

	return results, nil
}

// InitFlowsContext ensures .loom/flows/ exists and produces an agent-ready blueprint.
// lang optionally specifies the human language (e.g. "it", "en") for flow prose;
// if empty, the agent matches the user's conversation language.
func InitFlowsContext(root, lang string) (*InitBlueprint, error) {
	flowsAbs := filepath.Join(root, loom.Dir, FlowsDir)
	if err := os.MkdirAll(flowsAbs, 0o755); err != nil {
		return nil, err
	}

	p, _ := loom.Load(root)
	loadedFlows, _ := LoadFlows(root)

	existing := make([]FlowStatusSummary, 0, len(loadedFlows))
	for _, lf := range loadedFlows {
		existing = append(existing, FlowStatusSummary{
			ID:           lf.ID,
			Title:        lf.Title,
			Path:         lf.Path,
			Status:       lf.Status,
			StepCount:    len(lf.Steps),
			RiskCount:    lf.RiskCount,
			StaleFiles:   nonNilStrings(lf.StaleFiles),
			MissingFiles: nonNilStrings(lf.MissingFiles),
		})
	}

	entrySet := map[string]bool{}
	var entrypoints []string
	addEntry := func(e string) {
		if e != "" && !entrySet[e] {
			entrySet[e] = true
			entrypoints = append(entrypoints, e)
		}
	}

	nodesSummary := make([]NodeBlueprintEntry, 0, len(p.Nodes))
	for _, id := range p.NodeIDs() {
		n := p.Nodes[id]
		resolved := resolveNodeFiles(p.Root, n.Files)
		sig := extractSignalsForFiles(p.Root, resolved)

		if n.Kind == "flow" {
			addEntry("node:" + n.ID + " (" + n.Title + ")")
		}
		for _, r := range sig.Routes {
			addEntry(r)
		}
		for _, f := range resolved {
			if isFrontendPageFile(f) {
				addEntry("ui:" + f)
			}
		}

		nodesSummary = append(nodesSummary, NodeBlueprintEntry{
			ID:            n.ID,
			Kind:          n.Kind,
			Title:         n.Title,
			ResolvedFiles: resolved,
			Routes:        sig.Routes,
			Models:        sig.Models,
			Externals:     sig.Externals,
		})
	}
	if unc, err := p.Uncovered(loom.UncoveredOptions{}); err == nil {
		for _, f := range unc.Uncovered {
			if isFrontendPageFile(f) {
				addEntry("ui:" + f)
			}
		}
	}
	slices.Sort(entrypoints)

	lang = strings.TrimSpace(lang)
	langInstruction := "Write all human-facing labels, summaries, I/O descriptions, and risks in the user's language (never translate actual code, file paths, or symbol names), and set `language:` on each flow."
	if lang != "" {
		langInstruction = fmt.Sprintf("Write all human-facing labels, summaries, I/O descriptions, and risks in language %q (never translate actual code, file paths, or symbol names), and set `language: %s` on each flow.", lang, lang)
	}

	return &InitBlueprint{
		ProjectRoot:          p.Root,
		FlowsDir:             loom.Dir + "/" + FlowsDir,
		Language:             lang,
		ExistingFlows:        existing,
		CandidateEntrypoints: entrypoints,
		NodesSummary:         nodesSummary,
		SchemaExample:        flowSchemaExample(),
		NextSteps: []string{
			langInstruction,
			"Decompose the codebase into focused 4-7 high-level schematic steps per end-to-end business flow (covering both backend API/worker flows and frontend ui user journeys; one .loom/flows/<id>.yaml per flow; omit low-level code plumbing and snippets).",
			"For each step, set kind (trigger|ui|auth|validate|logic|db_read|db_write|external|response|error), schematic label/summary, conceptual inputs/outputs, next branches, semantic risks, plus file/lines as background anchors.",
			"Run `loom graph seal` to validate flows and lock SHA-256 source_hashes.",
			"Run `loom graph` to inspect all flows interactively in the browser.",
		},
	}, nil
}

// isFrontendPageFile reports whether rel looks like a frontend page/screen entrypoint
// suitable for discovering UI user journeys alongside backend API routes.
func isFrontendPageFile(rel string) bool {
	p := strings.ToLower(normalizeRelPath(rel))
	if p == "" || strings.Contains(p, "/__tests__/") || strings.Contains(p, "/api/") || strings.HasPrefix(p, "pages/api/") || strings.HasPrefix(p, "src/pages/api/") {
		return false
	}
	base := pathBase(p)
	if strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") {
		return false
	}
	switch base {
	case "page.tsx", "page.jsx", "page.ts", "page.js", "+page.svelte":
		return true
	}
	ext := filepath.Ext(base)
	switch ext {
	case ".tsx", ".jsx", ".vue", ".svelte":
		if strings.HasPrefix(base, "_") {
			return false
		}
		for _, dir := range []string{"pages/", "/pages/", "views/", "/views/", "screens/", "/screens/"} {
			if strings.Contains(p, dir) {
				return true
			}
		}
	}
	return false
}

func pathBase(slashPath string) string {
	if idx := strings.LastIndexByte(slashPath, '/'); idx >= 0 {
		return slashPath[idx+1:]
	}
	return slashPath
}

func normalizeFlowSpec(spec *FlowSpec) {
	if spec.Tags == nil {
		spec.Tags = []string{}
	}
	if spec.SourceHashes == nil {
		spec.SourceHashes = map[string]string{}
	}
	if spec.Steps == nil {
		spec.Steps = []FlowStep{}
	}
	if spec.Tests == nil {
		spec.Tests = []FlowTest{}
	}
	for i := range spec.Steps {
		s := &spec.Steps[i]
		s.File = normalizeRelPath(s.File)
		if s.Inputs == nil {
			s.Inputs = []string{}
		}
		if s.Outputs == nil {
			s.Outputs = []string{}
		}
		if s.Next == nil {
			s.Next = []FlowNext{}
		}
		if s.Risks == nil {
			s.Risks = []StepRisk{}
		}
	}
	for i := range spec.Tests {
		t := &spec.Tests[i]
		t.File = normalizeRelPath(t.File)
		t.Cwd = normalizeRelPath(t.Cwd)
		if t.Path == nil {
			t.Path = []string{}
		}
		if t.RequiresEnv == nil {
			t.RequiresEnv = []string{}
		}
		if t.RequiresFiles == nil {
			t.RequiresFiles = []string{}
		}
		for j := range t.RequiresFiles {
			t.RequiresFiles[j] = normalizeRelPath(t.RequiresFiles[j])
		}
	}
}

func validateFlowSpec(spec *FlowSpec, relPath string) []loom.Issue {
	var issues []loom.Issue
	if !loom.ValidNodeID(spec.ID) {
		issues = append(issues, loom.Issue{
			Severity: loom.SevError,
			Path:     relPath,
			Msg:      fmt.Sprintf("invalid flow id %q: use kebab-case", spec.ID),
		})
	}
	if strings.TrimSpace(spec.Title) == "" {
		issues = append(issues, loom.Issue{
			Severity: loom.SevError,
			Path:     relPath,
			Msg:      "missing flow title",
		})
	}
	if len(spec.Steps) == 0 {
		issues = append(issues, loom.Issue{
			Severity: loom.SevError,
			Path:     relPath,
			Msg:      "flow must define at least one step",
		})
		return issues
	}

	stepIDs := make(map[string]bool, len(spec.Steps))
	for _, s := range spec.Steps {
		if s.ID == "" {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      "step is missing id",
			})
			continue
		}
		if stepIDs[s.ID] {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      fmt.Sprintf("duplicate step id %q", s.ID),
			})
		}
		stepIDs[s.ID] = true

		if !slices.Contains(ValidStepKinds, s.Kind) {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      fmt.Sprintf("step %q has invalid kind %q (expected one of %s)", s.ID, s.Kind, strings.Join(ValidStepKinds, ", ")),
			})
		}
		if strings.TrimSpace(s.Label) == "" {
			issues = append(issues, loom.Issue{
				Severity: loom.SevWarn,
				Path:     relPath,
				Msg:      fmt.Sprintf("step %q is missing label", s.ID),
			})
		}
		for _, r := range s.Risks {
			if r.Severity != "error" && r.Severity != "warn" && r.Severity != "info" {
				issues = append(issues, loom.Issue{
					Severity: loom.SevError,
					Path:     relPath,
					Msg:      fmt.Sprintf("step %q risk has invalid severity %q (use error, warn, or info)", s.ID, r.Severity),
				})
			}
		}
	}

	for _, s := range spec.Steps {
		for _, nxt := range s.Next {
			if nxt.To == "" || !stepIDs[nxt.To] {
				issues = append(issues, loom.Issue{
					Severity: loom.SevError,
					Path:     relPath,
					Msg:      fmt.Sprintf("step %q next target %q does not exist in flow", s.ID, nxt.To),
				})
			}
			if !slices.Contains(ValidBranchTypes, nxt.Branch) {
				issues = append(issues, loom.Issue{
					Severity: loom.SevWarn,
					Path:     relPath,
					Msg:      fmt.Sprintf("step %q next branch %q should be ok, error, cond, or empty", s.ID, nxt.Branch),
				})
			}
		}
	}

	testIDs := make(map[string]bool, len(spec.Tests))
	for _, t := range spec.Tests {
		if strings.TrimSpace(t.ID) == "" {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      "test entry is missing id",
			})
			continue
		}
		if testIDs[t.ID] {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      fmt.Sprintf("duplicate test id %q", t.ID),
			})
		}
		testIDs[t.ID] = true

		if strings.TrimSpace(t.Name) == "" {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      fmt.Sprintf("test %q is missing name", t.ID),
			})
		}
		if !slices.Contains(ValidTestKinds, t.Kind) {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      fmt.Sprintf("test %q has invalid kind %q (expected one of %s)", t.ID, t.Kind, strings.Join(ValidTestKinds, ", ")),
			})
		}
		if strings.TrimSpace(t.Command) == "" {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      fmt.Sprintf("test %q is missing command", t.ID),
			})
		}
		if t.Cwd != "" {
			cleanCwd := filepath.Clean(filepath.FromSlash(t.Cwd))
			if filepath.IsAbs(cleanCwd) || cleanCwd == ".." || strings.HasPrefix(cleanCwd, ".."+string(filepath.Separator)) {
				issues = append(issues, loom.Issue{
					Severity: loom.SevError,
					Path:     relPath,
					Msg:      fmt.Sprintf("test %q cwd %q must stay within project root", t.ID, t.Cwd),
				})
			}
		}
		if len(t.Path) == 0 {
			issues = append(issues, loom.Issue{
				Severity: loom.SevError,
				Path:     relPath,
				Msg:      fmt.Sprintf("test %q must specify non-empty path of step ids", t.ID),
			})
		} else {
			for _, sid := range t.Path {
				if !stepIDs[sid] {
					issues = append(issues, loom.Issue{
						Severity: loom.SevError,
						Path:     relPath,
						Msg:      fmt.Sprintf("test %q path references unknown step %q", t.ID, sid),
					})
				}
			}
		}
	}

	return issues
}

func collectFlowFiles(spec *FlowSpec) []string {
	seen := make(map[string]bool)
	var files []string
	for _, s := range spec.Steps {
		if s.File != "" && !seen[s.File] {
			seen[s.File] = true
			files = append(files, s.File)
		}
	}
	slices.Sort(files)
	return files
}

func computeFlowStaleness(root string, spec *FlowSpec) (status string, stale []string, missing []string) {
	stale = []string{}
	missing = []string{}
	refFiles := collectFlowFiles(spec)

	if len(refFiles) == 0 && len(spec.SourceHashes) == 0 {
		return "fresh", stale, missing
	}

	if len(spec.SourceHashes) == 0 {
		for _, f := range refFiles {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err != nil {
				missing = append(missing, f)
			}
		}
		return "unsealed", stale, missing
	}

	allFiles := make([]string, 0, len(refFiles)+len(spec.SourceHashes))
	seen := make(map[string]bool)
	for _, f := range refFiles {
		seen[f] = true
		allFiles = append(allFiles, f)
	}
	for f := range spec.SourceHashes {
		norm := normalizeRelPath(f)
		if !seen[norm] {
			seen[norm] = true
			allFiles = append(allFiles, norm)
		}
	}
	slices.Sort(allFiles)

	for _, f := range allFiles {
		expected, hasExpected := spec.SourceHashes[f]
		actual, err := hashProjectFile(root, f)
		if err != nil {
			missing = append(missing, f)
			continue
		}
		if !hasExpected || actual != expected {
			stale = append(stale, f)
		}
	}

	if len(stale) > 0 || len(missing) > 0 {
		return "stale", stale, missing
	}
	return "fresh", stale, missing
}

func hashProjectFile(root, rel string) (string, error) {
	abs := filepath.Join(root, filepath.FromSlash(normalizeRelPath(rel)))
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func normalizeRelPath(p string) string {
	p = strings.TrimSpace(filepath.ToSlash(p))
	p = strings.TrimPrefix(p, "./")
	return p
}

func flowSchemaExample() string {
	return `id: create-link
title: Create Short Link
language: en
summary: Validates link request, verifies user session, and persists short link
trigger: POST /links
tags: [api, links]
steps:
  - id: entry
    kind: trigger
    label: Receive Create Link Request
    node: links-api
    file: src/routes/links.ts
    lines: 10-18
    outputs: [Destination URL, Requested slug]
    next:
      - to: check-auth
        branch: ok
  - id: check-auth
    kind: auth
    label: Verify User Session
    file: src/middleware/auth.ts
    lines: 5-20
    outputs: [Authenticated user]
    next:
      - to: save-link
        label: authenticated
        branch: ok
      - to: err-unauth
        label: missing or expired session
        branch: error
  - id: save-link
    kind: db_write
    label: Persist New Short Link
    node: links-db
    file: src/db/links.ts
    lines: 22-38
    inputs: [Authenticated user, Destination URL, Requested slug]
    outputs: [Created link record]
    risks:
      - severity: warn
        message: No rate limit or duplicate slug check before insert
    next:
      - to: ok-resp
        branch: ok
  - id: ok-resp
    kind: response
    label: Return Created Link
    inputs: [Created link record]
  - id: err-unauth
    kind: error
    label: Reject Unauthenticated Request`
}
