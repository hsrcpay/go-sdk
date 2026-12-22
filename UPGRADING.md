# Upgrading from 1.0.0-rc.1 and rc.2

The SDK is now generated from the HSRCPay OpenAPI document with sdkgen. It covers the current API, including customer
wallets, and changes the Go surface.

| Before | Now |
|---|---|
| `client.Customers.Get(ctx, id)` | `client.Customers.Retrieve(ctx, id, nil)` |
| `CheckoutSessions.GetByToken` | `CheckoutSessions.RetrieveByToken` |
| `PaymentCreateParams`, `CustomerListParams` | `CreatePaymentParams`, `ListCustomersParams` (verb first) |
| `hsrcpay.String(x)`, `Int64(x)`, `Bool(x)` | `hsrcpay.Ptr(x)` |
| `hsrcpay.Value(x)` for a nullable field | `hsrcpay.NullableOf(x)` |
| `CurrencyTRY` | `CurrencyTry` |
| `PageParams{Page, Limit}` embedded in list params | `Page` and `Limit` fields, `*float64` |
| `page.HasMore()` | `page.HasNextPage()` |
| `CardPaymentMethod(Card{PAN, CVV})` | `NewPaymentMethod{Type: NewPaymentMethodTypeCard, Data: CardData{Pan, Cvv}}` |
| `HostedCardPaymentMethod()` | `HostedPaymentMethod{Type: "card", Hosted: true}` |
| `*APIError`, `ErrorCode` | `*Error`, `Code` |
| `Classify(err).Kind`, `IsKind(err, kind)` | `KindOf(err)`, or `errors.Is(err, ErrConflict)` |
| `ValidationError.Issues[i].Path` | `ValidationError.Issues` is a list of messages |
| `WithDefaultTimeout`, `WithDefaultMaxRetries` | `WithTimeout`, `WithMaxRetries` (client and call) |
| `WithAppInfo` | removed; set a header with `WithHeader` |
| `ParseWebhookRequest(r, secret)` | read the body, then `ConstructWebhookEvent[T](body, WebhookSignature(r.Header), secret)` |
| `VerifyWebhookSignature` returns a bool | returns an error |
| `time.Time` timestamps | ISO 8601 strings |
| `int64` response amounts | `float64`, or a string on wallets, as the API sends them |
| `prepared.Payment.ID` | `*prepared.CheckoutSession.PaymentID` |
| No retry of `POST` calls without your own key | Calls the API deduplicates get a random `Idempotency-Key` and are retried |
