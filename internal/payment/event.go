package payment

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"
)

// Errors of ReadEvent.
var (
	ErrNoSecret     = errors.New("the webhook secret is not set")
	ErrBadSignature = errors.New("the event is not signed by Stripe")
)

// Paid says that the customer has paid for the booking on this page.
type Paid struct {
	BookingID int64
	PageID    string
}

// ReadEvent checks that the message is from Stripe and reads it. payload must be the
// body exactly as it came: the signature is made from its bytes. ok is false for an
// event that does not say that one of our bookings is paid: there is nothing to do.
func (s *Stripe) ReadEvent(payload []byte, signature string) (paid Paid, ok bool, err error) {
	// Anybody can sign with an empty secret.
	if s.webhookSecret == "" {
		return Paid{}, false, ErrNoSecret
	}
	// It also refuses signatures older than 5 minutes: somebody could have recorded one.
	event, err := webhook.ConstructEventWithOptions(payload, signature, s.webhookSecret, webhook.ConstructEventOptions{
		// The version is set in the Stripe account, not here. We read only a few basic fields.
		IgnoreAPIVersionMismatch: true,
	})
	if err != nil {
		return Paid{}, false, fmt.Errorf("%w: %w", ErrBadSignature, err)
	}
	if event.Type != stripe.EventTypeCheckoutSessionCompleted {
		return Paid{}, false, nil
	}
	var page stripe.CheckoutSession
	if err := json.Unmarshal(event.Data.Raw, &page); err != nil {
		return Paid{}, false, fmt.Errorf("event %s: %w", event.ID, err)
	}
	id, err := strconv.ParseInt(page.ClientReferenceID, 10, 64)
	if err != nil || page.PaymentStatus != stripe.CheckoutSessionPaymentStatusPaid {
		return Paid{}, false, nil // a page that is not ours, or the money has not come
	}
	return Paid{BookingID: id, PageID: page.ID}, true, nil
}
