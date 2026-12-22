// Package e2e_test drives whole merchant flows through the public SDK API against a local, stateful fake of the
// HSRCPay API. Nothing here talks to a real environment.
package e2e_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	hsrcpay "github.com/hsrcpay/go-sdk"
)

const webhookSecret = "whsec_e2e"

type webhookEvent struct {
	ID       string `json:"id"`
	Event    string `json:"event"`
	Metadata struct {
		SubjectID string `json:"subjectId"`
	} `json:"metadata"`
	Data struct {
		Object hsrcpay.Payment `json:"object"`
	} `json:"data"`
}

type env struct {
	api    *fakeAPI
	client *hsrcpay.Client
	public *hsrcpay.PublicClient

	mu     sync.Mutex
	events []webhookEvent
}

func setup(t *testing.T) *env {
	t.Helper()
	e := &env{api: newFakeAPI(t)}
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		event, err := hsrcpay.ConstructWebhookEvent[webhookEvent](body, hsrcpay.WebhookSignature(r.Header), webhookSecret)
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
		hsrcpay.WithTimeout(5 * time.Second),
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

func card(pan string) hsrcpay.NewPaymentMethod {
	return hsrcpay.NewPaymentMethod{
		Type: hsrcpay.NewPaymentMethodTypeCard,
		Data: hsrcpay.CardData{Name: "Ada Lovelace", Pan: pan, Month: "12", Year: "2030", Cvv: hsrcpay.Ptr("123")},
	}
}

var testCard = card("4242424242424242")

// TestHostedCheckoutFlow walks the whole hosted checkout: the merchant server builds the catalog and a checkout
// session with its secret key, the payer's browser prepares and confirms with the publishable key, the merchant
// receives a signed webhook, reads the payment and refunds it.
func TestHostedCheckoutFlow(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	customer, err := e.client.Customers.Create(ctx, &hsrcpay.CreateCustomerParams{
		Name: "Ada Lovelace", Email: hsrcpay.NullableOf("ada@example.com"), ExternalReference: hsrcpay.NullableOf("user-42"),
	})
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}

	product, err := e.client.Products.Create(ctx, &hsrcpay.CreateProductParams{Name: "Pro plan", Description: hsrcpay.NullableOf("Everything")})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	price, err := e.client.Products.Prices.Create(ctx, product.ID, &hsrcpay.CreatePriceParams{
		Type: hsrcpay.ProductDefaultPriceTypeOneTime,
		Currencies: []hsrcpay.CreateProductParamsDefaultPriceDataCurrency{
			{Currency: hsrcpay.CurrencyTry, Amount: hsrcpay.Ptr[int64](2500)},
		},
	})
	if err != nil {
		t.Fatalf("create price: %v", err)
	}

	session, err := e.client.CheckoutSessions.Create(ctx, &hsrcpay.CreateCheckoutSessionParams{
		Currency:   hsrcpay.CurrencyTry,
		CustomerID: &customer.ID,
		LineItems:  []hsrcpay.CreateCheckoutSessionParamsLineItem{{PriceID: price.ID, Quantity: hsrcpay.Ptr[int64](2)}},
		Metadata:   hsrcpay.Metadata{"order": "ord_1"},
	})
	if err != nil {
		t.Fatalf("create checkout session: %v", err)
	}
	if *session.FinalAmount != 5000 || session.LineItems[0].Subtotal != 5000 || session.Status != hsrcpay.CheckoutSessionStatusPending {
		t.Fatalf("session %+v", session)
	}

	// Payer side: only the token and a publishable key.
	view, err := e.public.CheckoutSessions.RetrieveByToken(ctx, session.Token)
	if err != nil {
		t.Fatalf("get by token: %v", err)
	}
	if len(view.PaymentMethodTypes) != 1 || view.PaymentMethodTypes[0] != "card" {
		t.Fatalf("hosted view %+v", view.PaymentMethodTypes)
	}
	prepared, err := e.public.CheckoutSessions.Prepare(ctx, session.Token, &hsrcpay.PrepareCheckoutParams{
		Payer: &hsrcpay.PrepareCheckoutParamsPayer{Name: hsrcpay.Ptr("Ada"), Email: hsrcpay.Ptr("ada@example.com")},
	})
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if prepared.CheckoutSession.Status != hsrcpay.CheckoutSessionStatusProcessing || prepared.CheckoutSession.PaymentID == nil {
		t.Fatalf("prepared %+v", prepared)
	}

	confirmed, err := e.public.Payments.Confirm(ctx, *prepared.CheckoutSession.PaymentID,
		&hsrcpay.ConfirmPaymentParams{PaymentMethod: testCard},
		hsrcpay.WithIdempotencyKey("confirm-"+*prepared.CheckoutSession.PaymentID))
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.Payment.Status != hsrcpay.PaymentStatusSucceeded || !confirmed.ConfirmResult.Ok || confirmed.Payment.Amount != 5000 {
		t.Fatalf("confirmed %+v", confirmed.Payment)
	}

	// Merchant side again.
	payment, err := e.client.Payments.Retrieve(ctx, *prepared.CheckoutSession.PaymentID, nil)
	if err != nil {
		t.Fatalf("get payment: %v", err)
	}
	if payment.CheckoutSessionID == nil || *payment.CheckoutSessionID != session.ID {
		t.Fatalf("payment is not linked to the session: %+v", payment)
	}
	partial, err := e.client.Payments.Refund(ctx, payment.ID, &hsrcpay.RefundPaymentParams{Amount: hsrcpay.Ptr[int64](1500)})
	if err != nil || partial.Status != hsrcpay.PaymentStatusSucceeded || partial.RefundedAmount != 1500 {
		t.Fatalf("partial refund: %+v, %v", partial, err)
	}
	refunded, err := e.client.Payments.Refund(ctx, payment.ID, &hsrcpay.RefundPaymentParams{})
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if refunded.Status != hsrcpay.PaymentStatusRefunded {
		t.Fatalf("refund status %s", refunded.Status)
	}

	names := e.eventNames()
	if strings.Join(names, ",") != "payment.succeeded,payment.refunded,payment.refunded" {
		t.Fatalf("webhooks %v", names)
	}
	e.mu.Lock()
	first := e.events[0]
	e.mu.Unlock()
	if first.Data.Object.ID != payment.ID || first.Metadata.SubjectID != payment.ID {
		t.Fatalf("event %+v", first)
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
		&hsrcpay.ConfirmPaymentParams{PaymentMethod: testCard},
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

// TestConfirmWithoutKeyGetsOne: the SDK makes a key when you pass none, so a lost reply is still safe to repeat.
func TestConfirmWithoutKeyGetsOne(t *testing.T) {
	e := setup(t)
	payment := preparedPayment(t, e)
	e.api.mu.Lock()
	e.api.failNextConfirm = true
	e.api.mu.Unlock()

	confirmed, err := e.client.Payments.Confirm(context.Background(), payment, &hsrcpay.ConfirmPaymentParams{PaymentMethod: testCard})
	if err != nil || confirmed.Payment.Status != hsrcpay.PaymentStatusSucceeded {
		t.Fatalf("confirm: %+v, %v", confirmed, err)
	}
	e.api.mu.Lock()
	calls, charges := e.api.confirmCalls, e.api.charges
	e.api.mu.Unlock()
	if calls != 2 || charges != 1 {
		t.Fatalf("want 2 calls and 1 charge, got %d calls and %d charges", calls, charges)
	}
}

// TestFailuresSurfaceAsTypedErrors covers a decline, a conflict, a publishable key on a secret route, a missing
// resource and a client-side validation failure.
func TestFailuresSurfaceAsTypedErrors(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	payment := preparedPayment(t, e)

	_, err := e.public.Payments.Confirm(ctx, payment, &hsrcpay.ConfirmPaymentParams{PaymentMethod: card("4000000000000002")})
	var apiErr *hsrcpay.Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 402 || apiErr.Code != "card_declined" || apiErr.RequestID != "req_fake" {
		t.Fatalf("decline: %v", err)
	}

	_, err = e.client.Payments.Refund(ctx, payment, nil)
	if !errors.As(err, &apiErr) || !errors.Is(err, hsrcpay.ErrConflict) || apiErr.Code != "payment_not_refundable" {
		t.Fatalf("refund before success: %v", err)
	}

	_, err = e.public.CheckoutSessions.RetrieveByToken(ctx, "tok_missing")
	if !(hsrcpay.KindOf(err) == hsrcpay.ErrorKindNotFound) {
		t.Fatalf("missing token: %v", err)
	}

	// PublicClient has no secret-only methods, and NewClient refuses a publishable key before any request.
	if _, err := hsrcpay.NewClient("pk_test_e2e"); err == nil {
		t.Fatal("NewClient must refuse a publishable key before any request")
	}

	_, err = e.client.Payments.Refund(ctx, payment, &hsrcpay.RefundPaymentParams{Amount: hsrcpay.Ptr[int64](-5)})
	if hsrcpay.KindOf(err) != hsrcpay.ErrorKindValidation {
		t.Fatalf("validation: %v", err)
	}

	unauthorized, _ := hsrcpay.NewClient("sk_live_unknown", hsrcpay.WithBaseURL(e.api.server.URL))
	_, err = unauthorized.Customers.Retrieve(ctx, "cus_1", nil)
	if !(hsrcpay.KindOf(err) == hsrcpay.ErrorKindAuthentication) {
		t.Fatalf("bad key: %v", err)
	}
}

// TestTamperedWebhookIsRejected checks that a delivery whose body changed after signing never parses.
func TestTamperedWebhookIsRejected(t *testing.T) {
	payload := []byte(`{"id":"evt_1","event":"payment.succeeded","createdAt":"2026-12-11T10:00:00.000Z","sandboxMode":true,"metadata":{},"data":{"object":{"id":"pay_1"}}}`)
	signature := "sha256=" + hmacHex(webhookSecret, payload)
	if _, err := hsrcpay.ConstructWebhookEvent[webhookEvent](payload, signature, webhookSecret); err != nil {
		t.Fatalf("valid delivery: %v", err)
	}
	tampered := append([]byte(nil), payload...)
	tampered[10] = 'X'
	_, err := hsrcpay.ConstructWebhookEvent[webhookEvent](tampered, signature, webhookSecret)
	if hsrcpay.KindOf(err) != hsrcpay.ErrorKindWebhookSignature {
		t.Fatalf("tampered delivery: %v", err)
	}
}

func preparedPayment(t *testing.T, e *env) string {
	t.Helper()
	ctx := context.Background()
	session, err := e.client.CheckoutSessions.Create(ctx, &hsrcpay.CreateCheckoutSessionParams{
		Currency: hsrcpay.CurrencyUsd, Amount: hsrcpay.Ptr[float64](1999), URL: hsrcpay.Ptr("https://shop.example.com/order/1"),
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	prepared, err := e.public.CheckoutSessions.Prepare(ctx, session.Token, nil)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	return *prepared.CheckoutSession.PaymentID
}
