package variables

import (
	"math"
	"testing"
)

func TestPrice(t *testing.T) {
	if got := Price(1); got != 40 {
		t.Errorf("Price(1) = %d, want 40", got)
	}
	if got := Price(3); got != 120 {
		t.Errorf("Price(3) = %d, want 120", got)
	}
}

func TestPriceForMember(t *testing.T) {
	if got := PriceForMember(2, false); got != 80 {
		t.Errorf("PriceForMember(2, false) = %d, want 80", got)
	}
	if got := PriceForMember(2, true); got != 70 {
		t.Errorf("PriceForMember(2, true) = %d, want 70 (did the -10 reach the outer price?)", got)
	}
}

func TestAveragePerHour(t *testing.T) {
	if got := AveragePerHour(90, 2); got != 45 {
		t.Errorf("AveragePerHour(90, 2) = %v, want 45", got)
	}
	if got := AveragePerHour(100, 3); math.Abs(got-33.333333) > 0.001 {
		t.Errorf("AveragePerHour(100, 3) = %v, want 33.33...", got)
	}
}
