package hsrcpay_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	hsrcpay "github.com/hsrcpay/go-sdk"
)

// The examples run against a local fake of the API (see example_fakeapi_test.go) so their output is fixed. In
// your code, leave out WithBaseURL: the client talks to https://api.hsrcpay.com.

// A full server-side flow: create a customer, create a payment for them and confirm it with a card.
func Example() {
	api := startExampleAPI()
	defer api.Close()

	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	customer, err := client.Customers.Create(ctx, &hsrcpay.CustomerCreateParams{
		Name:  "Ada Lovelace",
		Email: hsrcpay.String("ada@example.com"),
	})
	if err != nil {
		log.Fatal(err)
	}

	// 25.00 TRY: amounts are integers in minor units.
	payment, err := client.Payments.Create(ctx, &hsrcpay.PaymentCreateParams{
		Amount:     hsrcpay.Int64(2500),
		Currency:   hsrcpay.Ptr(hsrcpay.CurrencyTRY),
		CustomerID: hsrcpay.String(customer.ID),
	})
	if err != nil {
		log.Fatal(err)
	}

	card := hsrcpay.Card{Name: "Ada Lovelace", PAN: "4242424242424242", Month: "12", Year: "2030", CVV: "123"}
	confirmed, err := client.Payments.Confirm(ctx, payment.ID,
		&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.CardPaymentMethod(card)},
		hsrcpay.WithIdempotencyKey("confirm-"+payment.ID))
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(customer.ID, *customer.Name)
	fmt.Println(payment.ID, payment.Status)
	fmt.Println(confirmed.Payment.ID, confirmed.Payment.Status, confirmed.Payment.Amount, confirmed.Payment.Currency)
	// Output:
	// cus_1 Ada Lovelace
	// pay_1 REQUIRES_PAYMENT_METHOD
	// pay_1 SUCCEEDED 2500 TRY
}

// NewClient takes a secret key and options that apply to every call. It refuses a publishable key before any
// request is sent.
func ExampleNewClient() {
	client, err := hsrcpay.NewClient("sk_test_123",
		hsrcpay.WithDefaultTimeout(20*time.Second), // per attempt, default 30s
		hsrcpay.WithDefaultMaxRetries(3),           // default 2
		hsrcpay.WithHTTPClient(&http.Client{}),     // proxies, tracing transports
		hsrcpay.WithAppInfo("my-shop/1.4.0"),       // appended to the User-Agent
	)
	fmt.Println(client != nil, err)

	_, err = hsrcpay.NewClient("pk_test_123")
	fmt.Println(err)
	// Output:
	// true <nil>
	// hsrcpay: NewClient needs a secret key (sk_...); this is a publishable key, use NewPublicClient
}

// Read the key from the environment in real code.
func ExampleNewClient_environment() {
	client, err := hsrcpay.NewClient(os.Getenv("HSRCPAY_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	_ = client
}

// A publishable key drives the hosted checkout: read the session by its token, prepare the payment, then confirm
// it. NewPublicClient refuses a secret key, so one never ends up in client-side code.
func ExampleNewPublicClient() {
	api := startExampleAPI()
	defer api.Close()

	public, err := hsrcpay.NewPublicClient("pk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	session, err := public.CheckoutSessions.GetByToken(ctx, "cs_tok_1")
	if err != nil {
		log.Fatal(err)
	}
	prepared, err := public.CheckoutSessions.Prepare(ctx, session.Token, &hsrcpay.CheckoutPrepareParams{
		Payer: &hsrcpay.CheckoutPayer{Email: hsrcpay.String("ada@example.com")},
	})
	if err != nil {
		log.Fatal(err)
	}
	confirmed, err := public.Payments.Confirm(ctx, prepared.Payment.ID,
		&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.HostedCardPaymentMethod()},
		hsrcpay.WithIdempotencyKey("confirm-"+prepared.Payment.ID))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(session.ID, session.Status)
	fmt.Println(confirmed.Payment.ID, confirmed.Payment.Status)

	_, err = hsrcpay.NewPublicClient("sk_test_123")
	fmt.Println(err)
	// Output:
	// cs_1 OPEN
	// pay_1 SUCCEEDED
	// hsrcpay: NewPublicClient needs a publishable key (pk_...); never use a secret key (sk_...) in client-side code
}

// Point a client at your own test server to test code that uses the SDK without network access.
func ExampleWithBaseURL() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println(r.Method, r.URL.Path, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"success":true,"message":"success","data":{"id":"cus_42","name":"Ada"}}`)
	}))
	defer server.Close()

	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(server.URL))
	if err != nil {
		log.Fatal(err)
	}
	customer, err := client.Customers.Get(context.Background(), "cus_42")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(customer.ID)
	// Output:
	// GET /v1/customers/cus_42 Bearer sk_test_123
	// cus_42
}

func ExampleDetectKeyKind() {
	fmt.Println(hsrcpay.DetectKeyKind("sk_live_abc"))
	fmt.Println(hsrcpay.DetectKeyKind("pk_test_abc"))
	fmt.Println(hsrcpay.IsTestKey("pk_test_abc"))
	// Output:
	// secret
	// publishable
	// true
}

func ExampleCustomersService_Create() {
	api := startExampleAPI()
	defer api.Close()
	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}

	customer, err := client.Customers.Create(context.Background(), &hsrcpay.CustomerCreateParams{
		Name:     "Ada Lovelace",
		Email:    hsrcpay.String("ada@example.com"),
		Metadata: hsrcpay.Metadata{"crm_id": "42"},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(customer.ID, *customer.Email)
	// Output:
	// cus_1 ada@example.com
}

// List returns one page. Page.HasMore tells whether another one exists.
func ExampleCustomersService_List() {
	api := startExampleAPI()
	defer api.Close()
	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}

	page, err := client.Customers.List(context.Background(), &hsrcpay.CustomerListParams{
		PageParams: hsrcpay.PageParams{Page: hsrcpay.Int(1), Limit: hsrcpay.Int(2)},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("page %d of %d, %d customers in total, more: %t\n", page.Page, page.Pages, page.Total, page.HasMore())
	for _, c := range page.Data {
		fmt.Println(c.ID)
	}
	// Output:
	// page 1 of 2, 3 customers in total, more: true
	// cus_1
	// cus_2
}

// ListAutoPaging walks every page with a range loop and fetches the next page only when the loop needs it.
func ExampleCustomersService_ListAutoPaging() {
	api := startExampleAPI()
	defer api.Close()
	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}

	for customer, err := range client.Customers.ListAutoPaging(context.Background(), &hsrcpay.CustomerListParams{
		PageParams: hsrcpay.PageParams{Limit: hsrcpay.Int(2)},
	}) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(customer.ID, *customer.Name)
	}
	// Output:
	// cus_1 Ada Lovelace
	// cus_2 Alan Turing
	// cus_3 Grace Hopper
}

// Confirm with an idempotency key: the API deduplicates the key, so the SDK may retry the call after a lost reply
// without charging twice.
func ExamplePaymentsService_Confirm() {
	api := startExampleAPI()
	defer api.Close()
	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	payment, err := client.Payments.Create(ctx, &hsrcpay.PaymentCreateParams{
		Amount:   hsrcpay.Int64(2500),
		Currency: hsrcpay.Ptr(hsrcpay.CurrencyTRY),
	})
	if err != nil {
		log.Fatal(err)
	}

	card := hsrcpay.Card{Name: "Ada Lovelace", PAN: "4242424242424242", Month: "12", Year: "2030", CVV: "123"}
	confirmed, err := client.Payments.Confirm(ctx, payment.ID,
		&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.CardPaymentMethod(card)},
		hsrcpay.WithIdempotencyKey("confirm-"+payment.ID))
	if err != nil {
		log.Fatal(err)
	}
	if next := confirmed.Payment.NextAction; next != nil {
		fmt.Println("the customer must act first (3D Secure, redirect or QR)")
	}
	fmt.Println(confirmed.Payment.Status)
	// Output:
	// SUCCEEDED
}

// A confirm sent with an idempotency key is retried automatically on 429, 502, 503, 504, timeouts and network
// errors. Here the first attempt gets a 503 and the retry succeeds.
func ExampleWithIdempotencyKey() {
	api := startExampleAPI()
	defer api.Close()
	client, err := hsrcpay.NewClient("sk_test_123",
		hsrcpay.WithBaseURL(api.URL),
		hsrcpay.WithRetryDelay(time.Millisecond), // keep the example fast; the default is 500ms
	)
	if err != nil {
		log.Fatal(err)
	}

	key := "flaky-order-1042"
	confirmed, err := client.Payments.Confirm(context.Background(), "pay_1",
		&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.HostedCardPaymentMethod()},
		hsrcpay.WithIdempotencyKey(key),     // 1 to 255 characters
		hsrcpay.WithTimeout(10*time.Second), // per attempt
		hsrcpay.WithMaxRetries(3),
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(confirmed.Payment.Status, "after", api.Attempts(key), "attempts")
	// Output:
	// SUCCEEDED after 2 attempts
}

// Classify sorts any SDK error into a stable kind with a retry hint and the API's error code.
func ExampleClassify() {
	api := startExampleAPI()
	defer api.Close()
	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}

	err = client.Customers.Delete(context.Background(), "cus_busy")
	c := hsrcpay.Classify(err)
	fmt.Println(c.Kind, c.StatusCode, c.ErrorCode, c.Retryable)

	switch {
	case hsrcpay.IsKind(err, hsrcpay.ErrorKindConflict) && c.ErrorCode == "customer_has_active_subscriptions":
		fmt.Println("cancel the subscriptions first")
	case hsrcpay.IsRetryable(err):
		fmt.Println("try again later")
	}
	// Output:
	// conflict 409 customer_has_active_subscriptions false
	// cancel the subscriptions first
}

// Use errors.As to read the details of an API error. Quote RequestID when you contact support.
func ExampleAPIError() {
	api := startExampleAPI()
	defer api.Close()
	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}

	_, err = client.Customers.Get(context.Background(), "cus_missing")
	var apiErr *hsrcpay.APIError
	if errors.As(err, &apiErr) {
		fmt.Println(apiErr.StatusCode, apiErr.Message, apiErr.RequestID)
	}
	fmt.Println(err)
	// Output:
	// 404 Customer not found req_123
	// hsrcpay: 404 Customer not found [request req_123]
}

// Params are checked before anything is sent. A ValidationError names each broken field.
func ExampleValidationError() {
	client, err := hsrcpay.NewClient("sk_test_123")
	if err != nil {
		log.Fatal(err)
	}

	_, err = client.Payments.Create(context.Background(), &hsrcpay.PaymentCreateParams{Amount: hsrcpay.Int64(5)})
	var valErr *hsrcpay.ValidationError
	if errors.As(err, &valErr) {
		for _, issue := range valErr.Issues {
			fmt.Println(issue.Path, issue.Message)
		}
	}
	fmt.Println(hsrcpay.Classify(err).Kind)
	// Output:
	// amount must be at least 10 (minor units, 10 = 0.10)
	// validation
}

// A Nullable field has three states: left out (the zero value), null (clears the stored value) or a value.
func ExampleNullable() {
	params := hsrcpay.FeatureUpdateParams{
		Name:        hsrcpay.String("Seats"),
		Description: hsrcpay.Null[string](), // clear the description
		// MeterID is left out, so it keeps its value.
	}
	body, err := json.Marshal(params)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(body))
	// Output:
	// {"name":"Seats","description":null}
}

// ParseWebhookRequest verifies and decodes a delivery inside an HTTP handler.
func ExampleParseWebhookRequest() {
	secret := "whsec_example" // from client.Webhooks.Secret; store it, do not log it

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		event, err := hsrcpay.ParseWebhookRequest(r, secret)
		if err != nil {
			http.Error(w, "invalid signature", http.StatusBadRequest)
			return
		}
		// Deliveries are retried and carry no timestamp: store event.ID and skip events you have seen.
		if event.Event == "payment.succeeded" {
			var payment hsrcpay.Payment
			if err := event.Data.UnmarshalObject(&payment); err == nil {
				fmt.Println("paid:", payment.ID, payment.Amount, payment.Currency)
			}
		}
		// A delivery counts as successful only with a 2xx status and the body "ok".
		_, _ = w.Write([]byte("ok"))
	})

	// Simulate a delivery from HSRCPay.
	body := `{"id":"evt_1","event":"payment.succeeded","createdAt":"2026-01-02T03:04:05Z","sandboxMode":true,` +
		`"metadata":{"accountId":"acc_1","subjectId":"pay_1","subjectType":"payment"},` +
		`"data":{"object":{"object":"payment","id":"pay_1","amount":2500,"currency":"TRY","status":"SUCCEEDED"}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhooks/hsrcpay", strings.NewReader(body))
	req.Header.Set(hsrcpay.WebhookSignatureHeader, sign(body, secret))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	fmt.Println(rec.Code, rec.Body.String())
	// Output:
	// paid: pay_1 2500 TRY
	// 200 ok
}

// Use ConstructWebhookEvent when a framework has already read the body.
func ExampleConstructWebhookEvent() {
	secret := "whsec_example"
	body := []byte(`{"id":"evt_1","event":"payment.succeeded","data":{"object":{"object":"payment","id":"pay_1"}}}`)

	event, err := hsrcpay.ConstructWebhookEvent(body, sign(string(body), secret), secret)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(event.ID, event.Event, event.Data.ObjectType())

	_, err = hsrcpay.ConstructWebhookEvent(body, "sha256=0000", secret)
	fmt.Println(errors.Is(err, hsrcpay.ErrWebhookSignature))
	// Output:
	// evt_1 payment.succeeded payment
	// true
}

func ExampleVerifyWebhookSignature() {
	secret := "whsec_example"
	body := []byte(`{"id":"evt_1"}`)

	fmt.Println(hsrcpay.VerifyWebhookSignature(body, sign(string(body), secret), secret))
	fmt.Println(hsrcpay.VerifyWebhookSignature(body, sign(string(body), "another secret"), secret))
	// Output:
	// true
	// false
}

// sign computes the X-Hsrcpay-Signature value the API sends: "sha256=" and the hex HMAC-SHA256 of the raw body.
func sign(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
