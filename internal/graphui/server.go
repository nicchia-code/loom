package graphui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const maxFilePreviewBytes = 256 * 1024

// NewHandler returns an http.Handler serving the embedded UI and JSON APIs for root.
func NewHandler(root string) http.Handler {
	absRoot, _ := filepath.Abs(root)
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := webFS.ReadFile("web/index.html")
		if err != nil {
			http.Error(w, "missing embedded index.html", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("GET /api/graph", func(w http.ResponseWriter, _ *http.Request) {
		snap, err := BuildSnapshot(absRoot)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, snap)
	})

	mux.HandleFunc("POST /api/tests/run", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			FlowID string `json:"flowId"`
			Kind   string `json:"kind"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&body)
		}
		var opts RunTestsOptions
		if strings.TrimSpace(body.FlowID) != "" {
			opts.FlowIDs = []string{strings.TrimSpace(body.FlowID)}
		}
		opts.Kind = strings.TrimSpace(body.Kind)
		res, err := RunFlowTests(r.Context(), absRoot, opts)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("GET /api/file", func(w http.ResponseWriter, r *http.Request) {
		relParam := strings.TrimSpace(r.URL.Query().Get("path"))
		if relParam == "" {
			writeJSONError(w, http.StatusBadRequest, "missing 'path' query parameter")
			return
		}

		cleaned := filepath.Clean(filepath.FromSlash(relParam))
		if filepath.IsAbs(cleaned) || cleaned == "." || strings.HasPrefix(cleaned, "..") {
			writeJSONError(w, http.StatusForbidden, "path traversal forbidden")
			return
		}

		target, err := filepath.Abs(filepath.Join(absRoot, cleaned))
		if err != nil {
			writeJSONError(w, http.StatusForbidden, "invalid path")
			return
		}
		relCheck, err := filepath.Rel(absRoot, target)
		if err != nil || relCheck == "." || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
			writeJSONError(w, http.StatusForbidden, "path escapes project root")
			return
		}

		fi, err := os.Stat(target)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				writeJSONError(w, http.StatusNotFound, "file not found")
				return
			}
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if fi.IsDir() {
			writeJSONError(w, http.StatusBadRequest, "path is a directory")
			return
		}

		f, err := os.Open(target)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer f.Close()

		limited := io.LimitReader(f, maxFilePreviewBytes+1)
		raw, err := io.ReadAll(limited)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		truncated := len(raw) > maxFilePreviewBytes
		if truncated {
			raw = raw[:maxFilePreviewBytes]
		}

		content := string(raw)
		lineCount := 0
		if len(raw) > 0 {
			lineCount = strings.Count(content, "\n") + 1
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"path":      filepath.ToSlash(relCheck),
			"content":   content,
			"lines":     lineCount,
			"truncated": truncated,
		})
	})

	return mux
}

// isLoopbackHost reports whether host refers exclusively to the local loopback interface.
func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(host)
	h = strings.TrimPrefix(h, "[")
	h = strings.TrimSuffix(h, "]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// Serve binds the graph HTTP server and blocks until ctx is cancelled.
func Serve(ctx context.Context, root, host string, port int, openBrowser bool) error {
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	if !isLoopbackHost(host) {
		fmt.Fprintf(os.Stderr, "warning: binding Loom Graph UI to non-loopback host %q; this server has no authentication and exposes /api/file and /api/tests/run — expose only on trusted private networks\n", host)
	}

	url := fmt.Sprintf("http://%s", ln.Addr().String())
	fmt.Printf("Loom Graph UI listening at %s\n", url)

	if openBrowser {
		go tryOpenBrowser(url)
	}

	srv := &http.Server{
		Handler:           NewHandler(root),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func tryOpenBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return
	}
	_ = cmd.Start()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
