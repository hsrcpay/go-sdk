// Package hsrcpay is the official Go SDK for HSRCPay, the payment orchestration platform: payments, checkout
// sessions, payment links, customer wallets, subscriptions, invoices, entitlements, metering and webhooks.
//
// The SDK uses only the standard library, needs Go 1.24 or newer, and is safe for concurrent use. The import path
// ends in go-sdk; the package name is hsrcpay:
//
//	import hsrcpay "github.com/hsrcpay/go-sdk"
//
// # Clients and API keys
//
//   - [NewClient] takes a secret key (sk_live_... or sk_test_...). Use it on your server only.
//   - [NewClientFromEnv] reads that key from HSRCPAY_API_KEY.
//   - [NewPublicClient] takes a publishable key (pk_live_... or pk_test_...), which can only drive the hosted
//     checkout flow.
//
// Each constructor refuses the other kind of key before any request is sent. A key that contains _test_ works in the
// sandbox ([IsTestKey]); there is no separate environment option. Create one client and reuse it.
//
// # Options
//
// The same options configure a client or a single call, and a call's option wins: [WithTimeout], [WithMaxRetries],
// [WithRetryDelay], [WithHeader], [WithIdempotencyKey] and [WithResponseInto]. [WithHTTPClient] and [WithBaseURL]
// plug in your own transport or a local test server.
//
// The context bounds the whole call, retries and backoff included. The timeout bounds each attempt and fails with
// [*TimeoutError].
//
// # Request fields
//
// Amounts are integers in minor units: 2500 is 25.00. Optional fields are pointers, set with [Ptr]. A field the API
// lets you clear is a [Nullable]: leave it as the zero value to omit it, use [Null] to clear it or [NullableOf] to set
// it. An optional list or map is left out when it is nil, and sent when it is empty.
//
// # Errors
//
//   - [*Error]: the API answered with a non-2xx status. Match its class with [errors.Is] and [ErrNotFound],
//     [ErrConflict], [ErrRateLimit] and the like.
//   - [*ValidationError]: the arguments break the API contract; nothing was sent.
//   - [*ConnectionError] and [*TimeoutError]: no usable reply.
//   - [*WebhookSignatureError]: a webhook signature did not match.
//
// [KindOf] maps any of them to a stable [ErrorKind] and [IsRetryable] tells whether repeating the call can succeed.
//
// # Retries and idempotency
//
// Connection errors, timeouts, 429, 502, 503 and 504 are retried with exponential backoff, honoring a short
// Retry-After. GET, PUT, DELETE and every POST the API deduplicates are retried: such a POST carries an Idempotency-Key,
// yours from [WithIdempotencyKey] or a random one. PATCH is sent once.
//
// # Pagination
//
// List methods return one [Page]. Each ListAutoPaging method returns an iterator over every item of every page and
// yields an error at most once, as its last value.
//
// # Webhooks
//
// [ConstructWebhookEvent] verifies the X-Hsrcpay-Signature header (read it with [WebhookSignature]) against the raw
// body and decodes the event into your type; [VerifyWebhookSignature] only verifies. Deliveries are retried, so store the
// event id and skip events you have already handled. Answer with a 2xx status and the body "ok".
package hsrcpay
