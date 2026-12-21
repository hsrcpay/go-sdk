package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"time"
)

// WalletStatus is the state of a wallet.
type WalletStatus string

// Wallet statuses.
const (
	WalletStatusActive WalletStatus = "active"
	// WalletStatusFrozen stops debits and new holds. Credits and closing open holds still work.
	WalletStatusFrozen   WalletStatus = "frozen"
	WalletStatusArchived WalletStatus = "archived"
)

// WalletGrantKind says why balance was given instead of paid for.
type WalletGrantKind string

// Wallet grant kinds.
const (
	WalletGrantKindPromotion     WalletGrantKind = "promotion"
	WalletGrantKindBillingCredit WalletGrantKind = "billing_credit"
)

// WalletTransactionType is what a ledger row did.
type WalletTransactionType string

// Wallet transaction types.
const (
	WalletTransactionTypeCredit   WalletTransactionType = "credit"
	WalletTransactionTypeDebit    WalletTransactionType = "debit"
	WalletTransactionTypeHold     WalletTransactionType = "hold"
	WalletTransactionTypeCapture  WalletTransactionType = "capture"
	WalletTransactionTypeRelease  WalletTransactionType = "release"
	WalletTransactionTypeReversal WalletTransactionType = "reversal"
	WalletTransactionTypeExpire   WalletTransactionType = "expire"
)

// WalletTransactionOrigin says who wrote a ledger row or a hold: an API call or the platform.
type WalletTransactionOrigin string

// Wallet transaction origins.
const (
	WalletTransactionOriginAPI    WalletTransactionOrigin = "api"
	WalletTransactionOriginSystem WalletTransactionOrigin = "system"
)

// WalletHoldStatus is the state of a hold.
type WalletHoldStatus string

// Wallet hold statuses.
const (
	WalletHoldStatusOpen     WalletHoldStatus = "open"
	WalletHoldStatusCaptured WalletHoldStatus = "captured"
	WalletHoldStatusReleased WalletHoldStatus = "released"
	WalletHoldStatusExpired  WalletHoldStatus = "expired"
)

// WalletAutoTopUpStatus is the state of an automatic top-up.
type WalletAutoTopUpStatus string

// Automatic top-up statuses.
const (
	WalletAutoTopUpStatusActive WalletAutoTopUpStatus = "active"
	WalletAutoTopUpStatusPaused WalletAutoTopUpStatus = "paused"
)

// Wallet is a customer's prepaid balance in one currency, spendable only on the account's payments, invoices and
// subscriptions. Amounts are minor units; the API sends them as integer strings.
type Wallet struct {
	// Object is always "wallet".
	Object     string       `json:"object"`
	ID         string       `json:"id"`
	AccountID  string       `json:"account_id"`
	CustomerID *string      `json:"customer_id"`
	Currency   Currency     `json:"currency"`
	Name       *string      `json:"name"`
	Status     WalletStatus `json:"status"`
	Balance    int64        `json:"balance,string"`
	Held       int64        `json:"held,string"`
	// Available is Balance minus Held.
	Available int64 `json:"available,string"`
	// Granted is the part of Balance that was given, not paid for.
	Granted    int64      `json:"granted,string"`
	Sequence   int64      `json:"sequence"`
	Metadata   Metadata   `json:"metadata"`
	ArchivedAt *time.Time `json:"archived_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// WalletTransactionAllocation is the part of a ledger row that came from or went to a grant.
type WalletTransactionAllocation struct {
	GrantID string `json:"grant_id"`
	Amount  int64  `json:"amount,string"`
}

// WalletTransaction is one row of a wallet's ledger. Amounts are minor units.
type WalletTransaction struct {
	// Object is always "wallet_transaction".
	Object                string                        `json:"object"`
	ID                    string                        `json:"id"`
	WalletID              string                        `json:"wallet_id"`
	Sequence              int64                         `json:"sequence"`
	Type                  WalletTransactionType         `json:"type"`
	Amount                int64                         `json:"amount,string"`
	BalanceAfter          int64                         `json:"balance_after,string"`
	HeldAfter             int64                         `json:"held_after,string"`
	HoldID                *string                       `json:"hold_id"`
	ReversesTransactionID *string                       `json:"reverses_transaction_id"`
	Allocations           []WalletTransactionAllocation `json:"allocations"`
	Origin                WalletTransactionOrigin       `json:"origin"`
	CustomerID            *string                       `json:"customer_id"`
	IdempotencyKey        *string                       `json:"idempotency_key"`
	SourceType            *string                       `json:"source_type"`
	SourceID              *string                       `json:"source_id"`
	Description           *string                       `json:"description"`
	Metadata              Metadata                      `json:"metadata"`
	CreatedAt             time.Time                     `json:"created_at"`
}

// WalletGrant is balance that was given: spent first, never paid out, gone after ExpiresAt.
type WalletGrant struct {
	// Object is always "wallet_grant".
	Object    string          `json:"object"`
	ID        string          `json:"id"`
	WalletID  string          `json:"wallet_id"`
	Kind      WalletGrantKind `json:"kind"`
	Amount    int64           `json:"amount,string"`
	Remaining int64           `json:"remaining,string"`
	ExpiresAt *time.Time      `json:"expires_at"`
	CreatedAt time.Time       `json:"created_at"`
}

// WalletHold is a reserved part of the balance.
type WalletHold struct {
	// Object is always "wallet_hold".
	Object         string                  `json:"object"`
	ID             string                  `json:"id"`
	WalletID       string                  `json:"wallet_id"`
	Amount         int64                   `json:"amount,string"`
	CapturedAmount int64                   `json:"captured_amount,string"`
	Status         WalletHoldStatus        `json:"status"`
	Origin         WalletTransactionOrigin `json:"origin"`
	IdempotencyKey *string                 `json:"idempotency_key"`
	SourceType     *string                 `json:"source_type"`
	SourceID       *string                 `json:"source_id"`
	Description    *string                 `json:"description"`
	Metadata       Metadata                `json:"metadata"`
	ExpiresAt      *time.Time              `json:"expires_at"`
	ClosedAt       *time.Time              `json:"closed_at"`
	CreatedAt      time.Time               `json:"created_at"`
	UpdatedAt      time.Time               `json:"updated_at"`
}

// WalletAutoTopUp charges a saved payment method when the available balance falls below Threshold.
type WalletAutoTopUp struct {
	// Object is always "wallet_auto_top_up".
	Object           string                `json:"object"`
	ID               string                `json:"id"`
	WalletID         string                `json:"wallet_id"`
	AccountID        string                `json:"account_id"`
	PaymentMethodID  string                `json:"payment_method_id"`
	Threshold        int64                 `json:"threshold,string"`
	Amount           int64                 `json:"amount,string"`
	MonthlyLimit     *int64                `json:"monthly_limit,string"`
	ChargedThisMonth int64                 `json:"charged_this_month,string"`
	Status           WalletAutoTopUpStatus `json:"status"`
	FailureCount     int                   `json:"failure_count"`
	FailureCode      *string               `json:"failure_code"`
	NextAttemptAt    *time.Time            `json:"next_attempt_at"`
	// PaymentID is the top-up payment that is running now.
	PaymentID *string   `json:"payment_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// WalletStatement is what moved in a wallet between two times.
type WalletStatement struct {
	// Object is always "wallet_statement".
	Object           string     `json:"object"`
	WalletID         string     `json:"wallet_id"`
	Currency         Currency   `json:"currency"`
	From             *time.Time `json:"from"`
	To               *time.Time `json:"to"`
	OpeningBalance   int64      `json:"opening_balance,string"`
	ClosingBalance   int64      `json:"closing_balance,string"`
	Credited         int64      `json:"credited,string"`
	Debited          int64      `json:"debited,string"`
	Expired          int64      `json:"expired,string"`
	Reversed         int64      `json:"reversed,string"`
	TransactionCount int64      `json:"transaction_count"`
}

func walletAmountOK(v *validation, path string, amount int64) {
	if amount <= 0 {
		v.add(path, "must be a positive integer")
	}
}

func walletGrantKindOK(v *validation, path string, kind WalletGrantKind) {
	v.required(path, string(kind))
	v.oneOf(path, string(kind), string(WalletGrantKindPromotion), string(WalletGrantKindBillingCredit))
}

// WalletCreateParams opens a wallet.
type WalletCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID  *string  `json:"-" query:"account_id"`
	Currency   Currency `json:"currency"`
	CustomerID *string  `json:"customer_id,omitempty"`
	Name       *string  `json:"name,omitempty"`
	Metadata   Metadata `json:"metadata,omitempty"`
}

func (p *WalletCreateParams) validate(v *validation) {
	checkoutValidateCurrency(v, "currency", p.Currency, true)
	paymentsNonEmpty(v, "customer_id", p.CustomerID)
	paymentsNonEmpty(v, "name", p.Name)
	v.metadata("metadata", p.Metadata)
}

// WalletListParams filters the wallet list. Archived wallets are left out unless IncludeArchived is true.
type WalletListParams struct {
	PageParams
	// AccountID defaults to the key's account.
	AccountID       *string       `query:"account_id"`
	CustomerID      *string       `query:"customer_id"`
	Currency        *Currency     `query:"currency"`
	Status          *WalletStatus `query:"status"`
	IncludeArchived *bool         `query:"include_archived"`
}

func (p *WalletListParams) validate(v *validation) {
	p.validatePage(v)
	if p.Currency != nil {
		checkoutValidateCurrency(v, "currency", *p.Currency, false)
	}
	if p.Status != nil {
		v.oneOf("status", string(*p.Status), string(WalletStatusActive), string(WalletStatusFrozen), string(WalletStatusArchived))
	}
}

// WalletUpdateParams changes the name, customer link or metadata. The customer link cannot change while a hold is
// open.
type WalletUpdateParams struct {
	Name       Nullable[string] `json:"name,omitzero"`
	CustomerID Nullable[string] `json:"customer_id,omitzero"`
	Metadata   Metadata         `json:"metadata,omitempty"`
}

func (p *WalletUpdateParams) validate(v *validation) {
	if name, ok := p.Name.Get(); ok {
		v.required("name", name)
	}
	if id, ok := p.CustomerID.Get(); ok {
		v.required("customer_id", id)
	}
	v.metadata("metadata", p.Metadata)
}

// WalletGrantParams makes a credit a grant.
type WalletGrantParams struct {
	Kind      WalletGrantKind `json:"kind"`
	ExpiresAt *time.Time      `json:"expires_at,omitempty"`
}

// WalletCreditParams adds to a wallet.
type WalletCreditParams struct {
	// Amount is a positive amount in minor units.
	Amount int64 `json:"amount"`
	// IdempotencyKey is unique per wallet, over movements and holds. The same request with the same key returns the
	// first result; another request with it answers 409.
	IdempotencyKey string   `json:"idempotency_key"`
	SourceType     *string  `json:"source_type,omitempty"`
	SourceID       *string  `json:"source_id,omitempty"`
	Description    *string  `json:"description,omitempty"`
	Metadata       Metadata `json:"metadata,omitempty"`
	// Grant credits given balance instead of cash.
	Grant *WalletGrantParams `json:"grant,omitempty"`
}

func (p *WalletCreditParams) validate(v *validation) {
	walletAmountOK(v, "amount", p.Amount)
	v.required("idempotency_key", p.IdempotencyKey)
	if p.Grant != nil {
		walletGrantKindOK(v, "grant.kind", p.Grant.Kind)
	}
	v.metadata("metadata", p.Metadata)
}

// WalletDebitParams spends from a wallet.
type WalletDebitParams struct {
	// Amount is a positive amount in minor units.
	Amount int64 `json:"amount"`
	// IdempotencyKey is unique per wallet, see [WalletCreditParams].
	IdempotencyKey string   `json:"idempotency_key"`
	SourceType     *string  `json:"source_type,omitempty"`
	SourceID       *string  `json:"source_id,omitempty"`
	Description    *string  `json:"description,omitempty"`
	Metadata       Metadata `json:"metadata,omitempty"`
}

func (p *WalletDebitParams) validate(v *validation) {
	walletAmountOK(v, "amount", p.Amount)
	v.required("idempotency_key", p.IdempotencyKey)
	v.metadata("metadata", p.Metadata)
}

// WalletRedeemParams redeems a gift code.
type WalletRedeemParams struct {
	// Code is the code as the customer typed it; case, dashes and spaces do not matter.
	Code string `json:"code"`
}

func (p *WalletRedeemParams) validate(v *validation) { v.required("code", p.Code) }

// WalletTransferCreditsParams moves invoice credit of the wallet's customer into the wallet.
type WalletTransferCreditsParams struct {
	// Amount is a positive amount in minor units.
	Amount int64 `json:"amount"`
	// IdempotencyKey is unique per wallet, see [WalletCreditParams].
	IdempotencyKey string `json:"idempotency_key"`
}

func (p *WalletTransferCreditsParams) validate(v *validation) {
	walletAmountOK(v, "amount", p.Amount)
	v.required("idempotency_key", p.IdempotencyKey)
}

// WalletStatementParams selects the period of a statement: From is part of it, To is not. Without them the period is
// the wallet's whole life.
type WalletStatementParams struct {
	From *time.Time `query:"from"`
	To   *time.Time `query:"to"`
}

func (p *WalletStatementParams) validate(*validation) {}

// WalletTransactionListParams selects ledger rows created from From up to To.
type WalletTransactionListParams struct {
	PageParams
	From *time.Time `query:"from"`
	To   *time.Time `query:"to"`
}

func (p *WalletTransactionListParams) validate(v *validation) { p.validatePage(v) }

// WalletTransactionReverseParams undoes a ledger row.
type WalletTransactionReverseParams struct {
	// Amount defaults to everything not reversed yet.
	Amount *int64 `json:"amount,omitempty"`
	// IdempotencyKey is unique per wallet, see [WalletCreditParams].
	IdempotencyKey string   `json:"idempotency_key"`
	Description    *string  `json:"description,omitempty"`
	Metadata       Metadata `json:"metadata,omitempty"`
}

func (p *WalletTransactionReverseParams) validate(v *validation) {
	if p.Amount != nil {
		walletAmountOK(v, "amount", *p.Amount)
	}
	v.required("idempotency_key", p.IdempotencyKey)
	v.metadata("metadata", p.Metadata)
}

// WalletHoldCreateParams reserves a part of the available balance.
type WalletHoldCreateParams struct {
	// Amount is a positive amount in minor units.
	Amount int64 `json:"amount"`
	// IdempotencyKey is unique per wallet, see [WalletCreditParams].
	IdempotencyKey string   `json:"idempotency_key"`
	SourceType     *string  `json:"source_type,omitempty"`
	SourceID       *string  `json:"source_id,omitempty"`
	Description    *string  `json:"description,omitempty"`
	Metadata       Metadata `json:"metadata,omitempty"`
	// ExpiresAt frees the hold when it is still open then. Default: never.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

func (p *WalletHoldCreateParams) validate(v *validation) {
	walletAmountOK(v, "amount", p.Amount)
	v.required("idempotency_key", p.IdempotencyKey)
	v.metadata("metadata", p.Metadata)
}

// WalletHoldListParams filters the holds of a wallet.
type WalletHoldListParams struct {
	PageParams
	Status *WalletHoldStatus `query:"status"`
}

func (p *WalletHoldListParams) validate(v *validation) {
	p.validatePage(v)
	if p.Status != nil {
		v.oneOf("status", string(*p.Status), string(WalletHoldStatusOpen), string(WalletHoldStatusCaptured),
			string(WalletHoldStatusReleased), string(WalletHoldStatusExpired))
	}
}

// WalletHoldCaptureParams debits a hold.
type WalletHoldCaptureParams struct {
	// Amount defaults to the whole hold; a smaller amount frees the rest.
	Amount *int64 `json:"amount,omitempty"`
}

func (p *WalletHoldCaptureParams) validate(v *validation) {
	if p.Amount != nil {
		walletAmountOK(v, "amount", *p.Amount)
	}
}

// WalletAutoTopUpUpdateParams creates or replaces the automatic top-up of a wallet.
type WalletAutoTopUpUpdateParams struct {
	// PaymentMethodID is a reusable payment method saved by the wallet's customer. It is charged without asking them
	// again, so you need their agreement.
	PaymentMethodID string `json:"payment_method_id"`
	// Threshold in minor units: a top-up starts when the available balance is below it.
	Threshold int64 `json:"threshold"`
	// Amount in minor units added by one top-up.
	Amount int64 `json:"amount"`
	// MonthlyLimit is the most it may charge in one UTC month. Leave it nil for no limit.
	MonthlyLimit *int64 `json:"monthly_limit,omitempty"`
}

func (p *WalletAutoTopUpUpdateParams) validate(v *validation) {
	v.required("payment_method_id", p.PaymentMethodID)
	walletAmountOK(v, "threshold", p.Threshold)
	walletAmountOK(v, "amount", p.Amount)
	if p.MonthlyLimit != nil {
		walletAmountOK(v, "monthly_limit", *p.MonthlyLimit)
	}
}

// WalletsService manages customer wallets.
type WalletsService struct {
	// Transactions is the ledger.
	Transactions *WalletTransactionsService
	Grants       *WalletGrantsService
	Holds        *WalletHoldsService
	AutoTopUp    *WalletAutoTopUpService

	b *backend
}

func newWalletsService(b *backend) *WalletsService {
	return &WalletsService{
		Transactions: &WalletTransactionsService{b: b},
		Grants:       &WalletGrantsService{b: b},
		Holds:        &WalletHoldsService{b: b},
		AutoTopUp:    &WalletAutoTopUpService{b: b},
		b:            b,
	}
}

// Create opens an empty wallet in one currency.
func (s *WalletsService) Create(ctx context.Context, params *WalletCreateParams, opts ...RequestOption) (*Wallet, error) {
	if params == nil {
		params = &WalletCreateParams{}
	}
	return call[Wallet](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallets"},
		query: params, body: params, params: params, label: "wallets.create params",
	}, opts)
}

// Get returns a wallet with its balance, held and available amounts.
func (s *WalletsService) Get(ctx context.Context, walletID string, opts ...RequestOption) (*Wallet, error) {
	return call[Wallet](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "wallets", walletID}}, opts)
}

// List returns one page of wallets, newest first.
func (s *WalletsService) List(ctx context.Context, params *WalletListParams, opts ...RequestOption) (*Page[Wallet], error) {
	return callPage[Wallet](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "wallets"},
		query: params, params: params, label: "wallets.list params",
	}, opts)
}

// ListAutoPaging iterates over every wallet from the page params selects, fetching pages as needed.
func (s *WalletsService) ListAutoPaging(ctx context.Context, params *WalletListParams, opts ...RequestOption) iter.Seq2[Wallet, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Wallet], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Update changes the name, customer link or metadata.
func (s *WalletsService) Update(ctx context.Context, walletID string, params *WalletUpdateParams, opts ...RequestOption) (*Wallet, error) {
	if params == nil {
		params = &WalletUpdateParams{}
	}
	return call[Wallet](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "wallets", walletID},
		body: params, params: params, label: "wallets.update params",
	}, opts)
}

func (s *WalletsService) post(ctx context.Context, walletID, action string, opts []RequestOption) (*Wallet, error) {
	return call[Wallet](ctx, s.b, &request{method: http.MethodPost, segments: []string{"v1", "wallets", walletID, action}}, opts)
}

// Freeze stops debits and new holds. Credits and closing open holds still work.
func (s *WalletsService) Freeze(ctx context.Context, walletID string, opts ...RequestOption) (*Wallet, error) {
	return s.post(ctx, walletID, "freeze", opts)
}

// Unfreeze makes a frozen wallet active again.
func (s *WalletsService) Unfreeze(ctx context.Context, walletID string, opts ...RequestOption) (*Wallet, error) {
	return s.post(ctx, walletID, "unfreeze", opts)
}

// Archive closes an empty wallet with no open hold that no live subscription pays from. It stays readable.
func (s *WalletsService) Archive(ctx context.Context, walletID string, opts ...RequestOption) (*Wallet, error) {
	return s.post(ctx, walletID, "archive", opts)
}

// Credit adds to the balance and returns the ledger row.
func (s *WalletsService) Credit(ctx context.Context, walletID string, params *WalletCreditParams, opts ...RequestOption) (*WalletTransaction, error) {
	if params == nil {
		params = &WalletCreditParams{}
	}
	return call[WalletTransaction](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallets", walletID, "credit"},
		body: params, params: params, label: "wallets.credit params",
	}, opts)
}

// Debit spends from the available balance and returns the ledger row. It answers 409 with ErrorCode
// "wallet_insufficient_balance" when the available balance is lower.
func (s *WalletsService) Debit(ctx context.Context, walletID string, params *WalletDebitParams, opts ...RequestOption) (*WalletTransaction, error) {
	if params == nil {
		params = &WalletDebitParams{}
	}
	return call[WalletTransaction](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallets", walletID, "debit"},
		body: params, params: params, label: "wallets.debit params",
	}, opts)
}

// Redeem credits a gift code to the wallet and returns the ledger row. A repeat on the same wallet returns the first
// result.
func (s *WalletsService) Redeem(ctx context.Context, walletID string, params *WalletRedeemParams, opts ...RequestOption) (*WalletTransaction, error) {
	if params == nil {
		params = &WalletRedeemParams{}
	}
	return call[WalletTransaction](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallets", walletID, "redeem"},
		body: params, params: params, label: "wallets.redeem params",
	}, opts)
}

// TransferCredits moves invoice credit of the wallet's customer, in the wallet's currency, into the wallet as a
// billing_credit grant.
func (s *WalletsService) TransferCredits(ctx context.Context, walletID string, params *WalletTransferCreditsParams, opts ...RequestOption) (*WalletTransaction, error) {
	if params == nil {
		params = &WalletTransferCreditsParams{}
	}
	return call[WalletTransaction](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallets", walletID, "transfer-credits"},
		body: params, params: params, label: "wallets.transferCredits params",
	}, opts)
}

// Statement returns the opening balance, the closing balance and what moved between them. params may be nil.
func (s *WalletsService) Statement(ctx context.Context, walletID string, params *WalletStatementParams, opts ...RequestOption) (*WalletStatement, error) {
	return call[WalletStatement](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "wallets", walletID, "statement"},
		query: params, params: params, label: "wallets.statement params",
	}, opts)
}

// WalletTransactionsService reads and reverses the ledger rows of a wallet.
type WalletTransactionsService struct{ b *backend }

// List returns one page of the ledger, newest row first.
func (s *WalletTransactionsService) List(ctx context.Context, walletID string, params *WalletTransactionListParams, opts ...RequestOption) (*Page[WalletTransaction], error) {
	return callPage[WalletTransaction](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "wallets", walletID, "transactions"},
		query: params, params: params, label: "wallets.transactions.list params",
	}, opts)
}

// ListAutoPaging iterates over every ledger row from the page params selects, fetching pages as needed.
func (s *WalletTransactionsService) ListAutoPaging(ctx context.Context, walletID string, params *WalletTransactionListParams, opts ...RequestOption) iter.Seq2[WalletTransaction, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[WalletTransaction], error) {
		return s.List(ctx, walletID, withPage(params, page), opts...)
	})
}

// Reverse undoes all or part of a credit, debit or hold capture with a new ledger row. Rows the platform wrote are
// undone by refunding their payment.
func (s *WalletTransactionsService) Reverse(ctx context.Context, walletID, transactionID string, params *WalletTransactionReverseParams, opts ...RequestOption) (*WalletTransaction, error) {
	if params == nil {
		params = &WalletTransactionReverseParams{}
	}
	return call[WalletTransaction](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallets", walletID, "transactions", transactionID, "reverse"},
		body: params, params: params, label: "wallets.transactions.reverse params",
	}, opts)
}

// WalletGrantsService reads the grants of a wallet.
type WalletGrantsService struct{ b *backend }

// List returns the grants with something left, in the order they are spent.
func (s *WalletGrantsService) List(ctx context.Context, walletID string, opts ...RequestOption) ([]WalletGrant, error) {
	return callList[WalletGrant](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "wallets", walletID, "grants"}}, opts)
}

// WalletHoldsService reserves balance and captures or releases it later.
type WalletHoldsService struct{ b *backend }

// Create reserves an amount of the available balance until it is captured, released or expired.
func (s *WalletHoldsService) Create(ctx context.Context, walletID string, params *WalletHoldCreateParams, opts ...RequestOption) (*WalletHold, error) {
	if params == nil {
		params = &WalletHoldCreateParams{}
	}
	return call[WalletHold](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallets", walletID, "holds"},
		body: params, params: params, label: "wallets.holds.create params",
	}, opts)
}

// Get returns one hold.
func (s *WalletHoldsService) Get(ctx context.Context, walletID, holdID string, opts ...RequestOption) (*WalletHold, error) {
	return call[WalletHold](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "wallets", walletID, "holds", holdID}}, opts)
}

// List returns one page of the wallet's holds, newest first.
func (s *WalletHoldsService) List(ctx context.Context, walletID string, params *WalletHoldListParams, opts ...RequestOption) (*Page[WalletHold], error) {
	return callPage[WalletHold](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "wallets", walletID, "holds"},
		query: params, params: params, label: "wallets.holds.list params",
	}, opts)
}

// ListAutoPaging iterates over every hold from the page params selects, fetching pages as needed.
func (s *WalletHoldsService) ListAutoPaging(ctx context.Context, walletID string, params *WalletHoldListParams, opts ...RequestOption) iter.Seq2[WalletHold, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[WalletHold], error) {
		return s.List(ctx, walletID, withPage(params, page), opts...)
	})
}

// Capture debits all or part of an open hold and frees the whole hold. params may be nil for the whole hold.
func (s *WalletHoldsService) Capture(ctx context.Context, walletID, holdID string, params *WalletHoldCaptureParams, opts ...RequestOption) (*WalletHold, error) {
	if params == nil {
		params = &WalletHoldCaptureParams{}
	}
	return call[WalletHold](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "wallets", walletID, "holds", holdID, "capture"},
		body: params, params: params, label: "wallets.holds.capture params",
	}, opts)
}

// Release frees an open hold without spending it.
func (s *WalletHoldsService) Release(ctx context.Context, walletID, holdID string, opts ...RequestOption) (*WalletHold, error) {
	return call[WalletHold](ctx, s.b, &request{method: http.MethodPost, segments: []string{"v1", "wallets", walletID, "holds", holdID, "release"}}, opts)
}

// WalletAutoTopUpService manages the automatic top-up of a wallet. A wallet has at most one.
type WalletAutoTopUpService struct{ b *backend }

func (s *WalletAutoTopUpService) request(method, walletID string) *request {
	return &request{method: method, segments: []string{"v1", "wallets", walletID, "auto-top-up"}}
}

// Get returns the automatic top-up. It answers 404 when the wallet has none.
func (s *WalletAutoTopUpService) Get(ctx context.Context, walletID string, opts ...RequestOption) (*WalletAutoTopUp, error) {
	return call[WalletAutoTopUp](ctx, s.b, s.request(http.MethodGet, walletID), opts)
}

// Update creates or replaces the automatic top-up and starts a paused one again. A wallet that is already low is
// topped up right away.
func (s *WalletAutoTopUpService) Update(ctx context.Context, walletID string, params *WalletAutoTopUpUpdateParams, opts ...RequestOption) (*WalletAutoTopUp, error) {
	if params == nil {
		params = &WalletAutoTopUpUpdateParams{}
	}
	req := s.request(http.MethodPut, walletID)
	req.body, req.params, req.label = params, params, "wallets.autoTopUp.update params"
	return call[WalletAutoTopUp](ctx, s.b, req, opts)
}

// Delete stops the automatic top-up and returns what was removed. A payment that is already running still fills the
// wallet.
func (s *WalletAutoTopUpService) Delete(ctx context.Context, walletID string, opts ...RequestOption) (*WalletAutoTopUp, error) {
	return call[WalletAutoTopUp](ctx, s.b, s.request(http.MethodDelete, walletID), opts)
}
