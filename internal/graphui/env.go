package graphui

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/nicchia-code/loom/internal/loom"
)

var envCandidateFiles = []string{".env", ".env.test", ".env.test.local"}

// LoadTestEnv loads environment variables from unversioned local env files in
// ascending precedence (.env < .env.test < .env.test.local < process env).
// Secret values are never logged or returned to UI callers — only injected into test subprocesses.
func LoadTestEnv(root string) (envMap map[string]string, loadedFiles []string) {
	envMap = make(map[string]string)

	for _, rel := range envCandidateFiles {
		abs := filepath.Join(root, rel)
		data, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		loadedFiles = append(loadedFiles, rel)
		parseDotEnv(string(data), envMap)
	}

	for _, entry := range os.Environ() {
		if k, v, ok := strings.Cut(entry, "="); ok {
			envMap[k] = v
		}
	}

	return envMap, loadedFiles
}

func parseDotEnv(content string, dst map[string]string) {
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		val := strings.TrimSpace(v)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		} else if idx := strings.Index(val, " #"); idx >= 0 {
			val = strings.TrimSpace(val[:idx])
		}
		dst[key] = val
	}
}

// CheckEnvGitignore warns if any existing .env* file inside a git repo is not gitignored.
func CheckEnvGitignore(root string) []loom.Issue {
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return nil
	}
	var issues []loom.Issue
	for _, rel := range envCandidateFiles {
		abs := filepath.Join(root, rel)
		if _, err := os.Stat(abs); err != nil {
			continue
		}
		cmd := exec.Command("git", "-C", root, "check-ignore", "-q", rel)
		if err := cmd.Run(); err != nil {
			issues = append(issues, loom.Issue{
				Severity: loom.SevWarn,
				Path:     rel,
				Msg:      rel + " exists but is not gitignored; add it to .gitignore so test secrets are never committed",
			})
		}
	}
	return issues
}

// CheckTestPrerequisites verifies env vars, fixture files, and optional target URL reachability.
func CheckTestPrerequisites(root string, t FlowTest, envMap map[string]string, probeURL bool) (blocked bool, reasons []string) {
	reasons = []string{}

	for _, key := range t.RequiresEnv {
		if strings.TrimSpace(envMap[key]) == "" {
			reasons = append(reasons, "missing env: "+key)
		}
	}

	for _, rel := range t.RequiresFiles {
		norm := normalizeRelPath(rel)
		if norm == "" {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(norm))
		if fi, err := os.Stat(abs); err != nil || fi.IsDir() {
			reasons = append(reasons, "missing file: "+norm)
		}
	}

	if probeURL && strings.TrimSpace(t.RequiresURL) != "" {
		client := &http.Client{Timeout: 1 * time.Second}
		resp, err := client.Get(t.RequiresURL)
		if err != nil {
			reasons = append(reasons, "unreachable url: "+t.RequiresURL)
		} else {
			_ = resp.Body.Close()
		}
	}

	return len(reasons) > 0, reasons
}
