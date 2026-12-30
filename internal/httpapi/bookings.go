package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// Bookings is what the createBooking handler needs from the database.
type Bookings interface {
	GetClub(ctx context.Context, id int64) (store.Club, error)
	CreateBooking(ctx context.Context, req store.NewBooking, now time.Time) (store.Booking, error)
	BookingByKey(ctx context.Context, userID int64, key uuid.UUID, now time.Time) (store.Booking, error)
}

// bookingTimeout bounds the database queries of one request, including the
// wait for other bookings of the same courts.
const bookingTimeout = 3 * time.Second

// maxBody is far more than a booking needs; without a limit a client could
// make the server read gigabytes.
const maxBody = 4 << 10 // 4 KiB

// bookingRequest is the JSON body. The fields are pointers to tell "not sent"
// (nil) from a sent zero: the json package does not report missing fields.
// A slice needs no pointer: not sent is nil, a sent [] is empty but not nil.
type bookingRequest struct {
	CourtIDs []int64 `json:"court_ids"`
	Start    *string `json:"start"` // parsed by hand, for a clear error
	Hours    *int    `json:"hours"`
}

type bookingResponse struct {
	ID       int64     `json:"id"`
	Status   string    `json:"status"` // a late repeat may get a booking cancelled since
	ClubID   int64     `json:"club_id"`
	CourtIDs []int64   `json:"court_ids"` // by id, not in the order of the request
	Start    time.Time `json:"start"`     // in the club's zone, as in GET /slots
	End      time.Time `json:"end"`
	// Of the whole booking, fixed when it was made. null: booked before prices existed.
	Price *moneyJSON `json:"price"`
	// Pay before this moment. Only for a held booking, otherwise there is no such field.
	HeldUntil *time.Time `json:"held_until,omitempty"`
}

// toBooking makes the answer to POST and to its repeat; zone is the club's.
func toBooking(b store.Booking, zone *time.Location) bookingResponse {
	return bookingResponse{
		ID: b.ID, Status: b.Status, ClubID: b.ClubID, CourtIDs: b.CourtIDs, Start: b.Start.In(zone), End: b.End.In(zone),
		Price: toMoney(b.Price), HeldUntil: heldUntil(b.Status, b.HeldUntil, zone),
	}
}

// moneyJSON keeps the number and its currency together.
type moneyJSON struct {
	Amount   int64  `json:"amount"` // whole units: 40 is 40 GEL
	Currency string `json:"currency"`
}

func toMoney(m *store.Money) *moneyJSON {
	if m == nil {
		return nil
	}
	return &moneyJSON{Amount: m.Amount, Currency: m.Currency}
}

// heldUntil is the end of the hold as the client sees it: in the club's zone and in
// whole seconds. nil if the booking is not held.
func heldUntil(status string, until *time.Time, zone *time.Location) *time.Time {
	if status != store.StatusHeld || until == nil {
		return nil
	}
	t := until.In(zone).Truncate(time.Second)
	return &t
}

// bookingTimeErrors are the client's mistakes among the errors of
// availability.BookingTime and WaitingTime; any other one means a bad schedule.
var bookingTimeErrors = []error{
	availability.ErrBadHours, availability.ErrDateInPast, availability.ErrDateTooFarAway,
	availability.ErrAlreadyStarted, availability.ErrNotSlotStart, availability.ErrPastClosing,
	availability.ErrTooLateToWait, // only of WaitingTime
}

// createBooking answers POST /clubs/{id}/bookings: the user from X-User-ID
// books one or more courts for a few hours in a row, all of them or none. A
// repeat of a request (the same Idempotency-Key) books nothing and gets the first
// booking again.
func createBooking(logger *slog.Logger, db Bookings, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := requestUser(r)
		if !ok {
			writeError(w, logger, http.StatusUnauthorized, badUserHeader)
			return
		}
		key, ok := idempotencyKey(r)
		if !ok {
			writeError(w, logger, http.StatusBadRequest, "Idempotency-Key must be given once, as a UUID")
			return
		}
		clubID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || clubID <= 0 {
			writeError(w, logger, http.StatusBadRequest, "club id must be a positive integer")
			return
		}
		courtIDs, start, hours, err := readBooking(w, r)
		if err != nil {
			writeError(w, logger, http.StatusBadRequest, err.Error())
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), bookingTimeout)
		defer cancel()
		club, err := db.GetClub(ctx, clubID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, logger, http.StatusNotFound, "club not found")
			return
		}
		if err != nil {
			internalError(w, logger, "create booking: get club", err)
			return
		}

		// answerRepeat answers with the booking already made with this key.
		answerRepeat := func(b store.Booking) {
			madeHours := int(b.End.Sub(b.Start) / time.Hour) // always whole hours, the database checks it
			// Both lists are sorted by id: the order the client wrote them in does not matter.
			if b.ClubID != clubID || !slices.Equal(b.CourtIDs, courtIDs) || !b.Start.Equal(start) || madeHours != hours {
				writeError(w, logger, http.StatusBadRequest, "this Idempotency-Key was used for another booking")
				return
			}
			writeJSON(w, logger, http.StatusCreated, toBooking(b, club.Schedule.Location))
		}
		reqNow := now() // one reading of the clock for all the checks and the hold
		// Before the rules below: a repeat sent a minute after the start of the
		// booking must get the booking, not "already started".
		made, err := db.BookingByKey(ctx, userID, key, reqNow)
		if err == nil {
			answerRepeat(made)
			return
		}
		if !errors.Is(err, store.ErrNotFound) {
			internalError(w, logger, "create booking: look up the key", err)
			return
		}

		// The rules of the club: opening hours, grid, dates, length.
		slot, err := availability.BookingTime(club.Schedule, start, hours, reqNow)
		if slices.ContainsFunc(bookingTimeErrors, func(e error) bool { return errors.Is(err, e) }) {
			writeError(w, logger, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			internalError(w, logger, "create booking: check time", err)
			return
		}

		// Whether the courts are free, only the database can say.
		booked, err := db.CreateBooking(ctx, store.NewBooking{
			UserID: userID, Key: key, ClubID: clubID, CourtIDs: courtIDs, Start: slot.Start, End: slot.End,
		}, reqNow)
		switch {
		case err == nil:
			writeJSON(w, logger, http.StatusCreated, toBooking(booked, club.Schedule.Location))
		case errors.Is(err, store.ErrKeyUsed):
			// The same request came in parallel and was stored after our look-up.
			made, err := db.BookingByKey(ctx, userID, key, reqNow)
			if err != nil {
				internalError(w, logger, "create booking: look up the used key", err)
				return
			}
			answerRepeat(made)
		case errors.Is(err, store.ErrTimeTaken):
			writeError(w, logger, http.StatusConflict, "this time is already taken on at least one of the courts")
		case errors.Is(err, store.ErrNoPrice):
			writeError(w, logger, http.StatusConflict, "the club does not take bookings yet: it has no price")
		case errors.Is(err, store.ErrUnknownUser):
			writeError(w, logger, http.StatusUnauthorized, "unknown user")
		case errors.Is(err, store.ErrNotFound):
			writeError(w, logger, http.StatusNotFound, "the club has no such court")
		default:
			internalError(w, logger, "create booking", err)
		}
	}
}

const badUserHeader = "X-User-ID must be given once, as a positive integer"

// requestUser says who sends the request. The header is taken on trust: anyone
// can name any user. The Bearer token (issue #42) will replace this function.
func requestUser(r *http.Request) (int64, bool) {
	values := r.Header.Values("X-User-ID")
	if len(values) != 1 {
		return 0, false
	}
	id, err := strconv.ParseInt(values[0], 10, 64)
	return id, err == nil && id > 0
}

// idempotencyKey reads the key the client made for this booking. The all-zero
// UUID is refused: it is what a client sends when it forgot to make one.
func idempotencyKey(r *http.Request) (uuid.UUID, bool) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) != 1 {
		return uuid.UUID{}, false
	}
	key, err := uuid.Parse(values[0])
	return key, err == nil && key != uuid.Nil()
}

// readBooking reads the body strictly and sorts the courts by id. Its errors are
// written for the client.
func readBooking(w http.ResponseWriter, r *http.Request) (courtIDs []int64, start time.Time, hours int, err error) {
	var body bookingRequest
	if err := decodeStrict(http.MaxBytesReader(w, r.Body, maxBody), &body); err != nil {
		return nil, time.Time{}, 0, err
	}
	switch {
	case body.CourtIDs == nil:
		err = errors.New("court_ids is required")
	case body.Start == nil:
		err = errors.New("start is required")
	case body.Hours == nil:
		err = errors.New("hours is required")
	}
	if err != nil {
		return nil, time.Time{}, 0, err
	}
	slices.Sort(body.CourtIDs)
	// After sorting equal ids are neighbours, and Compact drops them (from a copy).
	if n := len(body.CourtIDs); n == 0 || len(slices.Compact(slices.Clone(body.CourtIDs))) != n {
		return nil, time.Time{}, 0, errors.New("court_ids must have at least one court, each of them once")
	}
	// The smallest one is first. Also catches [7, null]: a null in the list is read as 0.
	if body.CourtIDs[0] <= 0 {
		return nil, time.Time{}, 0, errors.New("court_ids must be positive integers")
	}
	start, err = parseStart(*body.Start)
	if err != nil {
		return nil, time.Time{}, 0, err
	}
	return body.CourtIDs, start, *body.Hours, nil
}

func parseStart(s string) (time.Time, error) {
	start, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, errors.New("start must be a time with a zone, like 2026-12-27T10:00:00+04:00")
	}
	return start, nil
}

// decodeStrict reads exactly one JSON value into dst. An error: a field that dst
// does not have, a field given twice, anything after the value. It uses json/v2:
// the first version of the package takes HOURS for hours and lets the last
// of two win. Go's own error texts name Go types, so they are replaced.
func decodeStrict(body io.Reader, dst any) error {
	err := json.UnmarshalRead(body, dst, json.RejectUnknownMembers(true))
	if err == nil {
		return nil
	}
	var tooBig *http.MaxBytesError
	var syntax *jsontext.SyntacticError // not valid JSON
	var semantic *json.SemanticError    // valid JSON that does not fit dst
	switch {
	case errors.As(err, &tooBig):
		return errors.New("the body is too large")
	case errors.Is(err, jsontext.ErrDuplicateName) && errors.As(err, &syntax):
		return fmt.Errorf("field %q is given twice", syntax.JSONPointer.LastToken())
	case errors.Is(err, json.ErrUnknownName) && errors.As(err, &semantic):
		return fmt.Errorf("unknown field %q", semantic.JSONPointer.LastToken())
	case errors.As(err, &semantic) && semantic.JSONPointer != "": // "" is the whole body
		// "/court_ids/0" is the first court of the list: name the field, not the "0".
		field, _, _ := strings.Cut(strings.TrimPrefix(string(semantic.JSONPointer), "/"), "/")
		return fmt.Errorf("field %q has a wrong type", field)
	}
	return errors.New("the body must be one JSON object")
}
