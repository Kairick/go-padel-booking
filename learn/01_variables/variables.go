// Package variables is lesson 1 of the Go basics course: variables, types,
// := versus =, zero values. See learn/README.md.
package variables

// Price returns the price of booking a court for the given number of hours.
// One hour costs 40.
//
// TODO(owner): declare a variable pricePerHour with := and return pricePerHour * hours.
func Price(hours int) int {
	pricePerHour := 40
	return pricePerHour * hours
}

// PriceForMember returns the price for the given hours. Members get 10 off.
//
// TODO(owner):
//  1. price := Price(hours)
//  2. if isMember { ... } — subtract 10 from price inside the braces.
//     Think: := or = inside the if?
//  3. return price
func PriceForMember(hours int, isMember bool) int {
	price := Price(hours)
	if isMember {
		price = price - 10
	}
	return price
}

// AveragePerHour returns total divided by hours, with the fractional part:
// AveragePerHour(90, 2) is 45.0, AveragePerHour(100, 3) is 33.33...
//
// TODO(owner): total and hours are int, the result is float64.
// Go does not convert types on its own: convert each with float64(x).
func AveragePerHour(total int, hours int) float64 {
	return float64(total) / float64(hours)
}
