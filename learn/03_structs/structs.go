// Package structs is lesson 3 of the Go basics course: structs and methods.
// See learn/README.md.
package structs

import (
	"errors"
)

// Court is a padel court.
//
// TODO(owner): add three fields, one per line, name then type:
//
//	Name         string
//	PricePerHour int
//	Indoor       bool
//
// Until the fields exist, the test does not compile ("unknown field").
type Court struct {
	Name         string
	PricePerHour int
	Indoor       bool
}

// NewCourt builds a Court with the given name and price.
// A price of 0 or less: return an empty Court{} and errors.New("price must be positive").
// Otherwise: return the Court and nil. Indoor is not passed in, so it stays false.
//
// TODO(owner): replace the return below; build the court with
// Court{Name: name, PricePerHour: price}. You will need import "errors".
func NewCourt(name string, price int) (Court, error) {
	if price <= 0 {
		return Court{}, errors.New("price must be positive")
	}
	return Court{Name: name, PricePerHour: price}, nil
}

// TODO(owner): write two methods below, on a value receiver (c Court):
//
//  1. Price(hours int) int — c.PricePerHour * hours.
//  2. Label() string — "Court 1 (indoor)" if c.Indoor, else "Court 1 (outdoor)",
//     where "Court 1" is c.Name. Strings are joined with +, as in Python.
//
// Until both exist, the test does not compile ("has no field or method").
func (c Court) Price(hours int) int {
	return c.PricePerHour * hours
}

func (c Court) Label() string {
	if c.Indoor {
		return c.Name + " (indoor)"
	}
	return c.Name + " (outdoor)"
}
