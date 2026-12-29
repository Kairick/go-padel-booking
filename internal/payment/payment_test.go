package payment

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type request struct {
	path, key, auth string
	form            url.Values
}

// fakeStripe answers with the codes in turn, the last one for ever, and keeps the requests.
func fakeStripe(t *testing.T, codes ...int) (*Stripe, *[]request) {
	t.Helper()
	var got []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		got = append(got, request{r.Method + " " + r.URL.Path, r.Header.Get("Idempotency-Key"), r.Header.Get("Authorization"), r.PostForm})
		code := codes[min(len(got), len(codes))-1]
		w.WriteHeader(code)
		body := `{"id":"cs_test_1","url":"https://checkout.stripe.com/c/pay/cs_test_1"}`
		if code != http.StatusOK {
			body = `{"error":{"type":"api_error","message":"broken"}}`
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return newStripe("sk_test_1", srv.URL), &got
}

var order = Order{BookingID: 15, Title: "Batumi Padel", Amount: 160, Currency: "GEL",
	HeldUntil: time.Date(2026, 12, 28, 9, 15, 0, 123_456_000, time.UTC)}

func TestCreatePage(t *testing.T) {
	s, got := fakeStripe(t, http.StatusOK)
	page, err := s.CreatePage(context.Background(), order)
	if err != nil || page != (Page{"cs_test_1", "https://checkout.stripe.com/c/pay/cs_test_1"}) {
		t.Fatalf("got %+v, %v", page, err)
	}
	r := (*got)[0]
	if r.path != "POST /v1/checkout/sessions" || r.auth != "Bearer sk_test_1" || r.key != "booking-15-1798449300123456" {
		t.Errorf("got %s, %s, key %s", r.path, r.auth, r.key)
	}
	want := url.Values{
		"mode": {"payment"}, "allowed_payment_method_types[0]": {"card"}, "client_reference_id": {"15"},
		"adaptive_pricing[enabled]": {"false"},
		"success_url":               {returnURL}, "expires_at": {"1798451160"}, // 09:46:00
		"line_items[0][quantity]": {"1"}, "line_items[0][price_data][currency]": {"gel"},
		"line_items[0][price_data][unit_amount]":        {"16000"}, // tetri
		"line_items[0][price_data][product_data][name]": {"Batumi Padel"},
	}
	if r.form.Encode() != want.Encode() {
		t.Errorf("got  %s\nwant %s", r.form.Encode(), want.Encode())
	}
}

// Stripe fails once: the library repeats with the same key, so there is one page.
func TestCreatePageRetry(t *testing.T) {
	s, got := fakeStripe(t, http.StatusInternalServerError, http.StatusOK)
	if _, err := s.CreatePage(context.Background(), order); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 2 || (*got)[0].key != (*got)[1].key {
		t.Errorf("got %+v, want two requests with one key", *got)
	}
}

func TestCreatePageErrors(t *testing.T) {
	s, got := fakeStripe(t, http.StatusInternalServerError)
	if page, err := s.CreatePage(context.Background(), order); err == nil || page != (Page{}) {
		t.Errorf("Stripe is down: got %+v, %v", page, err)
	}
	if len(*got) != 2 {
		t.Errorf("%d requests, want 2", len(*got))
	}

	s, got = fakeStripe(t, http.StatusOK)
	yen := order
	yen.Currency = "JPY"
	if _, err := s.CreatePage(context.Background(), yen); err == nil || !strings.Contains(err.Error(), "JPY") || len(*got) != 0 {
		t.Errorf("unknown currency: got %v after %d requests, want an error and none", err, len(*got))
	}
}

// Stripe hangs: the caller's deadline ends the wait, without a retry.
func TestCreatePageDeadline(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release) // before Close, which waits for the handler
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := newStripe("sk_test_1", srv.URL).CreatePage(ctx, order)
	if took := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || took > 2*time.Second {
		t.Errorf("got %v after %v", err, took)
	}
}

func TestClosePage(t *testing.T) {
	bodies := map[int]string{ // Stripe's answers to expire
		200: `{"id":"cs_1","status":"expired"}`,
		400: `{"error":{"type":"invalid_request_error","message":"only open sessions can be expired"}}`,
		500: `{"error":{"type":"api_error","message":"broken"}}`,
	}
	tests := []struct {
		name       string
		code       int    // the answer to expire
		status     string // of the page, if we ask
		payment    string // its payment_status
		want       error
		wantFailed bool
	}{
		{name: "open", code: 200},
		{name: "closed before", code: 400, status: "expired"},
		{name: "paid", code: 400, status: "complete", payment: "paid", want: ErrPaid, wantFailed: true},
		{name: "complete, the money has not come", code: 400, status: "complete", payment: "unpaid", wantFailed: true},
		{name: "refused for another reason", code: 400, status: "open", wantFailed: true},
		{name: "Stripe is down", code: 500, status: "expired", wantFailed: true}, // the status is not asked
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "POST /v1/checkout/sessions/cs_1/expire":
					w.WriteHeader(tt.code)
					_, _ = w.Write([]byte(bodies[tt.code]))
				case "GET /v1/checkout/sessions/cs_1":
					_, _ = w.Write([]byte(`{"id":"cs_1","status":"` + tt.status + `","payment_status":"` + tt.payment + `"}`))
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
			}))
			defer srv.Close()
			err := newStripe("sk_test_1", srv.URL).ClosePage(context.Background(), "cs_1")
			if (err != nil) != tt.wantFailed || errors.Is(err, ErrPaid) != (tt.want != nil) {
				t.Errorf("got %v, want %v, an error: %v", err, tt.want, tt.wantFailed)
			}
		})
	}
}

func TestRefund(t *testing.T) {
	const paid = `{"id":"cs_1","payment_intent":"pi_1"}`
	tests := []struct {
		name, page string
		code       int // the answer to the refund; 0: must not be asked for
		refund     string
		failed     bool
	}{
		{"refunded", paid, 200, `{"id":"re_1","status":"succeeded"}`, false},
		{"on its way", paid, 200, `{"id":"re_1","status":"pending"}`, false},
		{"refunded before", paid, 400, `{"error":{"type":"invalid_request_error","code":"charge_already_refunded"}}`, false},
		{"failed", paid, 200, `{"id":"re_1","status":"failed"}`, true},
		{"canceled", paid, 200, `{"id":"re_1","status":"canceled"}`, true},
		{"refused", paid, 400, `{"error":{"type":"invalid_request_error","code":"balance_insufficient"}}`, true},
		{"nothing paid", `{"id":"cs_1","payment_intent":null}`, 0, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /v1/checkout/sessions/cs_1":
					_, _ = w.Write([]byte(tt.page))
				case "POST /v1/refunds":
					_ = r.ParseForm()
					// Only the payment: with no sum Stripe returns everything.
					if got := r.PostForm.Encode(); tt.code == 0 || got != "payment_intent=pi_1" || r.Header.Get("Idempotency-Key") != "refund-cs_1" {
						t.Errorf("asked for %q, key %q", got, r.Header.Get("Idempotency-Key"))
					}
					w.WriteHeader(max(tt.code, 200))
					_, _ = w.Write([]byte(tt.refund))
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
			}))
			defer srv.Close()
			if err := newStripe("sk_test_1", srv.URL).Refund(context.Background(), "cs_1"); (err != nil) != tt.failed {
				t.Errorf("got %v, want an error: %v", err, tt.failed)
			}
		})
	}
}
