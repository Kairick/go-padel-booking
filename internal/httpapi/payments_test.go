package httpapi

import (
	"bytes"
	"context"
	"errors"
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

func (f *fakeCatalog) GetUserBooking(ctx context.Context, userID, id int64) (store.UserBooking, error) {
	f.record(ctx, userID)
	f.ids = append(f.ids, id)
	return f.got, f.gotErr
}

type fakePayments struct {
	err      error
	orders   []payment.Order
	deadline time.Time
}

func (f *fakePayments) CreatePage(ctx context.Context, o payment.Order) (string, error) {
	f.orders = append(f.orders, o)
	f.deadline, _ = ctx.Deadline()
	return "https://pay.example/1", f.err
}

func pay(t *testing.T, cat *fakeCatalog, payments Payments, id, user string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), &fakePinger{}, cat, payments, func() time.Time { return myNow })
	r := httptest.NewRequest(http.MethodPost, "/bookings/"+id+"/payment", nil)
	r.Header.Set("X-User-ID", user)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, r)
	return rec, logs.String()
}

// heldBooking is held for 10 minutes more after myNow.
func heldBooking(t *testing.T) store.UserBooking {
	t.Helper()
	tbilisi, err := time.LoadLocation("Asia/Tbilisi")
	if err != nil {
		t.Fatal(err)
	}
	until, start := myNow.Add(10*time.Minute), time.Date(2026, 12, 19, 6, 0, 0, 0, time.UTC)
	return store.UserBooking{ID: 15, Status: store.StatusHeld, ClubName: "Batumi Padel", Location: tbilisi,
		Start: start, End: start.Add(2 * time.Hour), HeldUntil: &until, Price: &store.Money{Amount: 160, Currency: "GEL"}}
}

func TestPayBooking(t *testing.T) {
	b, p := heldBooking(t), &fakePayments{}
	cat := &fakeCatalog{got: b}
	before := time.Now()
	rec, _ := pay(t, cat, p, "15", "42")
	if want := `{"url":"https://pay.example/1"}` + "\n"; rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Errorf("got %d %s, want 200 %s", rec.Code, rec.Body, want)
	}
	want := []payment.Order{{BookingID: 15, Title: "Batumi Padel, 19.12.2026 10:00–12:00", Amount: 160, Currency: "GEL", HeldUntil: *b.HeldUntil}}
	if !slices.Equal(p.orders, want) || !slices.Equal(cat.ids, []int64{42, 15}) {
		t.Errorf("ordered %+v for %v, want %+v", p.orders, cat.ids, want)
	}
	// One limit for the query and the call to Stripe together.
	if p.deadline.IsZero() || !p.deadline.Equal(cat.deadlines[0]) || p.deadline.After(time.Now().Add(paymentTimeout)) || p.deadline.Before(before) {
		t.Errorf("deadlines: Stripe %v, query %v", p.deadline, cat.deadlines[0])
	}
}

func TestPayBookingErrors(t *testing.T) {
	with := func(change func(b *store.UserBooking)) *fakeCatalog {
		b := heldBooking(t)
		change(&b)
		return &fakeCatalog{got: b}
	}
	held := func(*store.UserBooking) {}
	tests := []struct {
		name     string
		cat      *fakeCatalog
		id, user string
		code     int
		text     string
	}{
		{"no user", with(held), "15", "", 401, badUserHeader},
		{"bad id", with(held), "abc", "42", 400, "positive integer"},
		{"unknown user", &fakeCatalog{gotErr: store.ErrUnknownUser}, "15", "42", 401, "unknown user"},
		{"not found", &fakeCatalog{gotErr: store.ErrNotFound}, "15", "42", 404, "no such booking"},
		{"database", &fakeCatalog{gotErr: errors.New("secret")}, "15", "42", 500, "internal error"},
		{"confirmed", with(func(b *store.UserBooking) { b.Status = store.StatusConfirmed }), "15", "42", 409, "already confirmed"},
		{"cancelled", with(func(b *store.UserBooking) { b.Status = store.StatusCancelled }), "15", "42", 409, "no longer held"},
		{"expired", with(func(b *store.UserBooking) { b.Status = store.StatusExpired }), "15", "42", 409, "no longer held"},
		{"overdue exactly now", with(func(b *store.UserBooking) { *b.HeldUntil = myNow }), "15", "42", 409, "no longer held"},
		{"no price", with(func(b *store.UserBooking) { b.Price = nil }), "15", "42", 409, "no price"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &fakePayments{}
			rec, _ := pay(t, tt.cat, p, tt.id, tt.user)
			if rec.Code != tt.code || !strings.Contains(rec.Body.String(), tt.text) || len(p.orders) != 0 {
				t.Errorf("got %d %s and %d payment pages, want %d %q and none", rec.Code, rec.Body, len(p.orders), tt.code, tt.text)
			}
		})
	}
}

func TestPayBookingStripeDown(t *testing.T) {
	rec, logs := pay(t, &fakeCatalog{got: heldBooking(t)}, &fakePayments{err: errors.New("stripe broke")}, "15", "42")
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "broke") || !strings.Contains(logs, "stripe broke") {
		t.Errorf("got %d %s, log %s; want 502 with the reason only in the log", rec.Code, rec.Body, logs)
	}
	if rec, _ := pay(t, &fakeCatalog{got: heldBooking(t)}, nil, "15", "42"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("payments are off: got %d, want 503", rec.Code)
	}
}
