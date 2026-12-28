package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// logLine runs one request through h, wrapped by logRequests or not, and returns the decoded log line.
func logLine(t *testing.T, h func(*slog.Logger) http.Handler, method, path string) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	h(logger).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, path, nil))

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("log is not one JSON line: %v\n%s", err, buf.String())
	}
	return line
}

func wrap(next http.HandlerFunc) func(*slog.Logger) http.Handler {
	return func(l *slog.Logger) http.Handler { return logRequests(l, next) }
}

func TestLogRequests(t *testing.T) {
	router := func(l *slog.Logger) http.Handler { return NewRouter(l, &fakePinger{}, nil, nil, nil) }

	tests := []struct {
		name       string
		handler    func(*slog.Logger) http.Handler
		method     string
		path       string
		wantStatus int
	}{
		{"router: GET /health", router, http.MethodGet, "/health", 200},
		{"router: POST /health is 405", router, http.MethodPost, "/health", 405},
		{"router: unknown path is 404", router, http.MethodGet, "/nope", 404},
		{"explicit WriteHeader", wrap(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
		}), http.MethodPost, "/x", 201},
		{"body only: implicit 200", wrap(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("hi"))
		}), http.MethodGet, "/x", 200},
		{"nothing written: implicit 200", wrap(func(http.ResponseWriter, *http.Request) {}),
			http.MethodGet, "/x", 200},
		{"second WriteHeader is ignored", wrap(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			w.WriteHeader(http.StatusInternalServerError)
		}), http.MethodGet, "/x", 202},
		{"WriteHeader after body is ignored", wrap(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("hi"))
			w.WriteHeader(http.StatusInternalServerError)
		}), http.MethodGet, "/x", 200},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := logLine(t, tt.handler, tt.method, tt.path)

			if line["msg"] != "request" || line["method"] != tt.method || line["path"] != tt.path {
				t.Errorf("msg/method/path = %v %v %v, want request %s %s", line["msg"], line["method"], line["path"], tt.method, tt.path)
			}
			// JSON numbers decode to float64.
			if got := line["status"]; got != float64(tt.wantStatus) {
				t.Errorf("status = %v, want %d", got, tt.wantStatus)
			}
			if _, ok := line["duration"]; !ok {
				t.Error("no duration field")
			}
		})
	}
}

// Without Unwrap, http.ResponseController cannot reach the real writer's Flush.
func TestStatusRecorderUnwrap(t *testing.T) {
	inner := httptest.NewRecorder()
	rec := newStatusRecorder(inner)

	if err := http.NewResponseController(rec).Flush(); err != nil {
		t.Fatalf("Flush through statusRecorder: %v", err)
	}
	if !inner.Flushed {
		t.Error("inner writer was not flushed")
	}
}
