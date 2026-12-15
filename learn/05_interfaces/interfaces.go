// Package interfaces is lesson 5 of the Go basics course: interfaces and
// embedding. See learn/README.md.
package interfaces

// Priced is anything that can tell its price for a number of hours.
// A type satisfies Priced just by having this method; nothing else to write.
type Priced interface {
	Price(hours int) int
}

// Court is a padel court. It already has Price, so it is Priced.
type Court struct {
	Name         string
	PricePerHour int
}

// Price returns the price of the court for the given hours.
func (c Court) Price(hours int) int {
	return c.PricePerHour * hours
}

// Coach is a coach that can be booked together with a court.
type Coach struct {
	Name string
	Rate int // per hour
}

// TODO(owner) 1: write a method Price(hours int) int for Coach: c.Rate * hours.
// Then Coach is Priced too.
func (c Coach) Price(hours int) int {
	return c.Rate * hours
}

// Total returns the price of a and b together for the same hours.
// It does not know whether a and b are courts or coaches; it only calls Price.
//
// TODO(owner) 2: replace 0 with a.Price(hours) + b.Price(hours).
func Total(a, b Priced, hours int) int {
	return a.Price(hours) + b.Price(hours)
}

// MemberCourt is a Court with a member discount per booking.
//
// TODO(owner) 3: add two fields:
//
//	Court          (embedded: only the type, no field name)
//	Discount int
//
// Then write a method Price(hours int) int for MemberCourt that returns
// the price of the inner court minus the discount: m.Court.Price(hours) - m.Discount.
type MemberCourt struct {
	Court
	Discount int
}

func (m MemberCourt) Price(hours int) int {
	return m.Court.Price(hours) - m.Discount
}
