package graphui

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/nicchia-code/loom/internal/loom"
)

var envCandidateFiles = []string{".env", ".env.local", ".env.test", ".env.test.local"}

// LoadTestEnv loads environment variables from unversioned local env files in
// ascending precedence (.env < .env.local < .env.test < .env.test.local < process env).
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

// CheckTestPrerequisites verifies cwd, package dependencies, env vars, fixture files, and optional target URL reachability.
func CheckTestPrerequisites(root string, t FlowTest, envMap map[string]string, probeURL bool) (blocked bool, reasons []string) {
	reasons = []string{}

	workDir := resolveTestWorkDir(root, t)
	if strings.TrimSpace(t.Cwd) != "" {
		if fi, err := os.Stat(workDir); err != nil || !fi.IsDir() {
			reasons = append(reasons, "missing cwd: "+normalizeRelPath(t.Cwd))
		}
	}

	pkgDir := inferCommandWorkDir(root, t)
	cmdLower := strings.ToLower(t.Command)
	if strings.Contains(cmdLower, "playwright") || fileImportsPackage(root, t.File, "@playwright/test") {
		if !hasNodePackage(pkgDir, root, "@playwright/test") && !hasNodePackage(pkgDir, root, "playwright") {
			reasons = append(reasons, "missing package: @playwright/test (run: npm i -D @playwright/test && npx playwright install chromium)")
		}
	}
	if (strings.Contains(cmdLower, "vitest") || fileImportsPackage(root, t.File, "vitest")) && !hasNodePackage(pkgDir, root, "vitest") {
		if _, err := exec.LookPath("vitest"); err != nil {
			reasons = append(reasons, "missing package: vitest (run: npm i -D vitest)")
		}
	}
	if (strings.Contains(cmdLower, "jest") || fileImportsPackage(root, t.File, "@jest/globals")) && !hasNodePackage(pkgDir, root, "jest") {
		if _, err := exec.LookPath("jest"); err != nil {
			reasons = append(reasons, "missing package: jest (run: npm i -D jest)")
		}
	}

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

func resolveTestWorkDir(root string, t FlowTest) string {
	cwd := normalizeRelPath(t.Cwd)
	if cwd == "" || cwd == "." {
		return root
	}
	return filepath.Join(root, filepath.FromSlash(cwd))
}

func inferCommandWorkDir(root string, t FlowTest) string {
	if strings.TrimSpace(t.Cwd) != "" {
		return resolveTestWorkDir(root, t)
	}
	trimmed := strings.TrimSpace(t.Command)
	if strings.HasPrefix(trimmed, "cd ") {
		rest := strings.TrimSpace(trimmed[3:])
		sepIdx := -1
		if idx := strings.Index(rest, "&&"); idx >= 0 {
			sepIdx = idx
		}
		if idx := strings.IndexByte(rest, ';'); idx >= 0 && (sepIdx < 0 || idx < sepIdx) {
			sepIdx = idx
		}
		if sepIdx > 0 {
			dirArg := strings.TrimSpace(rest[:sepIdx])
			dirArg = strings.Trim(dirArg, `"'`)
			norm := normalizeRelPath(dirArg)
			if norm != "" && !filepath.IsAbs(norm) && !strings.HasPrefix(norm, "..") {
				cand := filepath.Join(root, filepath.FromSlash(norm))
				if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
					return cand
				}
			}
		}
	}
	return root
}

func hasNodePackage(workDir, root, pkg string) bool {
	absWork, err := filepath.Abs(workDir)
	if err != nil {
		return false
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	pkgRel := filepath.FromSlash(pkg)
	dir := absWork
	for {
		if _, err := os.Stat(filepath.Join(dir, "node_modules", pkgRel)); err == nil {
			return true
		}
		if dir == absRoot {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return false
}

func fileImportsPackage(root, relFile, pkg string) bool {
	norm := normalizeRelPath(relFile)
	if norm == "" {
		return false
	}
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(norm)))
	if err != nil {
		return false
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 8192))
	if err != nil {
		return false
	}
	text := string(raw)
	return strings.Contains(text, `"`+pkg+`"`) || strings.Contains(text, `'`+pkg+`'`)
}
