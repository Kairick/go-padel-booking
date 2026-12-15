package interfaces

import "testing"

func TestCoachPrice(t *testing.T) {
	coach := Coach{Name: "Ana", Rate: 30}
	if got := coach.Price(2); got != 60 {
		t.Errorf("Coach{Rate: 30}.Price(2) = %d, want 60", got)
	}
}

func TestTotal(t *testing.T) {
	court := Court{Name: "Court 1", PricePerHour: 40}
	coach := Coach{Name: "Ana", Rate: 30}
	if got := Total(court, coach, 2); got != 140 {
		t.Errorf("Total(court 40/h, coach 30/h, 2) = %d, want 140", got)
	}
}

func TestMemberCourtEmbedding(t *testing.T) {
	m := MemberCourt{Court: Court{Name: "Court 1", PricePerHour: 40}, Discount: 10}
	if m.Name != "Court 1" {
		t.Errorf("m.Name = %q, want \"Court 1\" (promoted from the embedded Court)", m.Name)
	}
	if got := m.Price(2); got != 70 {
		t.Errorf("MemberCourt{40/h, Discount 10}.Price(2) = %d, want 70 (80 means Court.Price ran, not yours)", got)
	}
	if got := m.Court.Price(2); got != 80 {
		t.Errorf("m.Court.Price(2) = %d, want 80 (the inner court, without discount)", got)
	}
}

func TestTotalWithMemberCourt(t *testing.T) {
	m := MemberCourt{Court: Court{Name: "Court 1", PricePerHour: 40}, Discount: 10}
	coach := Coach{Name: "Ana", Rate: 30}
	if got := Total(m, coach, 2); got != 130 {
		t.Errorf("Total(member court, coach, 2) = %d, want 130", got)
	}
}
