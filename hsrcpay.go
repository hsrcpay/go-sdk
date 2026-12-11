// Package hsrcpay is the official Go SDK for HSRCPay, the payment orchestration platform.
//
// Create a [Client] with a secret key on your server, or a [PublicClient] with a publishable key for the hosted
// checkout steps. Every call takes a [context.Context] first, returns typed values, and fails with an error you can
// inspect with [errors.As] (for example [*APIError]) or summarize with [Classify].
//
//	client, err := hsrcpay.NewClient(os.Getenv("HSRCPAY_API_KEY"))
//	if err != nil {
//		log.Fatal(err)
//	}
//	customer, err := client.Customers.Create(ctx, &hsrcpay.CustomerCreateParams{Name: "Ada Lovelace"})
//
// Amounts are integers in minor units (2500 is 25.00). Optional request fields are pointers: set them with [String],
// [Int64], [Bool] or [Ptr]. A field that the API lets you clear with null is a [Nullable].
package hsrcpay

import (
	"bytes"
	"encoding/json"
)

// Version is the SDK version, sent in the User-Agent header.
const Version = "1.0.0-rc.1" // x-release-please-version

// Ptr returns a pointer to v. Use it for optional request fields.
func Ptr[T any](v T) *T { return &v }

// String returns a pointer to v.
func String(v string) *string { return &v }

// Int returns a pointer to v.
func Int(v int) *int { return &v }

// Int64 returns a pointer to v.
func Int64(v int64) *int64 { return &v }

// Float64 returns a pointer to v.
func Float64(v float64) *float64 { return &v }

// Bool returns a pointer to v.
func Bool(v bool) *bool { return &v }

// Metadata is free-form key-value data stored on a resource. The API accepts at most 100 keys.
type Metadata = map[string]any

// MaxMetadataKeys is the most keys a [Metadata] map may hold.
const MaxMetadataKeys = 100

// Currency is an ISO 4217 currency code.
type Currency string

// Currencies the API accepts.
const (
	CurrencyUSD Currency = "USD"
	CurrencyTRY Currency = "TRY"
	CurrencyEUR Currency = "EUR"
	CurrencyGBP Currency = "GBP"
)

// Nullable is a request field with three states: left out (the zero value), explicitly null ([Null]) or set
// ([Value]). Use it where sending null clears a stored value. Tag the field `json:",omitzero"`.
type Nullable[T any] struct {
	value T
	state uint8 // 0 unset, 1 null, 2 value
}

// Value returns a [Nullable] that holds v.
func Value[T any](v T) Nullable[T] { return Nullable[T]{value: v, state: 2} }

// Null returns a [Nullable] that is sent as JSON null.
func Null[T any]() Nullable[T] { return Nullable[T]{state: 1} }

// IsZero reports whether the field is left out. encoding/json calls it for `omitzero`.
func (n Nullable[T]) IsZero() bool { return n.state == 0 }

// IsNull reports whether the field is sent as null.
func (n Nullable[T]) IsNull() bool { return n.state == 1 }

// Get returns the value and whether one is set.
func (n Nullable[T]) Get() (T, bool) { return n.value, n.state == 2 }

// MarshalJSON writes null or the value.
func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if n.state != 2 {
		return []byte("null"), nil
	}
	return json.Marshal(n.value)
}

// UnmarshalJSON reads null or a value.
func (n *Nullable[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*n = Null[T]()
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*n = Value(v)
	return nil
}
