// Package payment asks Stripe for the pages where customers pay. The card number is
// typed on Stripe's page and never comes to us.
package payment

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v87"
)

// minorUnits is how many of Stripe's units are in one of ours: we keep whole lari,
// Stripe takes tetri. A list, not "always 100": the yen has no smaller unit, and
// 5000 JPY would be charged as 500000.
var minorUnits = map[string]int64{"GEL": 100, "EUR": 100, "USD": 100}

// returnURL is where Stripe sends the customer after the payment. We have no site yet.
const returnURL = "https://example.com/"

// PageAfterHold is how long after the end of the hold Stripe closes the page by itself.
// Stripe allows 30 minutes from now at least, more than our hold.
const PageAfterHold = 31 * time.Minute

// ErrPaid means the page cannot be closed: the customer has already paid on it.
var ErrPaid = errors.New("the page is already paid")

// Order is what the customer pays for: one held booking.
type Order struct {
	BookingID int64
	Title     string // shown on the page
	Amount    int64  // whole units of Currency, as everywhere in our code
	Currency  string // ISO 4217, "GEL"
	HeldUntil time.Time
}

// Page is a payment page at Stripe.
type Page struct {
	ID  string // Stripe's id, cs_...
	URL string // what the customer opens
}

// Stripe creates payment pages (Checkout Sessions) and reads Stripe's messages about them.
type Stripe struct {
	client        *stripe.Client
	webhookSecret string
}

// New returns a Stripe that uses this secret key. It does not call Stripe yet.
// webhookSecret may be empty: then ReadEvent accepts nothing.
func New(key, webhookSecret string) *Stripe {
	s := newStripe(key, stripe.APIURL)
	s.webhookSecret = webhookSecret
	return s
}

func newStripe(key, url string) *Stripe {
	return &Stripe{client: stripe.NewClient(key, stripe.WithBackends(stripe.NewBackendsWithConfig(&stripe.BackendConfig{
		URL: stripe.String(url),
		// One, not two: the customer waits. A repeat is safe, see the key in CreatePage.
		MaxNetworkRetries: stripe.Int64(1),
		// Errors are returned and logged by the caller; the library would print them again.
		LeveledLogger:   &stripe.LeveledLogger{Level: stripe.LevelNull},
		EnableTelemetry: stripe.Bool(false),
	})))}
}

// CreatePage returns the payment page for the order. For the same order it
// is the same page. The library itself would wait up to 80 seconds: ctx must have a deadline.
func (s *Stripe) CreatePage(ctx context.Context, o Order) (Page, error) {
	units, ok := minorUnits[o.Currency]
	if !ok {
		return Page{}, fmt.Errorf("payment page for booking %d: currency %q is not supported", o.BookingID, o.Currency)
	}
	id := strconv.FormatInt(o.BookingID, 10)
	params := &stripe.CheckoutSessionCreateParams{
		Mode: stripe.String(stripe.CheckoutSessionModePayment),
		// Only cards: some other methods confirm the payment days later, a hold is 15 minutes.
		AllowedPaymentMethodTypes: []*string{stripe.String("card")},
		// Off: otherwise Stripe may offer the sum in the currency of the customer's card, with
		// its own markup. The customer pays exactly what the booking says.
		AdaptivePricing: &stripe.CheckoutSessionCreateAdaptivePricingParams{Enabled: stripe.Bool(false)},
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
				Currency:    stripe.String(strings.ToLower(o.Currency)),
				UnitAmount:  stripe.Int64(o.Amount * units),
				ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: stripe.String(o.Title)},
			},
		}},
		ClientReferenceID: stripe.String(id), // to find the booking when the payment comes
		SuccessURL:        stripe.String(returnURL),
		// Counted from the hold, not from now: a repeat must send exactly the same request.
		ExpiresAt: stripe.Int64(o.HeldUntil.Add(PageAfterHold).Unix()),
	}
	// Stripe answers a known key with the page it has already made. The time is in the
	// key because ids start from 1 again in a new local database, and Stripe remembers.
	params.SetIdempotencyKey("booking-" + id + "-" + strconv.FormatInt(o.HeldUntil.UnixMicro(), 10))
	page, err := s.client.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return Page{}, fmt.Errorf("payment page for booking %d: %w", o.BookingID, err)
	}
	return Page{ID: page.ID, URL: page.URL}, nil
}

// ClosePage makes the page useless: nobody can pay on it any more. Already closed is
// fine too. ErrPaid: too late. As in CreatePage, ctx must have a deadline.
func (s *Stripe) ClosePage(ctx context.Context, id string) error {
	_, err := s.client.V1CheckoutSessions.Expire(ctx, id, nil)
	if err == nil {
		return nil
	}
	// Stripe closes only open pages. It has refused: look what the page is now.
	if e, ok := errors.AsType[*stripe.Error](err); ok && e.Type == stripe.ErrorTypeInvalidRequest {
		page, getErr := s.client.V1CheckoutSessions.Retrieve(ctx, id, nil)
		switch {
		case getErr != nil:
			err = getErr
		case page.Status == stripe.CheckoutSessionStatusExpired:
			return nil
		case page.Status == stripe.CheckoutSessionStatusComplete && page.PaymentStatus == stripe.CheckoutSessionPaymentStatusPaid:
			err = ErrPaid
		}
	}
	return fmt.Errorf("close payment page %s: %w", id, err)
}

// Refund returns all the money paid on the page. Refunded before is fine too, so it is
// safe to repeat. As in CreatePage, ctx must have a deadline.
func (s *Stripe) Refund(ctx context.Context, pageID string) error {
	// Stripe refunds a payment, not a page: ask which payment was made on it.
	page, err := s.client.V1CheckoutSessions.Retrieve(ctx, pageID, nil)
	if err != nil {
		return fmt.Errorf("refund page %s: %w", pageID, err)
	}
	if page.PaymentIntent == nil {
		return fmt.Errorf("refund page %s: nothing is paid on it", pageID)
	}
	// No sum: everything is returned.
	params := &stripe.RefundCreateParams{PaymentIntent: stripe.String(page.PaymentIntent.ID)}
	params.SetIdempotencyKey("refund-" + pageID)
	refund, err := s.client.V1Refunds.Create(ctx, params)
	// Stripe forgets a key after a day or so, but it never returns more than was paid.
	if e, ok := errors.AsType[*stripe.Error](err); ok && e.Code == stripe.ErrorCodeChargeAlreadyRefunded {
		return nil
	}
	if err != nil {
		return fmt.Errorf("refund page %s: %w", pageID, err)
	}
	if refund.Status == stripe.RefundStatusFailed || refund.Status == stripe.RefundStatusCanceled {
		return fmt.Errorf("refund page %s: refund %s is %s", pageID, refund.ID, refund.Status)
	}
	return nil // succeeded, or pending: Stripe finishes it without us
}
