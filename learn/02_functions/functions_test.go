package functions

import (
	"errors"
	"strconv"
	"testing"
)

func TestSplitBill(t *testing.T) {
	each, rest := SplitBill(100, 3)
	if each != 33 || rest != 1 {
		t.Errorf("SplitBill(100, 3) = %d, %d, want 33, 1", each, rest)
	}
	each, rest = SplitBill(80, 4)
	if each != 20 || rest != 0 {
		t.Errorf("SplitBill(80, 4) = %d, %d, want 20, 0", each, rest)
	}
}

func TestParseHoursOK(t *testing.T) {
	hours, err := ParseHours("2")
	if err != nil {
		t.Fatalf("ParseHours(\"2\") returned error %v, want nil", err)
	}
	if hours != 2 {
		t.Errorf("ParseHours(\"2\") = %d, want 2", hours)
	}
}

func TestParseHoursNotNumber(t *testing.T) {
	hours, err := ParseHours("abc")
	if err == nil {
		t.Fatalf("ParseHours(\"abc\") returned nil error, want the error from strconv.Atoi")
	}
	var numErr *strconv.NumError
	if !errors.As(err, &numErr) {
		t.Errorf("ParseHours(\"abc\") error = %q, want the original error from strconv.Atoi", err)
	}
	if hours != 0 {
		t.Errorf("ParseHours(\"abc\") = %d, want 0 together with the error", hours)
	}
}

func TestParseHoursOutOfRange(t *testing.T) {
	for _, s := range []string{"0", "4", "-1"} {
		hours, err := ParseHours(s)
		if err == nil {
			t.Errorf("ParseHours(%q) returned nil error, want \"hours must be 1-3\"", s)
			continue
		}
		if err.Error() != "hours must be 1-3" {
			t.Errorf("ParseHours(%q) error = %q, want \"hours must be 1-3\"", s, err.Error())
		}
		if hours != 0 {
			t.Errorf("ParseHours(%q) = %d, want 0 together with the error", s, hours)
		}
	}
}

func TestPriceFromText(t *testing.T) {
	price, err := PriceFromText("3")
	if err != nil || price != 120 {
		t.Errorf("PriceFromText(\"3\") = %d, %v, want 120, nil", price, err)
	}
	price, err = PriceFromText("5")
	if err == nil || err.Error() != "hours must be 1-3" {
		t.Errorf("PriceFromText(\"5\") error = %v, want the error from ParseHours", err)
	}
	if price != 0 {
		t.Errorf("PriceFromText(\"5\") = %d, want 0 together with the error", price)
	}
	price, err = PriceFromText("abc")
	var numErr *strconv.NumError
	if !errors.As(err, &numErr) {
		t.Errorf("PriceFromText(\"abc\") error = %v, want the original error from strconv.Atoi", err)
	}
	if price != 0 {
		t.Errorf("PriceFromText(\"abc\") = %d, want 0 together with the error", price)
	}
}
