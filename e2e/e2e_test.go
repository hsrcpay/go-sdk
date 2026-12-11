// Package e2e_test drives whole merchant flows through the public SDK API against a local, stateful fake of the
// HSRCPay API. Nothing here talks to a real environment.
package e2e_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	hsrcpay "github.com/hsrcpay/go-sdk"
)

const webhookSecret = "whsec_e2e"

type env struct {
	api    *fakeAPI
	client *hsrcpay.Client
	public *hsrcpay.PublicClient

	mu     sync.Mutex
	events []*hsrcpay.WebhookEvent
}

func setup(t *testing.T) *env {
	t.Helper()
	e := &env{api: newFakeAPI(t)}
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		event, err := hsrcpay.ParseWebhookRequest(r, webhookSecret)
		if err != nil {
			t.Errorf("webhook rejected: %v", err)
			http.Error(w, "bad signature", http.StatusBadRequest)
			return
		}
		e.mu.Lock()
		e.events = append(e.events, event)
		e.mu.Unlock()
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(receiver.Close)
	e.api.webhookURL = receiver.URL
	e.api.webhookSecret = webhookSecret

	opts := []hsrcpay.Option{
		hsrcpay.WithBaseURL(e.api.server.URL),
		hsrcpay.WithRetryDelay(time.Millisecond),
		hsrcpay.WithDefaultTimeout(5 * time.Second),
		hsrcpay.WithAppInfo("e2e/1.0"),
	}
	var err error
	if e.client, err = hsrcpay.NewClient("sk_test_e2e", opts...); err != nil {
		t.Fatal(err)
	}
	if e.public, err = hsrcpay.NewPublicClient("pk_test_e2e", opts...); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) eventNames() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	names := make([]string, 0, len(e.events))
	for _, event := range e.events {
		names = append(names, event.Event)
	}
	return names
}

var testCard = hsrcpay.Card{Name: "Ada Lovelace", PAN: "4242 4242 4242 4242", Month: "12", Year: "2030", CVV: "123"}

// TestHostedCheckoutFlow walks the whole hosted checkout: the merchant server builds the catalog and a checkout
// session with its secret key, the payer's browser prepares and confirms with the publishable key, the merchant
// receives a signed webhook, reads the payment and refunds it.
func TestHostedCheckoutFlow(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	customer, err := e.client.Customers.Create(ctx, &hsrcpay.CustomerCreateParams{
		Name: "Ada Lovelace", Email: hsrcpay.String("ada@example.com"), ExternalReference: hsrcpay.String("user-42"),
	})
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}

	product, err := e.client.Products.Create(ctx, &hsrcpay.ProductCreateParams{Name: "Pro plan", Description: hsrcpay.String("Everything")})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	price, err := e.client.Products.Prices.Create(ctx, product.ID, &hsrcpay.PriceCreateParams{
		PriceDraft: hsrcpay.PriceDraft{Type: hsrcpay.PriceTypeOneTime, Amount: hsrcpay.Int64(2500), Currency: hsrcpay.CurrencyTRY},
	})
	if err != nil {
		t.Fatalf("create price: %v", err)
	}

	session, err := e.client.CheckoutSessions.Create(ctx, &hsrcpay.CheckoutSessionCreateParams{
		Currency:   hsrcpay.CurrencyTRY,
		CustomerID: &customer.ID,
		LineItems:  []hsrcpay.CheckoutSessionLineItemInput{{PriceID: price.ID, Quantity: hsrcpay.Int64(2)}},
		Metadata:   hsrcpay.Metadata{"order": "ord_1"},
	})
	if err != nil {
		t.Fatalf("create checkout session: %v", err)
	}
	if *session.FinalAmount != 5000 || session.LineItems[0].Subtotal != 5000 || session.Status != hsrcpay.CheckoutSessionStatusPending {
		t.Fatalf("session %+v", session)
	}

	// Payer side: only the token and a publishable key.
	view, err := e.public.CheckoutSessions.GetByToken(ctx, session.Token)
	if err != nil {
		t.Fatalf("get by token: %v", err)
	}
	if len(view.PaymentMethodTypes) != 1 || view.PaymentMethodTypes[0] != "card" {
		t.Fatalf("hosted view %+v", view.PaymentMethodTypes)
	}
	prepared, err := e.public.CheckoutSessions.Prepare(ctx, session.Token, &hsrcpay.CheckoutPrepareParams{
		Payer: &hsrcpay.CheckoutPayer{Name: hsrcpay.String("Ada"), Email: hsrcpay.String("ada@example.com")},
	})
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if prepared.CheckoutSession.Status != hsrcpay.CheckoutSessionStatusProcessing || prepared.Payment.ID == "" {
		t.Fatalf("prepared %+v", prepared)
	}

	confirmed, err := e.public.Payments.Confirm(ctx, prepared.Payment.ID,
		&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.CardPaymentMethod(testCard)},
		hsrcpay.WithIdempotencyKey("confirm-"+prepared.Payment.ID))
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.Payment.Status != hsrcpay.PaymentStatusSucceeded || !confirmed.ConfirmResult.OK || confirmed.Payment.Amount != 5000 {
		t.Fatalf("confirmed %+v", confirmed.Payment)
	}

	// Merchant side again.
	payment, err := e.client.Payments.Get(ctx, prepared.Payment.ID, nil)
	if err != nil {
		t.Fatalf("get payment: %v", err)
	}
	if payment.CheckoutSessionID == nil || *payment.CheckoutSessionID != session.ID {
		t.Fatalf("payment is not linked to the session: %+v", payment)
	}
	refunded, err := e.client.Payments.Refund(ctx, payment.ID, &hsrcpay.PaymentRefundParams{})
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if refunded.Status != hsrcpay.PaymentStatusRefunded {
		t.Fatalf("refund status %s", refunded.Status)
	}

	names := e.eventNames()
	if len(names) != 2 || names[0] != "payment.succeeded" || names[1] != "payment.refunded" {
		t.Fatalf("webhooks %v", names)
	}
	var fromEvent hsrcpay.Payment
	e.mu.Lock()
	first := e.events[0]
	e.mu.Unlock()
	if err := first.Data.UnmarshalObject(&fromEvent); err != nil || fromEvent.ID != payment.ID || first.Metadata.SubjectID != payment.ID {
		t.Fatalf("event object %+v, %v", fromEvent, err)
	}
}

// TestConfirmRetriesSafelyWithIdempotencyKey loses the reply of a confirmation that already charged the card. The
// SDK retries because the endpoint honors Idempotency-Key, and the API replays the first result: one charge only.
func TestConfirmRetriesSafelyWithIdempotencyKey(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	payment := preparedPayment(t, e)

	e.api.mu.Lock()
	e.api.failNextConfirm = true
	e.api.mu.Unlock()

	confirmed, err := e.client.Payments.Confirm(ctx, payment,
		&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.CardPaymentMethod(testCard)},
		hsrcpay.WithIdempotencyKey("confirm-once"))
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.Payment.Status != hsrcpay.PaymentStatusSucceeded {
		t.Fatalf("status %s", confirmed.Payment.Status)
	}
	e.api.mu.Lock()
	calls, charges := e.api.confirmCalls, e.api.charges
	e.api.mu.Unlock()
	if calls != 2 || charges != 1 {
		t.Fatalf("want 2 calls and 1 charge, got %d calls and %d charges", calls, charges)
	}
}

// TestConfirmWithoutKeyIsNotRetried: without an idempotency key a lost reply is reported, never repeated.
func TestConfirmWithoutKeyIsNotRetried(t *testing.T) {
	e := setup(t)
	payment := preparedPayment(t, e)
	e.api.mu.Lock()
	e.api.failNextConfirm = true
	e.api.mu.Unlock()

	_, err := e.client.Payments.Confirm(context.Background(), payment,
		&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.CardPaymentMethod(testCard)})
	if c := hsrcpay.Classify(err); c.StatusCode != 503 || !c.Retryable {
		t.Fatalf("want a retryable 503, got %+v (%v)", c, err)
	}
	e.api.mu.Lock()
	calls := e.api.confirmCalls
	e.api.mu.Unlock()
	if calls != 1 {
		t.Fatalf("sent %d times", calls)
	}
}

// TestFailuresSurfaceAsTypedErrors covers a decline, a conflict, a publishable key on a secret route, a missing
// resource and a client-side validation failure.
func TestFailuresSurfaceAsTypedErrors(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	payment := preparedPayment(t, e)

	declined := testCard
	declined.PAN = "4000000000000002"
	_, err := e.public.Payments.Confirm(ctx, payment, &hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.CardPaymentMethod(declined)})
	var apiErr *hsrcpay.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 402 || apiErr.ErrorCode != "card_declined" || apiErr.RequestID != "req_fake" {
		t.Fatalf("decline: %v", err)
	}

	_, err = e.client.Payments.Refund(ctx, payment, nil)
	if c := hsrcpay.Classify(err); c.Kind != hsrcpay.ErrorKindConflict || c.ErrorCode != "payment_not_refundable" {
		t.Fatalf("refund before success: %+v", c)
	}

	_, err = e.public.CheckoutSessions.GetByToken(ctx, "tok_missing")
	if !hsrcpay.IsKind(err, hsrcpay.ErrorKindNotFound) {
		t.Fatalf("missing token: %v", err)
	}

	// PublicClient has no secret-only methods, and NewClient refuses a publishable key before any request.
	if _, err := hsrcpay.NewClient("pk_test_e2e"); err == nil {
		t.Fatal("NewClient must refuse a publishable key before any request")
	}

	_, err = e.client.Customers.Create(ctx, &hsrcpay.CustomerCreateParams{Name: "Bad", Email: hsrcpay.String("not-an-email")})
	var valErr *hsrcpay.ValidationError
	if !errors.As(err, &valErr) || valErr.Issues[0].Path != "email" {
		t.Fatalf("validation: %v", err)
	}

	unauthorized, _ := hsrcpay.NewClient("sk_live_unknown", hsrcpay.WithBaseURL(e.api.server.URL))
	_, err = unauthorized.Customers.Get(ctx, "cus_1")
	if !hsrcpay.IsKind(err, hsrcpay.ErrorKindAuthentication) {
		t.Fatalf("bad key: %v", err)
	}
}

// TestTamperedWebhookIsRejected checks that a delivery whose body changed after signing never parses.
func TestTamperedWebhookIsRejected(t *testing.T) {
	payload := []byte(`{"id":"evt_1","event":"payment.succeeded","createdAt":"2026-12-11T10:00:00.000Z","sandboxMode":true,"metadata":{},"data":{"object":{"id":"pay_1"}}}`)
	signature := "sha256=" + hmacHex(webhookSecret, payload)
	if _, err := hsrcpay.ConstructWebhookEvent(payload, signature, webhookSecret); err != nil {
		t.Fatalf("valid delivery: %v", err)
	}
	tampered := append([]byte(nil), payload...)
	tampered[10] = 'X'
	_, err := hsrcpay.ConstructWebhookEvent(tampered, signature, webhookSecret)
	if !errors.Is(err, hsrcpay.ErrWebhookSignature) || hsrcpay.Classify(err).Kind != hsrcpay.ErrorKindWebhookSignature {
		t.Fatalf("tampered delivery: %v", err)
	}
}

// TestEveryServiceIsWired checks that every service and sub-service on both clients is set, so no accessor is
// ever nil.
func TestEveryServiceIsWired(t *testing.T) {
	e := setup(t)
	c := e.client
	services := map[string]any{
		"Payments": c.Payments, "Charges": c.Charges, "Refunds": c.Refunds, "Disputes": c.Disputes,
		"Transactions": c.Transactions, "RoutingPlans": c.RoutingPlans, "RoutingPolicy": c.RoutingPolicy,
		"PaymentMethods": c.PaymentMethods, "PaymentProviders": c.PaymentProviders,
		"PaymentProviderConfigs": c.PaymentProviderConfigs, "Customers": c.Customers, "Products": c.Products,
		"Prices": c.Prices, "CheckoutSessions": c.CheckoutSessions, "PaymentLinks": c.PaymentLinks,
		"Subscriptions": c.Subscriptions, "Invoices": c.Invoices, "BillingSettings": c.BillingSettings,
		"Features": c.Features, "Entitlements": c.Entitlements, "Meters": c.Meters, "MeterEvents": c.MeterEvents,
		"Account": c.Account, "Webhooks": c.Webhooks, "Reports": c.Reports, "Search": c.Search,
		"Customers.Addresses": c.Customers.Addresses, "Customers.Credits": c.Customers.Credits,
		"Customers.Entitlements": c.Customers.Entitlements, "Products.Prices": c.Products.Prices,
		"Public.CheckoutSessions": e.public.CheckoutSessions, "Public.Payments": e.public.Payments,
	}
	for name, service := range services {
		if isNil(service) {
			t.Errorf("%s is nil", name)
		}
	}
}

func preparedPayment(t *testing.T, e *env) string {
	t.Helper()
	ctx := context.Background()
	session, err := e.client.CheckoutSessions.Create(ctx, &hsrcpay.CheckoutSessionCreateParams{
		Currency: hsrcpay.CurrencyUSD, Amount: hsrcpay.Int64(1999), URL: hsrcpay.String("https://shop.example.com/order/1"),
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	prepared, err := e.public.CheckoutSessions.Prepare(ctx, session.Token, nil)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	return prepared.Payment.ID
}
