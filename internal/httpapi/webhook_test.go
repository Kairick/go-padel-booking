package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/store"
)

func (f *fakeCatalog) ConfirmBooking(ctx context.Context, id int64, pageID string, now time.Time) error {
	f.record(ctx, id)
	f.confirmed = append(f.confirmed, fmt.Sprint(id, " ", pageID, " ", now.Equal(myNow)))
	return f.confirmErr
}

func (f *fakePayments) ReadEvent(payload []byte, signature string) (payment.Paid, bool, error) {
	f.event = string(payload) + " " + signature
	return payment.Paid{BookingID: 15, PageID: "cs_1"}, !f.ignore, f.eventErr
}

func TestStripeWebhook(t *testing.T) {
	const body = "{ \"id\": \"evt_1\" }\n" // must reach ReadEvent byte for byte
	tests := []struct {
		name       string
		pay        *fakePayments
		confirmErr error
		body       string
		code       int
		confirmed  bool
		log        string
	}{
		{"paid", &fakePayments{}, nil, body, 200, true, "booking paid"},
		{"another event", &fakePayments{ignore: true}, nil, body, 200, false, ""},
		{"not from Stripe", &fakePayments{eventErr: payment.ErrBadSignature}, nil, body, 400, false, "level=WARN"},
		{"no secret", &fakePayments{eventErr: payment.ErrNoSecret}, nil, body, 503, false, "level=ERROR"},
		{"too big", &fakePayments{}, nil, strings.Repeat("x", maxEventSize+1), 400, false, ""},
		// 200: Stripe would only repeat what cannot be done.
		{"lost", &fakePayments{}, store.ErrLost, body, 200, true, "refund needed"},
		{"unknown booking", &fakePayments{}, store.ErrNotFound, body, 200, true, "refund it by hand"},
		// 500: Stripe sends it again, and by then the database may be back.
		{"database is down", &fakePayments{}, errors.New("secret"), body, 500, true, "level=ERROR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			cat := &fakeCatalog{confirmErr: tt.confirmErr}
			router := NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), &fakePinger{}, cat, tt.pay, func() time.Time { return myNow })
			r := httptest.NewRequest(http.MethodPost, "/stripe/webhook", strings.NewReader(tt.body))
			r.Header.Set("Stripe-Signature", "t=1,v1=abc")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, r)

			if rec.Code != tt.code || strings.Contains(rec.Body.String(), "secret") {
				t.Errorf("got %d %s, want %d", rec.Code, rec.Body, tt.code)
			}
			var want []string
			if tt.confirmed {
				want = []string{"15 cs_1 true"}
				if len(cat.deadlines) != 1 || cat.deadlines[0].IsZero() {
					t.Error("the query has no deadline")
				}
			}
			if !slices.Equal(cat.confirmed, want) {
				t.Errorf("confirmed %q, want %q", cat.confirmed, want)
			}
			if tt.body == body && tt.pay.event != body+" t=1,v1=abc" {
				t.Errorf("read %q", tt.pay.event)
			}
			if !strings.Contains(logs.String(), tt.log) {
				t.Errorf("log: %s, want %q", logs.String(), tt.log)
			}
		})
	}
}

func TestStripeWebhookOff(t *testing.T) {
	router := NewRouter(slog.New(slog.DiscardHandler), &fakePinger{}, &fakeCatalog{}, nil, time.Now)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/stripe/webhook", strings.NewReader("{}")))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("got %d, want 503", rec.Code)
	}
}
