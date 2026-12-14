package httpapi

import "net/http"

// statusRecorder wraps an http.ResponseWriter and remembers the status code
// the handler sends, so that logRequests can log it.
//
// [owner] TODO: implement. `make test` checks it: the cases in middleware_test.go
// (TestLogRequests, TestStatusRecorderUnwrap) describe the expected behaviour.
type statusRecorder struct {
	// TODO
}

func newStatusRecorder(w http.ResponseWriter) *statusRecorder {
	// TODO
	return &statusRecorder{}
}

// Status returns the status code sent to the client.
func (r *statusRecorder) Status() int {
	// TODO
	return 0
}
