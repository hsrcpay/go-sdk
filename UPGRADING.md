# Upgrading from 1.0.0-rc.3

| Before | Now |
|---|---|
| `any` amounts on `CheckoutSessions.UpdateAmount`, customer credits (`MaxAmount` on apply), pending invoice items and invoice lines (also `UnitAmount`) | integers in minor units: `int64`, `*int64` or `Nullable[int64]` |
| `any` for `FixedAmount`, `CustomerInputMin`, `CustomerInputMax`, `CustomerInputPreset` on payment links | `*string` of digits: `hsrcpay.Ptr("2900")` |
| `IncludeStats`, `IncludeArchived` as `*string` | `*bool`: `hsrcpay.Ptr(true)` |
| `Guest`, `HasActiveSubscription` in `ListCustomersParams` as `*string` | `*BooleanText`: `hsrcpay.Ptr(hsrcpay.BooleanTextTrue)` |
| `RetrievePaymentProviderParamsSandboxMode` | `BooleanText` |
| `Account.Update` returns `*Account` | returns `*AccountUpdateResult`, without the requirement fields |
| `Address`, `City`, `State`, `Zip` in `UpdateCustomerParams` (the API ignored them) | `Customers.Addresses.Create` and `Customers.Addresses.Update` |
| `Name`, `Phone`, `Country` in `UpdateCustomerParams` as `*string` | `Nullable[string]`: `hsrcpay.NullableOf("Ada")`, or `hsrcpay.Null[string]()` to clear |
| `Nullable[any]` for `BillingCycleAnchor` on subscriptions, `PeriodStart` and `PeriodEnd` on invoice lines | `Nullable[string]`: ISO 8601 text with `Z` or a UTC offset |
| `Card` in `ConfirmPaymentParamsPreferences` as `*CreatePaymentParamsPreferencesCard` | `*ConfirmPaymentParamsPreferencesCard`, where `Authentication` is a required value |
| A `false` query flag is left out | It is sent as `false`; leave the field nil to send nothing |
| Only the top level of the params was checked | Nested structs are checked too, before anything is sent |

`CustomerInputMin` and `CustomerInputMax` in `UpdatePaymentLinkParams` are `Nullable[string]`; `hsrcpay.Null[string]()`
removes the limit. `Account.Retrieve` also returns `RequirementsStatus`, `Requirements` and `PartnerSuspension`. New methods:
`Payments.LookupCard` and `Account.Requirements.List`, `Retrieve` and `Submit`.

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
