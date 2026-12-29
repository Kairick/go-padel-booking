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

	"github.com/Kairick/go-padel-booking/internal/store"
)

func (f *fakeCatalog) ListUserBookings(ctx context.Context, userID int64, now time.Time) ([]store.UserBooking, error) {
	f.record(ctx, userID)
	f.mineNow = now
	return f.mine, f.mineErr
}

func (f *fakeCatalog) CancelBooking(ctx context.Context, userID, id int64, startsFrom time.Time) (store.UserBooking, error) {
	f.record(ctx, userID)
	f.cancelArgs, f.cancelFrom = fmt.Sprintf("%d/%d", userID, id), startsFrom
	return f.cancelled, f.cancelErr
}

var myNow = time.Date(2026, 12, 18, 8, 30, 0, 0, time.UTC)

func getMyBookings(t *testing.T, cat *fakeCatalog, users ...string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), &fakePinger{}, cat, nil, func() time.Time { return myNow })
	r := httptest.NewRequest(http.MethodGet, "/bookings", nil)
	for _, u := range users {
		r.Header.Add("X-User-ID", u)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, r)
	// On every answer, errors included.
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", cc)
	}
	return rec, logs.String()
}

func TestMyBookings(t *testing.T) {
	tbilisi, err := time.LoadLocation("Asia/Tbilisi")
	if err != nil {
		t.Fatal(err)
	}
	prague, err := time.LoadLocation("Europe/Prague")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 19, 6, 0, 0, 0, time.UTC)
	until := time.Date(2026, 12, 18, 8, 40, 0, 0, time.UTC)
	cat := &fakeCatalog{mine: []store.UserBooking{
		{ID: 15, Status: "confirmed", ClubID: 2, ClubName: "Batumi Padel", Location: tbilisi,
			Courts: []store.Court{{ID: 7, Name: "Корт 1"}, {ID: 9, Name: "Корт 3"}}, Start: start, End: start.Add(2 * time.Hour), HeldUntil: &until,
			Price: &store.Money{Amount: 160, Currency: "GEL"}},
		{ID: 9, Status: "held", ClubID: 3, ClubName: "Praha Padel", Location: prague,
			Courts: []store.Court{{ID: 8, Name: "Kurt 2"}}, Start: start.Add(4 * time.Hour), End: start.Add(5 * time.Hour), HeldUntil: &until},
	}}
	before := time.Now()
	rec, _ := getMyBookings(t, cat, "42")
	after := time.Now()
	want := `{"bookings":[` +
		`{"id":15,"status":"confirmed","club":{"id":2,"name":"Batumi Padel","timezone":"Asia/Tbilisi"},"courts":[{"id":7,"name":"Корт 1"},{"id":9,"name":"Корт 3"}],"start":"2026-12-19T10:00:00+04:00","end":"2026-12-19T12:00:00+04:00","price":{"amount":160,"currency":"GEL"}},` +
		`{"id":9,"status":"held","club":{"id":3,"name":"Praha Padel","timezone":"Europe/Prague"},"courts":[{"id":8,"name":"Kurt 2"}],"start":"2026-12-19T11:00:00+01:00","end":"2026-12-19T12:00:00+01:00","price":null,"held_until":"2026-12-18T09:40:00+01:00"}` +
		"]}\n"
	if rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Errorf("got %d %s\nwant 200 %s", rec.Code, rec.Body, want)
	}
	if !slices.Equal(cat.ids, []int64{42}) || !cat.mineNow.Equal(myNow) {
		t.Errorf("asked about users %v at %v, want 42 at %v", cat.ids, cat.mineNow, myNow)
	}
	if dl := cat.deadlines[0]; dl.Before(before.Add(bookingTimeout)) || dl.After(after.Add(bookingTimeout)) {
		t.Errorf("deadline %v, want %v after the request", dl, bookingTimeout)
	}
}

func TestMyBookingsNone(t *testing.T) {
	rec, _ := getMyBookings(t, &fakeCatalog{}, "42")
	if rec.Code != http.StatusOK || rec.Body.String() != `{"bookings":[]}`+"\n" {
		t.Errorf("got %d %s, want 200 and an empty list", rec.Code, rec.Body)
	}
}

func TestMyBookingsRefused(t *testing.T) {
	for _, users := range [][]string{nil, {"anna"}, {"0"}, {"1", "2"}} {
		cat := &fakeCatalog{}
		rec, _ := getMyBookings(t, cat, users...)
		checkError(t, rec, 401, "X-User-ID")
		if cat.calls != 0 {
			t.Errorf("users %q: %d queries, want 0", users, cat.calls)
		}
	}
	rec, _ := getMyBookings(t, &fakeCatalog{mineErr: fmt.Errorf("list: %w", store.ErrUnknownUser)}, "42")
	checkError(t, rec, 401, "unknown user")
	rec, logs := getMyBookings(t, &fakeCatalog{mineErr: errors.New("secret detail")}, "42")
	checkError(t, rec, 500, "internal error")
	if !strings.Contains(logs, "secret detail") {
		t.Errorf("the cause is not in the log: %s", logs)
	}
}

func postCancel(cat *fakeCatalog, id string, users ...string) (*httptest.ResponseRecorder, string) {
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), &fakePinger{}, cat, nil, func() time.Time { return myNow })
	r := httptest.NewRequest(http.MethodPost, "/bookings/"+id+"/cancel", nil)
	for _, u := range users {
		r.Header.Add("X-User-ID", u)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, r)
	return rec, logs.String()
}

func TestCancelBooking(t *testing.T) {
	tbilisi, err := time.LoadLocation("Asia/Tbilisi")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 19, 6, 0, 0, 0, time.UTC)
	cat := &fakeCatalog{cancelled: store.UserBooking{ID: 15, Status: store.StatusCancelled, ClubID: 2, ClubName: "Batumi Padel",
		Location: tbilisi, Courts: []store.Court{{ID: 7, Name: "Корт 1"}, {ID: 9, Name: "Корт 3"}}, Start: start, End: start.Add(2 * time.Hour)}}
	before := time.Now()
	rec, _ := postCancel(cat, "15", "42")
	after := time.Now()
	want := `{"id":15,"status":"cancelled","club":{"id":2,"name":"Batumi Padel","timezone":"Asia/Tbilisi"},"courts":[{"id":7,"name":"Корт 1"},{"id":9,"name":"Корт 3"}],"start":"2026-12-19T10:00:00+04:00","end":"2026-12-19T12:00:00+04:00","price":null}` + "\n"
	if rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Errorf("got %d %s\nwant 200 %s", rec.Code, rec.Body, want)
	}
	for _, refund := range []string{store.RefundPending, store.RefundDone} {
		paid := &fakeCatalog{cancelled: cat.cancelled}
		paid.cancelled.Refund = refund
		if rec, _ := postCancel(paid, "15", "42"); !strings.HasSuffix(rec.Body.String(), `"price":null,"refund":"`+refund+`"}`+"\n") {
			t.Errorf("refund %s: got %s", refund, rec.Body)
		}
	}
	// Only bookings that start an hour from now or later.
	if cat.cancelArgs != "42/15" || !cat.cancelFrom.Equal(myNow.Add(time.Hour)) {
		t.Errorf("asked to cancel %s starting from %v", cat.cancelArgs, cat.cancelFrom)
	}
	if dl := cat.deadlines[0]; dl.Before(before.Add(bookingTimeout)) || dl.After(after.Add(bookingTimeout)) {
		t.Errorf("deadline %v, want %v after the request", dl, bookingTimeout)
	}
}

func TestCancelBookingRefused(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		users  []string
		err    error
		status int
		msg    string
		calls  int
	}{
		{"no user", "15", nil, nil, 401, "X-User-ID", 0},
		{"bad id", "abc", []string{"42"}, nil, 400, "booking id", 0},
		{"zero id", "0", []string{"42"}, nil, 400, "booking id", 0},
		{"too late", "15", []string{"42"}, store.ErrTooLate, 409, "at least 1 hour before", 1},
		{"unknown user", "15", []string{"42"}, store.ErrUnknownUser, 401, "unknown user", 1},
		{"no such booking", "15", []string{"42"}, store.ErrNotFound, 404, "no such booking", 1},
		{"database error", "15", []string{"42"}, errors.New("secret detail"), 500, "internal error", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cat := &fakeCatalog{}
			if tt.err != nil {
				cat.cancelErr = fmt.Errorf("cancel: %w", tt.err)
			}
			rec, logs := postCancel(cat, tt.id, tt.users...)
			checkError(t, rec, tt.status, tt.msg)
			if cat.calls != tt.calls {
				t.Errorf("%d queries, want %d", cat.calls, tt.calls)
			}
			if tt.status == 500 && !strings.Contains(logs, "secret detail") {
				t.Errorf("the cause is not in the log: %s", logs)
			}
		})
	}
}
