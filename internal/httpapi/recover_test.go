package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serveOnce runs h behind logRequests and recoverPanics on a real HTTP server,
// makes one GET request and returns the response (nil if the connection broke) and the log lines.
func serveOnce(t *testing.T, h http.HandlerFunc) (*http.Response, []map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	srv := httptest.NewUnstartedServer(logRequests(logger, recoverPanics(logger, h)))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0) // silence net/http's own panic log
	srv.Start()

	resp, err := http.Get(srv.URL)
	if err == nil {
		_, _ = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
	} else {
		resp = nil
	}
	srv.Close() // waits for the handler to finish, so buf is complete and safe to read

	var lines []map[string]any
	for _, raw := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(raw) == 0 {
			continue
		}
		var line map[string]any
		if err := json.Unmarshal(raw, &line); err != nil {
			t.Fatalf("bad log line %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return resp, lines
}

// findLine returns the first log line with the given msg, or nil.
func findLine(lines []map[string]any, msg string) map[string]any {
	for _, l := range lines {
		if l["msg"] == msg {
			return l
		}
	}
	return nil
}

func TestRecoverPanics(t *testing.T) {
	t.Run("panic before response: client gets 500", func(t *testing.T) {
		resp, lines := serveOnce(t, func(http.ResponseWriter, *http.Request) {
			panic("boom")
		})

		if resp == nil || resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("response = %v, want status 500", resp)
		}
		p := findLine(lines, "panic")
		if p == nil || p["level"] != "ERROR" || p["err"] != "boom" {
			t.Fatalf("panic log line = %v, want level ERROR err boom", p)
		}
		if stack, _ := p["stack"].(string); !strings.Contains(stack, "recover_test.go") {
			t.Errorf("stack does not point at the panicking handler:\n%s", stack)
		}
		if req := findLine(lines, "request"); req == nil || req["status"] != float64(500) {
			t.Errorf("request log line = %v, want status 500", req)
		}
	})

	t.Run("panic after headers: client keeps its status", func(t *testing.T) {
		resp, lines := serveOnce(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			panic("late")
		})

		if resp == nil || resp.StatusCode != http.StatusAccepted {
			t.Fatalf("response = %v, want status 202", resp)
		}
		if p := findLine(lines, "panic"); p == nil || p["err"] != "late" {
			t.Errorf("panic log line = %v, want err late", p)
		}
		if req := findLine(lines, "request"); req == nil || req["status"] != float64(202) {
			t.Errorf("request log line = %v, want status 202", req)
		}
	})

	t.Run("ErrAbortHandler is passed on", func(t *testing.T) {
		resp, lines := serveOnce(t, func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		})

		if resp != nil {
			t.Errorf("got a response with status %d, want the connection aborted", resp.StatusCode)
		}
		if p := findLine(lines, "panic"); p != nil {
			t.Errorf("unexpected panic log line for a deliberate abort: %v", p)
		}
	})

	t.Run("no panic: untouched", func(t *testing.T) {
		resp, lines := serveOnce(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		})

		if resp == nil || resp.StatusCode != http.StatusTeapot {
			t.Fatalf("response = %v, want status 418", resp)
		}
		if p := findLine(lines, "panic"); p != nil {
			t.Errorf("unexpected panic log line: %v", p)
		}
	})
}
