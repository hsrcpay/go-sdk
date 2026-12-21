package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"time"
)

// WalletGiftCodeStatus is the state of a gift code.
type WalletGiftCodeStatus string

// Gift code statuses.
const (
	WalletGiftCodeStatusActive   WalletGiftCodeStatus = "active"
	WalletGiftCodeStatusRedeemed WalletGiftCodeStatus = "redeemed"
	WalletGiftCodeStatusDisabled WalletGiftCodeStatus = "disabled"
)

// WalletGiftCode is a single-use code worth a fixed amount of wallet balance.
type WalletGiftCode struct {
	// Object is always "wallet_gift_code".
	Object    string `json:"object"`
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	// Code is the whole code, only in the answer of Create.
	Code      *string  `json:"code"`
	CodeLast4 string   `json:"code_last4"`
	Currency  Currency `json:"currency"`
	// Amount is in minor units. The API sends it as an integer string.
	Amount int64 `json:"amount,string"`
	// GrantKind is nil for a gift card (cash).
	GrantKind        *WalletGrantKind     `json:"grant_kind"`
	CreditExpiresAt  *time.Time           `json:"credit_expires_at"`
	ExpiresAt        *time.Time           `json:"expires_at"`
	Status           WalletGiftCodeStatus `json:"status"`
	RedeemedWalletID *string              `json:"redeemed_wallet_id"`
	RedeemedAt       *time.Time           `json:"redeemed_at"`
	Metadata         Metadata             `json:"metadata"`
	CreatedAt        time.Time            `json:"created_at"`
	UpdatedAt        time.Time            `json:"updated_at"`
}

// WalletGiftCodeCreateParams issues a gift code.
type WalletGiftCodeCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID *string  `json:"-" query:"account_id"`
	Currency  Currency `json:"currency"`
	// Amount is a positive amount in minor units.
	Amount int64 `json:"amount"`
	// GrantKind makes the credit a grant: spent first, never paid out. Leave it nil for a gift card (cash).
	GrantKind *WalletGrantKind `json:"grant_kind,omitempty"`
	// CreditExpiresAt is when the credited grant expires; only with GrantKind.
	CreditExpiresAt *time.Time `json:"credit_expires_at,omitempty"`
	// ExpiresAt is the last moment the code can be redeemed.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Metadata  Metadata   `json:"metadata,omitempty"`
}

func (p *WalletGiftCodeCreateParams) validate(v *validation) {
	checkoutValidateCurrency(v, "currency", p.Currency, true)
	walletAmountOK(v, "amount", p.Amount)
	if p.GrantKind != nil {
		walletGrantKindOK(v, "grant_kind", *p.GrantKind)
	}
	v.metadata("metadata", p.Metadata)
}

// WalletGiftCodeListParams filters the gift code list.
type WalletGiftCodeListParams struct {
	PageParams
	// AccountID defaults to the key's account.
	AccountID *string               `query:"account_id"`
	Status    *WalletGiftCodeStatus `query:"status"`
}

func (p *WalletGiftCodeListParams) validate(v *validation) {
	p.validatePage(v)
	if p.Status != nil {
		v.oneOf("status", string(*p.Status), string(WalletGiftCodeStatusActive), string(WalletGiftCodeStatusRedeemed),
			string(WalletGiftCodeStatusDisabled))
	}
}

// WalletGiftCodesService issues gift codes. [WalletsService.Redeem] spends one.
type WalletGiftCodesService struct{ b *backend }

func newWalletGiftCodesService(b *backend) *WalletGiftCodesService {
	return &WalletGiftCodesService{b: b}
}

// Create issues a single-use code worth a fixed amount. The code is only in this answer.
func (s *WalletGiftCodesService) Create(ctx context.Context, params *WalletGiftCodeCreateParams, opts ...RequestOption) (*WalletGiftCode, error) {
	if params == nil {
		params = &WalletGiftCodeCreateParams{}
	}
	return call[WalletGiftCode](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallet-gift-codes"},
		query: params, body: params, params: params, label: "walletGiftCodes.create params",
	}, opts)
}

// List returns one page of gift codes, newest first.
func (s *WalletGiftCodesService) List(ctx context.Context, params *WalletGiftCodeListParams, opts ...RequestOption) (*Page[WalletGiftCode], error) {
	return callPage[WalletGiftCode](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "wallet-gift-codes"},
		query: params, params: params, label: "walletGiftCodes.list params",
	}, opts)
}

// ListAutoPaging iterates over every gift code from the page params selects, fetching pages as needed.
func (s *WalletGiftCodesService) ListAutoPaging(ctx context.Context, params *WalletGiftCodeListParams, opts ...RequestOption) iter.Seq2[WalletGiftCode, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[WalletGiftCode], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Disable switches an unused code off, forever.
func (s *WalletGiftCodesService) Disable(ctx context.Context, giftCodeID string, opts ...RequestOption) (*WalletGiftCode, error) {
	return call[WalletGiftCode](ctx, s.b, &request{method: http.MethodPost, segments: []string{"v1", "wallet-gift-codes", giftCodeID, "disable"}}, opts)
}
