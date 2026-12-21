package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"time"
)

// CustomerCreditTransactionType is what a currency credit transaction did.
type CustomerCreditTransactionType string

// Customer credit transaction types.
const (
	CustomerCreditTransactionTypeIssue  CustomerCreditTransactionType = "ISSUE"
	CustomerCreditTransactionTypeApply  CustomerCreditTransactionType = "APPLY"
	CustomerCreditTransactionTypeAdjust CustomerCreditTransactionType = "ADJUST"
)

// CustomerCreditReason is why currency credit was issued, applied or adjusted.
type CustomerCreditReason string

// Customer credit reasons.
const (
	CustomerCreditReasonProrationDowngrade CustomerCreditReason = "PRORATION_DOWNGRADE"
	// CustomerCreditReasonProrationCancellation: unused time of a paid period, returned when a subscription is
	// canceled immediately with proration.
	CustomerCreditReasonProrationCancellation CustomerCreditReason = "PRORATION_CANCELLATION"
	CustomerCreditReasonManual                CustomerCreditReason = "MANUAL"
	CustomerCreditReasonInvoiceApply          CustomerCreditReason = "INVOICE_APPLY"
	// CustomerCreditReasonWalletTransfer: credit moved into a wallet with [WalletsService.TransferCredits]. Only the
	// platform writes it.
	CustomerCreditReasonWalletTransfer CustomerCreditReason = "WALLET_TRANSFER"
)

// CustomerCreditBalance is the credit a customer holds in one currency.
type CustomerCreditBalance struct {
	ID         string   `json:"id"`
	CustomerID string   `json:"customer_id"`
	Currency   Currency `json:"currency"`
	// Amount is in minor units. The API sends it as an integer string.
	Amount    int64     `json:"amount,string"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CustomerCreditTransaction is one movement of a currency credit balance.
type CustomerCreditTransaction struct {
	ID              string   `json:"id"`
	CustomerID      string   `json:"customer_id"`
	CreditBalanceID string   `json:"credit_balance_id"`
	Currency        Currency `json:"currency"`
	// Amount is in minor units: positive for ISSUE, negative for APPLY, either sign for ADJUST. The API sends it as
	// an integer string.
	Amount               int64                         `json:"amount,string"`
	Type                 CustomerCreditTransactionType `json:"type"`
	Reason               *CustomerCreditReason         `json:"reason"`
	SubscriptionChangeID *string                       `json:"subscription_change_id"`
	InvoiceID            *string                       `json:"invoice_id"`
	InvoiceLineItemID    *string                       `json:"invoice_line_item_id"`
	Metadata             Metadata                      `json:"metadata"`
	CreatedAt            time.Time                     `json:"created_at"`
}

func customerCreditCurrencyOK(v *validation, path string, value Currency, required bool) {
	if required {
		v.required(path, string(value))
	}
	priceCurrencyOK(v, path, value)
}

func customerCreditReasonOK(v *validation, path string, value CustomerCreditReason) {
	v.oneOf(path, string(value), string(CustomerCreditReasonProrationDowngrade), string(CustomerCreditReasonProrationCancellation),
		string(CustomerCreditReasonManual), string(CustomerCreditReasonInvoiceApply))
}

// CustomerCreditBalanceParams filters [CustomerCreditsService.Balance].
type CustomerCreditBalanceParams struct {
	// Currency returns only the balance in this currency.
	Currency *Currency `query:"currency"`
}

func (p *CustomerCreditBalanceParams) validate(v *validation) {
	if p.Currency != nil {
		customerCreditCurrencyOK(v, "currency", *p.Currency, false)
	}
}

// CustomerCreditTransactionListParams filters the credit transactions of a customer.
type CustomerCreditTransactionListParams struct {
	PageParams
	Currency *Currency                      `query:"currency"`
	Type     *CustomerCreditTransactionType `query:"type"`
}

func (p *CustomerCreditTransactionListParams) validate(v *validation) {
	p.validatePage(v)
	if p.Currency != nil {
		customerCreditCurrencyOK(v, "currency", *p.Currency, false)
	}
	if p.Type != nil {
		v.oneOf("type", string(*p.Type), string(CustomerCreditTransactionTypeIssue), string(CustomerCreditTransactionTypeApply),
			string(CustomerCreditTransactionTypeAdjust))
	}
}

// CustomerCreditIssueParams grants credit from a manual or proration flow.
type CustomerCreditIssueParams struct {
	Currency Currency `json:"currency"`
	// Amount is a positive amount in minor units.
	Amount int64                `json:"amount"`
	Reason CustomerCreditReason `json:"reason"`
	// SubscriptionChangeID is the subscription change the credit comes from.
	SubscriptionChangeID *string  `json:"subscription_change_id,omitempty"`
	Metadata             Metadata `json:"metadata,omitempty"`
}

func (p *CustomerCreditIssueParams) validate(v *validation) {
	customerCreditCurrencyOK(v, "currency", p.Currency, true)
	if p.Amount <= 0 {
		v.add("amount", "must be a positive integer")
	}
	v.required("reason", string(p.Reason))
	customerCreditReasonOK(v, "reason", p.Reason)
	if p.SubscriptionChangeID != nil && *p.SubscriptionChangeID == "" {
		v.add("subscription_change_id", "must not be empty")
	}
	v.metadata("metadata", p.Metadata)
}

// CustomerCreditApplyParams applies available credit to a draft invoice of the customer.
type CustomerCreditApplyParams struct {
	InvoiceID string `json:"invoice_id"`
	// MaxAmount caps the applied amount, in minor units. Positive.
	MaxAmount *int64 `json:"max_amount,omitempty"`
}

func (p *CustomerCreditApplyParams) validate(v *validation) {
	v.required("invoice_id", p.InvoiceID)
	if p.MaxAmount != nil && *p.MaxAmount <= 0 {
		v.add("max_amount", "must be a positive integer")
	}
}

// CustomerCreditAdjustParams corrects a currency balance up or down.
type CustomerCreditAdjustParams struct {
	Currency Currency `json:"currency"`
	// Amount is a non-zero amount in minor units: positive adds credit, negative removes it. It must not overdraw
	// the balance.
	Amount int64 `json:"amount"`
	// Reason defaults to MANUAL.
	Reason   *CustomerCreditReason `json:"reason,omitempty"`
	Metadata Metadata              `json:"metadata,omitempty"`
}

func (p *CustomerCreditAdjustParams) validate(v *validation) {
	customerCreditCurrencyOK(v, "currency", p.Currency, true)
	if p.Amount == 0 {
		v.add("amount", "must be a non-zero integer")
	}
	if p.Reason != nil {
		customerCreditReasonOK(v, "reason", *p.Reason)
	}
	v.metadata("metadata", p.Metadata)
}

// CustomerCreditsService moves the currency credit of one customer: a balance per currency, changed by issue, apply
// and adjust. This is money, not the per-feature entitlement credit of [CustomerEntitlementsService.CreditLedger].
// No call takes an account id: the customer id identifies the account.
type CustomerCreditsService struct{ b *backend }

func newCustomerCreditsService(b *backend) *CustomerCreditsService {
	return &CustomerCreditsService{b: b}
}

// Balance returns one balance per currency the customer holds credit in.
func (s *CustomerCreditsService) Balance(ctx context.Context, customerID string, params *CustomerCreditBalanceParams, opts ...RequestOption) ([]CustomerCreditBalance, error) {
	return callList[CustomerCreditBalance](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "customers", customerID, "credits", "balance"},
		query: params, params: params, label: "customers.credits.balance params",
	}, opts)
}

// Transactions returns one page of the customer's credit transactions, newest first.
func (s *CustomerCreditsService) Transactions(ctx context.Context, customerID string, params *CustomerCreditTransactionListParams, opts ...RequestOption) (*Page[CustomerCreditTransaction], error) {
	return callPage[CustomerCreditTransaction](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "customers", customerID, "credits", "transactions"},
		query: params, params: params, label: "customers.credits.transactions params",
	}, opts)
}

// TransactionsAutoPaging iterates over every credit transaction from the page params selects, fetching pages as
// needed.
func (s *CustomerCreditsService) TransactionsAutoPaging(ctx context.Context, customerID string, params *CustomerCreditTransactionListParams, opts ...RequestOption) iter.Seq2[CustomerCreditTransaction, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[CustomerCreditTransaction], error) {
		return s.Transactions(ctx, customerID, withPage(params, page), opts...)
	})
}

// Issue grants credit, for example on a proration. The API refuses an amount that is not positive with 400.
func (s *CustomerCreditsService) Issue(ctx context.Context, customerID string, params *CustomerCreditIssueParams, opts ...RequestOption) (*CustomerCreditTransaction, error) {
	if params == nil {
		params = &CustomerCreditIssueParams{}
	}
	return call[CustomerCreditTransaction](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "customers", customerID, "credits", "issue"},
		body: params, params: params, label: "customers.credits.issue params",
	}, opts)
}

// Apply applies available credit to a draft invoice of the customer, up to MaxAmount when given.
func (s *CustomerCreditsService) Apply(ctx context.Context, customerID string, params *CustomerCreditApplyParams, opts ...RequestOption) (*CustomerCreditTransaction, error) {
	if params == nil {
		params = &CustomerCreditApplyParams{}
	}
	return call[CustomerCreditTransaction](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "customers", customerID, "credits", "apply"},
		body: params, params: params, label: "customers.credits.apply params",
	}, opts)
}

// Adjust corrects a currency balance up or down. The API refuses a correction that would overdraw the balance.
func (s *CustomerCreditsService) Adjust(ctx context.Context, customerID string, params *CustomerCreditAdjustParams, opts ...RequestOption) (*CustomerCreditTransaction, error) {
	if params == nil {
		params = &CustomerCreditAdjustParams{}
	}
	return call[CustomerCreditTransaction](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "customers", customerID, "credits", "adjust"},
		body: params, params: params, label: "customers.credits.adjust params",
	}, opts)
}
