package httpapi

import "net/http"

// statusRecorder wraps an http.ResponseWriter and remembers the status code
// the handler sends, so that logRequests can log it.
type statusRecorder struct {
	http.ResponseWriter
	RecordStatus int
	WroteHeader  bool
}

func newStatusRecorder(w http.ResponseWriter) *statusRecorder {
	return &statusRecorder{ResponseWriter: w, RecordStatus: http.StatusOK}
}

// Status returns the status code sent to the client.
func (r *statusRecorder) Status() int {
	return r.RecordStatus
}

func (r *statusRecorder) WriteHeader(code int) {
	// Forward first: net/http panics on an invalid code (e.g. 0), and then
	// nothing was sent, so nothing must be recorded.
	r.ResponseWriter.WriteHeader(code)
	if !r.WroteHeader {
		r.RecordStatus = code
		r.WroteHeader = true
	}
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.WroteHeader = true
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
