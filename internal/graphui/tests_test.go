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
