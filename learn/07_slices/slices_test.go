package slices7

import (
	"slices"
	"testing"
)

func TestTotal(t *testing.T) {
	if got := Total([]int{40, 40, 60}); got != 140 {
		t.Errorf("Total([40 40 60]) = %d, want 140", got)
	}
	if got := Total(nil); got != 0 {
		t.Errorf("Total(nil) = %d, want 0", got)
	}
}

func TestHourStarts(t *testing.T) {
	if got := HourStarts(8, 11); !slices.Equal(got, []int{8, 9, 10}) {
		t.Errorf("HourStarts(8, 11) = %v, want [8 9 10]", got)
	}
	if got := HourStarts(10, 10); len(got) != 0 {
		t.Errorf("HourStarts(10, 10) = %v, want []", got)
	}
}

func TestFreeHours(t *testing.T) {
	starts := []int{8, 9, 10, 11, 12}
	if got := FreeHours(starts, []int{9, 11}); !slices.Equal(got, []int{8, 10, 12}) {
		t.Errorf("FreeHours(%v, [9 11]) = %v, want [8 10 12]", starts, got)
	}
	if got := FreeHours(starts, nil); !slices.Equal(got, starts) {
		t.Errorf("FreeHours(%v, nil) = %v, want all of them", starts, got)
	}
	if got := FreeHours(starts, starts); len(got) != 0 {
		t.Errorf("FreeHours with everything busy = %v, want []", got)
	}
	if !slices.Equal(starts, []int{8, 9, 10, 11, 12}) {
		t.Errorf("FreeHours changed its input: starts = %v", starts)
	}
}

func TestShift(t *testing.T) {
	hours := []int{8, 9}
	Shift(hours, 1)
	if !slices.Equal(hours, []int{9, 10}) {
		t.Errorf("after Shift([8 9], 1) hours = %v, want [9 10]", hours)
	}
}
