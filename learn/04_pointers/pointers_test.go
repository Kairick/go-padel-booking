package pointers

import "testing"

func TestRename(t *testing.T) {
	c := Court{Name: "Court 1"}
	c.Rename("Center")
	if c.Name != "Center" {
		t.Errorf("after c.Rename(\"Center\") c.Name = %q, want \"Center\" (did the method change a copy?)", c.Name)
	}
}

func TestApplyDiscount(t *testing.T) {
	p := 100
	ApplyDiscount(&p, 10)
	if p != 90 {
		t.Errorf("p := 100; ApplyDiscount(&p, 10): p = %d, want 90", p)
	}
}

func TestNewCourt(t *testing.T) {
	c := NewCourt("Court 2", 50)
	if c == nil {
		t.Fatal("NewCourt returned nil, want a pointer to a Court")
	}
	if c.Name != "Court 2" || c.PricePerHour != 50 {
		t.Errorf("NewCourt(\"Court 2\", 50) = %+v, want {Name:Court 2 PricePerHour:50}", *c)
	}
	c.Rename("Center")
	if c.Name != "Center" {
		t.Errorf("after c.Rename(\"Center\") c.Name = %q, want \"Center\"", c.Name)
	}
}
