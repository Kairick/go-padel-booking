package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/Kairick/go-padel-booking/internal/store"
)

// Clubs is what the list of clubs needs from the database.
type Clubs interface {
	ListClubs(ctx context.Context) ([]store.Club, error)
}

type clubsResponse struct {
	Clubs []listedClubJSON `json:"clubs"`
}

type listedClubJSON struct {
	ID       int64      `json:"id"`
	Name     string     `json:"name"`
	Timezone string     `json:"timezone"`
	Address  *string    `json:"address"`        // nil → null
	Location *pointJSON `json:"location"`       // nil → null
	PerHour  *moneyJSON `json:"price_per_hour"` // of one court; null: takes no bookings yet
}

// pointJSON is enough for the client to make a map link.
type pointJSON struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// listClubs answers GET /clubs: all clubs by name. It is the same for everybody,
// so there is no X-User-ID; there are few clubs, so there are no pages.
func listClubs(logger *slog.Logger, db Clubs) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), slotsTimeout)
		defer cancel()
		list, err := db.ListClubs(ctx)
		if err != nil {
			internalError(w, logger, "list clubs", err)
			return
		}
		resp := clubsResponse{Clubs: make([]listedClubJSON, 0, len(list))}
		for _, c := range list {
			item := listedClubJSON{ID: c.ID, Name: c.Name, Timezone: c.Schedule.Location.String(), Address: c.Address, PerHour: toMoney(c.PerHour)}
			if c.Point != nil {
				item.Location = &pointJSON{Lat: c.Point.Lat, Lon: c.Point.Lon}
			}
			resp.Clubs = append(resp.Clubs, item)
		}
		writeJSON(w, logger, http.StatusOK, resp)
	}
}
