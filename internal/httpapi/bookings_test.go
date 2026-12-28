package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

func (f *fakeCatalog) CreateBooking(ctx context.Context, req store.NewBooking, now time.Time) (store.Booking, error) {
	f.record(ctx, req.ClubID)
	f.bookedNow = now
	f.booked = append(f.booked, req)
	if f.raced != nil {
		f.made = f.raced
		return store.Booking{}, fmt.Errorf("create booking: %w", store.ErrKeyUsed)
	}
	if f.bookErr != nil {
		return store.Booking{}, fmt.Errorf("create booking: %w", f.bookErr) // wrapped, as the store does
	}
	until := now.Add(10 * time.Minute) // not the real 15: the handler must take it from here
	return store.Booking{
		ID: 15, Status: store.StatusHeld, ClubID: req.ClubID, CourtIDs: req.CourtIDs, Start: req.Start, End: req.End,
		HeldUntil: &until, Price: &store.Money{Amount: 160, Currency: "GEL"},
	}, nil
}

func (f *fakeCatalog) BookingByKey(ctx context.Context, userID int64, key uuid.UUID, now time.Time) (store.Booking, error) {
	f.record(ctx, 1)
	f.keyNow = now
	f.keys = append(f.keys, fmt.Sprintf("%d/%s", userID, key))
	if f.keyErr != nil {
		return store.Booking{}, f.keyErr
	}
	if f.made == nil {
		return store.Booking{}, fmt.Errorf("booking by key: %w", store.ErrNotFound)
	}
	return *f.made, nil
}

const testKey = "6f1c2a9e-3b0d-4c55-9a51-0d7f3f1f2b10"

// goodBooking names the courts out of order: they are sorted on the way in.
const goodBooking = `{"court_ids":[9,7],"start":"2026-12-18T09:00:00+04:00","hours":2}`

// postBooking sends a booking with testKey to club 1, open 08:00–12:00 in Batumi, at 08:30 on 2026-12-18.
func postBooking(t *testing.T, cat *fakeCatalog, path, body string, users ...string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	return postBookingAt(t, 8, 30, cat, path, body, []string{testKey}, users...)
}

func postBookingAt(t *testing.T, hour, minute int, cat *fakeCatalog, path, body string, keys []string, users ...string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	tbilisi, err := time.LoadLocation("Asia/Tbilisi")
	if err != nil {
		t.Fatal(err)
	}
	if cat.club.ID == 0 {
		cat.club = store.Club{ID: 1, Schedule: availability.Schedule{Location: tbilisi, Open: 8 * time.Hour, Close: 12 * time.Hour}}
	}
	clock := func() time.Time { return time.Date(2026, 12, 18, hour, minute, 0, 0, tbilisi) }
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), &fakePinger{}, cat, nil, clock)
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	for _, k := range keys {
		r.Header.Add("Idempotency-Key", k)
	}
	for _, u := range users {
		r.Header.Add("X-User-ID", u)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, r)
	return rec, logs.String()
}

func TestCreateBooking(t *testing.T) {
	// The same moment written in UTC: the answer is on the club's clock anyway.
	for _, body := range []string{goodBooking, strings.Replace(goodBooking, "09:00:00+04:00", "05:00:00Z", 1)} {
		cat := &fakeCatalog{}
		before := time.Now()
		rec, _ := postBooking(t, cat, "/clubs/1/bookings", body, "42")
		after := time.Now()
		want := `{"id":15,"status":"held","club_id":1,"court_ids":[7,9],"start":"2026-12-18T09:00:00+04:00","end":"2026-12-18T11:00:00+04:00","price":{"amount":160,"currency":"GEL"},"held_until":"2026-12-18T08:40:00+04:00"}` + "\n"
		if rec.Code != http.StatusCreated || rec.Body.String() != want {
			t.Fatalf("got %d %s, want 201 %s", rec.Code, rec.Body, want)
		}
		if len(cat.booked) != 1 {
			t.Fatalf("%d bookings, want 1", len(cat.booked))
		}
		b := cat.booked[0]
		if b.UserID != 42 || b.Key != uuid.MustParse(testKey) || b.ClubID != 1 || !slices.Equal(b.CourtIDs, []int64{7, 9}) ||
			b.Start.UTC().Hour() != 5 || b.End.Sub(b.Start) != 2*time.Hour {
			t.Errorf("booked %+v", b)
		}
		if want := time.Date(2026, 12, 18, 4, 30, 0, 0, time.UTC); !cat.bookedNow.Equal(want) {
			t.Errorf("held from %v, want the clock of the request, %v", cat.bookedNow, want)
		}
		for i, dl := range cat.deadlines {
			if dl.Before(before.Add(bookingTimeout)) || dl.After(after.Add(bookingTimeout)) {
				t.Errorf("query %d: deadline %v, want %v after the request", i, dl, bookingTimeout)
			}
		}
	}
}

func TestCreateBookingRefused(t *testing.T) {
	with := func(old, repl string) string { return strings.Replace(goodBooking, old, repl, 1) }
	const path = "/clubs/1/bookings"
	tests := []struct {
		name, path, body string
		users            []string
		status           int
		msg              string // part of the error
		calls            int    // queries made before the refusal
	}{
		{"no user", path, goodBooking, nil, 401, "X-User-ID", 0},
		{"user is not a number", path, goodBooking, []string{"anna"}, 401, "X-User-ID", 0},
		{"user is zero", path, goodBooking, []string{"0"}, 401, "X-User-ID", 0},
		{"two users", path, goodBooking, []string{"1", "2"}, 401, "X-User-ID", 0},
		{"bad club id", "/clubs/abc/bookings", goodBooking, []string{"1"}, 400, "club id", 0},

		{"empty body", path, "", []string{"1"}, 400, "one JSON object", 0},
		{"not JSON", path, "hours=2", []string{"1"}, 400, "one JSON object", 0},
		{"a list", path, "[]", []string{"1"}, 400, "one JSON object", 0},
		{"null", path, "null", []string{"1"}, 400, "court_ids is required", 0},
		{"two objects", path, goodBooking + goodBooking, []string{"1"}, 400, "one JSON object", 0},
		{"no court", path, with(`"court_ids":[9,7],`, ""), []string{"1"}, 400, "court_ids is required", 0},
		{"courts are null", path, with("[9,7]", "null"), []string{"1"}, 400, "court_ids is required", 0},
		{"empty list of courts", path, with("[9,7]", "[]"), []string{"1"}, 400, "at least one court", 0},
		{"a court twice", path, with("[9,7]", "[7,9,7]"), []string{"1"}, 400, "each of them once", 0},
		{"null in the list", path, with("[9,7]", "[7,null]"), []string{"1"}, 400, "positive integers", 0},
		{"negative court", path, with("[9,7]", "[7,-1]"), []string{"1"}, 400, "positive integers", 0},
		{"courts are not a list", path, with("[9,7]", "7"), []string{"1"}, 400, `field "court_ids" has a wrong type`, 0},
		{"a court as text", path, with("[9,7]", `[7,"9"]`), []string{"1"}, 400, `field "court_ids" has a wrong type`, 0},
		{"no start", path, `{"court_ids":[7],"hours":2}`, []string{"1"}, 400, "start is required", 0},
		{"no hours", path, with(`,"hours":2`, ""), []string{"1"}, 400, "hours is required", 0},
		{"typo in a field", path, with("hours", "hour"), []string{"1"}, 400, `unknown field "hour"`, 0},
		{"hours as text", path, with(`:2}`, `:"2"}`), []string{"1"}, 400, `field "hours" has a wrong type`, 0},
		{"hours not whole", path, with(":2}", ":1.5}"), []string{"1"}, 400, `field "hours" has a wrong type`, 0},
		{"name in capitals", path, with("court_ids", "COURT_IDS"), []string{"1"}, 400, `unknown field "COURT_IDS"`, 0},
		{"second name in capitals", path, with(`,"hours"`, `,"COURT_IDS":[8],"hours"`), []string{"1"}, 400, `unknown field "COURT_IDS"`, 0},
		{"field twice", path, with(`,"hours"`, `,"court_ids":[8],"hours"`), []string{"1"}, 400, `"court_ids" is given twice`, 0},
		{"start without a zone", path, with("+04:00", ""), []string{"1"}, 400, "start must be a time with a zone", 0},
		{"huge body", path, strings.Repeat(" ", maxBody) + goodBooking, []string{"1"}, 400, "too large", 0},
		{"huge tail", path, goodBooking + strings.Repeat(" ", maxBody), []string{"1"}, 400, "too large", 0},

		{"no such club", "/clubs/2/bookings", goodBooking, []string{"1"}, 404, "club not found", 1},
		{"zero hours", path, with(":2}", ":0}"), []string{"1"}, 400, availability.ErrBadHours.Error(), 2},
		{"yesterday", path, with("12-18", "12-17"), []string{"1"}, 400, availability.ErrDateInPast.Error(), 2},
		{"a week ahead", path, with("12-18", "12-25"), []string{"1"}, 400, availability.ErrDateTooFarAway.Error(), 2},
		{"already started", path, with("T09", "T08"), []string{"1"}, 400, availability.ErrAlreadyStarted.Error(), 2},
		{"off the grid", path, with("09:00:00", "09:30:00"), []string{"1"}, 400, availability.ErrNotSlotStart.Error(), 2},
		{"past closing", path, with("T09", "T11"), []string{"1"}, 400, availability.ErrPastClosing.Error(), 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cat := &fakeCatalog{}
			rec, _ := postBooking(t, cat, tt.path, tt.body, tt.users...)
			checkError(t, rec, tt.status, tt.msg)
			if cat.calls != tt.calls || len(cat.booked) != 0 {
				t.Errorf("%d queries, %d bookings; want %d and 0", cat.calls, len(cat.booked), tt.calls)
			}
		})
	}
}

func TestCreateBookingKeyRequired(t *testing.T) {
	for _, keys := range [][]string{
		nil, {""}, {"abc"}, {"00000000-0000-0000-0000-000000000000"}, {testKey, testKey},
	} {
		cat := &fakeCatalog{}
		rec, _ := postBookingAt(t, 8, 30, cat, "/clubs/1/bookings", goodBooking, keys, "1")
		checkError(t, rec, 400, "Idempotency-Key must be given once")
		if cat.calls != 0 {
			t.Errorf("keys %q: %d queries, want 0", keys, cat.calls)
		}
	}
}

// A repeat gets the first booking and books nothing, also when the time has
// started since, or when both requests came in parallel.
func TestCreateBookingRepeat(t *testing.T) {
	start := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC) // 09:00 in Batumi; the database may give any zone
	made := store.Booking{ID: 3, Status: store.StatusConfirmed, ClubID: 1, CourtIDs: []int64{7, 9}, Start: start, End: start.Add(2 * time.Hour),
		Price: &store.Money{Amount: 120, Currency: "GEL"}}
	change := func(f func(b *store.Booking)) *store.Booking { b := made; f(&b); return &b }
	const same = `{"id":3,"status":"confirmed","club_id":1,"court_ids":[7,9],"start":"2026-12-18T09:00:00+04:00","end":"2026-12-18T11:00:00+04:00","price":{"amount":120,"currency":"GEL"}}` + "\n"
	tests := []struct {
		name   string
		cat    *fakeCatalog
		hour   int // now
		same   bool
		booked int // calls of CreateBooking
	}{
		{"repeat", &fakeCatalog{made: &made}, 8, true, 0},
		{"repeat after the start", &fakeCatalog{made: &made}, 10, true, 0},
		{"parallel repeat", &fakeCatalog{raced: &made}, 8, true, 1},
		{"other club", &fakeCatalog{made: change(func(b *store.Booking) { b.ClubID = 2 })}, 8, false, 0},
		{"other court", &fakeCatalog{made: change(func(b *store.Booking) { b.CourtIDs = []int64{7, 8} })}, 8, false, 0},
		{"fewer courts", &fakeCatalog{made: change(func(b *store.Booking) { b.CourtIDs = []int64{7} })}, 8, false, 0},
		{"other start", &fakeCatalog{made: change(func(b *store.Booking) {
			b.Start, b.End = b.Start.Add(time.Hour), b.End.Add(time.Hour)
		})}, 8, false, 0},
		{"other length", &fakeCatalog{made: change(func(b *store.Booking) { b.End = b.End.Add(time.Hour) })}, 8, false, 0},
		{"parallel, other court", &fakeCatalog{raced: change(func(b *store.Booking) { b.CourtIDs = []int64{7, 8} })}, 8, false, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, _ := postBookingAt(t, tt.hour, 30, tt.cat, "/clubs/1/bookings", goodBooking, []string{testKey}, "42")
			if !tt.same {
				checkError(t, rec, 400, "used for another booking")
			} else if rec.Code != http.StatusCreated || rec.Body.String() != same {
				t.Errorf("got %d %s, want 201 %s", rec.Code, rec.Body, same)
			}
			if len(tt.cat.booked) != tt.booked {
				t.Errorf("CreateBooking called %d times, want %d", len(tt.cat.booked), tt.booked)
			}
			if now := tt.cat.keyNow.UTC(); now.Hour() != tt.hour-4 || now.Minute() != 30 {
				t.Errorf("looked up at %v, want the clock of the request", now)
			}
			for _, k := range tt.cat.keys {
				if k != "42/"+testKey {
					t.Errorf("looked up %s", k)
				}
			}
		})
	}
}

// A repeat gets held_until too, in the club's zone and whole seconds, but only while
// the booking is held: the database keeps it for the other statuses as well.
func TestCreateBookingRepeatHeldUntil(t *testing.T) {
	start := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)
	until := time.Date(2026, 12, 18, 4, 40, 7, 999_999_000, time.UTC)
	for status, want := range map[string]string{
		store.StatusHeld:      `,"held_until":"2026-12-18T08:40:07+04:00"}`,
		store.StatusConfirmed: `"end":"2026-12-18T11:00:00+04:00","price":null}`,
		store.StatusExpired:   `"end":"2026-12-18T11:00:00+04:00","price":null}`,
	} {
		cat := &fakeCatalog{made: &store.Booking{
			ID: 3, Status: status, ClubID: 1, CourtIDs: []int64{7, 9}, Start: start, End: start.Add(2 * time.Hour), HeldUntil: &until,
		}}
		rec, _ := postBooking(t, cat, "/clubs/1/bookings", goodBooking, "42")
		if rec.Code != http.StatusCreated || !strings.HasSuffix(rec.Body.String(), want+"\n") {
			t.Errorf("%s: got %d %s, want 201 and %s at the end", status, rec.Code, rec.Body, want)
		}
	}
}

// What the database answers, and what the client sees.
func TestCreateBookingDatabaseErrors(t *testing.T) {
	secret := errors.New("secret detail")
	badHours := store.Club{ID: 1, Schedule: availability.Schedule{Location: time.UTC, Open: 9 * time.Hour, Close: 8 * time.Hour}}
	tests := []struct {
		name   string
		cat    *fakeCatalog
		status int
		msg    string
		log    string // the cause of a 500, only in the log
	}{
		{"time taken", &fakeCatalog{bookErr: store.ErrTimeTaken}, 409, "already taken", ""},
		{"no price", &fakeCatalog{bookErr: store.ErrNoPrice}, 409, "it has no price", ""},
		{"unknown user", &fakeCatalog{bookErr: store.ErrUnknownUser}, 401, "unknown user", ""},
		{"no such court", &fakeCatalog{bookErr: store.ErrNotFound}, 404, "no such court", ""},
		{"booking fails", &fakeCatalog{bookErr: secret}, 500, "internal error", "secret detail"},
		{"look-up by key fails", &fakeCatalog{keyErr: secret}, 500, "internal error", "secret detail"},
		{"club fails", &fakeCatalog{clubErr: secret}, 500, "internal error", "secret detail"},
		{"bad schedule", &fakeCatalog{club: badHours}, 500, "internal error", "check time"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, logs := postBooking(t, tt.cat, "/clubs/1/bookings", goodBooking, "1")
			checkError(t, rec, tt.status, tt.msg)
			if logged := strings.Contains(logs, "level=ERROR"); logged != (tt.status == 500) {
				t.Errorf("error logged: %v; logs: %s", logged, logs)
			}
			if !strings.Contains(logs, tt.log) {
				t.Errorf("no %q in the log: %s", tt.log, logs)
			}
		})
	}
}

func checkError(t *testing.T, rec *httptest.ResponseRecorder, status int, msg string) {
	t.Helper()
	var body struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	if rec.Code != status || !strings.Contains(body.Error, msg) || strings.Contains(body.Error, "secret") {
		t.Errorf("got %d %q, want %d with %q", rec.Code, body.Error, status, msg)
	}
}

// A late repeat of the request for a booking cancelled since says so.
func TestCreateBookingRepeatOfCancelled(t *testing.T) {
	start := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)
	cat := &fakeCatalog{made: &store.Booking{
		ID: 3, Status: store.StatusCancelled, ClubID: 1, CourtIDs: []int64{7, 9}, Start: start, End: start.Add(2 * time.Hour),
	}}
	rec, _ := postBooking(t, cat, "/clubs/1/bookings", goodBooking, "42")
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"status":"cancelled"`) || len(cat.booked) != 0 {
		t.Errorf("got %d %s, %d bookings", rec.Code, rec.Body, len(cat.booked))
	}
}
