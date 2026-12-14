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
	if !r.WroteHeader {
		r.RecordStatus = code
		r.WroteHeader = true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.WroteHeader = true
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
