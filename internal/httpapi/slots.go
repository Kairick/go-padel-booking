package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// Catalog is what the slots handler needs from the database. It is declared
// here, where it is used: *store.Store has these methods, so it satisfies the
// interface without knowing about it; tests pass a fake.
type Catalog interface {
	GetClub(ctx context.Context, id int64) (store.Club, error)
	ListCourts(ctx context.Context, clubID int64) ([]store.Court, error)
	ListBusy(ctx context.Context, clubID int64, during availability.Interval, now time.Time) (map[int64][]availability.Interval, error)
}

// dateLayout is YYYY-MM-DD. Go layouts are written as the reference time
// Mon Jan 2 15:04:05 MST 2006, not as %Y-%m-%d.
const dateLayout = "2006-01-02"

// slotsTimeout bounds the database queries of one request.
const slotsTimeout = 3 * time.Second

type slotsResponse struct {
	ClubID   int64      `json:"club_id"`
	Date     string     `json:"date"`
	Timezone string     `json:"timezone"`
	PerHour  *moneyJSON `json:"price_per_hour"` // as in GET /clubs
	Slots    []slotJSON `json:"slots"`
}

type slotJSON struct {
	Start  time.Time   `json:"start"` // RFC 3339 in the club's zone, e.g. 2026-12-18T08:00:00+04:00
	End    time.Time   `json:"end"`
	Courts []courtJSON `json:"courts"`
}

type courtJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// slots answers GET /clubs/{id}/slots?date=YYYY-MM-DD: the club's free slots
// on that day (a date in the club's time zone), each with its free courts.
// Only dates from today to today + 6 are answered, and only slots that have
// not started yet are shown. now is the clock: time.Now in main, a fixed time
// in tests (owner's choice, task 1-5c).
func slots(logger *slog.Logger, catalog Catalog, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Path and query values are strings; we check them ourselves (FastAPI would).
		clubID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || clubID <= 0 {
			writeError(w, logger, http.StatusBadRequest, "club id must be a positive integer")
			return
		}
		// Exactly one date. r.URL.Query().Get would take the first of several
		// and silently drop a malformed pair like date=%ZZ.
		query, err := url.ParseQuery(r.URL.RawQuery)
		dates := query["date"]
		if err != nil || len(dates) != 1 {
			writeError(w, logger, http.StatusBadRequest, "date must be given once, as YYYY-MM-DD")
			return
		}
		date, err := time.Parse(dateLayout, dates[0])
		if err != nil {
			writeError(w, logger, http.StatusBadRequest, "date must be a real date as YYYY-MM-DD")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), slotsTimeout)
		defer cancel()
		club, err := catalog.GetClub(ctx, clubID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, logger, http.StatusNotFound, "club not found")
			return
		}
		if err != nil {
			internalError(w, logger, "slots: get club", err)
			return
		}
		// One reading of the clock per request: the window and the filter below
		// must agree on what "now" is. "Today" needs the club's time zone, so
		// this check comes after the club is loaded.
		reqNow := now()
		if err := availability.CheckDate(club.Schedule.Location, date, reqNow); err != nil {
			writeError(w, logger, http.StatusBadRequest, err.Error())
			return
		}
		courts, err := catalog.ListCourts(ctx, clubID)
		if err != nil {
			internalError(w, logger, "slots: list courts", err)
			return
		}

		// Bookings within the working hours: every slot below lies inside them.
		// Not midnight to midnight: some zones change the clock at midnight, and
		// then that moment does not exist (Codex review of PR #40).
		hours, err := club.Schedule.OpenHours(date)
		if err != nil {
			// Bad hours on this date (e.g. a clock change): our data, not the client's request.
			internalError(w, logger, "slots: open hours", err)
			return
		}
		booked, err := catalog.ListBusy(ctx, clubID, hours, reqNow)
		if err != nil {
			internalError(w, logger, "slots: list busy time", err)
			return
		}

		busy := make([]availability.CourtBusy, len(courts))
		names := make(map[int64]string, len(courts)) // court id → name, for lookups only
		for i, c := range courts {
			busy[i] = availability.CourtBusy{CourtID: c.ID, Busy: booked[c.ID]} // no key → nil: no bookings
			names[c.ID] = c.Name
		}
		free, err := availability.FreeCourts(club.Schedule, date, busy)
		if err != nil {
			internalError(w, logger, "slots: free courts", err)
			return
		}
		free = availability.NotStarted(free, reqNow)

		// Order comes from the slices (time, then court order); the map is never ranged over.
		resp := slotsResponse{
			ClubID:   club.ID,
			Date:     date.Format(dateLayout),
			Timezone: club.Schedule.Location.String(),
			PerHour:  toMoney(club.PerHour),
			Slots:    make([]slotJSON, 0, len(free)),
		}
		for _, sc := range free {
			s := slotJSON{Start: sc.Slot.Start, End: sc.Slot.End, Courts: make([]courtJSON, 0, len(sc.CourtIDs))}
			for _, id := range sc.CourtIDs {
				s.Courts = append(s.Courts, courtJSON{ID: id, Name: names[id]})
			}
			resp.Slots = append(resp.Slots, s)
		}
		writeJSON(w, logger, http.StatusOK, resp)
	}
}

// internalError logs the real cause and gives the client only a generic 500:
// database errors can name tables, hosts or users.
func internalError(w http.ResponseWriter, logger *slog.Logger, msg string, err error) {
	logger.Error(msg, "err", err)
	writeError(w, logger, http.StatusInternalServerError, "internal error")
}
