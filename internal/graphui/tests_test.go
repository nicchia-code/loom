package graphui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnumerateFlowPathsHappyAndUnhappy(t *testing.T) {
	spec := &FlowSpec{
		ID:    "checkout",
		Title: "Checkout",
		Steps: []FlowStep{
			{ID: "entry", Kind: "trigger", Label: "Submit Order", Next: []FlowNext{{To: "auth", Branch: "ok"}}},
			{ID: "auth", Kind: "auth", Label: "Check Session", Next: []FlowNext{
				{To: "pay", Branch: "ok"},
				{To: "err-auth", Branch: "error"},
			}},
			{ID: "pay", Kind: "external", Label: "Charge Card", Next: []FlowNext{
				{To: "ok", Branch: "ok"},
				{To: "err-pay", Branch: "error"},
			}},
			{ID: "ok", Kind: "response", Label: "Order Confirmed"},
			{ID: "err-auth", Kind: "error", Label: "Unauthorized"},
			{ID: "err-pay", Kind: "error", Label: "Payment Declined"},
		},
	}

	paths, summary := EnumerateFlowPaths(t.TempDir(), spec, map[string]TestRunRecord{}, map[string]string{})
	if summary.TotalPaths != 3 || summary.UntestedPaths != 3 {
		t.Fatalf("expected 3 untested paths, got %+v", summary)
	}

	happy, unhappy := 0, 0
	for _, p := range paths {
		if p.Outcome == "happy" {
			happy++
		} else if p.Outcome == "unhappy" {
			unhappy++
		}
		if strings.TrimSpace(p.AgentPrompt) == "" {
			t.Errorf("empty agentPrompt on path %s", p.ID)
		}
	}
	if happy != 1 || unhappy != 2 {
		t.Fatalf("expected 1 happy and 2 unhappy paths, got happy=%d unhappy=%d", happy, unhappy)
	}
}

func TestEnvPrecedenceSecretRedactionAndRunner(t *testing.T) {
	root := setupFixtureProject(t)
	if _, err := InitFlowsContext(root, "en"); err != nil {
		t.Fatal(err)
	}

	// Write unversioned .env and .env.test.local (precedence: .env.test.local overrides .env)
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("STRIPE_KEY=old_secret_alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env.test.local"), []byte("STRIPE_KEY=super_secret_beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	envMap, loaded := LoadTestEnv(root)
	if len(loaded) != 2 || envMap["STRIPE_KEY"] != "super_secret_beta" {
		t.Fatalf("unexpected env precedence: loaded=%v val=%q", loaded, envMap["STRIPE_KEY"])
	}

	flowYAML := `id: pay-flow
title: Payment Flow
steps:
  - id: entry
    kind: trigger
    label: Start Payment
    file: src/routes/links.ts
    next:
      - to: charge
        branch: ok
      - to: fail
        branch: error
  - id: charge
    kind: external
    label: Charge Stripe
    next:
      - to: done
        branch: ok
  - id: done
    kind: response
    label: Paid
  - id: fail
    kind: error
    label: Failed
tests:
  - id: test-happy
    name: Charges with env secret
    kind: integration
    path: [entry, charge, done]
    file: src/routes/links.ts
    command: 'case "$STRIPE_KEY" in *beta) exit 0;; *) exit 1;; esac'
    requires_env: [STRIPE_KEY]
  - id: test-blocked
    name: Needs missing key
    kind: integration
    path: [entry, fail]
    file: src/routes/links.ts
    command: "true"
    requires_env: [MISSING_API_KEY]
  - id: test-fail-redact
    name: Fails and redacts secret
    kind: unit
    path: [entry, fail]
    file: src/routes/links.ts
    command: 'echo "leaked=$STRIPE_KEY"; exit 1'
    requires_env: [STRIPE_KEY]
`
	if err := os.WriteFile(filepath.Join(root, ".loom", "flows", "pay-flow.yaml"), []byte(flowYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := RunFlowTests(context.Background(), root, RunTestsOptions{})
	if err != nil {
		t.Fatalf("RunFlowTests: %v", err)
	}
	if res.Passed != 1 || res.Blocked != 1 || res.Failed != 1 {
		t.Fatalf("expected 1 pass, 1 blocked, 1 fail, got %+v", res)
	}

	// Ensure secret value never appears in RunFlowTests output or BuildSnapshot JSON
	snap, err := BuildSnapshot(root)
	if err != nil {
		t.Fatalf("BuildSnapshot: %v", err)
	}
	rawJSON, _ := json.Marshal(snap)
	if strings.Contains(string(rawJSON), "super_secret_beta") || strings.Contains(string(rawJSON), "old_secret_alpha") {
		t.Fatalf("secret leaked in BuildSnapshot JSON!")
	}

	// Also verify POST /api/tests/run endpoint works
	h := NewHandler(root)
	req := httptest.NewRequest(http.MethodPost, "/api/tests/run", bytes.NewBufferString(`{"flowId":"pay-flow","kind":"integration"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/tests/run failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var httpRes TestRunSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &httpRes); err != nil {
		t.Fatalf("invalid /api/tests/run JSON: %v", err)
	}
	if httpRes.Passed != 1 || httpRes.Blocked != 1 || httpRes.Failed != 0 {
		t.Fatalf("expected 1 pass, 1 blocked, 0 fail for kind=integration, got %+v", httpRes)
	}
}

func TestRunFlowTestsStreamsEventsAndRedactsLiveOutput(t *testing.T) {
	root := setupFixtureProject(t)
	if _, err := InitFlowsContext(root, "en"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("STRIPE_KEY=live_secret_value_1234\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	flowYAML := `id: stream-flow
title: Stream Flow
steps:
  - id: entry
    kind: trigger
    label: Start
    file: src/routes/links.ts
    next:
      - to: ok
        branch: ok
      - to: err
        branch: error
  - id: ok
    kind: response
    label: Done
  - id: err
    kind: error
    label: Failed
tests:
  - id: t1-pass
    name: Emits lines cleanly
    kind: integration
    path: [entry, ok]
    file: src/routes/links.ts
    command: 'echo "first $STRIPE_KEY"; echo "second line"'
    requires_env: [STRIPE_KEY]
  - id: t2-blocked
    name: Missing env var
    kind: unit
    path: [entry, err]
    file: src/routes/links.ts
    command: "true"
    requires_env: [MISSING_STREAM_KEY]
  - id: t3-fail
    name: Fails after output
    kind: unit
    path: [entry, err]
    file: src/routes/links.ts
    command: 'echo "failing step"; exit 1'
`
	if err := os.WriteFile(filepath.Join(root, ".loom", "flows", "stream-flow.yaml"), []byte(flowYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	var events []TestEvent
	res, err := RunFlowTests(context.Background(), root, RunTestsOptions{
		OnEvent: func(ev TestEvent) {
			events = append(events, ev)
		},
	})
	if err != nil {
		t.Fatalf("RunFlowTests: %v", err)
	}
	if res.Passed != 1 || res.Blocked != 1 || res.Failed != 1 {
		t.Fatalf("expected 1 pass, 1 blocked, 1 fail, got %+v", res)
	}

	var seq []string
	var redactedSeen bool
	for _, ev := range events {
		if ev.Total != 3 {
			t.Fatalf("expected Total=3 on event %+v", ev)
		}
		seq = append(seq, ev.TestID+":"+ev.Type)
		if ev.Type == "output" {
			if strings.Contains(ev.Line, "live_secret_value_1234") {
				t.Fatalf("secret leaked in live output event: %q", ev.Line)
			}
			if strings.Contains(ev.Line, "[REDACTED:STRIPE_KEY]") {
				redactedSeen = true
			}
		}
		if ev.Type == "done" && ev.Record == nil {
			t.Fatalf("expected non-nil Record on done event: %+v", ev)
		}
	}
	if !redactedSeen {
		t.Fatalf("expected [REDACTED:STRIPE_KEY] in live output events, got %+v", events)
	}

	wantSeq := []string{
		"t1-pass:start",
		"t1-pass:output",
		"t1-pass:output",
		"t1-pass:done",
		"t2-blocked:start",
		"t2-blocked:done",
		"t3-fail:start",
		"t3-fail:output",
		"t3-fail:done",
	}
	if strings.Join(seq, ",") != strings.Join(wantSeq, ",") {
		t.Fatalf("unexpected event sequence:\n got: %v\nwant: %v", seq, wantSeq)
	}
}

func TestPreflightMissingPackagesCwdAndEnvLocal(t *testing.T) {
	root := setupFixtureProject(t)
	if _, err := InitFlowsContext(root, "en"); err != nil {
		t.Fatal(err)
	}

	// Verify .env.local precedence: .env < .env.local < .env.test
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("APP_TOKEN=from_env\nLOCAL_ONLY=hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env.local"), []byte("APP_TOKEN=from_env_local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envMap, loaded := LoadTestEnv(root)
	if len(loaded) != 2 || envMap["APP_TOKEN"] != "from_env_local" || envMap["LOCAL_ONLY"] != "hello" {
		t.Fatalf("unexpected .env.local precedence: loaded=%v env=%v", loaded, envMap)
	}

	e2eFile := filepath.Join(root, "frontend", "tests", "e2e.spec.ts")
	if err := os.MkdirAll(filepath.Dir(e2eFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e2eFile, []byte("import { test } from '@playwright/test';\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	flowYAML := `id: ui-login
title: Login UI
steps:
  - id: entry
    kind: trigger
    label: Open Login
    file: frontend/tests/e2e.spec.ts
tests:
  - id: ui-happy
    name: Submits login form
    kind: ui
    path: [entry]
    file: frontend/tests/e2e.spec.ts
    cwd: frontend
    command: "true"
`
	if err := os.WriteFile(filepath.Join(root, ".loom", "flows", "ui-login.yaml"), []byte(flowYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Without node_modules/@playwright/test installed -> blocked in both dry-run and run
	dryRes, err := RunFlowTests(context.Background(), root, RunTestsOptions{DryRun: true})
	if err != nil {
		t.Fatalf("RunFlowTests dry-run: %v", err)
	}
	if dryRes.Blocked != 1 || len(dryRes.Preview) != 1 || !dryRes.Preview[0].Blocked {
		t.Fatalf("expected 1 blocked preview item, got %+v", dryRes)
	}
	if !strings.Contains(strings.Join(dryRes.Preview[0].BlockedReasons, ";"), "missing package: @playwright/test") {
		t.Fatalf("expected missing package reason, got %v", dryRes.Preview[0].BlockedReasons)
	}

	runRes, err := RunFlowTests(context.Background(), root, RunTestsOptions{})
	if err != nil {
		t.Fatalf("RunFlowTests: %v", err)
	}
	if runRes.Blocked != 1 || runRes.Failed != 0 || runRes.Passed != 0 {
		t.Fatalf("expected 1 blocked / 0 failed when @playwright/test is missing, got %+v", runRes)
	}

	// Now install frontend/node_modules/@playwright/test -> passes preflight and runs inside cwd=frontend
	pwPkg := filepath.Join(root, "frontend", "node_modules", "@playwright", "test", "package.json")
	if err := os.MkdirAll(filepath.Dir(pwPkg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pwPkg, []byte(`{"name":"@playwright/test"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	passRes, err := RunFlowTests(context.Background(), root, RunTestsOptions{})
	if err != nil {
		t.Fatalf("RunFlowTests after install: %v", err)
	}
	if passRes.Passed != 1 || passRes.Blocked != 0 || passRes.Failed != 0 {
		t.Fatalf("expected 1 pass after installing @playwright/test, got %+v", passRes)
	}
}
