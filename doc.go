// Package hsrcpay is the official Go SDK for HSRCPay, the payment orchestration platform: payments, checkout
// sessions, payment links, subscriptions, invoices, entitlements, metering and webhooks.
//
// The SDK uses only the standard library, needs Go 1.24 or newer, and is safe for concurrent use. Every call takes
// a [context.Context], sends typed params, returns typed values and fails with an error you can inspect with
// [errors.As] or summarize with [Classify].
//
// # Install
//
//	go get github.com/hsrcpay/go-sdk
//
// The import path ends in go-sdk; the package name is hsrcpay:
//
//	import hsrcpay "github.com/hsrcpay/go-sdk"
//
// # Clients and API keys
//
// HSRCPay issues two kinds of keys, and the SDK has one client for each:
//
//   - [NewClient] takes a secret key (sk_live_... or sk_test_...). Use it on your server only. Its services on
//     [Client] cover the whole v1 API: [Client.Payments], [Client.Customers], [Client.Subscriptions],
//     [Client.Webhooks] and the rest.
//   - [NewPublicClient] takes a publishable key (pk_live_... or pk_test_...). The API limits such a key to the hosted
//     checkout flow, so [PublicClient] can only read a checkout session by its token, set the customer-entered
//     amount, prepare the payment, and read or confirm it.
//
// Each constructor refuses the other kind of key before any request is sent, so a secret key cannot end up in
// client-side code by accident. [DetectKeyKind] tells the kinds apart yourself.
//
// A key that contains _test_ works in the sandbox ([IsTestKey]); there is no separate environment option.
//
//	client, err := hsrcpay.NewClient(os.Getenv("HSRCPAY_API_KEY"))
//	if err != nil {
//		log.Fatal(err)
//	}
//	customer, err := client.Customers.Create(ctx, &hsrcpay.CustomerCreateParams{Name: "Ada Lovelace"})
//
// Create one client and reuse it: it holds no per-call state.
//
// # Configuration
//
// Pass options to the constructor to change the defaults of every call:
//
//   - [WithDefaultTimeout] limits each attempt (default [DefaultTimeout], 30s).
//   - [WithDefaultMaxRetries] sets the retry budget (default [DefaultMaxRetries], 2).
//   - [WithRetryDelay] sets the base delay of the exponential backoff (default [DefaultRetryDelay], 500ms).
//   - [WithHTTPClient] plugs in your own [net/http.Client], for proxies or tracing transports.
//   - [WithAppInfo] appends "your-app/1.2.0" to the User-Agent.
//   - [WithBaseURL] points the client at another origin, for example a local mock server in tests.
//
// Request options change a single call and win over the client's settings: [WithTimeout], [WithMaxRetries],
// [WithIdempotencyKey] and [WithHeader].
//
// # Context and timeouts
//
// The context bounds the whole call, retries and backoff included. When it is canceled or its deadline passes, the
// call returns the context's error ([context.Canceled] or [context.DeadlineExceeded]), which [Classify] reports as
// [ErrorKindAborted]. The SDK timeout bounds each attempt instead and fails with [*TimeoutError].
//
// # Request fields
//
// Amounts are integers in minor units: 2500 is 25.00. Required request fields are plain values; optional ones are
// pointers, set with [String], [Int], [Int64], [Bool], [Float64] or the generic [Ptr]. A field that the API lets
// you clear by sending null is a [Nullable]: leave it as the zero value to omit it, set [Null] to clear it, or
// [Value] to set it. Free-form [Metadata] holds at most [MaxMetadataKeys] keys.
//
// Params are checked against the API contract before anything is sent. A broken contract returns a
// [*ValidationError] that lists each [ValidationIssue] with its field path.
//
// # Errors
//
// Every error the SDK returns is one of these, possibly wrapped:
//
//   - [*APIError]: the API answered with a non-2xx status. It carries the status, the message, the
//     machine-readable ErrorCode, the RequestID to quote to support and the Retry-After delay.
//   - [*ValidationError]: the arguments were rejected before sending.
//   - [*ConnectionError]: no usable response (DNS, socket, TLS, or a body that is not JSON).
//   - [*TimeoutError]: one attempt ran longer than its timeout.
//   - the context's error, when the caller's context ended.
//   - [ErrWebhookSignature]: a webhook signature did not match.
//
// [Classify] maps any of them to a stable [ErrorKind] (not found, conflict, rate limited, ...), the HTTP status, the
// error code, and whether repeating the call can succeed. [IsKind] and [IsRetryable] are shorthands for it.
//
//	var apiErr *hsrcpay.APIError
//	if errors.As(err, &apiErr) {
//		log.Printf("hsrcpay %d %s (request %s)", apiErr.StatusCode, apiErr.ErrorCode, apiErr.RequestID)
//	}
//
// # Retries and idempotency
//
// A call that fails with a connection error, a timeout, 429, 502, 503 or 504 is retried with exponential backoff
// and jitter, honoring a Retry-After header of up to 8 seconds; a longer wait, such as planned maintenance, is
// returned as the [*APIError] instead. The SDK retries only calls that are safe to repeat:
//
//   - GET, PUT and DELETE are retried.
//   - POST and PATCH are sent once, unless the endpoint honors the Idempotency-Key header and you pass one with
//     [WithIdempotencyKey]. Payment confirmation is such an endpoint, so a confirm with a key survives a lost reply
//     without charging twice.
//
// Use a key that names the operation, for example "confirm-" plus the payment id, and reuse it when you repeat the
// operation yourself.
//
// # Pagination
//
// List methods return one [Page] at a time; [PageParams] picks the page and its size, and [Page.HasMore] tells
// whether another page exists. Each ListAutoPaging method returns an [iter.Seq2] that walks every page for you:
//
//	for customer, err := range client.Customers.ListAutoPaging(ctx, nil) {
//		if err != nil {
//			return err
//		}
//		fmt.Println(customer.ID)
//	}
//
// The iterator fetches the next page only when the loop needs it, and yields an error at most once, as its last
// value. Breaking out of the loop stops the requests.
//
// # Webhooks
//
// HSRCPay signs every delivery with the webhook's secret: the [WebhookSignatureHeader] header holds "sha256=" and
// the hex HMAC-SHA256 of the raw body. In an HTTP handler, [ParseWebhookRequest] reads the body, verifies it and
// returns the [WebhookEvent]. [ConstructWebhookEvent] does the same for a body you already read, and
// [VerifyWebhookSignature] only checks the signature.
//
// Deliveries are retried, and the scheme carries no timestamp, so store [WebhookEvent].ID and skip events you have
// already handled. Answer with a 2xx status and the body "ok"; any other answer counts as a failed delivery.
// [WebhookEventData.UnmarshalObject] decodes the resource of the event into a type of your choice.
//
// Register endpoints and read their delivery log with [Client.Webhooks].
//
// # Versioning
//
// The module follows semantic versioning. [Version] is the SDK version, also sent in the User-Agent header.
package hsrcpay
