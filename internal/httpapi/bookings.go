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
	"time"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// Bookings is what the createBooking handler needs from the database.
type Bookings interface {
	GetClub(ctx context.Context, id int64) (store.Club, error)
	CreateBooking(ctx context.Context, req store.NewBooking) (int64, error)
}

// bookingTimeout bounds the database queries of one request, including the
// wait for another booking of the same court.
const bookingTimeout = 3 * time.Second

// maxBody is far more than a booking needs; without a limit a client could
// make the server read gigabytes.
const maxBody = 4 << 10 // 4 KiB

// bookingRequest is the JSON body. The fields are pointers to tell "not sent"
// (nil) from a sent zero: the json package does not report missing fields.
type bookingRequest struct {
	CourtID *int64  `json:"court_id"`
	Start   *string `json:"start"` // parsed by hand, for a clear error
	Hours   *int    `json:"hours"`
}

type bookingResponse struct {
	ID      int64     `json:"id"`
	ClubID  int64     `json:"club_id"`
	CourtID int64     `json:"court_id"`
	Start   time.Time `json:"start"` // in the club's zone, as in GET /slots
	End     time.Time `json:"end"`
}

// bookingTimeErrors are the client's mistakes among the errors of
// availability.BookingTime; any other one means a bad schedule.
var bookingTimeErrors = []error{
	availability.ErrBadHours, availability.ErrDateInPast, availability.ErrDateTooFarAway,
	availability.ErrAlreadyStarted, availability.ErrNotSlotStart, availability.ErrPastClosing,
}

// createBooking answers POST /clubs/{id}/bookings: the user from X-User-ID
// books one court for a few hours in a row.
func createBooking(logger *slog.Logger, db Bookings, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := requestUser(r)
		if !ok {
			writeError(w, logger, http.StatusUnauthorized, "X-User-ID must be given once, as a positive integer")
			return
		}
		clubID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || clubID <= 0 {
			writeError(w, logger, http.StatusBadRequest, "club id must be a positive integer")
			return
		}
		courtID, start, hours, err := readBooking(w, r)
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
		// The rules of the club: opening hours, grid, dates, length.
		slot, err := availability.BookingTime(club.Schedule, start, hours, now())
		if slices.ContainsFunc(bookingTimeErrors, func(e error) bool { return errors.Is(err, e) }) {
			writeError(w, logger, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			internalError(w, logger, "create booking: check time", err)
			return
		}

		// Whether the court is free, only the database can say.
		id, err := db.CreateBooking(ctx, store.NewBooking{
			UserID: userID, ClubID: clubID, CourtID: courtID, Start: slot.Start, End: slot.End,
		})
		switch {
		case err == nil:
			writeJSON(w, logger, http.StatusCreated, bookingResponse{
				ID: id, ClubID: clubID, CourtID: courtID, Start: slot.Start, End: slot.End,
			})
		case errors.Is(err, store.ErrTimeTaken):
			writeError(w, logger, http.StatusConflict, "this time is already taken")
		case errors.Is(err, store.ErrUnknownUser):
			writeError(w, logger, http.StatusUnauthorized, "unknown user")
		case errors.Is(err, store.ErrNotFound):
			writeError(w, logger, http.StatusNotFound, "the club has no such court")
		default:
			internalError(w, logger, "create booking", err)
		}
	}
}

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

// readBooking reads the body strictly. Its errors are written for the client.
func readBooking(w http.ResponseWriter, r *http.Request) (courtID int64, start time.Time, hours int, err error) {
	var body bookingRequest
	if err := decodeStrict(http.MaxBytesReader(w, r.Body, maxBody), &body); err != nil {
		return 0, time.Time{}, 0, err
	}
	switch {
	case body.CourtID == nil:
		err = errors.New("court_id is required")
	case body.Start == nil:
		err = errors.New("start is required")
	case body.Hours == nil:
		err = errors.New("hours is required")
	}
	if err != nil {
		return 0, time.Time{}, 0, err
	}
	start, err = time.Parse(time.RFC3339, *body.Start)
	if err != nil {
		return 0, time.Time{}, 0, errors.New("start must be a time with a zone, like 2026-12-27T10:00:00+04:00")
	}
	return *body.CourtID, start, *body.Hours, nil
}

// decodeStrict reads exactly one JSON value into dst. An error: a field that dst
// does not have, a field given twice, anything after the value. It uses json/v2:
// the first version of the package takes COURT_ID for court_id and lets the last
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
		return fmt.Errorf("field %q has a wrong type", semantic.JSONPointer.LastToken())
	}
	return errors.New("the body must be one JSON object")
}
