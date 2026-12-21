package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"time"
)

// RefundReason says why a payment is refunded.
type RefundReason string

// Refund reasons.
const (
	RefundReasonDefault         RefundReason = "DEFAULT"
	RefundReasonCustomerRequest RefundReason = "CUSTOMER_REQUEST"
	RefundReasonRestock         RefundReason = "RESTOCK"
	RefundReasonFraud           RefundReason = "FRAUD"
	RefundReasonOther           RefundReason = "OTHER"
)

func refundsValidateReason(v *validation, path string, reason RefundReason) {
	v.required(path, string(reason))
	v.oneOf(path, string(reason), string(RefundReasonDefault), string(RefundReasonCustomerRequest),
		string(RefundReasonRestock), string(RefundReasonFraud), string(RefundReasonOther))
}

// RefundTarget is where a refund sends the money.
type RefundTarget string

// Refund targets.
const (
	// RefundTargetOriginal: back to the card or method that paid, and to the wallet for its part.
	RefundTargetOriginal RefundTarget = "original"
	// RefundTargetWallet: the customer gets the money as wallet balance; nothing is asked from the provider.
	RefundTargetWallet RefundTarget = "wallet"
)

// RefundStatus is the state of a refund. Unknown values from the API decode as they are.
type RefundStatus string

// Refund statuses.
const (
	RefundStatusCreated    RefundStatus = "CREATED"
	RefundStatusProcessing RefundStatus = "PROCESSING"
	RefundStatusCompleted  RefundStatus = "COMPLETED"
	RefundStatusFailed     RefundStatus = "FAILED"
)

// RefundDestination is where the funds of a crypto refund go. Network must match the payment's network. The same
// type is the Destination of [PaymentRefundParams].
type RefundDestination struct {
	Address string  `json:"address"`
	Network string  `json:"network"`
	Asset   *string `json:"asset,omitempty"`
	// Memo is the memo or destination tag.
	Memo *string `json:"memo,omitempty"`
}

// Refund is a refund of a payment. Amounts are integers in minor units.
type Refund struct {
	// Object is always "refund".
	Object string `json:"object"`
	ID     string `json:"id"`
	// ChargeID is the refunded charge; empty for the part of a payment a wallet paid.
	ChargeID  string       `json:"charge_id"`
	PaymentID *string      `json:"payment_id"`
	Target    RefundTarget `json:"target"`
	// WalletID is the wallet that got the money, or nil.
	WalletID *string      `json:"wallet_id"`
	Status   RefundStatus `json:"status"`
	// Reason is one of the RefundReason constants.
	Reason      RefundReason `json:"reason"`
	ReasonOther *string      `json:"reason_other"`
	Metadata    Metadata     `json:"metadata"`
	Amount      int64        `json:"amount"`
	Currency    Currency     `json:"currency"`
	// Destination is where a crypto refund was sent; nil otherwise.
	Destination *RefundDestination `json:"destination"`
	// AssetAmount is the crypto refund amount in the asset's own units, as a decimal string; nil otherwise.
	AssetAmount *string `json:"asset_amount"`
	// Rate is presentment units per asset unit of a crypto refund, as a decimal string; nil otherwise.
	Rate            *string `json:"rate"`
	ProviderQuoteID *string `json:"provider_quote_id"`
	// OverpayReturn is true when the refund returns only the overpaid part of a crypto payment.
	OverpayReturn bool      `json:"overpay_return"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// RefundListParams filters the refund list.
type RefundListParams struct {
	PageParams
	AccountID *string `query:"account_id"`
	PaymentID *string `query:"payment_id"`
	ChargeID  *string `query:"charge_id"`
}

func (p *RefundListParams) validate(v *validation) { p.validatePage(v) }

// RefundsService reads refunds. Refund a payment with [PaymentsService.Refund].
type RefundsService struct{ b *backend }

func newRefundsService(b *backend) *RefundsService { return &RefundsService{b: b} }

// Get returns a refund.
func (s *RefundsService) Get(ctx context.Context, refundID string, opts ...RequestOption) (*Refund, error) {
	return call[Refund](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "refunds", refundID}}, opts)
}

// List returns one page of refunds.
func (s *RefundsService) List(ctx context.Context, params *RefundListParams, opts ...RequestOption) (*Page[Refund], error) {
	return callPage[Refund](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "refunds"},
		query: params, params: params, label: "refunds.list params",
	}, opts)
}

// ListAutoPaging iterates over every refund from the page params selects, fetching pages as needed.
func (s *RefundsService) ListAutoPaging(ctx context.Context, params *RefundListParams, opts ...RequestOption) iter.Seq2[Refund, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Refund], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}
