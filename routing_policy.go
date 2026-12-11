package hsrcpay

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"time"
)

// RoutingPolicyStatus is the state of a routing policy version.
type RoutingPolicyStatus string

// Routing policy statuses.
const (
	RoutingPolicyStatusActive   RoutingPolicyStatus = "active"
	RoutingPolicyStatusArchived RoutingPolicyStatus = "archived"
)

// RoutingPolicyStrategy is how a rule orders its configs: as listed, cheapest first, or by weights.
type RoutingPolicyStrategy string

// Routing policy strategies.
const (
	RoutingPolicyStrategyOrdered  RoutingPolicyStrategy = "ordered"
	RoutingPolicyStrategyCheapest RoutingPolicyStrategy = "cheapest"
	RoutingPolicyStrategyWeighted RoutingPolicyStrategy = "weighted"
)

// RoutingPolicyCountry is a country a rule or a simulation sample can name.
type RoutingPolicyCountry string

// Routing policy countries.
const (
	RoutingPolicyCountryUS RoutingPolicyCountry = "US"
	RoutingPolicyCountryTR RoutingPolicyCountry = "TR"
)

// RoutingPolicySource is which policy a simulation ran: the candidate rules of the request, the active policy, or
// none (autopilot).
type RoutingPolicySource string

// Routing policy sources.
const (
	RoutingPolicySourceCandidate RoutingPolicySource = "candidate"
	RoutingPolicySourceActive    RoutingPolicySource = "active"
	RoutingPolicySourceNone      RoutingPolicySource = "none"
)

// RoutingSimulationOrigin is what decided the order in a simulation. Lowercase, unlike [RoutingOrigin].
type RoutingSimulationOrigin string

// Routing simulation origins.
const (
	RoutingSimulationOriginAutopilot RoutingSimulationOrigin = "autopilot"
	RoutingSimulationOriginPolicy    RoutingSimulationOrigin = "policy"
	RoutingSimulationOriginPinned    RoutingSimulationOrigin = "pinned"
)

// RoutingSampleCardNetwork is a card network of a simulation sample.
type RoutingSampleCardNetwork string

// Routing sample card networks.
const (
	RoutingSampleCardNetworkVisa       RoutingSampleCardNetwork = "visa"
	RoutingSampleCardNetworkMastercard RoutingSampleCardNetwork = "mastercard"
	RoutingSampleCardNetworkTroy       RoutingSampleCardNetwork = "troy"
	RoutingSampleCardNetworkAmex       RoutingSampleCardNetwork = "amex"
	RoutingSampleCardNetworkDiscover   RoutingSampleCardNetwork = "discover"
	RoutingSampleCardNetworkMaestro    RoutingSampleCardNetwork = "maestro"
	RoutingSampleCardNetworkUnionpay   RoutingSampleCardNetwork = "unionpay"
	RoutingSampleCardNetworkDiners     RoutingSampleCardNetwork = "diners"
	RoutingSampleCardNetworkJCB        RoutingSampleCardNetwork = "jcb"
)

// RoutingSampleCardFunding is the funding of a sample card.
type RoutingSampleCardFunding string

// Routing sample card fundings.
const (
	RoutingSampleCardFundingCredit  RoutingSampleCardFunding = "credit"
	RoutingSampleCardFundingDebit   RoutingSampleCardFunding = "debit"
	RoutingSampleCardFundingPrepaid RoutingSampleCardFunding = "prepaid"
)

// RoutingSampleThreeDs is the 3D Secure enrollment of a sample card.
type RoutingSampleThreeDs string

// Routing sample 3D Secure enrollments.
const (
	RoutingSampleThreeDsEnrolled    RoutingSampleThreeDs = "enrolled"
	RoutingSampleThreeDsNotEnrolled RoutingSampleThreeDs = "not_enrolled"
	RoutingSampleThreeDsUnknown     RoutingSampleThreeDs = "unknown"
)

// RoutingSampleTokenSource is the wallet token source of a sample card.
type RoutingSampleTokenSource string

// Routing sample token sources.
const (
	RoutingSampleTokenSourceNone      RoutingSampleTokenSource = "none"
	RoutingSampleTokenSourceApplePay  RoutingSampleTokenSource = "apple_pay"
	RoutingSampleTokenSourceGooglePay RoutingSampleTokenSource = "google_pay"
)

// RoutingPolicyIssue is one finding of a rule list. Path points into the request body, for example
// `rules[2].then.configIds[0]`.
type RoutingPolicyIssue struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// RoutingPolicyAmountRange is the amount condition of a stored rule. Amounts are minor units as decimal strings.
type RoutingPolicyAmountRange struct {
	Min *string `json:"min"`
	Max *string `json:"max"`
}

// RoutingPolicyIntRange is an inclusive integer range of a rule.
type RoutingPolicyIntRange struct {
	Min *int `json:"min,omitempty"`
	Max *int `json:"max,omitempty"`
}

// RoutingPolicyBinRange is an inclusive range of BIN prefixes (digit strings).
type RoutingPolicyBinRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// RoutingPolicyRuleConditions are the conditions of a stored rule. Empty means catch-all.
type RoutingPolicyRuleConditions struct {
	MethodKinds   []string                  `json:"methodKinds"`
	MethodKeys    []string                  `json:"methodKeys"`
	Currencies    []string                  `json:"currencies"`
	AmountMinor   *RoutingPolicyAmountRange `json:"amountMinor"`
	CardNetworks  []string                  `json:"cardNetworks"`
	CardCountries []string                  `json:"cardCountries"`
	Issuers       []string                  `json:"issuers"`
	BinRanges     []RoutingPolicyBinRange   `json:"binRanges"`
	Installments  *RoutingPolicyIntRange    `json:"installments"`
	Metadata      map[string]string         `json:"metadata"`
}

// RoutingPolicyRuleTarget is what a stored rule does: the configs, the strategy and, for weighted, the weights.
type RoutingPolicyRuleTarget struct {
	ConfigIDs []string              `json:"configIds"`
	Strategy  RoutingPolicyStrategy `json:"strategy"`
	Weights   map[string]float64    `json:"weights"`
}

// RoutingPolicyRule is one stored rule.
type RoutingPolicyRule struct {
	// Object is always "routing_policy_rule".
	Object string `json:"object"`
	ID     string `json:"id"`
	// Priority is the 1-based position in the list; lower runs first.
	Priority int                         `json:"priority"`
	When     RoutingPolicyRuleConditions `json:"when"`
	Then     RoutingPolicyRuleTarget     `json:"then"`
}

// RoutingPolicy is one version of the account routing policy, with its rules in priority order.
type RoutingPolicy struct {
	// Object is always "routing_policy".
	Object    string              `json:"object"`
	ID        string              `json:"id"`
	AccountID string              `json:"account_id"`
	Version   int                 `json:"version"`
	Status    RoutingPolicyStatus `json:"status"`
	// Layout is opaque flow editor state, returned as it was saved; JSON null when none.
	Layout    json.RawMessage     `json:"layout"`
	CreatedBy *string             `json:"created_by"`
	CreatedAt time.Time           `json:"created_at"`
	Rules     []RoutingPolicyRule `json:"rules"`
}

// RoutingPolicyVersion is one entry of the version history (without rules).
type RoutingPolicyVersion struct {
	// Object is always "routing_policy_version".
	Object    string              `json:"object"`
	ID        string              `json:"id"`
	Version   int                 `json:"version"`
	Status    RoutingPolicyStatus `json:"status"`
	CreatedBy *string             `json:"created_by"`
	CreatedAt time.Time           `json:"created_at"`
	RuleCount int                 `json:"rule_count"`
}

// SavedRoutingPolicy is the result of a save: the new active version and the warnings of its rules (errors reject
// the save with 422).
type SavedRoutingPolicy struct {
	Policy   RoutingPolicy        `json:"policy"`
	Warnings []RoutingPolicyIssue `json:"warnings"`
}

// DisabledRoutingPolicy is the result of a disable. PolicyID and Version are nil when no policy was active.
type DisabledRoutingPolicy struct {
	Disabled bool    `json:"disabled"`
	PolicyID *string `json:"policy_id"`
	Version  *int    `json:"version"`
}

// RoutingSimulation is the result of a simulation: the steps the real resolver would run, in order, and the configs
// it left out.
type RoutingSimulation struct {
	PolicySource  RoutingPolicySource     `json:"policy_source"`
	RoutingOrigin RoutingSimulationOrigin `json:"routing_origin"`
	Steps         []RoutingExecutionStep  `json:"steps"`
	Rejected      []RoutingRejectedConfig `json:"rejected"`
	// Warnings are the warnings of the candidate rules.
	Warnings []RoutingPolicyIssue `json:"warnings"`
}

// RoutingPolicyAmountRangeParams is the amount condition of a rule, in minor units. Both ends are optional.
type RoutingPolicyAmountRangeParams struct {
	Min *int64 `json:"min,omitempty"`
	Max *int64 `json:"max,omitempty"`
}

// RoutingPolicyConditionsParams are the conditions of a rule as written. Every condition is optional; a rule
// without any matches every payment.
type RoutingPolicyConditionsParams struct {
	MethodKinds []PreferredMethodKind `json:"methodKinds,omitempty"`
	// MethodKeys are for example `card:visa`, `wallet:cash_app_pay`.
	MethodKeys    []string                        `json:"methodKeys,omitempty"`
	Currencies    []Currency                      `json:"currencies,omitempty"`
	AmountMinor   *RoutingPolicyAmountRangeParams `json:"amountMinor,omitempty"`
	CardNetworks  []string                        `json:"cardNetworks,omitempty"`
	CardCountries []RoutingPolicyCountry          `json:"cardCountries,omitempty"`
	Issuers       []string                        `json:"issuers,omitempty"`
	BinRanges     []RoutingPolicyBinRange         `json:"binRanges,omitempty"`
	Installments  *RoutingPolicyIntRange          `json:"installments,omitempty"`
	// Metadata lists metadata values the payment must carry.
	Metadata map[string]string `json:"metadata,omitempty"`
}

func (p *RoutingPolicyConditionsParams) validate(v *validation, path string) {
	for i, kind := range p.MethodKinds {
		paymentsValidateMethodKind(v, indexPath(path+".methodKinds", i, ""), kind)
	}
	for i, c := range p.Currencies {
		paymentsValidateCurrency(v, indexPath(path+".currencies", i, ""), c)
	}
	if p.AmountMinor != nil {
		v.nonNegative(path+".amountMinor.min", p.AmountMinor.Min)
		v.nonNegative(path+".amountMinor.max", p.AmountMinor.Max)
	}
	for i, c := range p.CardCountries {
		routingPolicyValidateCountry(v, indexPath(path+".cardCountries", i, ""), c)
	}
}

func routingPolicyValidateCountry(v *validation, path string, c RoutingPolicyCountry) {
	v.required(path, string(c))
	v.oneOf(path, string(c), string(RoutingPolicyCountryUS), string(RoutingPolicyCountryTR))
}

// RoutingPolicyTargetParams is what a rule does.
type RoutingPolicyTargetParams struct {
	// ConfigIDs are the configs of the rule, in order for `ordered`. At least one.
	ConfigIDs []string              `json:"configIds"`
	Strategy  RoutingPolicyStrategy `json:"strategy"`
	// Weights maps a config id to a weight of at least 0; `weighted` only.
	Weights map[string]float64 `json:"weights,omitempty"`
}

func (p *RoutingPolicyTargetParams) validate(v *validation, path string) {
	if len(p.ConfigIDs) == 0 {
		v.add(path+".configIds", "must list at least one config")
	}
	for i, id := range p.ConfigIDs {
		v.required(indexPath(path+".configIds", i, ""), id)
	}
	v.required(path+".strategy", string(p.Strategy))
	v.oneOf(path+".strategy", string(p.Strategy), string(RoutingPolicyStrategyOrdered),
		string(RoutingPolicyStrategyCheapest), string(RoutingPolicyStrategyWeighted))
	for _, id := range slices.Sorted(maps.Keys(p.Weights)) {
		if p.Weights[id] < 0 {
			v.add(path+".weights."+id, "must not be negative")
		}
	}
}

// RoutingPolicyRuleParams is one rule as written. Its position in the list is its priority.
type RoutingPolicyRuleParams struct {
	// When is optional; leave it nil for a catch-all rule.
	When *RoutingPolicyConditionsParams `json:"when,omitempty"`
	Then RoutingPolicyTargetParams      `json:"then"`
}

func routingPolicyValidateRules(v *validation, rules []RoutingPolicyRuleParams) {
	for i := range rules {
		rule := &rules[i]
		if rule.When != nil {
			rule.When.validate(v, indexPath("rules", i, "when"))
		}
		rule.Then.validate(v, indexPath("rules", i, "then"))
	}
}

// RoutingPolicyRetrieveParams selects the account of [RoutingPolicyService.Get]. AccountID defaults to the account
// of the API key.
type RoutingPolicyRetrieveParams struct {
	AccountID *string `query:"account_id"`
}

// RoutingPolicyDisableParams selects the account of [RoutingPolicyService.Disable].
type RoutingPolicyDisableParams struct {
	AccountID *string `query:"account_id"`
}

// RoutingPolicyVersionRetrieveParams selects the account of [RoutingPolicyVersionsService.Get].
type RoutingPolicyVersionRetrieveParams struct {
	AccountID *string `query:"account_id"`
}

// RoutingPolicyVersionListParams filters the version history.
type RoutingPolicyVersionListParams struct {
	PageParams
	AccountID *string `query:"account_id"`
}

func (p *RoutingPolicyVersionListParams) validate(v *validation) { p.validatePage(v) }

// RoutingPolicySaveParams writes the full rule list.
type RoutingPolicySaveParams struct {
	// AccountID is sent as a query parameter.
	AccountID *string `json:"-" query:"account_id"`
	// Rules is the full rule list in priority order; it replaces the current one. An empty list is sent as [].
	Rules []RoutingPolicyRuleParams `json:"rules"`
	// Layout is opaque flow editor positions, stored as sent (at most 256 KB).
	Layout any `json:"layout,omitempty"`
}

func (p *RoutingPolicySaveParams) validate(v *validation) { routingPolicyValidateRules(v, p.Rules) }

// RoutingSampleCard describes the card of a simulation sample.
type RoutingSampleCard struct {
	// Brand is required.
	Brand RoutingSampleCardNetwork `json:"brand"`
	// AcceptanceNetworks are other networks that can process the card (co-badge).
	AcceptanceNetworks []RoutingSampleCardNetwork `json:"acceptance_networks,omitempty"`
	// Funding defaults to `credit`.
	Funding *RoutingSampleCardFunding `json:"funding,omitempty"`
	// Country is the issuer country.
	Country *RoutingPolicyCountry `json:"country,omitempty"`
	Issuer  *string               `json:"issuer,omitempty"`
	// Bin is 1 to 19 digits.
	Bin *string `json:"bin,omitempty"`
	// ThreeDs defaults to `unknown`.
	ThreeDs               *RoutingSampleThreeDs `json:"three_ds,omitempty"`
	IssuerRequiresThreeDs *bool                 `json:"issuer_requires_three_ds,omitempty"`
	// TokenSource defaults to `none`.
	TokenSource           *RoutingSampleTokenSource `json:"token_source,omitempty"`
	PlatformHoldsCardData *bool                     `json:"platform_holds_card_data,omitempty"`
}

// RoutingSampleCrypto is the crypto asset of a simulation sample: lowercase letters, digits and underscores.
type RoutingSampleCrypto struct {
	Asset   string `json:"asset"`
	Network string `json:"network"`
}

// RoutingSampleMethodKey is a wallet or bank method of a simulation sample.
type RoutingSampleMethodKey struct {
	// Kind is `wallet`, `bank_debit` or `bank_transfer`.
	Kind PreferredMethodKind `json:"kind"`
	// MethodKey is for example `wallet:cash_app_pay`.
	MethodKey string `json:"method_key"`
}

// RoutingSampleMethod is the method of a simulation sample: card facts, a crypto asset, or the method key of a
// wallet or bank method. Build it with [CardSampleMethod], [CryptoSampleMethod] or [MethodKeySampleMethod]; set
// exactly one field when you fill it yourself.
type RoutingSampleMethod struct {
	Card      *RoutingSampleCard
	Crypto    *RoutingSampleCrypto
	MethodKey *RoutingSampleMethodKey
}

// CardSampleMethod is a sample paid by card.
func CardSampleMethod(card RoutingSampleCard) RoutingSampleMethod {
	return RoutingSampleMethod{Card: &card}
}

// CryptoSampleMethod is a sample paid with a crypto asset on a network.
func CryptoSampleMethod(asset, network string) RoutingSampleMethod {
	return RoutingSampleMethod{Crypto: &RoutingSampleCrypto{Asset: asset, Network: network}}
}

// MethodKeySampleMethod is a sample paid with a wallet or bank method, for example
// MethodKeySampleMethod(PreferredMethodKindWallet, "wallet:cash_app_pay").
func MethodKeySampleMethod(kind PreferredMethodKind, methodKey string) RoutingSampleMethod {
	return RoutingSampleMethod{MethodKey: &RoutingSampleMethodKey{Kind: kind, MethodKey: methodKey}}
}

func (m *RoutingSampleMethod) variants() int {
	n := 0
	if m.Card != nil {
		n++
	}
	if m.Crypto != nil {
		n++
	}
	if m.MethodKey != nil {
		n++
	}
	return n
}

var (
	routingPolicyLowerToken = regexp.MustCompile(`^[a-z0-9_]+$`)
	routingPolicyBin        = regexp.MustCompile(`^\d{1,19}$`)
)

func (m *RoutingSampleMethod) validate(v *validation, path string) {
	if m.variants() != 1 {
		v.add(path, "set exactly one of Card, Crypto or MethodKey")
		return
	}
	switch {
	case m.Card != nil:
		c := m.Card
		v.required(path+".brand", string(c.Brand))
		routingPolicyValidateNetwork(v, path+".brand", c.Brand)
		for i, n := range c.AcceptanceNetworks {
			routingPolicyValidateNetwork(v, indexPath(path+".acceptance_networks", i, ""), n)
		}
		if c.Funding != nil {
			v.oneOf(path+".funding", string(*c.Funding), string(RoutingSampleCardFundingCredit),
				string(RoutingSampleCardFundingDebit), string(RoutingSampleCardFundingPrepaid))
		}
		if c.Country != nil {
			routingPolicyValidateCountry(v, path+".country", *c.Country)
		}
		if c.Bin != nil && !routingPolicyBin.MatchString(*c.Bin) {
			v.add(path+".bin", "must be 1 to 19 digits")
		}
		if c.ThreeDs != nil {
			v.oneOf(path+".three_ds", string(*c.ThreeDs), string(RoutingSampleThreeDsEnrolled),
				string(RoutingSampleThreeDsNotEnrolled), string(RoutingSampleThreeDsUnknown))
		}
		if c.TokenSource != nil {
			v.oneOf(path+".token_source", string(*c.TokenSource), string(RoutingSampleTokenSourceNone),
				string(RoutingSampleTokenSourceApplePay), string(RoutingSampleTokenSourceGooglePay))
		}
	case m.Crypto != nil:
		if !routingPolicyLowerToken.MatchString(m.Crypto.Asset) {
			v.add(path+".asset", "lowercase letters, digits and underscore only")
		}
		if !routingPolicyLowerToken.MatchString(m.Crypto.Network) {
			v.add(path+".network", "lowercase letters, digits and underscore only")
		}
	case m.MethodKey != nil:
		v.required(path+".kind", string(m.MethodKey.Kind))
		v.oneOf(path+".kind", string(m.MethodKey.Kind), string(PreferredMethodKindWallet),
			string(PreferredMethodKindBankDebit), string(PreferredMethodKindBankTransfer))
		v.required(path+".method_key", m.MethodKey.MethodKey)
	}
}

func routingPolicyValidateNetwork(v *validation, path string, n RoutingSampleCardNetwork) {
	v.oneOf(path, string(n), string(RoutingSampleCardNetworkVisa), string(RoutingSampleCardNetworkMastercard),
		string(RoutingSampleCardNetworkTroy), string(RoutingSampleCardNetworkAmex), string(RoutingSampleCardNetworkDiscover),
		string(RoutingSampleCardNetworkMaestro), string(RoutingSampleCardNetworkUnionpay),
		string(RoutingSampleCardNetworkDiners), string(RoutingSampleCardNetworkJCB))
}

// MarshalJSON writes the variant with its `kind` discriminator.
func (m RoutingSampleMethod) MarshalJSON() ([]byte, error) {
	type card RoutingSampleCard
	switch {
	case m.variants() != 1:
		return nil, fmt.Errorf("hsrcpay: sample method: set exactly one of Card, Crypto or MethodKey")
	case m.Card != nil:
		return json.Marshal(struct {
			Kind string `json:"kind"`
			card
		}{"card", card(*m.Card)})
	case m.Crypto != nil:
		return json.Marshal(struct {
			Kind string `json:"kind"`
			RoutingSampleCrypto
		}{"crypto", *m.Crypto})
	default:
		return json.Marshal(m.MethodKey)
	}
}

// RoutingSimulationPreferences are the preferences of a simulation sample (snake_case keys, unlike the rules).
type RoutingSimulationPreferences struct {
	MethodKinds        []PreferredMethodKind `json:"method_kinds,omitempty"`
	Capture            *PaymentCapture       `json:"capture,omitempty"`
	CardAuthentication *CardAuthentication   `json:"card_authentication,omitempty"`
	Reuse              *PaymentReuse         `json:"reuse,omitempty"`
	Channel            *PaymentChannel       `json:"channel,omitempty"`
	ConfigIDs          []string              `json:"config_ids,omitempty"`
}

// RoutingSimulationSample is a sample payment for a simulation.
type RoutingSimulationSample struct {
	// AmountMinor is the amount in minor units; not negative.
	AmountMinor int64               `json:"amount_minor"`
	Currency    Currency            `json:"currency"`
	Method      RoutingSampleMethod `json:"method"`
	// CustomerCountry is the customer's country, when known.
	CustomerCountry *RoutingPolicyCountry `json:"customer_country,omitempty"`
	// Installments is at least 1.
	Installments *int                          `json:"installments,omitempty"`
	Preferences  *RoutingSimulationPreferences `json:"preferences,omitempty"`
	Metadata     map[string]string             `json:"metadata,omitempty"`
	// Seed seeds the weighted strategy so a simulation is reproducible (0 to 4294967295).
	Seed *int64 `json:"seed,omitempty"`
}

func (s *RoutingSimulationSample) validate(v *validation, path string) {
	if s.AmountMinor < 0 {
		v.add(path+".amount_minor", "must not be negative")
	}
	paymentsValidateCurrency(v, path+".currency", s.Currency)
	s.Method.validate(v, path+".method")
	if s.CustomerCountry != nil {
		routingPolicyValidateCountry(v, path+".customer_country", *s.CustomerCountry)
	}
	if s.Installments != nil && *s.Installments < 1 {
		v.add(path+".installments", "must be at least 1")
	}
	if p := s.Preferences; p != nil {
		paymentsValidatePreferenceFields(v, path+".preferences", p.MethodKinds, p.Capture, p.Reuse, p.Channel, p.ConfigIDs)
		if p.CardAuthentication != nil {
			paymentsValidateCardAuthentication(v, path+".preferences.card_authentication", *p.CardAuthentication)
		}
	}
	if s.Seed != nil && (*s.Seed < 0 || *s.Seed > 0xffffffff) {
		v.add(path+".seed", "must be between 0 and 4294967295")
	}
}

// RoutingPolicySimulateParams runs the resolver on a sample payment.
type RoutingPolicySimulateParams struct {
	// AccountID is sent as a query parameter.
	AccountID *string                 `json:"-" query:"account_id"`
	Sample    RoutingSimulationSample `json:"sample"`
	// Rules is a candidate rule list, same shape as a save. nil runs the active policy; an empty non-nil list is sent
	// as [] (no rules).
	Rules []RoutingPolicyRuleParams `json:"rules,omitzero"`
}

func (p *RoutingPolicySimulateParams) validate(v *validation) {
	p.Sample.validate(v, "sample")
	routingPolicyValidateRules(v, p.Rules)
}

// RoutingPolicyService manages the account routing policy: ordered rules that pick and order provider configs for
// a payment. Without an active policy the account runs on autopilot (cost order). AccountID goes in the query and
// defaults to the account of the API key.
type RoutingPolicyService struct {
	b *backend
	// Versions reads the version history.
	Versions *RoutingPolicyVersionsService
}

func newRoutingPolicyService(b *backend) *RoutingPolicyService {
	return &RoutingPolicyService{b: b, Versions: &RoutingPolicyVersionsService{b: b}}
}

// Get returns the active policy, or nil (and no error) when the account runs on autopilot. params may be nil.
func (s *RoutingPolicyService) Get(ctx context.Context, params *RoutingPolicyRetrieveParams, opts ...RequestOption) (*RoutingPolicy, error) {
	policy, err := call[*RoutingPolicy](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "routing-policy"},
		query: params, params: params, label: "routingPolicy.retrieve params",
	}, opts)
	if err != nil {
		return nil, err
	}
	return *policy, nil
}

// Save writes the full rule list as a new version and activates it; the previous version is archived. Rule errors
// answer 422 with `details.errors`; warnings are saved and returned.
//
// Every call writes a new version, so this PUT is sent once by default, unlike other PUT calls. Pass
// [WithMaxRetries] to retry anyway.
func (s *RoutingPolicyService) Save(ctx context.Context, params *RoutingPolicySaveParams, opts ...RequestOption) (*SavedRoutingPolicy, error) {
	body := RoutingPolicySaveParams{}
	if params != nil {
		body = *params
	}
	if body.Rules == nil {
		body.Rules = []RoutingPolicyRuleParams{}
	}
	return call[SavedRoutingPolicy](ctx, s.b, &request{
		method: http.MethodPut, segments: []string{"v1", "routing-policy"},
		query: &body, body: &body, params: &body, label: "routingPolicy.save params", sendOnce: true,
	}, opts)
}

// Disable archives the active policy: payments go back to autopilot. params may be nil.
func (s *RoutingPolicyService) Disable(ctx context.Context, params *RoutingPolicyDisableParams, opts ...RequestOption) (*DisabledRoutingPolicy, error) {
	return call[DisabledRoutingPolicy](ctx, s.b, &request{
		method: http.MethodDelete, segments: []string{"v1", "routing-policy"},
		query: params, params: params, label: "routingPolicy.disable params",
	}, opts)
}

// Simulate runs the real resolver on a sample payment with the candidate Rules, or the active policy when Rules is
// nil. Writes nothing.
func (s *RoutingPolicyService) Simulate(ctx context.Context, params *RoutingPolicySimulateParams, opts ...RequestOption) (*RoutingSimulation, error) {
	if params == nil {
		params = &RoutingPolicySimulateParams{}
	}
	return call[RoutingSimulation](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "routing-policy", "simulate"},
		query: params, body: params, params: params, label: "routingPolicy.simulate params",
	}, opts)
}

// RoutingPolicyVersionsService reads the version history of the routing policy, newest first.
type RoutingPolicyVersionsService struct{ b *backend }

// List returns one page of versions, newest first.
func (s *RoutingPolicyVersionsService) List(ctx context.Context, params *RoutingPolicyVersionListParams, opts ...RequestOption) (*Page[RoutingPolicyVersion], error) {
	return callPage[RoutingPolicyVersion](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "routing-policy", "versions"},
		query: params, params: params, label: "routingPolicy.versions.list params",
	}, opts)
}

// ListAutoPaging iterates over every version from the page params selects, fetching pages as needed.
func (s *RoutingPolicyVersionsService) ListAutoPaging(ctx context.Context, params *RoutingPolicyVersionListParams, opts ...RequestOption) iter.Seq2[RoutingPolicyVersion, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[RoutingPolicyVersion], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Get returns one version with its rules, active or archived. params may be nil.
func (s *RoutingPolicyVersionsService) Get(ctx context.Context, versionID string, params *RoutingPolicyVersionRetrieveParams, opts ...RequestOption) (*RoutingPolicy, error) {
	return call[RoutingPolicy](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "routing-policy", "versions", versionID},
		query: params, params: params, label: "routingPolicy.versions.retrieve params",
	}, opts)
}
