// Package closures is lesson 6 of the Go basics course: functions as values,
// closures, defer. See learn/README.md.
package closures

import "errors"

// Discounter returns a function that takes a price and returns it minus amount.
//
//	minus10 := Discounter(10)
//	minus10(100)  // 90
//
// TODO(owner) 1: replace nil with a function literal that uses amount:
// return func(price int) int { ... }
func Discounter(amount int) func(int) int {
	return func(price int) int {
		return price - amount
	}
}

// Counter returns a function that returns 1, 2, 3, ... on each call.
// Each Counter() has its own count.
//
// TODO(owner) 2: before the return, count := 0; the returned function
// does count++ and returns count.
func Counter() func() int {
	count := 0
	return func() int {
		count++
		return count
	}
}

// WithFee wraps a price function: the new function calls next and adds fee.
// It is a decorator, the same shape as our HTTP middleware.
//
//	courtPrice := func(hours int) int { return hours * 40 }
//	withFee := WithFee(5, courtPrice)
//	withFee(2)  // 85
//
// TODO(owner) 3: return func(hours int) int { ... next(hours) ... fee ... }
func WithFee(fee int, next func(int) int) func(int) int {
	return func(hours int) int { return next(hours) + fee }
}

// Process writes the steps it went through into *log.
// "end" must be written last, on every way out of the function:
//
//	fail == false: "start work end"
//	fail == true:  "start end", and an error
//
// TODO(owner) 4: add one defer line right after "start ", so that
// "end" is appended when the function returns, whichever return it is.
func Process(log *string, fail bool) error {
	*log += "start "
	defer func() {
		*log += "end"
	}()
	if fail {
		return errors.New("failed")
	}
	*log += "work "
	return nil
}
