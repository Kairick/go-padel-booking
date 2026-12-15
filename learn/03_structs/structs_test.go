package structs

import "testing"

func TestNewCourt(t *testing.T) {
	c, err := NewCourt("Court 1", 40)
	if err != nil {
		t.Fatalf("NewCourt(\"Court 1\", 40) returned error %v, want nil", err)
	}
	if c.Name != "Court 1" || c.PricePerHour != 40 || c.Indoor {
		t.Errorf("NewCourt(\"Court 1\", 40) = %+v, want {Name:Court 1 PricePerHour:40 Indoor:false}", c)
	}
}

func TestNewCourtBadPrice(t *testing.T) {
	for _, price := range []int{0, -5} {
		c, err := NewCourt("Court 1", price)
		if err == nil || err.Error() != "price must be positive" {
			t.Errorf("NewCourt(\"Court 1\", %d) error = %v, want \"price must be positive\"", price, err)
		}
		if c != (Court{}) {
			t.Errorf("NewCourt(\"Court 1\", %d) = %+v, want an empty Court{} together with the error", price, c)
		}
	}
}

func TestPrice(t *testing.T) {
	c := Court{Name: "Court 2", PricePerHour: 50}
	if got := c.Price(3); got != 150 {
		t.Errorf("Court{PricePerHour: 50}.Price(3) = %d, want 150", got)
	}
}

func TestLabel(t *testing.T) {
	indoor := Court{Name: "Court 1", Indoor: true}
	if got := indoor.Label(); got != "Court 1 (indoor)" {
		t.Errorf("Label() = %q, want \"Court 1 (indoor)\"", got)
	}
	outdoor := Court{Name: "Court 2"}
	if got := outdoor.Label(); got != "Court 2 (outdoor)" {
		t.Errorf("Label() = %q, want \"Court 2 (outdoor)\"", got)
	}
}
