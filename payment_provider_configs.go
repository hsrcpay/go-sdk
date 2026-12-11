package hsrcpay

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"time"
)

// PaymentProviderConfigStatus says whether a config takes payments. Routing skips a disabled config.
type PaymentProviderConfigStatus string

// Payment provider config statuses.
const (
	PaymentProviderConfigStatusActive   PaymentProviderConfigStatus = "active"
	PaymentProviderConfigStatusDisabled PaymentProviderConfigStatus = "disabled"
)

// FeeRuleCardOrigin is where a card was issued, relative to the account.
type FeeRuleCardOrigin string

// Fee rule card origins.
const (
	FeeRuleCardOriginDomestic      FeeRuleCardOrigin = "domestic"
	FeeRuleCardOriginInternational FeeRuleCardOrigin = "international"
)

// PaymentProviderConfigRoutingStrategy is how a routing rule picks among its configs.
type PaymentProviderConfigRoutingStrategy string

// Routing strategies.
const (
	PaymentProviderConfigRoutingStrategyOrdered  PaymentProviderConfigRoutingStrategy = "ordered"
	PaymentProviderConfigRoutingStrategyCheapest PaymentProviderConfigRoutingStrategy = "cheapest"
	PaymentProviderConfigRoutingStrategyWeighted PaymentProviderConfigRoutingStrategy = "weighted"
)

// ProviderCredentials are the secrets of a provider connection, keyed by the provider's credentials_fields. They
// are encoded as a plain JSON object, but fmt prints only the key count, so a logged params value never shows a
// secret.
type ProviderCredentials map[string]any

// String hides the values.
func (c ProviderCredentials) String() string {
	return fmt.Sprintf("ProviderCredentials[%d keys redacted]", len(c))
}

// GoString hides the values for %#v.
func (c ProviderCredentials) GoString() string { return c.String() }

// PaymentProviderConfigFeeRule is what a provider charges for the payments a rule matches: PercentBps plus
// FixedMinor. The match (method key, installments, card origin, currency) is unique per config; a nil match field
// matches anything.
type PaymentProviderConfigFeeRule struct {
	// Object is always "payment_provider_config_fee_rule".
	Object                  string `json:"object"`
	ID                      string `json:"id"`
	PaymentProviderConfigID string `json:"payment_provider_config_id"`
	// MethodKey is for example "card:visa". Nil matches any method.
	MethodKey *string `json:"method_key"`
	// Installments nil is a single payment.
	Installments *int `json:"installments"`
	// CardOrigin nil matches any origin.
	CardOrigin *FeeRuleCardOrigin `json:"card_origin"`
	// Currency is the payment currency. Nil matches any currency.
	Currency *Currency `json:"currency"`
	// PercentBps is in basis points: 290 is 2.90%.
	PercentBps int `json:"percent_bps"`
	// FixedMinor is in minor units of FixedCurrency. The API sends it as a decimal string.
	FixedMinor    int64     `json:"fixed_minor,string"`
	FixedCurrency Currency  `json:"fixed_currency"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// PaymentProviderConfigFeeRuleView is a fee rule as the FeeRules calls return it: the rule plus readable labels.
type PaymentProviderConfigFeeRuleView struct {
	PaymentProviderConfigFeeRule
	// MethodLabel is "Any method" when MethodKey is nil.
	MethodLabel string `json:"method_label"`
	// MethodKind is a PaymentProviderMethodKind value; nil when MethodKey is nil.
	MethodKind *PaymentProviderMethodKind `json:"method_kind"`
	// InstallmentsLabel is "Single payment" or "N installments".
	InstallmentsLabel string `json:"installments_label"`
	// Percent is PercentBps as a decimal string with two digits, for example "2.90".
	Percent string `json:"percent"`
}

// PaymentProviderConfigFeeRuleMethodOption is one method a fee rule of the config can match.
type PaymentProviderConfigFeeRuleMethodOption struct {
	MethodKey            string                    `json:"method_key"`
	Label                string                    `json:"label"`
	Kind                 PaymentProviderMethodKind `json:"kind"`
	SupportsInstallments bool                      `json:"supports_installments"`
	InstallmentCounts    []int                     `json:"installment_counts"`
	// CardOriginApplicable says whether CardOrigin applies to the method.
	CardOriginApplicable bool `json:"card_origin_applicable"`
}

// PaymentProviderConfigFeeRuleOptions is what a fee rule of the config can match.
type PaymentProviderConfigFeeRuleOptions struct {
	// Object is always "payment_provider_config_fee_rule_options".
	Object string `json:"object"`
	// Methods are the methods the config allows.
	Methods              []PaymentProviderConfigFeeRuleMethodOption `json:"methods"`
	SupportsInstallments bool                                       `json:"supports_installments"`
	CardOrigins          []FeeRuleCardOrigin                        `json:"card_origins"`
	Currencies           []Currency                                 `json:"currencies"`
	// PercentBps is the allowed range of PercentBps.
	PercentBps struct {
		Min int `json:"min"`
		Max int `json:"max"`
	} `json:"percent_bps"`
}

// PaymentProviderConfigDefinitionIssue is something in a config that the current provider definition no longer
// accepts.
type PaymentProviderConfigDefinitionIssue struct {
	// Path is for example "credentials.api_key".
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// PaymentProviderConfig is a connection of the account to one provider of the catalog.
//
// Credentials are masked: a secret field comes back as {"secret": true, "set": bool, "hint": string or null}, the
// other fields as stored. Their keys depend on the provider (CredentialsFields of the catalog entry).
type PaymentProviderConfig struct {
	// Object is always "payment_provider_config".
	Object    string `json:"object"`
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	Name      string `json:"name"`
	// ProviderIdentifier is the identifier of the provider in the catalog ([PaymentProvidersService.Get]).
	ProviderIdentifier string                      `json:"provider_identifier"`
	Status             PaymentProviderConfigStatus `json:"status"`
	// WebhookURL is the URL to paste into the provider's dashboard. Nil when the provider sends no notifications.
	WebhookURL *string `json:"webhook_url"`
	// Credentials are masked; see the type documentation.
	Credentials map[string]any `json:"credentials"`
	// Options are the non-secret provider settings.
	Options map[string]any `json:"options"`
	// AllowedCapabilities are the methods the merchant contract allows, a subset of the provider capabilities.
	// Amounts are decimal strings.
	AllowedCapabilities []json.RawMessage `json:"allowed_capabilities"`
	// DefinitionHashAtWrite is the hash of the provider definition the config was last written against.
	DefinitionHashAtWrite string `json:"definition_hash_at_write"`
	// DefinitionIssues is empty when the config is valid against the current provider definition.
	DefinitionIssues []PaymentProviderConfigDefinitionIssue `json:"definition_issues"`
	Metadata         Metadata                               `json:"metadata"`
	Deleted          bool                                   `json:"deleted"`
	CreatedAt        time.Time                              `json:"created_at"`
	UpdatedAt        time.Time                              `json:"updated_at"`
	// FeeRules is set by Get, without labels. Nil on the other calls.
	FeeRules []PaymentProviderConfigFeeRule `json:"fee_rules"`
}

// PaymentProviderConfigRoutingReference is a routing rule of the active policy that lists the config.
type PaymentProviderConfigRoutingReference struct {
	PolicyID      string `json:"policy_id"`
	PolicyVersion int    `json:"policy_version"`
	RuleID        string `json:"rule_id"`
	Priority      int    `json:"priority"`
	// Position is the 1-based position of the config in the rule's config list.
	Position int                                  `json:"position"`
	Strategy PaymentProviderConfigRoutingStrategy `json:"strategy"`
}

// PaymentProviderConfigRoutingPolicy names the active routing policy version.
type PaymentProviderConfigRoutingPolicy struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

// PaymentProviderConfigRouting is where the active routing policy uses a config.
type PaymentProviderConfigRouting struct {
	ConfigID string `json:"config_id"`
	// Policy is the active routing policy; nil when the account has none.
	Policy *PaymentProviderConfigRoutingPolicy `json:"policy"`
	// Referenced is false when no rule of the active policy lists the config.
	Referenced bool                                    `json:"referenced"`
	References []PaymentProviderConfigRoutingReference `json:"references"`
}

// PaymentProviderConfigListParams filters the config list.
type PaymentProviderConfigListParams struct {
	PageParams
	// AccountID defaults to the account of the API key.
	AccountID *string `query:"account_id"`
}

func (p *PaymentProviderConfigListParams) validate(v *validation) {
	p.validatePage(v)
	if p.AccountID != nil && *p.AccountID == "" {
		v.add("account_id", "must not be empty")
	}
}

// PaymentProviderConfigCreateParams connects the account to a provider of the catalog.
//
// AccountID is required and goes in the query: the API answers 400 without it, even with an API key. Configs are
// written in live mode only: sandbox keys (sk_test_) get 403.
type PaymentProviderConfigCreateParams struct {
	AccountID string `json:"-" query:"account_id"`
	// Name defaults to "unnamed provider config" on the server.
	Name *string `json:"name,omitempty"`
	// ProviderIdentifier is the identifier of a provider in the catalog ([PaymentProvidersService.List]).
	ProviderIdentifier string                       `json:"provider_identifier"`
	Status             *PaymentProviderConfigStatus `json:"status,omitempty"`
	// Credentials are the secrets of the provider, validated against its credentials schema and stored encrypted.
	// Required; fmt never prints their values.
	Credentials ProviderCredentials `json:"credentials"`
	// Options are non-secret settings, validated against the provider's options schema.
	Options map[string]any `json:"options,omitempty"`
	// AllowedCapabilities are the methods the merchant contract allows: a subset of the provider capabilities.
	// Required. There is no wildcard; to allow everything, send the provider's whole list.
	// SuggestedAllowedCapabilities of the catalog entry is a good start.
	AllowedCapabilities []map[string]any `json:"allowed_capabilities"`
	Metadata            Metadata         `json:"metadata,omitempty"`
}

func (p *PaymentProviderConfigCreateParams) validate(v *validation) {
	v.required("account_id", p.AccountID)
	v.required("provider_identifier", p.ProviderIdentifier)
	if p.Status != nil {
		paymentProviderConfigsStatus(v, *p.Status)
	}
	if p.Credentials == nil {
		v.add("credentials", "is required")
	}
	if p.AllowedCapabilities == nil {
		v.add("allowed_capabilities", "is required (an empty list allows nothing)")
	}
	v.metadata("metadata", p.Metadata)
}

// PaymentProviderConfigUpdateParams changes a config. Fields left out keep their value. Inside Credentials and
// Options, keys left out keep their stored value. A masked value ({secret, set, hint}) or an empty secret is
// refused with 422. Credentials, options and capabilities are validated again together.
type PaymentProviderConfigUpdateParams struct {
	Name   *string                      `json:"name,omitempty"`
	Status *PaymentProviderConfigStatus `json:"status,omitempty"`
	// Credentials patch the stored secrets; fmt never prints their values.
	Credentials ProviderCredentials `json:"credentials,omitempty"`
	Options     map[string]any      `json:"options,omitempty"`
	// AllowedCapabilities replaces the whole list.
	AllowedCapabilities []map[string]any `json:"allowed_capabilities,omitempty"`
	Metadata            Metadata         `json:"metadata,omitempty"`
}

func (p *PaymentProviderConfigUpdateParams) validate(v *validation) {
	if p.Status != nil {
		paymentProviderConfigsStatus(v, *p.Status)
	}
	v.metadata("metadata", p.Metadata)
}

// PaymentProviderConfigRoutingParams selects the account whose routing policy is read.
type PaymentProviderConfigRoutingParams struct {
	// AccountID defaults to the account of the API key.
	AccountID *string `query:"account_id"`
}

func (p *PaymentProviderConfigRoutingParams) validate(v *validation) {
	if p.AccountID != nil && *p.AccountID == "" {
		v.add("account_id", "must not be empty")
	}
}

// PaymentProviderConfigFeeRuleCreateParams adds a fee rule. Match fields left out are null (match anything). A
// match another rule already has fails with 409.
type PaymentProviderConfigFeeRuleCreateParams struct {
	// MethodKey is a method key the config allows (see [PaymentProviderConfigFeeRulesService.Options]).
	MethodKey *string `json:"method_key,omitempty"`
	// Installments is 2 or more, for a method that offers that many installments. Nil is a single payment.
	Installments *int `json:"installments,omitempty"`
	// CardOrigin applies to card methods only.
	CardOrigin *FeeRuleCardOrigin `json:"card_origin,omitempty"`
	// Currency is the payment currency the rule matches.
	Currency *Currency `json:"currency,omitempty"`
	// PercentBps is in basis points, 0 to 10000 (290 is 2.90%).
	PercentBps int `json:"percent_bps"`
	// FixedMinor is a non-negative amount in minor units of FixedCurrency. Sent as a decimal string.
	FixedMinor    int64    `json:"fixed_minor,string"`
	FixedCurrency Currency `json:"fixed_currency"`
}

func (p *PaymentProviderConfigFeeRuleCreateParams) validate(v *validation) {
	paymentProviderConfigsFeeMatch(v, p.MethodKey, p.Installments, p.CardOrigin, p.Currency)
	paymentProviderConfigsPercent(v, p.PercentBps)
	v.nonNegative("fixed_minor", &p.FixedMinor)
	v.required("fixed_currency", string(p.FixedCurrency))
}

// PaymentProviderConfigFeeRuleUpdateParams changes a fee rule. Fields left out keep their value; [Null] on a match
// field sets it to "any".
type PaymentProviderConfigFeeRuleUpdateParams struct {
	MethodKey     Nullable[string]            `json:"method_key,omitzero"`
	Installments  Nullable[int]               `json:"installments,omitzero"`
	CardOrigin    Nullable[FeeRuleCardOrigin] `json:"card_origin,omitzero"`
	Currency      Nullable[Currency]          `json:"currency,omitzero"`
	PercentBps    *int                        `json:"percent_bps,omitempty"`
	FixedMinor    *int64                      `json:"fixed_minor,omitempty,string"`
	FixedCurrency *Currency                   `json:"fixed_currency,omitempty"`
}

func (p *PaymentProviderConfigFeeRuleUpdateParams) validate(v *validation) {
	var methodKey *string
	if value, ok := p.MethodKey.Get(); ok {
		methodKey = &value
	}
	var installments *int
	if value, ok := p.Installments.Get(); ok {
		installments = &value
	}
	var origin *FeeRuleCardOrigin
	if value, ok := p.CardOrigin.Get(); ok {
		origin = &value
	}
	var cur *Currency
	if value, ok := p.Currency.Get(); ok {
		cur = &value
	}
	paymentProviderConfigsFeeMatch(v, methodKey, installments, origin, cur)
	if p.PercentBps != nil {
		paymentProviderConfigsPercent(v, *p.PercentBps)
	}
	v.nonNegative("fixed_minor", p.FixedMinor)
	if p.FixedCurrency != nil {
		v.required("fixed_currency", string(*p.FixedCurrency))
	}
}

func paymentProviderConfigsStatus(v *validation, status PaymentProviderConfigStatus) {
	v.required("status", string(status))
	v.oneOf("status", string(status), string(PaymentProviderConfigStatusActive), string(PaymentProviderConfigStatusDisabled))
}

func paymentProviderConfigsFeeMatch(v *validation, methodKey *string, installments *int, origin *FeeRuleCardOrigin, currency *Currency) {
	if methodKey != nil && *methodKey == "" {
		v.add("method_key", "must not be empty (leave it out or send null for any method)")
	}
	if installments != nil && *installments < 2 {
		v.add("installments", "must be at least 2 (leave it out or send null for a single payment)")
	}
	if origin != nil {
		v.required("card_origin", string(*origin))
		v.oneOf("card_origin", string(*origin), string(FeeRuleCardOriginDomestic), string(FeeRuleCardOriginInternational))
	}
	if currency != nil {
		v.required("currency", string(*currency))
	}
}

func paymentProviderConfigsPercent(v *validation, bps int) {
	if bps < 0 || bps > 10000 {
		v.add("percent_bps", "must be between 0 and 10000")
	}
}

// PaymentProviderConfigsService manages the account's connections to payment providers. Writes are live mode only:
// sandbox keys (sk_test_) can read configs, but Create, Update and Delete answer 403.
type PaymentProviderConfigsService struct {
	b *backend
	// FeeRules manages the fee rules of one config.
	FeeRules *PaymentProviderConfigFeeRulesService
}

func newPaymentProviderConfigsService(b *backend) *PaymentProviderConfigsService {
	return &PaymentProviderConfigsService{b: b, FeeRules: &PaymentProviderConfigFeeRulesService{b: b}}
}

// List returns one page of configs.
func (s *PaymentProviderConfigsService) List(ctx context.Context, params *PaymentProviderConfigListParams, opts ...RequestOption) (*Page[PaymentProviderConfig], error) {
	return callPage[PaymentProviderConfig](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payment-provider-configs"},
		query: params, params: params, label: "paymentProviderConfigs.list params",
	}, opts)
}

// ListAutoPaging iterates over every config from the page params selects, fetching pages as needed.
func (s *PaymentProviderConfigsService) ListAutoPaging(ctx context.Context, params *PaymentProviderConfigListParams, opts ...RequestOption) iter.Seq2[PaymentProviderConfig, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[PaymentProviderConfig], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Create connects the account to a provider after validating the config against the provider definition. The
// account id is required and goes in the query.
func (s *PaymentProviderConfigsService) Create(ctx context.Context, params *PaymentProviderConfigCreateParams, opts ...RequestOption) (*PaymentProviderConfig, error) {
	if params == nil {
		params = &PaymentProviderConfigCreateParams{}
	}
	return call[PaymentProviderConfig](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payment-provider-configs"},
		query: params, body: params, params: params, label: "paymentProviderConfigs.create params",
	}, opts)
}

// Get returns a config with its FeeRules. The config id identifies the account.
func (s *PaymentProviderConfigsService) Get(ctx context.Context, configID string, opts ...RequestOption) (*PaymentProviderConfig, error) {
	return call[PaymentProviderConfig](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "payment-provider-configs", configID}}, opts)
}

// Update changes a config with PUT, but every field is optional: fields left out keep their value.
func (s *PaymentProviderConfigsService) Update(ctx context.Context, configID string, params *PaymentProviderConfigUpdateParams, opts ...RequestOption) (*PaymentProviderConfig, error) {
	if params == nil {
		params = &PaymentProviderConfigUpdateParams{}
	}
	return call[PaymentProviderConfig](ctx, s.b, &request{
		method: http.MethodPut, segments: []string{"v1", "payment-provider-configs", configID},
		body: params, params: params, label: "paymentProviderConfigs.update params",
	}, opts)
}

// Delete soft-deletes a config; charges keep pointing to it.
func (s *PaymentProviderConfigsService) Delete(ctx context.Context, configID string, opts ...RequestOption) error {
	return callVoid(ctx, s.b, &request{method: http.MethodDelete, segments: []string{"v1", "payment-provider-configs", configID}}, opts)
}

// Routing returns the rules of the active routing policy that list the config. params may be nil.
func (s *PaymentProviderConfigsService) Routing(ctx context.Context, configID string, params *PaymentProviderConfigRoutingParams, opts ...RequestOption) (*PaymentProviderConfigRouting, error) {
	return call[PaymentProviderConfigRouting](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payment-provider-configs", configID, "routing"},
		query: params, params: params, label: "paymentProviderConfigs.routing params",
	}, opts)
}

// PaymentProviderConfigFeeRulesService manages the fee rules of one config. The config id identifies the account.
// Writes are live mode only: sandbox keys get 403.
type PaymentProviderConfigFeeRulesService struct{ b *backend }

func paymentProviderConfigsFeeRulePath(configID string, rest ...string) []string {
	return append([]string{"v1", "payment-provider-configs", configID, "fee-rules"}, rest...)
}

// List returns every rule of the config, not paginated: any method first, then by installments, card origin and
// currency.
func (s *PaymentProviderConfigFeeRulesService) List(ctx context.Context, configID string, opts ...RequestOption) ([]PaymentProviderConfigFeeRuleView, error) {
	return callList[PaymentProviderConfigFeeRuleView](ctx, s.b, &request{method: http.MethodGet, segments: paymentProviderConfigsFeeRulePath(configID)}, opts)
}

// Create adds a fee rule. A clash with an existing match fails with 409; validation errors are 422 with field paths.
func (s *PaymentProviderConfigFeeRulesService) Create(ctx context.Context, configID string, params *PaymentProviderConfigFeeRuleCreateParams, opts ...RequestOption) (*PaymentProviderConfigFeeRuleView, error) {
	if params == nil {
		params = &PaymentProviderConfigFeeRuleCreateParams{}
	}
	return call[PaymentProviderConfigFeeRuleView](ctx, s.b, &request{
		method: http.MethodPost, segments: paymentProviderConfigsFeeRulePath(configID),
		body: params, params: params, label: "paymentProviderConfigs.feeRules.create params",
	}, opts)
}

// Update changes a fee rule with PUT, but every field is optional: fields left out keep their value.
func (s *PaymentProviderConfigFeeRulesService) Update(ctx context.Context, configID, ruleID string, params *PaymentProviderConfigFeeRuleUpdateParams, opts ...RequestOption) (*PaymentProviderConfigFeeRuleView, error) {
	if params == nil {
		params = &PaymentProviderConfigFeeRuleUpdateParams{}
	}
	return call[PaymentProviderConfigFeeRuleView](ctx, s.b, &request{
		method: http.MethodPut, segments: paymentProviderConfigsFeeRulePath(configID, ruleID),
		body: params, params: params, label: "paymentProviderConfigs.feeRules.update params",
	}, opts)
}

// Delete removes a fee rule.
func (s *PaymentProviderConfigFeeRulesService) Delete(ctx context.Context, configID, ruleID string, opts ...RequestOption) error {
	return callVoid(ctx, s.b, &request{method: http.MethodDelete, segments: paymentProviderConfigsFeeRulePath(configID, ruleID)}, opts)
}

// Options returns what a rule of the config can match: the allowed methods, card origins, currencies and the
// percent range.
func (s *PaymentProviderConfigFeeRulesService) Options(ctx context.Context, configID string, opts ...RequestOption) (*PaymentProviderConfigFeeRuleOptions, error) {
	return call[PaymentProviderConfigFeeRuleOptions](ctx, s.b, &request{
		method: http.MethodGet, segments: paymentProviderConfigsFeeRulePath(configID, "options"),
	}, opts)
}
