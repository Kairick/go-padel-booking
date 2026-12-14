package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// result of one request through serveOnce.
type result struct {
	resp  *http.Response // nil if the request failed
	body  string
	err   error // error of the request or of reading the body
	ran   bool  // the handler was called
	lines []map[string]any
}

// serveOnce runs h behind logRequests and recoverPanics on a real HTTP server,
// makes one GET request and returns what the client got and the log lines.
func serveOnce(t *testing.T, h http.HandlerFunc) result {
	t.Helper()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	var res result
	wrapped := func(w http.ResponseWriter, r *http.Request) {
		res.ran = true
		h(w, r)
	}
	srv := httptest.NewUnstartedServer(logRequests(logger, recoverPanics(logger, http.HandlerFunc(wrapped))))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0) // silence net/http's own panic log
	srv.Start()

	resp, err := http.Get(srv.URL)
	if err == nil {
		var b []byte
		b, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		res.resp, res.body = resp, string(b)
	}
	res.err = err
	srv.Close() // waits for the handler to finish, so buf and res.ran are complete and safe to read

	for _, raw := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(raw) == 0 {
			continue
		}
		var line map[string]any
		if err := json.Unmarshal(raw, &line); err != nil {
			t.Fatalf("bad log line %q: %v", raw, err)
		}
		res.lines = append(res.lines, line)
	}
	return res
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
		res := serveOnce(t, func(http.ResponseWriter, *http.Request) {
			panic("boom")
		})
		resp, lines := res.resp, res.lines

		if res.err != nil || resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("response = %v, err = %v, want status 500", resp, res.err)
		}
		if res.body != "Internal Server Error\n" {
			t.Errorf("body = %q, want %q", res.body, "Internal Server Error\n")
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

	t.Run("panic after response started: connection aborted", func(t *testing.T) {
		res := serveOnce(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte("partial"))
			_ = http.NewResponseController(w).Flush() // status and part of the body reach the client
			panic("late")
		})

		// The client got 202, but the body is cut off: an error, not a "successful" response.
		if res.resp == nil || res.resp.StatusCode != http.StatusAccepted {
			t.Fatalf("response = %v, err = %v, want status 202", res.resp, res.err)
		}
		if !errors.Is(res.err, io.ErrUnexpectedEOF) {
			t.Errorf("body read err = %v, want io.ErrUnexpectedEOF", res.err)
		}
		if strings.Contains(res.body, "Internal Server Error") {
			t.Errorf("body = %q, 500 text must not be appended to a started response", res.body)
		}
		if p := findLine(res.lines, "panic"); p == nil || p["err"] != "late" {
			t.Errorf("panic log line = %v, want err late", p)
		}
		if req := findLine(res.lines, "request"); req == nil || req["status"] != float64(202) {
			t.Errorf("request log line = %v, want status 202", req)
		}
	})

	t.Run("invalid status code: client gets 500", func(t *testing.T) {
		res := serveOnce(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(0) // net/http panics on it
		})

		if res.err != nil || res.resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("response = %v, err = %v, want status 500", res.resp, res.err)
		}
		if req := findLine(res.lines, "request"); req == nil || req["status"] != float64(500) {
			t.Errorf("request log line = %v, want status 500", req)
		}
	})

	t.Run("ErrAbortHandler is passed on", func(t *testing.T) {
		res := serveOnce(t, func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		})

		// The handler must have run, and the client must see the connection closed without a response.
		if !res.ran {
			t.Fatal("handler did not run")
		}
		if res.resp != nil || !errors.Is(res.err, io.EOF) {
			t.Errorf("response = %v, err = %v, want no response and io.EOF", res.resp, res.err)
		}
		if p := findLine(res.lines, "panic"); p != nil {
			t.Errorf("unexpected panic log line for a deliberate abort: %v", p)
		}
	})

	t.Run("no panic: untouched", func(t *testing.T) {
		res := serveOnce(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		})

		if res.err != nil || res.resp.StatusCode != http.StatusTeapot {
			t.Fatalf("response = %v, err = %v, want status 418", res.resp, res.err)
		}
		if p := findLine(res.lines, "panic"); p != nil {
			t.Errorf("unexpected panic log line: %v", p)
		}
	})
}
