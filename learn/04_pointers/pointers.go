// Package pointers is lesson 4 of the Go basics course: pointers * and &.
// See learn/README.md.
package pointers

// Court is a padel court (the same as in lesson 3, shorter).
type Court struct {
	Name         string
	PricePerHour int
}

// Rename changes the name of the court.
//
// TODO(owner): this method has the bug from the lesson 3 quiz: the test calls
// Rename, but the name does not change. Fix it by adding one character.
func (c *Court) Rename(name string) {
	c.Name = name
}

// ApplyDiscount lowers the number that price points to by amount:
//
//	p := 100
//	ApplyDiscount(&p, 10)  // now p is 90
//
// TODO(owner): one line, change the value at the address: *price = ...
func ApplyDiscount(price *int, amount int) {
	*price = *price - amount
}

// NewCourt returns a pointer to a new Court with the given name and price.
//
// TODO(owner): replace nil with &Court{...}, the same literal as in lesson 3
// with & in front.
func NewCourt(name string, price int) *Court {
	return &Court{Name: name, PricePerHour: price}
}
