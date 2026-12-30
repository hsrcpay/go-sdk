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

- Typed params and responses for the merchant v1 API, wallets included, plus the hosted checkout steps of a
  publishable key.
- `context.Context` on every call, errors you can match with `errors.Is` and `errors.As`.
- Safe automatic retries with backoff and idempotency keys; `Retry-After` is honored.
- Iterators (`ListAutoPaging`) that walk every page with `for ... range`.
- Webhook signature verification in one call.
- Standard library only: no dependencies.

The client code is generated from the HSRCPay OpenAPI document with
[sdkgen](https://github.com/hsrcpay/sdk-generator). Coming from an earlier release candidate? See
[UPGRADING.md](UPGRADING.md).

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
payment, err := client.Payments.Create(ctx, &hsrcpay.CreatePaymentParams{
	Amount:   hsrcpay.Ptr[int64](2500),
	Currency: hsrcpay.Ptr(hsrcpay.CurrencyTry),
})
if err != nil {
	log.Fatal(err)
}

card := hsrcpay.NewPaymentMethod{
	Type: hsrcpay.NewPaymentMethodTypeCard,
	Data: hsrcpay.CardData{Name: "Ada Lovelace", Pan: "4242424242424242", Month: "12", Year: "2030", Cvv: hsrcpay.Ptr("123")},
}
confirmed, err := client.Payments.Confirm(ctx, payment.ID,
	&hsrcpay.ConfirmPaymentParams{PaymentMethod: card},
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
	hsrcpay.WithTimeout(20*time.Second),  // per attempt, default 30s (130s for confirm, capture, refund)
	hsrcpay.WithMaxRetries(3),            // default 2
	hsrcpay.WithHTTPClient(myHTTPClient), // proxies, tracing transports
)
```

`NewClientFromEnv` reads the key from `HSRCPAY_API_KEY`.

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
| Account | `Account` (`.Settings`, `.Activity`, `.Requirements`), `Webhooks` (`.Deliveries`), `Reports`, `Search` |

Methods follow one shape: `Create`, `Retrieve`, `List`, `ListAutoPaging`, `Update`, `Delete`, plus the resource's own
verbs (`Confirm`, `Capture`, `Refund`, `Expire`, `Finalize`, ...). Every method takes a `context.Context` first and
optional `Option`s last. The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/hsrcpay/go-sdk).

## Optional fields

Optional request fields are pointers: set them with `hsrcpay.Ptr`, leave them nil to leave them out. An optional list
or map is left out when nil and sent when empty.

A field the API lets you clear is a `hsrcpay.Nullable[T]`: `hsrcpay.NullableOf(x)` sets it, `hsrcpay.Null[T]()` sends
`null`, and the zero value leaves it out.

Nullable response fields are pointers too; timestamps are ISO 8601 strings. Unknown response fields are ignored and
unknown enum values still decode, so a newer API never breaks an older SDK.

## Pagination

`List` returns one `*hsrcpay.Page[T]` (`Data`, `Total`, `Page`, `Limit`, `Pages`, `HasNextPage()`). `ListAutoPaging`
walks every page:

```go
for customer, err := range client.Customers.ListAutoPaging(ctx, &hsrcpay.ListCustomersParams{
	Limit: hsrcpay.Ptr[float64](100),
}) {
	if err != nil {
		return err
	}
	fmt.Println(customer.ID)
}
```

Breaking out of the loop stops fetching.

## Wallets

```go
wallet, err := client.Wallets.Create(ctx, &hsrcpay.CreateWalletParams{
	Currency:   hsrcpay.CurrencyTry,
	CustomerID: hsrcpay.Ptr(customer.ID),
})
// Add 50.00 TRY. The key makes a repeated call return the first result.
_, err = client.Wallets.Credit(ctx, wallet.ID, &hsrcpay.CreditWalletParams{Amount: 5000, IdempotencyKey: "welcome-42"})
// Let the signed-in customer pay with it on the hosted checkout.
session, err := client.CheckoutSessions.Create(ctx, &hsrcpay.CreateCheckoutSessionParams{
	Currency: hsrcpay.CurrencyTry, Amount: hsrcpay.Ptr[float64](2500), WalletIds: []string{wallet.ID},
})
```

Attach a wallet only for a customer you have signed in: whoever holds the checkout link can spend it.

## Errors

| Error | When |
| --- | --- |
| `*hsrcpay.Error` | The API answered with a non-2xx status: `StatusCode`, `Message`, `Code`, `Param`, `Details`, `RequestID`, `RetryAfter`, `Body`. |
| `*hsrcpay.ValidationError` | The arguments break the API contract; nothing was sent. `Issues` lists each broken rule. |
| `*hsrcpay.TimeoutError` | One attempt ran longer than its timeout. |
| `*hsrcpay.OutcomeUnknownError` | An earlier attempt with the same idempotency key is still running after the last retry. |
| `*hsrcpay.ConnectionError` | DNS, socket, TLS, or a reply that is not JSON. |
| `context.Canceled`, `context.DeadlineExceeded` | Your context ended. |

```go
if err := client.Customers.Delete(ctx, id); err != nil {
	var apiErr *hsrcpay.Error
	if errors.As(err, &apiErr) && apiErr.Code == "customer_has_active_subscriptions" {
		// cancel the subscriptions first
	}
	if errors.Is(err, hsrcpay.ErrNotFound) {
		// already gone
	}
}
```

`hsrcpay.KindOf(err)` maps any error to a stable kind (`authentication`, `not_found`, `conflict`, `rate_limited`,
`server`, `network`, `timeout`, `validation`, ...), and `hsrcpay.IsRetryable(err)` tells whether repeating can help.

## Retries and idempotency

The SDK retries `429`, `502`, `503`, `504`, timeouts and network failures with exponential backoff and jitter,
honoring a short `Retry-After` (a longer wait, such as planned maintenance, is returned as an error).

`GET`, `PUT` and `DELETE` are retried. So is every `POST` the API deduplicates: it carries an `Idempotency-Key`, yours
or a random one, so a lost reply never creates a duplicate. `PATCH` is sent once.

```go
client.Payments.Confirm(ctx, id, params,
	hsrcpay.WithIdempotencyKey("order-1042-confirm"),
	hsrcpay.WithTimeout(10*time.Second), // per attempt
	hsrcpay.WithMaxRetries(5),
)
```

A `409` with `idempotency_key_in_use` means that an earlier attempt is still running, so the SDK repeats the call with the
same key. `OutcomeUnknownError`, `TimeoutError` and `ConnectionError` carry the key in `IdempotencyKey`. The API may have
applied such a call. Repeat it with that key; a new key can charge twice.

Pass your own key when your program itself may repeat the operation, for example after a restart.

## Webhooks

Every delivery carries `X-Hsrcpay-Signature: sha256=<hex HMAC-SHA256 of the raw body>`, keyed with the webhook's
secret (`client.Webhooks.Secret`). Decode it into your own type:

```go
type paymentEvent struct {
	ID    string `json:"id"`
	Event string `json:"event"`
	Data  struct {
		Object hsrcpay.Payment `json:"object"`
	} `json:"data"`
}

http.HandleFunc("/webhooks/hsrcpay", func(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	event, err := hsrcpay.ConstructWebhookEvent[paymentEvent](body, hsrcpay.WebhookSignature(r.Header), secret)
	if err != nil {
		http.Error(w, "invalid signature", http.StatusBadRequest)
		return
	}
	if event.Event == "payment.succeeded" {
		fulfil(event.Data.Object)
	}
	w.Write([]byte("ok")) // a delivery succeeds only with a 2xx status and the body "ok"
})
```

Deliveries are retried, so dedupe on `event.ID`. Pass several secrets while you rotate one.

## Hosted checkout with a publishable key

```go
public, _ := hsrcpay.NewPublicClient("pk_test_...")
prepared, _ := public.CheckoutSessions.Prepare(ctx, token, &hsrcpay.PrepareCheckoutParams{
	Payer: &hsrcpay.PrepareCheckoutParamsPayer{Email: hsrcpay.Ptr("ada@example.com")},
})
confirmed, _ := public.Payments.Confirm(ctx, *prepared.CheckoutSession.PaymentID, &hsrcpay.ConfirmPaymentParams{
	PaymentMethod: hsrcpay.HostedPaymentMethod{Type: "card", Hosted: true},
})
_ = confirmed
```

## Testing your code

Point the client at your own test server with `hsrcpay.WithBaseURL(server.URL)`. The SDK's own suite does the same:
a table of every endpoint and end-to-end flows in [`e2e/`](e2e) against a stateful fake of the API. Nothing in it calls
a real environment.

## Versioning

Semantic versioning, released with release-please from conventional commits. The first release is
`v1.0.0-rc.1`. See [CHANGELOG.md](CHANGELOG.md) and [docs/releasing.md](docs/releasing.md).

## Support and security

See [SUPPORT.md](SUPPORT.md). Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE), copyright Phine Up LLC.
