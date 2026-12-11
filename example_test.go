package hsrcpay_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	hsrcpay "github.com/hsrcpay/go-sdk"
)

func ExampleNewClient() {
	client, err := hsrcpay.NewClient(os.Getenv("HSRCPAY_API_KEY"),
		hsrcpay.WithDefaultTimeout(20*time.Second),
		hsrcpay.WithDefaultMaxRetries(3),
		hsrcpay.WithAppInfo("my-shop/1.4.0"),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = client
}

func ExamplePaymentsService_Confirm() {
	client, err := hsrcpay.NewClient(os.Getenv("HSRCPAY_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	// 25.00 TRY: amounts are integers in minor units.
	payment, err := client.Payments.Create(ctx, &hsrcpay.PaymentCreateParams{
		Amount:   hsrcpay.Int64(2500),
		Currency: hsrcpay.Ptr(hsrcpay.CurrencyTRY),
	})
	if err != nil {
		log.Fatal(err)
	}

	card := hsrcpay.Card{Name: "Ada Lovelace", PAN: "4242424242424242", Month: "12", Year: "2030", CVV: "123"}
	// The idempotency key makes the confirmation safe to retry: the SDK retries it on a lost reply.
	confirmed, err := client.Payments.Confirm(ctx, payment.ID,
		&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.CardPaymentMethod(card)},
		hsrcpay.WithIdempotencyKey("confirm-"+payment.ID))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(confirmed.Payment.Status)
}

func ExampleCustomersService_ListAutoPaging() {
	client, err := hsrcpay.NewClient(os.Getenv("HSRCPAY_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	for customer, err := range client.Customers.ListAutoPaging(context.Background(), &hsrcpay.CustomerListParams{
		PageParams: hsrcpay.PageParams{Limit: hsrcpay.Int(100)},
	}) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(customer.ID)
	}
}

func ExampleClassify() {
	client, err := hsrcpay.NewClient(os.Getenv("HSRCPAY_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	err = client.Customers.Delete(context.Background(), "cus_123")

	var apiErr *hsrcpay.APIError
	switch {
	case err == nil:
	case hsrcpay.IsKind(err, hsrcpay.ErrorKindConflict) && hsrcpay.Classify(err).ErrorCode == "customer_has_active_subscriptions":
		fmt.Println("cancel the subscriptions first")
	case errors.As(err, &apiErr):
		fmt.Println(apiErr.StatusCode, apiErr.Message, apiErr.RequestID)
	case hsrcpay.IsRetryable(err):
		fmt.Println("try again later")
	default:
		log.Fatal(err)
	}
}

func ExampleParseWebhookRequest() {
	secret := os.Getenv("HSRCPAY_WEBHOOK_SECRET")
	http.HandleFunc("/webhooks/hsrcpay", func(w http.ResponseWriter, r *http.Request) {
		event, err := hsrcpay.ParseWebhookRequest(r, secret)
		if err != nil {
			http.Error(w, "invalid signature", http.StatusBadRequest)
			return
		}
		// The scheme has no timestamp: store event.ID and skip events you have seen.
		if event.Event == "payment.succeeded" {
			var payment hsrcpay.Payment
			if err := event.Data.UnmarshalObject(&payment); err == nil {
				fmt.Println("paid:", payment.ID)
			}
		}
		// The delivery counts as successful only with a 2xx status and the body "ok".
		_, _ = w.Write([]byte("ok"))
	})
}

func ExampleNewPublicClient() {
	// In a browser or app backend-for-frontend: a publishable key and the checkout session token only.
	public, err := hsrcpay.NewPublicClient(os.Getenv("HSRCPAY_PUBLISHABLE_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	prepared, err := public.CheckoutSessions.Prepare(ctx, "cs_token_from_the_url", &hsrcpay.CheckoutPrepareParams{
		Payer: &hsrcpay.CheckoutPayer{Email: hsrcpay.String("ada@example.com")},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(prepared.Payment.ID)
}
