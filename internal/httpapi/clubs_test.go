package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

func (f *fakeCatalog) ListClubs(ctx context.Context) ([]store.Club, error) {
	f.record(ctx, 0)
	return f.clubs, f.clubsErr
}

func getClubs(cat *fakeCatalog) (*httptest.ResponseRecorder, string) {
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), &fakePinger{}, cat, nil, time.Now)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/clubs", nil))
	return rec, logs.String()
}

func TestListClubs(t *testing.T) {
	tbilisi, err := time.LoadLocation("Asia/Tbilisi")
	if err != nil {
		t.Fatal(err)
	}
	schedule := availability.Schedule{Location: tbilisi}
	address := "ул. Руставели, 1"
	cat := &fakeCatalog{clubs: []store.Club{
		{ID: 5, Name: "Batumi Padel", Schedule: schedule, Address: &address, Point: &store.Point{Lat: 41.65, Lon: 41.64},
			PerHour: &store.Money{Amount: 40, Currency: "GEL"}},
		{ID: 2, Name: "Null Island", Schedule: schedule, Point: &store.Point{}}, // 0, 0 is a real point
		{ID: 3, Name: "Somewhere", Schedule: schedule},
	}}
	before := time.Now()
	rec, _ := getClubs(cat)
	after := time.Now()
	want := `{"clubs":[` +
		`{"id":5,"name":"Batumi Padel","timezone":"Asia/Tbilisi","address":"ул. Руставели, 1","location":{"lat":41.65,"lon":41.64},"price_per_hour":{"amount":40,"currency":"GEL"}},` +
		`{"id":2,"name":"Null Island","timezone":"Asia/Tbilisi","address":null,"location":{"lat":0,"lon":0},"price_per_hour":null},` +
		`{"id":3,"name":"Somewhere","timezone":"Asia/Tbilisi","address":null,"location":null,"price_per_hour":null}` +
		"]}\n"
	if rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Errorf("got %d %s\nwant 200 %s", rec.Code, rec.Body, want)
	}
	if dl := cat.deadlines[0]; dl.Before(before.Add(slotsTimeout)) || dl.After(after.Add(slotsTimeout)) {
		t.Errorf("deadline %v, want %v after the request", dl, slotsTimeout)
	}
}

func TestListClubsNone(t *testing.T) {
	rec, _ := getClubs(&fakeCatalog{})
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"clubs\":[]}\n" {
		t.Errorf("got %d %s, want 200 and an empty list, not null", rec.Code, rec.Body)
	}
}

func TestListClubsDatabaseError(t *testing.T) {
	rec, logs := getClubs(&fakeCatalog{clubsErr: errors.New("db host 10.0.0.5 is down")})
	checkError(t, rec, http.StatusInternalServerError, "internal error")
	if !strings.Contains(logs, "10.0.0.5") {
		t.Errorf("the cause is not in the log: %s", logs)
	}
}
