package payment

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v87/webhook"
)

const paidEvent = `{"id":"evt_1","object":"event","api_version":"2020-08-27","type":"checkout.session.completed",
	"data":{"object":{"id":"cs_1","object":"checkout.session","client_reference_id":"15","payment_status":"paid"}}}`

func sign(payload, secret string, at time.Time) string {
	return webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: []byte(payload), Secret: secret, Timestamp: at}).Header
}

func TestReadEvent(t *testing.T) {
	s := New("sk_test_1", "whsec_1")
	tests := []struct {
		name    string
		payload string
		ok      bool
	}{
		{"paid", paidEvent, true},
		{"another event", strings.Replace(paidEvent, "session.completed", "session.expired", 1), false},
		{"no money yet", strings.Replace(paidEvent, `"paid"`, `"unpaid"`, 1), false},
		{"not our page", strings.Replace(paidEvent, `"15"`, "null", 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			paid, ok, err := s.ReadEvent([]byte(tt.payload), sign(tt.payload, "whsec_1", time.Now()))
			want := Paid{}
			if tt.ok {
				want = Paid{BookingID: 15, PageID: "cs_1"}
			}
			if err != nil || ok != tt.ok || paid != want {
				t.Errorf("got %+v, %v, %v, want %+v, %v", paid, ok, err, want, tt.ok)
			}
		})
	}
}

func TestReadEventRefuses(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name, secret, payload, signature string
		want                             error
	}{
		{"no signature", "whsec_1", paidEvent, "", ErrBadSignature},
		{"another secret", "whsec_1", paidEvent, sign(paidEvent, "whsec_2", now), ErrBadSignature},
		{"changed body", "whsec_1", strings.Replace(paidEvent, `"15"`, `"16"`, 1), sign(paidEvent, "whsec_1", now), ErrBadSignature},
		{"old", "whsec_1", paidEvent, sign(paidEvent, "whsec_1", now.Add(-6*time.Minute)), ErrBadSignature},
		{"empty secret on both sides", "", paidEvent, sign(paidEvent, "", now), ErrNoSecret},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok, err := New("sk_test_1", tt.secret).ReadEvent([]byte(tt.payload), tt.signature)
			if ok || !errors.Is(err, tt.want) {
				t.Errorf("got %v, %v, want %v", ok, err, tt.want)
			}
		})
	}
}
