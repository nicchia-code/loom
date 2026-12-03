package graphui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nicchia-code/loom/internal/loom"
)

const (
	testResultsFile    = "test-results.json"
	maxEnumeratedPaths = 50
	maxTestOutputBytes = 4096
	perTestTimeout     = 60 * time.Second
)

// TestResultsStore persists test run records in .loom/test-results.json.
type TestResultsStore struct {
	Version int                      `json:"version"`
	Records map[string]TestRunRecord `json:"records"`
}

// TestEvent is emitted live while RunFlowTests executes each test.
type TestEvent struct {
	Type   string // "start" | "output" | "done"
	Index  int    // 1-based index of this test
	Total  int    // total tests scheduled
	FlowID string
	TestID string
	Name   string
	Kind   string
	Line   string         // redacted stdout/stderr line when Type == "output"
	Record *TestRunRecord // completed record when Type == "done"
}

// RunTestsOptions configures RunFlowTests.
type RunTestsOptions struct {
	FlowIDs []string
	Kind    string // optional filter: unit | integration | ui
	DryRun  bool   // list tests & prerequisites without executing any command
	OnEvent func(TestEvent)
}

// TestPreviewItem describes one test in dry-run preview mode.
type TestPreviewItem struct {
	FlowID         string   `json:"flowId"`
	TestID         string   `json:"testId"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	Path           []string `json:"path"`
	File           string   `json:"file,omitempty"`
	Command        string   `json:"command"`
	Blocked        bool     `json:"blocked"`
	BlockedReasons []string `json:"blockedReasons,omitempty"`
}

// TestRunSummary is returned by `loom graph test` and `POST /api/tests/run`.
type TestRunSummary struct {
	DryRun        bool              `json:"dryRun,omitempty"`
	Preview       []TestPreviewItem `json:"preview,omitempty"`
	Records       []TestRunRecord   `json:"records"`
	Passed        int               `json:"passed"`
	Failed        int               `json:"failed"`
	Blocked       int               `json:"blocked"`
	UntestedPaths int               `json:"untestedPaths"`
}

func testRecordKey(flowID, testID string) string {
	return flowID + ":" + testID
}

// LoadTestResults loads persisted test outcomes from .loom/test-results.json.
func LoadTestResults(root string) TestResultsStore {
	path := filepath.Join(root, loom.Dir, testResultsFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return TestResultsStore{Version: 1, Records: map[string]TestRunRecord{}}
	}
	var store TestResultsStore
	if err := json.Unmarshal(data, &store); err != nil || store.Records == nil {
		return TestResultsStore{Version: 1, Records: map[string]TestRunRecord{}}
	}
	if store.Version == 0 {
		store.Version = 1
	}
	return store
}

// SaveTestResults persists test outcomes to .loom/test-results.json.
func SaveTestResults(root string, store TestResultsStore) error {
	if store.Version == 0 {
		store.Version = 1
	}
	if store.Records == nil {
		store.Records = map[string]TestRunRecord{}
	}
	dir := filepath.Join(root, loom.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, testResultsFile), append(encoded, '\n'), 0o644)
}

// EnumerateFlowPaths deterministically lists all acyclic execution paths from trigger/root
// steps to terminal steps in spec, matching declared FlowTests and resolving statuses.
func EnumerateFlowPaths(
	root string,
	spec *FlowSpec,
	records map[string]TestRunRecord,
	envMap map[string]string,
) ([]FlowPath, FlowTestSummary) {
	summary := FlowTestSummary{TotalTests: len(spec.Tests)}
	if len(spec.Steps) == 0 {
		return []FlowPath{}, summary
	}

	stepMap := make(map[string]FlowStep, len(spec.Steps))
	inDeg := make(map[string]int, len(spec.Steps))
	for _, s := range spec.Steps {
		stepMap[s.ID] = s
		inDeg[s.ID] = 0
	}
	for _, s := range spec.Steps {
		for _, nxt := range s.Next {
			if _, ok := stepMap[nxt.To]; ok {
				inDeg[nxt.To]++
			}
		}
	}

	var roots []string
	for _, s := range spec.Steps {
		if s.Kind == "trigger" || inDeg[s.ID] == 0 {
			roots = append(roots, s.ID)
		}
	}
	if len(roots) == 0 {
		roots = append(roots, spec.Steps[0].ID)
	}

	type rawPath struct {
		steps      []string
		labels     []string
		hasErrEdge bool
	}

	var rawPaths []rawPath
	var dfs func(cur string, steps []string, labels []string, hasErr bool, seen map[string]bool)
	dfs = func(cur string, steps []string, labels []string, hasErr bool, seen map[string]bool) {
		if len(rawPaths) >= maxEnumeratedPaths {
			return
		}
		st, ok := stepMap[cur]
		if !ok {
			return
		}
		nextSteps := append(append([]string{}, steps...), st.ID)
		lbl := st.Label
		if lbl == "" {
			lbl = st.ID
		}
		nextLabels := append(append([]string{}, labels...), lbl)

		var validNext []FlowNext
		for _, nxt := range st.Next {
			if _, exists := stepMap[nxt.To]; exists && !seen[nxt.To] {
				validNext = append(validNext, nxt)
			}
		}

		if len(validNext) == 0 {
			rawPaths = append(rawPaths, rawPath{
				steps:      nextSteps,
				labels:     nextLabels,
				hasErrEdge: hasErr || st.Kind == "error",
			})
			return
		}

		seen[cur] = true
		for _, nxt := range validNext {
			dfs(nxt.To, nextSteps, nextLabels, hasErr || nxt.Branch == "error", seen)
		}
		delete(seen, cur)
	}

	for _, r := range roots {
		dfs(r, nil, nil, false, map[string]bool{})
	}

	paths := make([]FlowPath, 0, len(rawPaths))
	for idx, rp := range rawPaths {
		outcome := "happy"
		if rp.hasErrEdge {
			outcome = "unhappy"
		}

		matchedIDs := []string{}
		status := "untested"
		hasFail, hasBlocked, hasPass := false, false, false

		for _, t := range spec.Tests {
			if !slices.Equal(t.Path, rp.steps) {
				continue
			}
			matchedIDs = append(matchedIDs, t.ID)

			if blocked, _ := CheckTestPrerequisites(root, t, envMap, false); blocked {
				hasBlocked = true
				continue
			}

			if rec, ok := records[t.ID]; ok {
				switch rec.Status {
				case "fail":
					hasFail = true
				case "blocked":
					hasBlocked = true
				case "pass":
					hasPass = true
				}
			}
		}

		if len(matchedIDs) > 0 {
			switch {
			case hasFail:
				status = "fail"
			case hasBlocked:
				status = "blocked"
			case hasPass:
				status = "pass"
			default:
				// Declared test hasn't been run yet and isn't blocked -> treat as untested until run
				status = "untested"
			}
		}

		switch status {
		case "pass":
			summary.PassedPaths++
		case "fail":
			summary.FailedPaths++
		case "blocked":
			summary.BlockedPaths++
		default:
			summary.UntestedPaths++
		}

		pathID := fmt.Sprintf("path-%d", idx+1)
		paths = append(paths, FlowPath{
			ID:          pathID,
			Steps:       rp.steps,
			Labels:      rp.labels,
			Outcome:     outcome,
			Status:      status,
			TestIDs:     matchedIDs,
			AgentPrompt: buildGenerateTestPrompt(spec, rp.steps, rp.labels, outcome),
		})
	}

	summary.TotalPaths = len(paths)
	return paths, summary
}

func buildGenerateTestPrompt(spec *FlowSpec, steps, labels []string, outcome string) string {
	isUI := false
	for _, s := range spec.Steps {
		if slices.Contains(steps, s.ID) && (s.Kind == "trigger" && strings.Contains(strings.ToLower(s.Label+spec.Trigger), "ui") ||
			strings.Contains(strings.ToLower(s.File), "tsx") ||
			strings.Contains(strings.ToLower(s.File), "jsx") ||
			strings.Contains(strings.ToLower(s.File), "page") ||
			strings.Contains(strings.ToLower(s.File), "component")) {
			isUI = true
		}
	}
	kindHint := "integration or unit test (mocking external network APIs by default)"
	if isUI {
		kindHint = "Playwright UI E2E test (only after confirming/installing @playwright/test in the project) using resilient selectors (getByRole, getByLabel, data-testid) + webServer/requires_url"
	}

	return fmt.Sprintf(
		"In flow `%s` (%s), generate a deterministic %s covering the %s path [%s] (%s). "+
			"Add the test entry under `tests:` in .loom/flows/%s.yaml with `path: [%s]` (and `requires_env` / `requires_files` only if live secrets/fixtures are needed — read from unversioned .env). "+
			"Then run `loom graph seal %s` and `loom graph test %s`.",
		spec.ID,
		spec.Title,
		kindHint,
		outcome,
		strings.Join(steps, " -> "),
		strings.Join(labels, " -> "),
		spec.ID,
		strings.Join(steps, ", "),
		spec.ID,
		spec.ID,
	)
}

// RunFlowTests executes matching tests deterministically, injecting unversioned .env variables,
// redacting secret values from captured output, and saving results to .loom/test-results.json.
func RunFlowTests(ctx context.Context, root string, opts RunTestsOptions) (*TestRunSummary, error) {
	flows, issues := LoadFlows(root)
	for _, is := range issues {
		if is.Severity == loom.SevError {
			return nil, fmt.Errorf("%s: %s", is.Path, is.Msg)
		}
	}

	wantFlow := make(map[string]bool, len(opts.FlowIDs))
	for _, id := range opts.FlowIDs {
		wantFlow[id] = true
	}
	if len(wantFlow) > 0 {
		known := make(map[string]bool, len(flows))
		for _, f := range flows {
			known[f.ID] = true
		}
		for _, id := range opts.FlowIDs {
			if !known[id] {
				return nil, fmt.Errorf("no flow %q in %s/%s/", id, loom.Dir, FlowsDir)
			}
		}
	}

	if opts.Kind != "" && !slices.Contains(ValidTestKinds, opts.Kind) {
		return nil, fmt.Errorf("invalid test kind %q (expected one of %s)", opts.Kind, strings.Join(ValidTestKinds, ", "))
	}

	envMap, _ := LoadTestEnv(root)
	store := LoadTestResults(root)
	summary := &TestRunSummary{DryRun: opts.DryRun, Records: []TestRunRecord{}}

	if opts.DryRun {
		summary.Preview = []TestPreviewItem{}
		for _, fl := range flows {
			if len(wantFlow) > 0 && !wantFlow[fl.ID] {
				continue
			}
			for _, t := range fl.Tests {
				if opts.Kind != "" && t.Kind != opts.Kind {
					continue
				}
				blocked, reasons := CheckTestPrerequisites(root, t, envMap, false)
				if blocked {
					summary.Blocked++
				}
				summary.Preview = append(summary.Preview, TestPreviewItem{
					FlowID:         fl.ID,
					TestID:         t.ID,
					Name:           t.Name,
					Kind:           t.Kind,
					Path:           t.Path,
					File:           t.File,
					Command:        t.Command,
					Blocked:        blocked,
					BlockedReasons: reasons,
				})
			}
			recMap := flowRecordsFromStore(fl.ID, store)
			_, ts := EnumerateFlowPaths(root, &fl.FlowSpec, recMap, envMap)
			summary.UntestedPaths += ts.UntestedPaths
		}
		return summary, nil
	}

	cmdEnv := make([]string, 0, len(envMap))
	for k, v := range envMap {
		cmdEnv = append(cmdEnv, k+"="+v)
	}
	slices.Sort(cmdEnv)

	type scheduledTest struct {
		flow LoadedFlow
		test FlowTest
	}
	var scheduled []scheduledTest
	for _, fl := range flows {
		if len(wantFlow) > 0 && !wantFlow[fl.ID] {
			continue
		}
		for _, t := range fl.Tests {
			if opts.Kind != "" && t.Kind != opts.Kind {
				continue
			}
			scheduled = append(scheduled, scheduledTest{flow: fl, test: t})
		}
	}

	total := len(scheduled)
	emit := func(ev TestEvent) {
		if opts.OnEvent != nil {
			opts.OnEvent(ev)
		}
	}

	for i, item := range scheduled {
		if ctx.Err() != nil {
			break
		}
		idx := i + 1
		fl := item.flow
		t := item.test

		emit(TestEvent{
			Type:   "start",
			Index:  idx,
			Total:  total,
			FlowID: fl.ID,
			TestID: t.ID,
			Name:   t.Name,
			Kind:   t.Kind,
		})

		nowStr := time.Now().UTC().Format(time.RFC3339)
		if blocked, reasons := CheckTestPrerequisites(root, t, envMap, true); blocked {
			rec := TestRunRecord{
				FlowID:         fl.ID,
				TestID:         t.ID,
				Status:         "blocked",
				DurationMs:     0,
				RanAt:          nowStr,
				BlockedReasons: reasons,
			}
			store.Records[testRecordKey(fl.ID, t.ID)] = rec
			summary.Records = append(summary.Records, rec)
			summary.Blocked++
			_ = SaveTestResults(root, store)
			emitRec := rec
			emit(TestEvent{
				Type:   "done",
				Index:  idx,
				Total:  total,
				FlowID: fl.ID,
				TestID: t.ID,
				Name:   t.Name,
				Kind:   t.Kind,
				Record: &emitRec,
			})
			continue
		}

		tCtx, cancel := context.WithTimeout(ctx, perTestTimeout)
		start := time.Now()
		cmd := exec.CommandContext(tCtx, "sh", "-c", t.Command)
		cmd.Dir = resolveTestWorkDir(root, t)
		cmd.Env = cmdEnv

		var onLine func(string)
		if opts.OnEvent != nil {
			onLine = func(line string) {
				emit(TestEvent{
					Type:   "output",
					Index:  idx,
					Total:  total,
					FlowID: fl.ID,
					TestID: t.ID,
					Name:   t.Name,
					Kind:   t.Kind,
					Line:   line,
				})
			}
		}
		sw := newStreamingOutputWriter(t.RequiresEnv, envMap, onLine)
		cmd.Stdout = sw
		cmd.Stderr = sw

		runErr := cmd.Run()
		sw.Flush()
		durMs := time.Since(start).Milliseconds()
		cancel()

		output := redactSecrets(sw.String(), t.RequiresEnv, envMap)
		if len(output) > maxTestOutputBytes {
			output = output[len(output)-maxTestOutputBytes:]
		}

		status := "pass"
		if runErr != nil {
			status = "fail"
			summary.Failed++
		} else {
			summary.Passed++
		}

		rec := TestRunRecord{
			FlowID:     fl.ID,
			TestID:     t.ID,
			Status:     status,
			DurationMs: durMs,
			RanAt:      nowStr,
			Output:     strings.TrimSpace(output),
		}
		store.Records[testRecordKey(fl.ID, t.ID)] = rec
		summary.Records = append(summary.Records, rec)
		_ = SaveTestResults(root, store)
		emitRec := rec
		emit(TestEvent{
			Type:   "done",
			Index:  idx,
			Total:  total,
			FlowID: fl.ID,
			TestID: t.ID,
			Name:   t.Name,
			Kind:   t.Kind,
			Record: &emitRec,
		})
	}

	if err := SaveTestResults(root, store); err != nil {
		return nil, err
	}

	// Count remaining untested paths across targeted flows
	for _, fl := range flows {
		if len(wantFlow) > 0 && !wantFlow[fl.ID] {
			continue
		}
		recMap := flowRecordsFromStore(fl.ID, store)
		_, ts := EnumerateFlowPaths(root, &fl.FlowSpec, recMap, envMap)
		summary.UntestedPaths += ts.UntestedPaths
	}

	return summary, nil
}

func flowRecordsFromStore(flowID string, store TestResultsStore) map[string]TestRunRecord {
	out := make(map[string]TestRunRecord)
	prefix := flowID + ":"
	for k, rec := range store.Records {
		if strings.HasPrefix(k, prefix) {
			out[rec.TestID] = rec
		}
	}
	return out
}

func redactSecrets(output string, requiredKeys []string, envMap map[string]string) string {
	res := output
	for _, k := range requiredKeys {
		val := envMap[k]
		if len(val) >= 4 {
			res = strings.ReplaceAll(res, val, "[REDACTED:"+k+"]")
		}
	}
	return res
}

type streamingOutputWriter struct {
	mu         sync.Mutex
	buf        bytes.Buffer
	partial    []byte
	lastWasCR  bool
	redactKeys []string
	envMap     map[string]string
	onLine     func(string)
}

func newStreamingOutputWriter(redactKeys []string, envMap map[string]string, onLine func(string)) *streamingOutputWriter {
	return &streamingOutputWriter{
		redactKeys: redactKeys,
		envMap:     envMap,
		onLine:     onLine,
	}
}

func (w *streamingOutputWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.buf.Write(p)
	var completed []string
	if w.onLine != nil {
		for _, b := range p {
			if b == '\n' && w.lastWasCR {
				w.lastWasCR = false
				continue
			}
			w.lastWasCR = false
			if b == '\r' || b == '\n' {
				w.lastWasCR = b == '\r'
				completed = append(completed, redactSecrets(string(w.partial), w.redactKeys, w.envMap))
				w.partial = w.partial[:0]
				continue
			}
			w.partial = append(w.partial, b)
		}
	}
	w.mu.Unlock()

	for _, line := range completed {
		w.onLine(line)
	}
	return len(p), nil
}

func (w *streamingOutputWriter) Flush() {
	w.mu.Lock()
	var rem string
	hasRem := false
	if w.onLine != nil && len(w.partial) > 0 {
		rem = redactSecrets(string(w.partial), w.redactKeys, w.envMap)
		w.partial = w.partial[:0]
		hasRem = true
	}
	w.lastWasCR = false
	w.mu.Unlock()

	if hasRem {
		w.onLine(rem)
	}
}

func (w *streamingOutputWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// Keep unused fs error import safe if needed in extensions
var _ = errors.Is
var _ = fs.ErrNotExist
