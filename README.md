# HSRCPay Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/hsrcpay/go-sdk.svg)](https://pkg.go.dev/github.com/hsrcpay/go-sdk)
[![CI](https://github.com/hsrcpay/go-sdk/actions/workflows/ci.yaml/badge.svg)](https://github.com/hsrcpay/go-sdk/actions/workflows/ci.yaml)
[![Go Report Card](https://goreportcard.com/badge/github.com/hsrcpay/go-sdk)](https://goreportcard.com/report/github.com/hsrcpay/go-sdk)
[![Release](https://img.shields.io/github/v/release/hsrcpay/go-sdk?include_prereleases&sort=semver)](https://github.com/hsrcpay/go-sdk/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**[API reference on pkg.go.dev](https://pkg.go.dev/github.com/hsrcpay/go-sdk)** ·
[Examples](https://pkg.go.dev/github.com/hsrcpay/go-sdk#pkg-examples) ·
[Changelog](CHANGELOG.md)

The official Go SDK for [HSRCPay](https://hsrcpay.com), the payment orchestration platform: payments, checkout,
subscriptions, invoices, entitlements and webhooks with typed requests and responses, built-in retries and
idempotency.

- Typed params and responses for the whole v1 API a secret key can call, plus the hosted checkout steps of a
  publishable key.
- `context.Context` on every call, errors you can inspect with `errors.As` or summarize with `Classify`.
- Safe automatic retries with backoff; `Retry-After` is honored.
- Iterators (`ListAutoPaging`) that walk every page with `for ... range`.
- Webhook signature verification in one call.
- Standard library only: no dependencies.

## Install

```sh
go get github.com/hsrcpay/go-sdk
```

Go 1.24 or newer. The package name is `hsrcpay`:

```go
import hsrcpay "github.com/hsrcpay/go-sdk"
```

## Quick start

```go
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
confirmed, err := client.Payments.Confirm(ctx, payment.ID,
	&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.CardPaymentMethod(card)},
	hsrcpay.WithIdempotencyKey("confirm-"+payment.ID))
if err != nil {
	log.Fatal(err)
}
fmt.Println(confirmed.Payment.ID, confirmed.Payment.Status)
```

A key that contains `_test_` works in the sandbox; there is no separate environment option.

## Clients

| Client | Key | Where | What it can do |
| --- | --- | --- | --- |
| `NewClient` | secret, `sk_...` | your server | everything below |
| `NewPublicClient` | publishable, `pk_...` | a browser, an app, or code acting for one | read a checkout session by token, set the entered amount, prepare; read and confirm the payment |

`NewClient` refuses a publishable key and `NewPublicClient` refuses a secret key, before any request is sent.

```go
client, err := hsrcpay.NewClient("sk_test_...",
	hsrcpay.WithDefaultTimeout(20*time.Second), // per attempt, default 30s
	hsrcpay.WithDefaultMaxRetries(3),           // default 2
	hsrcpay.WithHTTPClient(myHTTPClient),       // proxies, tracing transports
	hsrcpay.WithAppInfo("my-shop/1.4.0"),       // appended to the User-Agent
)
```

## Resources

| Area | Services on `Client` |
| --- | --- |
| Payments | `Payments`, `Charges`, `Refunds`, `Transactions`, `Disputes` |
| Routing | `RoutingPlans`, `RoutingPolicy` (`.Versions`), `PaymentProviders`, `PaymentProviderConfigs` (`.FeeRules`) |
| Customers | `Customers` (`.Addresses`, `.Credits`, `.Entitlements` with `.Grants` and `.CreditLedger`), `PaymentMethods` |
| Wallets | `Wallets` (`.Transactions`, `.Grants`, `.Holds`, `.AutoTopUp`), `WalletGiftCodes` |
| Catalog | `Products` (`.Prices`, `.Features`), `Prices`, `Features`, `Entitlements` |
| Checkout | `CheckoutSessions`, `PaymentLinks` |
| Billing | `Subscriptions` (`.Changes`), `Invoices` (`.Lines`), `BillingSettings`, `Meters`, `MeterEvents` |
| Account | `Account` (`.Settings`, `.Activity`), `Webhooks` (`.Deliveries`), `Reports`, `Search` |

Methods follow one shape: `Create`, `Get`, `List`, `ListAutoPaging`, `Update`, `Delete`, plus the resource's own
verbs (`Confirm`, `Capture`, `Refund`, `Expire`, `Finalize`, ...). Every method takes a `context.Context` first and
optional `RequestOption`s last. The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/hsrcpay/go-sdk).

## Optional fields

Optional request fields are pointers. Set them with `hsrcpay.String`, `hsrcpay.Int64`, `hsrcpay.Bool`,
`hsrcpay.Int` or the generic `hsrcpay.Ptr`. Leave them nil to leave them out.

A field the API lets you clear is a `hsrcpay.Nullable[T]`: `hsrcpay.Value(x)` sets it, `hsrcpay.Null[T]()` sends
`null`, and the zero value leaves it out.

Nullable response fields are pointers too; timestamps are `time.Time`, amounts `int64` in minor units, free-form data
`hsrcpay.Metadata` (`map[string]any`). Unknown response fields are ignored and unknown enum values still decode, so a
newer API never breaks an older SDK.

## Pagination

`List` returns one `*hsrcpay.Page[T]` (`Data`, `Total`, `Page`, `Limit`, `Pages`, `HasMore()`). `ListAutoPaging`
walks every page:

```go
for customer, err := range client.Customers.ListAutoPaging(ctx, &hsrcpay.CustomerListParams{
	PageParams: hsrcpay.PageParams{Limit: hsrcpay.Int(100)},
}) {
	if err != nil {
		return err
	}
	fmt.Println(customer.ID)
}
```

Breaking out of the loop stops fetching. Cursor-based lists (account activity, settings audit) iterate the same way.

## Errors

| Error | When |
| --- | --- |
| `*hsrcpay.APIError` | The API answered with a non-2xx status: `StatusCode`, `Message`, `ErrorCode`, `Details`, `RequestID`, `RetryAfter`, `Body`. |
| `*hsrcpay.ValidationError` | The arguments break the API contract; nothing was sent. `Issues` lists each field. |
| `*hsrcpay.TimeoutError` | One attempt ran longer than its timeout. |
| `*hsrcpay.ConnectionError` | DNS, socket, TLS, or a reply that is not JSON. |
| `context.Canceled`, `context.DeadlineExceeded` | Your context ended. |

`hsrcpay.Classify(err)` maps any of them to a stable `Kind` (`authentication`, `not_found`, `conflict`,
`rate_limited`, `server`, `network`, `timeout`, `validation`, ...) with a `Retryable` hint and the API's `ErrorCode`:

```go
if err := client.Customers.Delete(ctx, id); err != nil {
	if hsrcpay.Classify(err).ErrorCode == "customer_has_active_subscriptions" {
		// cancel the subscriptions first
	}
	var apiErr *hsrcpay.APIError
	if errors.As(err, &apiErr) {
		log.Printf("hsrcpay %d: %s (request %s)", apiErr.StatusCode, apiErr.Message, apiErr.RequestID)
	}
}
```

## Retries and idempotency

The SDK retries `429`, `502`, `503`, `504`, timeouts and network failures with exponential backoff and jitter,
honoring `Retry-After` up to 8 seconds (a longer wait, such as planned maintenance, is returned as an error).

Only calls that are safe to repeat are retried: `GET`, `PUT` and `DELETE`, and a payment confirmation sent with
`WithIdempotencyKey`, which the API deduplicates. Every other `POST` and `PATCH` is sent once, so a lost reply never
creates a duplicate. Saving the routing policy writes a new version each time, so it is sent once too.

```go
client.Payments.Confirm(ctx, id, params,
	hsrcpay.WithIdempotencyKey("order-1042-confirm"), // 1 to 255 characters
	hsrcpay.WithTimeout(10*time.Second),                // per attempt
	hsrcpay.WithMaxRetries(5),
)
```

## Webhooks

Every delivery carries `X-Hsrcpay-Signature: sha256=<hex HMAC-SHA256 of the raw body>`, keyed with the webhook's
secret (`client.Webhooks.Secret`).

```go
http.HandleFunc("/webhooks/hsrcpay", func(w http.ResponseWriter, r *http.Request) {
	event, err := hsrcpay.ParseWebhookRequest(r, secret)
	if err != nil { // hsrcpay.ErrWebhookSignature on a bad signature
		http.Error(w, "invalid signature", http.StatusBadRequest)
		return
	}
	if event.Event == "payment.succeeded" {
		var payment hsrcpay.Payment
		_ = event.Data.UnmarshalObject(&payment)
	}
	w.Write([]byte("ok")) // a delivery succeeds only with a 2xx status and the body "ok"
})
```

The signature has no timestamp, so dedupe on `event.ID`. With a framework that already read the body, use
`hsrcpay.ConstructWebhookEvent(body, signature, secret)` or `hsrcpay.VerifyWebhookSignature`.

## Hosted checkout with a publishable key

```go
public, _ := hsrcpay.NewPublicClient("pk_test_...")
session, _ := public.CheckoutSessions.GetByToken(ctx, token)
prepared, _ := public.CheckoutSessions.Prepare(ctx, token, &hsrcpay.CheckoutPrepareParams{
	Payer: &hsrcpay.CheckoutPayer{Email: hsrcpay.String("ada@example.com")},
})
confirmed, _ := public.Payments.Confirm(ctx, prepared.Payment.ID,
	&hsrcpay.PaymentConfirmParams{PaymentMethod: hsrcpay.HostedCardPaymentMethod()},
	hsrcpay.WithIdempotencyKey("confirm-"+prepared.Payment.ID))
_ = session
_ = confirmed
```

## Testing your code

Point the client at your own test server with `hsrcpay.WithBaseURL(server.URL)`. The SDK's own suite does the same:
unit tests per resource and end-to-end flows in [`e2e/`](e2e) against a stateful fake of the API. Nothing in it calls
a real environment.

## Versioning

Semantic versioning, released with release-please from conventional commits. The first release is
`v1.0.0-rc.1`. See [CHANGELOG.md](CHANGELOG.md) and [docs/releasing.md](docs/releasing.md).

## Support and security

See [SUPPORT.md](SUPPORT.md). Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE), copyright Phine Up LLC.
