package hsrcpay

import (
	"context"
	"net/http"
	"time"
)

// TransactionPaymentMethod is a payment method as a transaction shows it: kind, method key and display fields;
// never card data.
type TransactionPaymentMethod struct {
	// Object is always "payment_method".
	Object     string              `json:"object"`
	ID         string              `json:"id"`
	AccountID  string              `json:"account_id"`
	CustomerID *string             `json:"customer_id"`
	Kind       PreferredMethodKind `json:"kind"`
	// MethodKey is for example `card:visa`.
	MethodKey     string  `json:"method_key"`
	DisplayBrand  *string `json:"display_brand"`
	DisplaySuffix *string `json:"display_suffix"`
	// Status is `ACTIVE` or `INACTIVE`.
	Status  string  `json:"status"`
	IsGuest bool    `json:"is_guest"`
	Country *string `json:"country"`
	// Details are kind-specific public details (card brand and expiry, wallet brand, crypto asset, ...).
	Details        map[string]any `json:"details"`
	SavePreference map[string]any `json:"save_preference"`
	Metadata       Metadata       `json:"metadata"`
	Deleted        bool           `json:"deleted"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

// TransactionPaymentProviderConfig is a provider config as a transaction shows it: identity and state only, never
// credentials.
type TransactionPaymentProviderConfig struct {
	// Object is always "payment_provider_config".
	Object             string    `json:"object"`
	ID                 string    `json:"id"`
	AccountID          string    `json:"account_id"`
	Name               string    `json:"name"`
	ProviderIdentifier string    `json:"provider_identifier"`
	Status             string    `json:"status"`
	Deleted            bool      `json:"deleted"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// TransactionPaymentProvider names a provider used by a transaction.
type TransactionPaymentProvider struct {
	// Object is always "payment_provider".
	Object     string `json:"object"`
	Identifier string `json:"identifier"`
	Name       string `json:"name"`
}

// Transaction is the payment context of one payment: the payment and the methods, configs and providers used by
// its charge attempts.
type Transaction struct {
	// Payment has the same shape as [PaymentsService.Get] returns.
	Payment                Payment                            `json:"payment"`
	PaymentMethods         []TransactionPaymentMethod         `json:"payment_methods"`
	PaymentProviderConfigs []TransactionPaymentProviderConfig `json:"payment_provider_configs"`
	PaymentProviders       []TransactionPaymentProvider       `json:"payment_providers"`
}

// TransactionsService reads payment contexts.
type TransactionsService struct{ b *backend }

func newTransactionsService(b *backend) *TransactionsService { return &TransactionsService{b: b} }

// Get looks up by payment id, not by transaction id: a transaction is the payment context of one payment.
func (s *TransactionsService) Get(ctx context.Context, paymentID string, opts ...RequestOption) (*Transaction, error) {
	return call[Transaction](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "transactions", paymentID}}, opts)
}
