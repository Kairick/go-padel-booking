package store

import (
	"context"
	"errors"
	"testing"
	"uuid"
)

func setPrice(t *testing.T, club int64, perHour, currency any) error {
	t.Helper()
	_, err := testStore.pool.Exec(context.Background(),
		`UPDATE clubs SET price_per_hour = $2, currency = $3 WHERE id = $1`, club, perHour, currency)
	return err
}

func storedSum(t *testing.T, booking int64) (amount int64, currency string) {
	t.Helper()
	err := testStore.pool.QueryRow(context.Background(),
		`SELECT amount, currency FROM bookings WHERE id = $1`, booking).Scan(&amount, &currency)
	if err != nil {
		t.Fatal(err)
	}
	return amount, currency
}

// The sum is price × courts × hours, and it stays when the club changes its price.
func TestBookingSum(t *testing.T) {
	club := insertClub(t, "Price", "Asia/Tbilisi", "08:00", "22:00")
	one, two, user := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2"), insertUser(t, "Anna")
	sum := func(id, want int64, wantCurrency string) {
		t.Helper()
		if amount, currency := storedSum(t, id); amount != want || currency != wantCurrency {
			t.Errorf("got %d %s, want %d %s", amount, currency, want, wantCurrency)
		}
	}
	hour := hold(t, user, club, 10, 11, at(9, 0), one)
	hours := hold(t, user, club, 11, 14, at(9, 0), one)
	courts := hold(t, user, club, 14, 16, at(9, 0), one, two)
	if err := setPrice(t, club, 55, "EUR"); err != nil {
		t.Fatal(err)
	}
	later := hold(t, user, club, 16, 18, at(9, 0), two)
	sum(hour, 40, "GEL")
	sum(hours, 120, "GEL")
	sum(courts, 160, "GEL")
	sum(later, 110, "EUR")
}

func TestClubWithoutPrice(t *testing.T) {
	club := insertClub(t, "Free", "Asia/Tbilisi", "08:00", "22:00")
	court, user := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	if err := setPrice(t, club, nil, nil); err != nil {
		t.Fatal(err)
	}
	before := countBookings(t)
	_, err := testStore.CreateBooking(context.Background(),
		NewBooking{user, uuid.New(), club, []int64{court}, at(10, 0), at(11, 0)}, at(9, 0))
	if !errors.Is(err, ErrNoPrice) {
		t.Errorf("got %v, want ErrNoPrice", err)
	}
	if after := countBookings(t); after != before {
		t.Errorf("bookings: %d before, %d after", before, after)
	}
}

func TestPriceRules(t *testing.T) {
	club := insertClub(t, "Rules", "Asia/Tbilisi", "08:00", "22:00")
	booking := insertBooking(t, club)
	for _, tt := range []struct {
		value, currency any
		want            string // the constraint after its table's name
	}{
		{0, "GEL", "positive"},
		{-40, "GEL", "positive"},
		{40, "gel", "currency_code"},
		{40, "lari", "currency_code"},
		{40, nil, "both_or_none"},
		{nil, "GEL", "both_or_none"},
		{40, "GEL", ""},
		{nil, nil, ""},
	} {
		names := map[string][2]string{
			"":              {"", ""},
			"positive":      {"clubs_price_positive", "bookings_amount_positive"},
			"currency_code": {"clubs_currency_code", "bookings_currency_code"},
			"both_or_none":  {"clubs_price_both_or_none", "bookings_amount_both_or_none"},
		}[tt.want]
		if got := violated(t, setPrice(t, club, tt.value, tt.currency)); got != names[0] {
			t.Errorf("club, %v %v: violated %q, want %q", tt.value, tt.currency, got, names[0])
		}
		_, err := testStore.pool.Exec(context.Background(),
			`UPDATE bookings SET amount = $2, currency = $3 WHERE id = $1`, booking, tt.value, tt.currency)
		if got := violated(t, err); got != names[1] {
			t.Errorf("booking, %v %v: violated %q, want %q", tt.value, tt.currency, got, names[1])
		}
	}
}
