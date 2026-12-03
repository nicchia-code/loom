// Package graphui builds the interactive n8n-style architecture snapshot,
// extracts real-code signals from node files, and serves the embedded web UI.
package graphui

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/nicchia-code/loom/internal/loom"
)

// Snapshot is the complete JSON payload returned by `loom graph --json` and `/api/graph`.
type Snapshot struct {
	ProjectName  string               `json:"projectName"`
	Root         string               `json:"root"`
	GeneratedAt  string               `json:"generatedAt"`
	Summary      SnapshotSummary      `json:"summary"`
	Flows        []LoadedFlow         `json:"flows"`
	Nodes        []GraphNode          `json:"nodes"`
	Edges        []GraphEdge          `json:"edges"`
	Requirements []GraphRequirement   `json:"requirements"`
	Risks        []GraphRisk          `json:"risks"`
	Uncovered    loom.UncoveredResult `json:"uncovered"`
}

// SnapshotSummary holds top-level counts for toolbar badges.
type SnapshotSummary struct {
	FlowCount        int `json:"flowCount"`
	StaleFlowCount   int `json:"staleFlowCount"`
	TotalPaths       int `json:"totalPaths"`
	PassedPaths      int `json:"passedPaths"`
	FailedPaths      int `json:"failedPaths"`
	BlockedPaths     int `json:"blockedPaths"`
	UntestedPaths    int `json:"untestedPaths"`
	NodeCount        int `json:"nodeCount"`
	EdgeCount        int `json:"edgeCount"`
	RequirementCount int `json:"requirementCount"`
	RiskCount        int `json:"riskCount"`
	ErrorCount       int `json:"errorCount"`
	WarnCount        int `json:"warnCount"`
	InfoCount        int `json:"infoCount"`
	CoveredFiles     int `json:"coveredFiles"`
	TotalFiles       int `json:"totalFiles"`
}

// GraphNode enriches a loom.Node with resolved files, reverse edges, code signals and risk count.
type GraphNode struct {
	ID            string      `json:"id"`
	Kind          string      `json:"kind"`
	Title         string      `json:"title,omitempty"`
	Summary       string      `json:"summary,omitempty"`
	Body          string      `json:"body,omitempty"`
	Path          string      `json:"path"`
	Tags          []string    `json:"tags"`
	Requirements  []string    `json:"requirements"`
	Files         []string    `json:"files"`
	ResolvedFiles []string    `json:"resolvedFiles"`
	PartOf        string      `json:"partOf,omitempty"`
	DependsOn     []string    `json:"dependsOn"`
	Calls         []string    `json:"calls"`
	Children      []string    `json:"children"`
	Dependents    []string    `json:"dependents"`
	Callers       []string    `json:"callers"`
	Signals       CodeSignals `json:"signals"`
	RiskCount     int         `json:"riskCount"`
}

// CodeSignals holds deterministic structural signals extracted from a node's source files.
type CodeSignals struct {
	Routes    []string `json:"routes"`
	Models    []string `json:"models"`
	Externals []string `json:"externals"`
	LineCount int      `json:"lineCount"`
}

// GraphEdge is a directed edge between two node IDs.
type GraphEdge struct {
	ID      string `json:"id"`
	From    string `json:"from"`
	To      string `json:"to"`
	Type    string `json:"type"`
	Missing bool   `json:"missing,omitempty"`
}

// GraphRequirement is a requirement plus the sorted list of nodes referencing it.
type GraphRequirement struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Body        string   `json:"body,omitempty"`
	Path        string   `json:"path"`
	Nodes       []string `json:"nodes"`
}

// GraphRisk describes a validation issue, uncovered area, or architectural gap with an agent prompt.
type GraphRisk struct {
	ID          string `json:"id"`
	Severity    string `json:"severity"` // error | warn | info
	Category    string `json:"category"` // check | uncovered | unanchored | broken_edge | orphan | no_reqs | stale_flow | flow_risk
	FlowID      string `json:"flowId,omitempty"`
	StepID      string `json:"stepId,omitempty"`
	NodeID      string `json:"nodeId,omitempty"`
	Path        string `json:"path,omitempty"`
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	AgentPrompt string `json:"agentPrompt"`
}

const maxFilesPerNodeSignalScan = 40
const maxBytesPerFileSignalScan = 256 * 1024

// BuildSnapshot loads a Loom project, extracts code signals, and assembles nodes, edges, requirements and risks.
func BuildSnapshot(root string) (*Snapshot, error) {
	p, loadIssues := loom.Load(root)
	checkIssues := p.Check()
	flows, flowIssues := LoadFlows(p.Root)
	envIssues := CheckEnvGitignore(p.Root)
	envMap, _ := LoadTestEnv(p.Root)
	testStore := LoadTestResults(p.Root)

	for i := range flows {
		recMap := flowRecordsFromStore(flows[i].ID, testStore)
		for _, t := range flows[i].Tests {
			if blocked, reasons := CheckTestPrerequisites(p.Root, t, envMap, false); blocked {
				rec := recMap[t.ID]
				rec.FlowID = flows[i].ID
				rec.TestID = t.ID
				rec.Status = "blocked"
				rec.BlockedReasons = reasons
				recMap[t.ID] = rec
			}
		}
		flows[i].Paths, flows[i].TestSummary = EnumerateFlowPaths(p.Root, &flows[i].FlowSpec, recMap, envMap)
		flows[i].TestRecords = recMap
	}

	allIssues := append(loadIssues, checkIssues...)
	allIssues = append(allIssues, flowIssues...)
	allIssues = append(allIssues, envIssues...)

	uncovered, err := p.Uncovered(loom.UncoveredOptions{})
	if err != nil {
		uncovered = loom.UncoveredResult{Uncovered: []string{}}
	}
	if uncovered.Uncovered == nil {
		uncovered.Uncovered = []string{}
	}

	nodeByPath := make(map[string]string, len(p.Nodes))
	for id, n := range p.Nodes {
		nodeByPath[n.Path] = id
	}

	nodes := make([]GraphNode, 0, len(p.Nodes))
	edges := make([]GraphEdge, 0)
	incomingCount := make(map[string]int, len(p.Nodes))

	for _, id := range p.NodeIDs() {
		n := p.Nodes[id]
		resolved := resolveNodeFiles(p.Root, n.Files)
		signals := extractSignalsForFiles(p.Root, resolved)

		for _, r := range n.Refs() {
			missing := p.Nodes[r.To] == nil
			edges = append(edges, GraphEdge{
				ID:      fmt.Sprintf("%s:%s->%s", r.Type, id, r.To),
				From:    id,
				To:      r.To,
				Type:    r.Type,
				Missing: missing,
			})
			if !missing {
				incomingCount[r.To]++
			}
		}

		nodes = append(nodes, GraphNode{
			ID:            n.ID,
			Kind:          n.Kind,
			Title:         n.Title,
			Summary:       n.Summary,
			Body:          n.Body,
			Path:          n.Path,
			Tags:          nonNilStrings(n.Tags),
			Requirements:  nonNilStrings(n.Requirements),
			Files:         nonNilStrings(n.Files),
			ResolvedFiles: resolved,
			PartOf:        n.PartOf,
			DependsOn:     nonNilStrings(n.DependsOn),
			Calls:         nonNilStrings(n.Calls),
			Children:      nonNilStrings(p.Children[id]),
			Dependents:    nonNilStrings(p.Dependents[id]),
			Callers:       nonNilStrings(p.Callers[id]),
			Signals:       signals,
		})
	}

	reqs := make([]GraphRequirement, 0, len(p.Reqs))
	for _, id := range p.ReqIDs() {
		r := p.Reqs[id]
		reqs = append(reqs, GraphRequirement{
			ID:          r.ID,
			Description: r.Description,
			Body:        r.Body,
			Path:        r.Path,
			Nodes:       nonNilStrings(p.NodesWithRequirement(id)),
		})
	}

	risks := buildRisks(allIssues, nodeByPath, nodes, incomingCount, uncovered, flows)

	staleFlows := 0
	totalPaths, passedPaths, failedPaths, blockedPaths, untestedPaths := 0, 0, 0, 0, 0
	for _, fl := range flows {
		if fl.Status != "fresh" {
			staleFlows++
		}
		totalPaths += fl.TestSummary.TotalPaths
		passedPaths += fl.TestSummary.PassedPaths
		failedPaths += fl.TestSummary.FailedPaths
		blockedPaths += fl.TestSummary.BlockedPaths
		untestedPaths += fl.TestSummary.UntestedPaths
	}

	riskCountByNode := make(map[string]int)
	errCount, warnCount, infoCount := 0, 0, 0
	for _, r := range risks {
		if r.NodeID != "" {
			riskCountByNode[r.NodeID]++
		}
		switch r.Severity {
		case "error":
			errCount++
		case "warn":
			warnCount++
		default:
			infoCount++
		}
	}
	for i := range nodes {
		nodes[i].RiskCount = riskCountByNode[nodes[i].ID]
	}

	return &Snapshot{
		ProjectName: filepath.Base(p.Root),
		Root:        p.Root,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Summary: SnapshotSummary{
			FlowCount:        len(flows),
			StaleFlowCount:   staleFlows,
			TotalPaths:       totalPaths,
			PassedPaths:      passedPaths,
			FailedPaths:      failedPaths,
			BlockedPaths:     blockedPaths,
			UntestedPaths:    untestedPaths,
			NodeCount:        len(nodes),
			EdgeCount:        len(edges),
			RequirementCount: len(reqs),
			RiskCount:        len(risks),
			ErrorCount:       errCount,
			WarnCount:        warnCount,
			InfoCount:        infoCount,
			CoveredFiles:     uncovered.Covered,
			TotalFiles:       uncovered.Total,
		},
		Flows:        flows,
		Nodes:        nodes,
		Edges:        edges,
		Requirements: reqs,
		Risks:        risks,
		Uncovered:    uncovered,
	}, nil
}

func buildRisks(
	issues []loom.Issue,
	nodeByPath map[string]string,
	nodes []GraphNode,
	incomingCount map[string]int,
	uncovered loom.UncoveredResult,
	flows []LoadedFlow,
) []GraphRisk {
	risks := make([]GraphRisk, 0)
	seq := 0
	nextID := func(prefix string) string {
		seq++
		return fmt.Sprintf("%s-%d", prefix, seq)
	}

	for _, is := range issues {
		sev := "warn"
		if is.Severity == loom.SevError {
			sev = "error"
		}
		nodeID := nodeByPath[is.Path]
		cat := "check"
		if strings.Contains(is.Msg, "references missing node") || strings.Contains(is.Msg, "references itself") {
			cat = "broken_edge"
		} else if strings.Contains(is.Msg, "no files and no children") {
			cat = "unanchored"
		}

		title := is.Msg
		if nodeID != "" {
			title = fmt.Sprintf("[%s] %s", nodeID, is.Msg)
		}

		prompt := fmt.Sprintf("Inspect and fix Loom issue at %s: %s.", is.Path, is.Msg)
		if nodeID != "" {
			prompt = fmt.Sprintf("Run `loom show %s` and fix this %s in %s: %s. Finish with `loom check`.", nodeID, cat, is.Path, is.Msg)
		}

		risks = append(risks, GraphRisk{
			ID:          nextID(cat),
			Severity:    sev,
			Category:    cat,
			NodeID:      nodeID,
			Path:        is.Path,
			Title:       title,
			Detail:      fmt.Sprintf("%s: %s", is.Path, is.Msg),
			AgentPrompt: prompt,
		})
	}

	if len(uncovered.Uncovered) > 0 {
		previewCount := min(5, len(uncovered.Uncovered))
		preview := strings.Join(uncovered.Uncovered[:previewCount], ", ")
		if len(uncovered.Uncovered) > previewCount {
			preview += fmt.Sprintf(" (+%d more)", len(uncovered.Uncovered)-previewCount)
		}
		risks = append(risks, GraphRisk{
			ID:       nextID("uncovered"),
			Severity: "warn",
			Category: "uncovered",
			Title:    fmt.Sprintf("%d file(s) not covered by any Loom node", len(uncovered.Uncovered)),
			Detail:   fmt.Sprintf("Covered %d/%d project files. Uncovered: %s", uncovered.Covered, uncovered.Total, preview),
			AgentPrompt: fmt.Sprintf(
				"Run `loom uncovered` to inspect the %d uncovered files (%s), then assign them to existing nodes with `loom set <id> --add-file <glob>` or create new nodes with `loom add`. Finish with `loom check`.",
				len(uncovered.Uncovered),
				preview,
			),
		})
	}

	for _, n := range nodes {
		outCount := len(n.Calls) + len(n.DependsOn)
		if n.PartOf != "" {
			outCount++
		}
		inCount := incomingCount[n.ID] + len(n.Children)
		if outCount == 0 && inCount == 0 {
			risks = append(risks, GraphRisk{
				ID:       nextID("orphan"),
				Severity: "info",
				Category: "orphan",
				NodeID:   n.ID,
				Path:     n.Path,
				Title:    fmt.Sprintf("[%s] Isolated node (no incoming or outgoing edges)", n.ID),
				Detail:   fmt.Sprintf("Node %q (%s) has no calls, depends_on, part_of, or child links.", n.ID, n.Kind),
				AgentPrompt: fmt.Sprintf(
					"Run `loom show %s` and check the code in [%s]. Connect this node to its callers/dependencies with `loom link` or confirm it is intentionally standalone.",
					n.ID,
					strings.Join(n.ResolvedFiles, ", "),
				),
			})
		}

		if (n.Kind == "flow" || n.Kind == "external" || n.Kind == "component") && len(n.Requirements) == 0 {
			risks = append(risks, GraphRisk{
				ID:       nextID("noreq"),
				Severity: "info",
				Category: "no_reqs",
				NodeID:   n.ID,
				Path:     n.Path,
				Title:    fmt.Sprintf("[%s] %s has no linked requirements", n.ID, n.Kind),
				Detail:   fmt.Sprintf("Node %q is a %s without project requirements attached.", n.ID, n.Kind),
				AgentPrompt: fmt.Sprintf(
					"Review `loom show %s` and check `.loom/requirements/`. If a project constraint applies to this %s, link it with `loom set %s --add-req <req-id>`.",
					n.ID,
					n.Kind,
					n.ID,
				),
			})
		}
	}

	for _, fl := range flows {
		if fl.Status == "stale" || fl.Status == "unsealed" {
			changed := append(append([]string{}, fl.StaleFiles...), fl.MissingFiles...)
			detail := fmt.Sprintf("Flow %q is %s.", fl.ID, fl.Status)
			if len(changed) > 0 {
				detail = fmt.Sprintf("Flow %q is %s; changed/missing files: %s", fl.ID, fl.Status, strings.Join(changed, ", "))
			}
			prompt := fmt.Sprintf(
				"Re-inspect changed files [%s] and update %s (steps, lines, inputs/outputs, risks), then run `loom graph seal %s`.",
				strings.Join(changed, ", "),
				fl.Path,
				fl.ID,
			)
			if fl.Status == "unsealed" {
				prompt = fmt.Sprintf("Verify %s matches the current source files and run `loom graph seal %s`.", fl.Path, fl.ID)
			}
			risks = append(risks, GraphRisk{
				ID:          nextID("staleflow"),
				Severity:    "warn",
				Category:    "stale_flow",
				FlowID:      fl.ID,
				Path:        fl.Path,
				Title:       fmt.Sprintf("[flow:%s] Flow map is %s", fl.ID, fl.Status),
				Detail:      detail,
				AgentPrompt: prompt,
			})
		}

		for _, st := range fl.Steps {
			for _, sr := range st.Risks {
				loc := st.File
				if st.Lines != "" && loc != "" {
					loc += ":" + st.Lines
				}
				prompt := fmt.Sprintf(
					"In flow `%s` (%s), step `%s` (%s) at `%s`: fix semantic risk: %s. After fixing, update %s if lines/steps changed and run `loom graph seal %s`.",
					fl.ID,
					fl.Path,
					st.ID,
					st.Label,
					loc,
					sr.Message,
					fl.Path,
					fl.ID,
				)
				risks = append(risks, GraphRisk{
					ID:          nextID("flowrisk"),
					Severity:    sr.Severity,
					Category:    "flow_risk",
					FlowID:      fl.ID,
					StepID:      st.ID,
					NodeID:      st.Node,
					Path:        st.File,
					Title:       fmt.Sprintf("[%s / %s] %s", fl.ID, st.Label, sr.Message),
					Detail:      fmt.Sprintf("%s (%s)", sr.Message, loc),
					AgentPrompt: prompt,
				})
			}
		}

		for _, t := range fl.Tests {
			rec, ok := fl.TestRecords[t.ID]
			if !ok {
				continue
			}
			firstStep := ""
			if len(t.Path) > 0 {
				firstStep = t.Path[0]
			}
			if rec.Status == "fail" {
				risks = append(risks, GraphRisk{
					ID:       nextID("testfail"),
					Severity: "error",
					Category: "test_fail",
					FlowID:   fl.ID,
					StepID:   firstStep,
					Path:     t.File,
					Title:    fmt.Sprintf("[%s] Test failed: %s", fl.ID, t.Name),
					Detail:   fmt.Sprintf("Command `%s` failed. %s", t.Command, rec.Output),
					AgentPrompt: fmt.Sprintf(
						"Test `%s` (%s, file: %s) in flow `%s` failed with:\n%s\nFix the implementation or test, then run `loom graph test %s`.",
						t.ID,
						t.Name,
						t.File,
						fl.ID,
						rec.Output,
						fl.ID,
					),
				})
			} else if rec.Status == "blocked" {
				reasons := strings.Join(rec.BlockedReasons, ", ")
				risks = append(risks, GraphRisk{
					ID:       nextID("testblocked"),
					Severity: "warn",
					Category: "test_blocked",
					FlowID:   fl.ID,
					StepID:   firstStep,
					Path:     t.File,
					Title:    fmt.Sprintf("[%s] Test blocked: %s", fl.ID, t.Name),
					Detail:   fmt.Sprintf("Prerequisites missing: %s", reasons),
					AgentPrompt: fmt.Sprintf(
						"Test `%s` (%s) in flow `%s` is blocked (%s). Either populate the missing key/fixture in unversioned `.env.test.local`, or ask the agent to mock that external dependency in %s.",
						t.ID,
						t.Name,
						fl.ID,
						reasons,
						t.File,
					),
				})
			}
		}

		for _, fp := range fl.Paths {
			if fp.Status != "untested" {
				continue
			}
			firstStep := ""
			if len(fp.Steps) > 0 {
				firstStep = fp.Steps[0]
			}
			risks = append(risks, GraphRisk{
				ID:          nextID("untested"),
				Severity:    "info",
				Category:    "test_untested",
				FlowID:      fl.ID,
				StepID:      firstStep,
				Path:        fl.Path,
				Title:       fmt.Sprintf("[%s] Untested %s path: %s", fl.ID, fp.Outcome, strings.Join(fp.Labels, " -> ")),
				Detail:      fmt.Sprintf("No deterministic test covers path [%s].", strings.Join(fp.Steps, " -> ")),
				AgentPrompt: fp.AgentPrompt,
			})
		}
	}

	sevRank := map[string]int{"error": 0, "warn": 1, "info": 2}
	slices.SortStableFunc(risks, func(a, b GraphRisk) int {
		if d := sevRank[a.Severity] - sevRank[b.Severity]; d != 0 {
			return d
		}
		if d := strings.Compare(a.Category, b.Category); d != 0 {
			return d
		}
		return strings.Compare(a.NodeID+a.Path, b.NodeID+b.Path)
	})

	return risks
}

func resolveNodeFiles(root string, patterns []string) []string {
	seen := make(map[string]bool)
	var out []string
	fsys := os.DirFS(root)

	for _, raw := range patterns {
		pat := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(raw), "./"), "/")
		if pat == "" {
			continue
		}
		if !strings.ContainsAny(pat, "*?[{\\") {
			abs := filepath.Join(root, filepath.FromSlash(pat))
			fi, err := os.Stat(abs)
			if err != nil {
				continue
			}
			if !fi.IsDir() {
				if !seen[pat] {
					seen[pat] = true
					out = append(out, pat)
				}
				continue
			}
			// Literal directory pattern covers files beneath it
			_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() {
					return nil
				}
				rel, err := filepath.Rel(root, p)
				if err == nil {
					relSlash := filepath.ToSlash(rel)
					if !seen[relSlash] {
						seen[relSlash] = true
						out = append(out, relSlash)
					}
				}
				return nil
			})
			continue
		}

		_ = doublestar.GlobWalk(fsys, pat, func(p string, d fs.DirEntry) error {
			if d.IsDir() {
				return nil
			}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
			return nil
		})
	}

	slices.Sort(out)
	return out
}

var (
	reGoHTTPRoute     = regexp.MustCompile(`\b(?:HandleFunc|Handle|GET|POST|PUT|PATCH|DELETE|get|post|put|patch|delete)\s*\(\s*["'\x60]([^"'\x60]+)["'\x60]`)
	reCobraUse        = regexp.MustCompile(`\bUse:\s*"([^"]+)"`)
	reLscRoute        = regexp.MustCompile(`^\s*route\s+(GET|POST|PUT|PATCH|DELETE)\s+"([^"]+)"`)
	reGoStruct        = regexp.MustCompile(`^\s*type\s+([A-Z][A-Za-z0-9_]*)\s+struct\b`)
	reTsModel         = regexp.MustCompile(`^\s*(?:export\s+)?(?:interface|type|class)\s+([A-Z][A-Za-z0-9_]*)\b`)
	reSQLTable        = regexp.MustCompile(`(?i)^\s*CREATE\s+TABLE(?:\s+IF\s+NOT\s+EXISTS)?\s+["'\x60]?([A-Za-z_][A-Za-z0-9_]*)`)
	reLscModel        = regexp.MustCompile(`^\s*(?:model|type)\s+([A-Z][A-Za-z0-9_]*)\s*(?:@[A-Za-z_]+)?\s*\{`)
	rePyRoute         = regexp.MustCompile(`^\s*@(?:app|router)\.(get|post|put|patch|delete)\(\s*["']([^"']+)["']`)
	rePyClass         = regexp.MustCompile(`^\s*class\s+([A-Z][A-Za-z0-9_]*)`)
	reExternalPattern = regexp.MustCompile(`\b(fetch\s*\(|net/http\b|http\.(?:Get|Post|NewRequest|Client)\b|supabase\b|stripe\b|axios\b|openai\b|anthropic\b|os/exec\b)`)
)

func extractSignalsForFiles(root string, relFiles []string) CodeSignals {
	sig := CodeSignals{
		Routes:    []string{},
		Models:    []string{},
		Externals: []string{},
	}
	seenRoutes := map[string]bool{}
	seenModels := map[string]bool{}
	seenExts := map[string]bool{}

	limit := min(len(relFiles), maxFilesPerNodeSignalScan)
	for _, rel := range relFiles[:limit] {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() || info.Size() > maxBytesPerFileSignalScan {
			continue
		}
		data, err := os.ReadFile(abs)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}

		ext := strings.ToLower(filepath.Ext(rel))
		text := string(data)
		lines := strings.Split(text, "\n")
		if len(data) > 0 {
			sig.LineCount += len(lines)
		}

		for _, line := range lines {
			if m := reLscRoute.FindStringSubmatch(line); m != nil {
				addSignal(&sig.Routes, seenRoutes, m[1]+" "+m[2])
			} else if m := rePyRoute.FindStringSubmatch(line); m != nil {
				addSignal(&sig.Routes, seenRoutes, strings.ToUpper(m[1])+" "+m[2])
			} else if m := reGoHTTPRoute.FindStringSubmatch(line); m != nil {
				addSignal(&sig.Routes, seenRoutes, m[1])
			} else if ext == ".go" {
				if m := reCobraUse.FindStringSubmatch(line); m != nil {
					addSignal(&sig.Routes, seenRoutes, "cmd:"+m[1])
				}
			}

			switch ext {
			case ".go":
				if m := reGoStruct.FindStringSubmatch(line); m != nil {
					addSignal(&sig.Models, seenModels, m[1])
				}
			case ".ts", ".tsx", ".js", ".jsx", ".mjs":
				if m := reTsModel.FindStringSubmatch(line); m != nil {
					addSignal(&sig.Models, seenModels, m[1])
				}
			case ".sql":
				if m := reSQLTable.FindStringSubmatch(line); m != nil {
					addSignal(&sig.Models, seenModels, m[1])
				}
			case ".lsc":
				if m := reLscModel.FindStringSubmatch(line); m != nil {
					addSignal(&sig.Models, seenModels, m[1])
				}
			case ".py":
				if m := rePyClass.FindStringSubmatch(line); m != nil {
					addSignal(&sig.Models, seenModels, m[1])
				}
			}

			for _, em := range reExternalPattern.FindAllStringSubmatch(line, -1) {
				token := strings.TrimSpace(strings.TrimSuffix(em[1], "("))
				addSignal(&sig.Externals, seenExts, token)
			}
		}
	}

	return sig
}

func addSignal(dst *[]string, seen map[string]bool, val string) {
	if val == "" || seen[val] {
		return
	}
	seen[val] = true
	*dst = append(*dst, val)
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}
