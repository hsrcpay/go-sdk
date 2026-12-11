package hsrcpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// EntitlementCheckCode is why an entitlement check was denied.
type EntitlementCheckCode string

// Entitlement check denial codes.
const (
	EntitlementCheckCodeNotEntitled         EntitlementCheckCode = "not_entitled"
	EntitlementCheckCodeLimitReached        EntitlementCheckCode = "limit_reached"
	EntitlementCheckCodeRateLimited         EntitlementCheckCode = "rate_limited"
	EntitlementCheckCodeInsufficientCredits EntitlementCheckCode = "insufficient_credits"
)

// EntitlementWarning flags an allowed check that is over or near its limit.
type EntitlementWarning string

// Entitlement warnings.
const (
	EntitlementWarningOverage   EntitlementWarning = "overage"
	EntitlementWarningNearLimit EntitlementWarning = "near_limit"
)

// EntitlementGrantMode says how a grant combines with subscription entitlements: add combines, replace overrides.
type EntitlementGrantMode string

// Entitlement grant modes.
const (
	EntitlementGrantModeAdd     EntitlementGrantMode = "add"
	EntitlementGrantModeReplace EntitlementGrantMode = "replace"
)

// EntitlementSourceType is where a resolved entitlement value came from.
type EntitlementSourceType string

// Entitlement source types.
const (
	EntitlementSourceTypeSubscriptionItem EntitlementSourceType = "subscription_item"
	EntitlementSourceTypeGrant            EntitlementSourceType = "grant"
)

// CreditLedgerEntryType is the kind of a credit ledger entry.
type CreditLedgerEntryType string

// Credit ledger entry types.
const (
	CreditLedgerEntryTypeGrant    CreditLedgerEntryType = "GRANT"
	CreditLedgerEntryTypeConsume  CreditLedgerEntryType = "CONSUME"
	CreditLedgerEntryTypeExpire   CreditLedgerEntryType = "EXPIRE"
	CreditLedgerEntryTypeRollover CreditLedgerEntryType = "ROLLOVER"
	CreditLedgerEntryTypeAdjust   CreditLedgerEntryType = "ADJUST"
)

// entitlementSignedDecimalPattern is a signed decimal with at most 9 fractional digits.
var entitlementSignedDecimalPattern = regexp.MustCompile(`^-?\d+(\.\d{1,9})?$`)

// entitlementAdjustKeyPattern is the API's idempotency key rule of a credit adjustment.
var entitlementAdjustKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const entitlementCheckKeyMaxLength = 255

// EntitlementUsage is the usage an entitlement check reports, as text: the caller's current usage (capacity), the
// real-time period usage (metered) or the spendable balance (credit). The API sends a number or a decimal string;
// both are kept as their text.
type EntitlementUsage string

// UnmarshalJSON reads a JSON number or string.
func (u *EntitlementUsage) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		*u = EntitlementUsage(text)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return err
	}
	*u = EntitlementUsage(number.String())
	return nil
}

// EntitlementCheckResult answers whether a customer may use a feature now.
type EntitlementCheckResult struct {
	Allowed bool `json:"allowed"`
	// Code is why the check was denied; nil when allowed.
	Code *EntitlementCheckCode `json:"code"`
	// Effective is the resolved value; nil when the customer has no entitlement.
	Effective *EntitlementValue `json:"effective"`
	// Usage is nil for feature types without usage.
	Usage   *EntitlementUsage   `json:"usage"`
	Warning *EntitlementWarning `json:"warning"`
}

// EntitlementSource is one source of a resolved entitlement.
type EntitlementSource struct {
	Type  EntitlementSourceType `json:"type"`
	ID    string                `json:"id"`
	Value EntitlementValue      `json:"value"`
}

// ResolvedEntitlement is the effective entitlement of a customer for one feature.
type ResolvedEntitlement struct {
	Feature   Feature             `json:"feature"`
	Effective EntitlementValue    `json:"effective"`
	Sources   []EntitlementSource `json:"sources"`
}

// EntitlementGrant grants a feature value to one customer outside any subscription.
type EntitlementGrant struct {
	ID         string               `json:"id"`
	AccountID  string               `json:"account_id"`
	CustomerID string               `json:"customer_id"`
	FeatureID  string               `json:"feature_id"`
	Value      EntitlementValue     `json:"value"`
	Mode       EntitlementGrantMode `json:"mode"`
	Reason     *string              `json:"reason"`
	StartsAt   time.Time            `json:"starts_at"`
	// ExpiresAt is nil for an open-ended grant. A revoked grant keeps its row with ExpiresAt set.
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedBy *string    `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// CreditLedgerEntry is one entry of the append-only credit ledger of a customer.
type CreditLedgerEntry struct {
	ID         string                `json:"id"`
	AccountID  string                `json:"account_id"`
	CustomerID string                `json:"customer_id"`
	FeatureID  string                `json:"feature_id"`
	Type       CreditLedgerEntryType `json:"type"`
	// Amount is a signed decimal string: positive for grants, rollovers and positive adjustments, negative for
	// consumption and expiry.
	Amount string `json:"amount"`
	// PeriodStart is the UTC period a per-period grant belongs to.
	PeriodStart *time.Time `json:"period_start"`
	// ExpiresAt is when the lot this entry opens stops being spendable.
	ExpiresAt *time.Time `json:"expires_at"`
	// SourceType is where the entry came from: subscription_item, grant, meter_event, entitlement_check, job or
	// manual.
	SourceType     string    `json:"source_type"`
	SourceID       *string   `json:"source_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
}

// CreditAdjustmentEntry is one ledger entry written by an adjustment.
type CreditAdjustmentEntry struct {
	ID string `json:"id"`
	// Amount is a signed decimal string.
	Amount         string    `json:"amount"`
	SourceID       *string   `json:"source_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
}

// CreditAdjustment is the result of [CreditLedgerService.Adjust].
type CreditAdjustment struct {
	Entries []CreditAdjustmentEntry `json:"entries"`
	// Balance is the balance after the adjustment, a decimal string.
	Balance string `json:"balance"`
	// Replayed is true when the idempotency key was already used and the first result is returned.
	Replayed bool `json:"replayed"`
}

// EntitlementCheckParams asks whether a customer may use a feature. Give exactly one of CustomerID or
// CustomerExternalReference.
type EntitlementCheckParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key.
	AccountID                 *string `json:"-" query:"account_id"`
	CustomerID                *string `json:"customer_id,omitempty"`
	CustomerExternalReference *string `json:"customer_external_reference,omitempty"`
	// LookupKey is the feature's lookup key.
	LookupKey string `json:"lookup_key"`
	// Quantity defaults to 1.
	Quantity *int64 `json:"quantity,omitempty"`
	// CurrentUsage is for capacity features only. The API rejects it for metered features, which read their own
	// usage.
	CurrentUsage *int64 `json:"current_usage,omitempty"`
	// Consume records credit consumption when the check passes. It needs IdempotencyKey.
	Consume *bool `json:"consume,omitempty"`
	// IdempotencyKey is required with Consume. Repeating the key replays the first result and debits once.
	IdempotencyKey *string `json:"idempotency_key,omitempty"`
}

func (p *EntitlementCheckParams) validate(v *validation) {
	hasID := p.CustomerID != nil && *p.CustomerID != ""
	hasRef := p.CustomerExternalReference != nil && *p.CustomerExternalReference != ""
	if hasID == hasRef {
		v.add("customer_id", "provide exactly one of customer_id or customer_external_reference")
	}
	v.required("lookup_key", p.LookupKey)
	v.positive("quantity", p.Quantity)
	v.nonNegative("current_usage", p.CurrentUsage)
	if p.IdempotencyKey != nil && (*p.IdempotencyKey == "" || len(*p.IdempotencyKey) > entitlementCheckKeyMaxLength) {
		v.add("idempotency_key", fmt.Sprintf("must be 1 to %d characters", entitlementCheckKeyMaxLength))
	}
	if p.Consume != nil && *p.Consume && p.IdempotencyKey == nil {
		v.add("idempotency_key", "is required when consume is true")
	}
}

// CustomerEntitlementScopeParams names the account of a per-customer entitlement call. Leave it empty with an API
// key.
type CustomerEntitlementScopeParams struct {
	AccountID *string `query:"account_id"`
}

// EntitlementGrantListParams filters the grants of a customer.
type EntitlementGrantListParams struct {
	PageParams
	AccountID *string `query:"account_id"`
}

func (p *EntitlementGrantListParams) validate(v *validation) { p.validatePage(v) }

// EntitlementGrantCreateParams grants a feature value to a customer.
type EntitlementGrantCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key.
	AccountID *string          `json:"-" query:"account_id"`
	FeatureID string           `json:"feature_id"`
	Value     EntitlementValue `json:"value"`
	// Mode defaults to add.
	Mode   *EntitlementGrantMode `json:"mode,omitempty"`
	Reason *string               `json:"reason,omitempty"`
	// StartsAt defaults to now.
	StartsAt *time.Time `json:"starts_at,omitempty"`
	// ExpiresAt defaults to open-ended. It must be after StartsAt.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

func (p *EntitlementGrantCreateParams) validate(v *validation) {
	v.required("feature_id", p.FeatureID)
	p.Value.validateAt(v, "value")
	if p.Mode != nil {
		v.oneOf("mode", string(*p.Mode), string(EntitlementGrantModeAdd), string(EntitlementGrantModeReplace))
	}
	if p.Reason != nil && *p.Reason == "" {
		v.add("reason", "must not be empty")
	}
	if p.StartsAt != nil && p.ExpiresAt != nil && !p.ExpiresAt.After(*p.StartsAt) {
		v.add("expires_at", "must be after starts_at")
	}
}

// CreditLedgerListParams filters the credit ledger of a customer.
type CreditLedgerListParams struct {
	// PageParams: Limit is at most 100 and defaults to 10.
	PageParams
	AccountID *string `query:"account_id"`
	// Feature is the lookup key of a credit feature.
	Feature *string `query:"feature"`
}

const creditLedgerMaxLimit = 100

func (p *CreditLedgerListParams) validate(v *validation) {
	p.validatePage(v)
	if p.Limit != nil && *p.Limit > creditLedgerMaxLimit {
		v.add("limit", fmt.Sprintf("must be at most %d", creditLedgerMaxLimit))
	}
	if p.Feature != nil && *p.Feature == "" {
		v.add("feature", "must not be empty")
	}
}

// CreditLedgerAdjustParams corrects the balance of a credit feature.
type CreditLedgerAdjustParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key.
	AccountID *string `json:"-" query:"account_id"`
	// Feature is the lookup key of the credit feature.
	Feature string `json:"feature"`
	// Amount is a non-zero signed decimal string with at most 9 fractional digits. Negative draws on spendable lots.
	Amount string `json:"amount"`
	// Reason is 3 to 500 characters.
	Reason string `json:"reason"`
	// IdempotencyKey uses letters, digits, '_' or '-' (1 to 64 characters). A repeat with the same amount returns
	// the first result; with another amount the API answers 409 "idempotency_key_reused".
	IdempotencyKey string `json:"idempotency_key"`
}

func (p *CreditLedgerAdjustParams) validate(v *validation) {
	v.required("feature", p.Feature)
	switch {
	case !entitlementSignedDecimalPattern.MatchString(p.Amount):
		v.add("amount", "must be a signed decimal with at most 9 fractional digits")
	case strings.Trim(strings.TrimPrefix(p.Amount, "-"), "0.") == "":
		v.add("amount", "must not be zero")
	}
	if length := utf8.RuneCountInString(strings.TrimSpace(p.Reason)); length < 3 || length > 500 {
		v.add("reason", "must be 3 to 500 characters")
	}
	if !entitlementAdjustKeyPattern.MatchString(p.IdempotencyKey) {
		v.add("idempotency_key", "uses letters, digits, '_' or '-' (1 to 64 characters)")
	}
}

// EntitlementsService answers whether a customer may use a feature now. Manage the entitlements of one customer
// with [CustomersService.Entitlements].
type EntitlementsService struct{ b *backend }

func newEntitlementsService(b *backend) *EntitlementsService { return &EntitlementsService{b: b} }

// Check answers whether a customer may use a feature now. Capacity checks use the caller's CurrentUsage, metered
// checks read the platform's real-time usage. With Consume set, a passing check debits credit once per
// IdempotencyKey. Consume without IdempotencyKey fails with 400 "idempotency_key_required".
func (s *EntitlementsService) Check(ctx context.Context, params *EntitlementCheckParams, opts ...RequestOption) (*EntitlementCheckResult, error) {
	if params == nil {
		params = &EntitlementCheckParams{}
	}
	return call[EntitlementCheckResult](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "entitlements", "check"},
		query: params, body: params, params: params, label: "entitlements.check params",
	}, opts)
}

// CustomerEntitlementsService reads the resolved entitlements of one customer and manages its grants and credit
// ledger. AccountID is optional everywhere.
type CustomerEntitlementsService struct {
	b *backend
	// Grants manages the entitlement grants of one customer.
	Grants *EntitlementGrantsService
	// CreditLedger reads and corrects the per-feature credit balance of one customer. It is not the currency credit
	// of [CustomersService.Credits].
	CreditLedger *CreditLedgerService
}

func newCustomerEntitlementsService(b *backend) *CustomerEntitlementsService {
	return &CustomerEntitlementsService{b: b, Grants: &EntitlementGrantsService{b: b}, CreditLedger: &CreditLedgerService{b: b}}
}

// Active returns the effective entitlements of a customer, resolved from active subscriptions, product features and
// grants. Usage is not included.
func (s *CustomerEntitlementsService) Active(ctx context.Context, customerID string, params *CustomerEntitlementScopeParams, opts ...RequestOption) ([]ResolvedEntitlement, error) {
	return callList[ResolvedEntitlement](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "customers", customerID, "active-entitlements"}, query: params,
	}, opts)
}

// EntitlementGrantsService manages the entitlement grants of one customer.
type EntitlementGrantsService struct{ b *backend }

// List returns one page of the customer's grants, newest first. Revoked grants stay listed with ExpiresAt set.
func (s *EntitlementGrantsService) List(ctx context.Context, customerID string, params *EntitlementGrantListParams, opts ...RequestOption) (*Page[EntitlementGrant], error) {
	return callPage[EntitlementGrant](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "customers", customerID, "entitlement-grants"},
		query: params, params: params, label: "customers.entitlements.grants.list params",
	}, opts)
}

// ListAutoPaging iterates over every grant of the customer from the page params selects, fetching pages as needed.
func (s *EntitlementGrantsService) ListAutoPaging(ctx context.Context, customerID string, params *EntitlementGrantListParams, opts ...RequestOption) iter.Seq2[EntitlementGrant, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[EntitlementGrant], error) {
		return s.List(ctx, customerID, withPage(params, page), opts...)
	})
}

// Create grants a feature value to the customer. It answers 201. Mode replace overrides the subscription
// entitlements of the feature; a credit grant also writes a GRANT ledger entry.
func (s *EntitlementGrantsService) Create(ctx context.Context, customerID string, params *EntitlementGrantCreateParams, opts ...RequestOption) (*EntitlementGrant, error) {
	if params == nil {
		params = &EntitlementGrantCreateParams{}
	}
	return call[EntitlementGrant](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "customers", customerID, "entitlement-grants"},
		query: params, body: params, params: params, label: "customers.entitlements.grants.create params",
	}, opts)
}

// Revoke ends a grant now by setting its ExpiresAt. Revoking a revoked grant is a no-op.
func (s *EntitlementGrantsService) Revoke(ctx context.Context, customerID, grantID string, params *CustomerEntitlementScopeParams, opts ...RequestOption) (*EntitlementGrant, error) {
	return call[EntitlementGrant](ctx, s.b, &request{
		method: http.MethodDelete, segments: []string{"v1", "customers", customerID, "entitlement-grants", grantID}, query: params,
	}, opts)
}

// CreditLedgerService reads and corrects the append-only ledger of the credit features of one customer.
type CreditLedgerService struct{ b *backend }

// List returns one page of the customer's ledger entries, newest first.
func (s *CreditLedgerService) List(ctx context.Context, customerID string, params *CreditLedgerListParams, opts ...RequestOption) (*Page[CreditLedgerEntry], error) {
	return callPage[CreditLedgerEntry](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "customers", customerID, "credit-ledger"},
		query: params, params: params, label: "customers.entitlements.creditLedger.list params",
	}, opts)
}

// ListAutoPaging iterates over every ledger entry of the customer from the page params selects, fetching pages as
// needed.
func (s *CreditLedgerService) ListAutoPaging(ctx context.Context, customerID string, params *CreditLedgerListParams, opts ...RequestOption) iter.Seq2[CreditLedgerEntry, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[CreditLedgerEntry], error) {
		return s.List(ctx, customerID, withPage(params, page), opts...)
	})
}

// Adjust corrects the balance of a credit feature. It answers 201. A negative amount draws on spendable lots and
// fails with "insufficient_credit" when they hold less. Repeating IdempotencyKey with the same amount returns the
// first result with Replayed set.
func (s *CreditLedgerService) Adjust(ctx context.Context, customerID string, params *CreditLedgerAdjustParams, opts ...RequestOption) (*CreditAdjustment, error) {
	if params == nil {
		params = &CreditLedgerAdjustParams{}
	}
	return call[CreditAdjustment](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "customers", customerID, "credit-ledger", "adjustments"},
		query: params, body: params, params: params, label: "customers.entitlements.creditLedger.adjust params",
	}, opts)
}
