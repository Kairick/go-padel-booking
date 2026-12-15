// Package functions is lesson 2 of the Go basics course: functions,
// multiple return values, errors as values. See learn/README.md.
package functions

import (
	"errors"
	"strconv"
)

// SplitBill splits the court price between players.
// It returns two values: how much each player pays and what is left over.
// SplitBill(100, 3) returns 33 and 1.
//
// TODO(owner): return total / players, total % players
// (% is the remainder, as in Python).
func SplitBill(total int, players int) (int, int) {
	return total / players, total % players
}

// ParseHours turns text like "2" into a number of hours, 1 to 3.
// Text that is not a number: return 0 and the error from strconv.Atoi.
// A number outside 1-3: return 0 and errors.New("hours must be 1-3").
// Otherwise: return the number and nil.
//
// TODO(owner):
//  1. add an import block under "package functions" with "errors" and "strconv"
//  2. hours, err := strconv.Atoi(s)
//  3. if err != nil { return 0, err }
//  4. if hours < 1 || hours > 3 { return 0, errors.New("hours must be 1-3") }
//  5. return hours, nil
func ParseHours(s string) (int, error) {
	hours, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	if hours < 1 || hours > 3 {
		return 0, errors.New("hours must be 1-3")
	}
	return hours, nil
}

// PriceFromText returns the price for hours given as text; one hour costs 40.
// If ParseHours returns an error, return 0 and that same error.
//
// TODO(owner): call ParseHours, check err, return hours * 40 and nil.
func PriceFromText(s string) (int, error) {
	hours, err := ParseHours(s)
	if err != nil {
		return 0, err
	}
	return hours * 40, nil
}
