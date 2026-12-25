package store

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func setPlace(id int64, address, lat, lon any) error {
	_, err := testStore.pool.Exec(context.Background(),
		`UPDATE clubs SET address = $2, latitude = $3, longitude = $4 WHERE id = $1`, id, address, lat, lon)
	return err
}

// The database is shared by all tests, so only this test's clubs are compared.
func TestListClubs(t *testing.T) {
	address, lat, lon := "1 Rustaveli Ave", 41.6423, -41.6339
	b := insertClub(t, "List B", "Asia/Tbilisi", "08:00", "22:00")
	a1 := insertClub(t, "List A", "Europe/Prague", "08:00", "22:00")
	a2 := insertClub(t, "List A", "Asia/Tbilisi", "08:00", "22:00")
	// Writes a new row version: without "id" in ORDER BY a1 would come after a2.
	if err := setPlace(a1, address, lat, lon); err != nil {
		t.Fatal(err)
	}

	all, err := testStore.ListClubs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []Club
	var ids []int64
	for _, c := range all {
		if slices.Contains([]int64{a1, a2, b}, c.ID) {
			got, ids = append(got, c), append(ids, c.ID)
		}
	}
	if !slices.Equal(ids, []int64{a1, a2, b}) {
		t.Fatalf("ids %v, want %v", ids, []int64{a1, a2, b})
	}
	full, empty := got[0], got[1]
	if full.Name != "List A" || full.Schedule.Location.String() != "Europe/Prague" {
		t.Errorf("got %+v", full)
	}
	if full.Address == nil || *full.Address != address || full.Point == nil || *full.Point != (Point{Lat: lat, Lon: lon}) {
		t.Errorf("address %v, point %v; want %q, %v %v", full.Address, full.Point, address, lat, lon)
	}
	if empty.Address != nil || empty.Point != nil {
		t.Errorf("address %v, point %v; want nil, nil", empty.Address, empty.Point)
	}
}

func TestListClubsBadTimeZone(t *testing.T) {
	insertBadZoneClub(t, "Mars/Olympus")
	if list, err := testStore.ListClubs(context.Background()); err == nil {
		t.Errorf("got %d clubs, want a time zone error", len(list))
	}
}

func TestListClubsQueryError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := testStore.ListClubs(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestClubPlaceRules(t *testing.T) {
	id := insertClub(t, "Place", "Asia/Tbilisi", "08:00", "22:00")
	tests := []struct {
		name     string
		address  any
		lat, lon any
		want     string // violated constraint, "" for none
	}{
		{"nothing", nil, nil, nil, ""},
		{"address only", "1 Main St", nil, nil, ""},
		{"point only", nil, 41.6, 41.6, ""},
		{"corner", nil, 90, 180, ""},
		{"other corner", nil, -90, -180, ""},
		{"no longitude", nil, 41.6, nil, "clubs_point_both_or_none"},
		{"no latitude", nil, nil, 41.6, "clubs_point_both_or_none"},
		{"latitude too big", nil, 90.001, 0, "clubs_latitude_range"},
		{"latitude too small", nil, -90.001, 0, "clubs_latitude_range"},
		{"longitude too big", nil, 0, 180.001, "clubs_longitude_range"},
		{"longitude too small", nil, 0, -180.001, "clubs_longitude_range"},
		{"not a number", nil, "NaN", 0, "clubs_latitude_range"},
		{"blank address", " \t", nil, nil, "clubs_address_not_blank"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := setPlace(id, tt.address, tt.lat, tt.lon)
			if got := violated(t, err); got != tt.want {
				t.Errorf("violated %q, want %q", got, tt.want)
			}
		})
	}
}
