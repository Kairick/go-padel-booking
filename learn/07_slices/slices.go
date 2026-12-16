// Package slices7 is lesson 7 of the Go basics course: slices and loops.
// See learn/README.md. Added before stage 1 task 1-1 (free slots).
package slices7

// Total returns the sum of all prices.
//
//	Total([]int{40, 40, 60})  // 140
//	Total(nil)                // 0
//
// TODO(owner) 1: a variable sum, a loop for _, p := range prices { ... }, return sum.
func Total(prices []int) int {
	sum := 0
	for _, p := range prices {
		sum = sum + p
	}
	return sum
}

// HourStarts returns the start hours of one-hour slots from open (included)
// to close (excluded).
//
//	HourStarts(8, 11)   // [8 9 10]
//	HourStarts(10, 10)  // []  (empty)
//
// TODO(owner) 2: var starts []int, a loop for h := open; h < close; h++ { ... },
// inside it starts = append(starts, h). Return starts.
func HourStarts(open, close int) []int {
	var starts []int
	for h := open; h < close; h++ {
		starts = append(starts, h)
	}
	return starts
}

// FreeHours returns the hours from starts that are not in busy, in the same order.
//
//	FreeHours([]int{8, 9, 10, 11}, []int{9, 11})  // [8 10]
//
// TODO(owner) 3: a loop over starts; inside it a second loop over busy that
// sets a bool flag when it finds the same hour; after the inner loop, append
// the hour only if the flag is false.
func FreeHours(starts, busy []int) []int {
	var available []int
	for _, s := range starts {
		flag := false
		for _, b := range busy {
			if s == b {
				flag = true
			}
		}
		if !flag {
			available = append(available, s)
		}
	}
	return available
}

// Shift moves every hour in the slice by delta, in place: the caller's slice changes.
//
//	hours := []int{8, 9}
//	Shift(hours, 1)  // hours is now [9 10]
//
// TODO(owner) 4: this function has a bug. The test fails and golangci-lint
// complains. Find why the caller's slice does not change and fix it in one line.
func Shift(hours []int, delta int) {
	for n, h := range hours {
		h += delta
		hours[n] = h
	}
}
