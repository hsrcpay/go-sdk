package hsrcpay_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	hsrcpay "github.com/hsrcpay/go-sdk"
)

// The examples run against a local fake of the API (see example_fakeapi_test.go) so their output is fixed. In
// your code, leave out WithBaseURL: the client talks to https://api.hsrcpay.com.

var exampleCard = hsrcpay.NewPaymentMethod{
	Type: hsrcpay.NewPaymentMethodTypeCard,
	Data: hsrcpay.CardData{Name: "Ada Lovelace", Pan: "4242424242424242", Month: "12", Year: "2030", Cvv: hsrcpay.Ptr("123")},
}

func exampleClient(api *exampleAPI) *hsrcpay.Client {
	client, err := hsrcpay.NewClient("sk_test_123",
		hsrcpay.WithBaseURL(api.URL),
		hsrcpay.WithRetryDelay(time.Millisecond), // keeps the examples fast; the default is 500ms
	)
	if err != nil {
		log.Fatal(err)
	}
	return client
}

// A full server-side flow: create a customer, create a payment for them and confirm it with a card.
func Example() {
	api := startExampleAPI()
	defer api.Close()
	client := exampleClient(api)
	ctx := context.Background()

	customer, err := client.Customers.Create(ctx, &hsrcpay.CreateCustomerParams{
		Name:  "Ada Lovelace",
		Email: hsrcpay.NullableOf("ada@example.com"),
	})
	if err != nil {
		log.Fatal(err)
	}

	// 25.00 TRY: amounts are integers in minor units.
	payment, err := client.Payments.Create(ctx, &hsrcpay.CreatePaymentParams{
		Amount:     hsrcpay.Ptr[int64](2500),
		Currency:   hsrcpay.Ptr(hsrcpay.CurrencyTry),
		CustomerID: hsrcpay.Ptr(customer.ID),
	})
	if err != nil {
		log.Fatal(err)
	}

	confirmed, err := client.Payments.Confirm(ctx, payment.ID,
		&hsrcpay.ConfirmPaymentParams{PaymentMethod: exampleCard},
		hsrcpay.WithIdempotencyKey("confirm-"+payment.ID))
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(customer.ID, payment.ID, payment.Status)
	fmt.Println(confirmed.Payment.Status, confirmed.Payment.Amount, confirmed.Payment.Currency)
	// Output:
	// cus_1 pay_1 REQUIRES_PAYMENT_METHOD
	// SUCCEEDED 2500 TRY
}

// NewClient takes a secret key and options that apply to every call. It refuses a publishable key before any
// request is sent.
func ExampleNewClient() {
	client, err := hsrcpay.NewClient("sk_test_123",
		hsrcpay.WithTimeout(20*time.Second),    // per attempt, default 30s
		hsrcpay.WithMaxRetries(3),              // default 2
		hsrcpay.WithHTTPClient(&http.Client{}), // proxies, tracing transports
	)
	fmt.Println(client != nil, err)

	_, err = hsrcpay.NewClient("pk_test_123")
	fmt.Println(hsrcpay.KindOf(err))
	// Output:
	// true <nil>
	// validation
}

// A publishable key drives the hosted checkout: read the session by its token, prepare the payment, then confirm it.
func ExampleNewPublicClient() {
	api := startExampleAPI()
	defer api.Close()
	public, err := hsrcpay.NewPublicClient("pk_test_123", hsrcpay.WithBaseURL(api.URL))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	session, err := public.CheckoutSessions.RetrieveByToken(ctx, "cs_tok_1")
	if err != nil {
		log.Fatal(err)
	}
	prepared, err := public.CheckoutSessions.Prepare(ctx, session.Token, &hsrcpay.PrepareCheckoutParams{
		Payer: &hsrcpay.PrepareCheckoutParamsPayer{Email: hsrcpay.Ptr("ada@example.com")},
	})
	if err != nil {
		log.Fatal(err)
	}
	confirmed, err := public.Payments.Confirm(ctx, *prepared.CheckoutSession.PaymentID,
		&hsrcpay.ConfirmPaymentParams{PaymentMethod: hsrcpay.HostedPaymentMethod{Type: "card", Hosted: true}})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(session.ID, confirmed.Payment.ID, confirmed.Payment.Status)
	// Output:
	// cs_1 pay_1 SUCCEEDED
}

// Point a client at your own test server to test code that uses the SDK without network access.
func ExampleWithBaseURL() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println(r.Method, r.URL.Path, r.Header.Get("Authorization"))
		fmt.Fprint(w, `{"success":true,"message":"success","data":{"id":"cus_42","name":"Ada"}}`)
	}))
	defer server.Close()

	client, err := hsrcpay.NewClient("sk_test_123", hsrcpay.WithBaseURL(server.URL))
	if err != nil {
		log.Fatal(err)
	}
	customer, err := client.Customers.Retrieve(context.Background(), "cus_42", nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(customer.ID)
	// Output:
	// GET /v1/customers/cus_42 Bearer sk_test_123
	// cus_42
}

// List returns one page. Page.HasNextPage tells whether another one exists.
func ExampleCustomersService_List() {
	api := startExampleAPI()
	defer api.Close()

	page, err := exampleClient(api).Customers.List(context.Background(), &hsrcpay.ListCustomersParams{
		Limit: hsrcpay.Ptr[float64](2),
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(page.Data), "of", page.Total, page.HasNextPage())
	// Output:
	// 2 of 3 true
}

// ListAutoPaging walks every page with a range loop and fetches the next page only when the loop needs it.
func ExampleCustomersService_ListAutoPaging() {
	api := startExampleAPI()
	defer api.Close()

	for customer, err := range exampleClient(api).Customers.ListAutoPaging(context.Background(), nil) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(customer.ID)
	}
	// Output:
	// cus_1
	// cus_2
	// cus_3
}

// The API deduplicates the key, so a call whose reply is lost is retried without charging twice. Here the first
// attempt gets a 503 and the retry succeeds.
func ExampleWithIdempotencyKey() {
	api := startExampleAPI()
	defer api.Close()

	key := "flaky-order-1042"
	confirmed, err := exampleClient(api).Payments.Confirm(context.Background(), "pay_1",
		&hsrcpay.ConfirmPaymentParams{PaymentMethod: exampleCard},
		hsrcpay.WithIdempotencyKey(key))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(confirmed.Payment.Status, "after", api.Attempts(key), "attempts")
	// Output:
	// SUCCEEDED after 2 attempts
}

// Use errors.As to read the details of an API error, and errors.Is or KindOf to branch on its class.
func ExampleError() {
	api := startExampleAPI()
	defer api.Close()

	err := exampleClient(api).Customers.Delete(context.Background(), "cus_busy")
	var apiErr *hsrcpay.Error
	if errors.As(err, &apiErr) {
		fmt.Println(apiErr.StatusCode, apiErr.Code, apiErr.RequestID)
	}
	fmt.Println(errors.Is(err, hsrcpay.ErrConflict), hsrcpay.KindOf(err), hsrcpay.IsRetryable(err))
	// Output:
	// 409 customer_has_active_subscriptions req_123
	// true conflict false
}

// Params are checked before anything is sent. A ValidationError lists each broken rule.
func ExampleValidationError() {
	client, err := hsrcpay.NewClient("sk_test_123")
	if err != nil {
		log.Fatal(err)
	}
	_, err = client.Payments.Refund(context.Background(), "pay_1", &hsrcpay.RefundPaymentParams{Amount: hsrcpay.Ptr[int64](0)})
	var invalid *hsrcpay.ValidationError
	if errors.As(err, &invalid) {
		fmt.Println(strings.Join(invalid.Issues, "\n"))
	}
	// Output:
	// amount must be greater than 0
}

// A Nullable field has three states: left out (the zero value), null (clears the stored value) or a value.
func ExampleNullable() {
	body, err := json.Marshal(hsrcpay.UpdateFeatureParams{
		Name:        hsrcpay.Ptr("Seats"),
		Description: hsrcpay.Null[string](), // clear the description
		// MeterID is left out, so it keeps its value.
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(body))
	// Output:
	// {"name":"Seats","description":null}
}

// Verify and decode a delivery inside an HTTP handler, with your own type for the event.
func ExampleConstructWebhookEvent() {
	type paymentEvent struct {
		ID    string `json:"id"`
		Event string `json:"event"`
		Data  struct {
			Object hsrcpay.Payment `json:"object"`
		} `json:"data"`
	}
	secret := "whsec_example" // from client.Webhooks.Secret; store it, do not log it

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "unreadable body", http.StatusBadRequest)
			return
		}
		event, err := hsrcpay.ConstructWebhookEvent[paymentEvent](body, hsrcpay.WebhookSignature(r.Header), secret)
		if err != nil {
			http.Error(w, "invalid signature", http.StatusBadRequest)
			return
		}
		// Deliveries are retried: store event.ID and skip events you have seen.
		if event.Event == "payment.succeeded" {
			fmt.Println("paid:", event.Data.Object.ID, event.Data.Object.Amount, event.Data.Object.Currency)
		}
		// A delivery counts as successful only with a 2xx status and the body "ok".
		_, _ = w.Write([]byte("ok"))
	})

	// Simulate a delivery from HSRCPay.
	body := `{"id":"evt_1","event":"payment.succeeded","data":{"object":{"id":"pay_1","amount":2500,"currency":"TRY"}}}`
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	req := httptest.NewRequest(http.MethodPost, "/webhooks/hsrcpay", strings.NewReader(body))
	req.Header.Set("X-Hsrcpay-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	fmt.Println(rec.Code, rec.Body.String())
	// Output:
	// paid: pay_1 2500 TRY
	// 200 ok
}
