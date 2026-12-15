package closures

import "testing"

func TestDiscounter(t *testing.T) {
	minus10 := Discounter(10)
	if minus10 == nil {
		t.Fatal("Discounter(10) returned nil, want a function")
	}
	if got := minus10(100); got != 90 {
		t.Errorf("Discounter(10)(100) = %d, want 90", got)
	}
	minus25 := Discounter(25)
	if got := minus25(100); got != 75 {
		t.Errorf("Discounter(25)(100) = %d, want 75", got)
	}
	if got := minus10(50); got != 40 {
		t.Errorf("Discounter(10)(50) = %d after Discounter(25) was made, want 40", got)
	}
}

func TestCounter(t *testing.T) {
	next := Counter()
	if next == nil {
		t.Fatal("Counter() returned nil, want a function")
	}
	for want := 1; want <= 3; want++ {
		if got := next(); got != want {
			t.Errorf("call %d of next() = %d, want %d", want, got, want)
		}
	}
	other := Counter()
	if got := other(); got != 1 {
		t.Errorf("a new Counter() starts at %d, want 1 (each counter has its own count)", got)
	}
	if got := next(); got != 4 {
		t.Errorf("first counter after a new Counter() was made = %d, want 4 (each counter has its own count)", got)
	}
}

func TestWithFee(t *testing.T) {
	courtPrice := func(hours int) int { return hours * 40 }
	withFee := WithFee(5, courtPrice)
	if withFee == nil {
		t.Fatal("WithFee returned nil, want a function")
	}
	if got := withFee(2); got != 85 {
		t.Errorf("WithFee(5, 40/h)(2) = %d, want 85", got)
	}
	twice := WithFee(10, withFee)
	if got := twice(1); got != 55 {
		t.Errorf("WithFee(10, WithFee(5, 40/h))(1) = %d, want 55", got)
	}
}

func TestProcessOK(t *testing.T) {
	log := ""
	if err := Process(&log, false); err != nil {
		t.Fatalf("Process(&log, false) returned error %v, want nil", err)
	}
	if log != "start work end" {
		t.Errorf("log = %q, want \"start work end\"", log)
	}
}

func TestProcessFail(t *testing.T) {
	log := ""
	if err := Process(&log, true); err == nil {
		t.Fatal("Process(&log, true) returned nil, want an error")
	}
	if log != "start end" {
		t.Errorf("log = %q, want \"start end\" (the early return must still write end)", log)
	}
}
