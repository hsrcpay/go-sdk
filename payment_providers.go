package hsrcpay

import (
	"bytes"
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"net/url"
	"strconv"
)

// PaymentProviderMethodKind is the kind of a payment method a provider supports.
type PaymentProviderMethodKind string

// Payment provider method kinds.
const (
	PaymentProviderMethodKindCard         PaymentProviderMethodKind = "card"
	PaymentProviderMethodKindWallet       PaymentProviderMethodKind = "wallet"
	PaymentProviderMethodKindBankDebit    PaymentProviderMethodKind = "bank_debit"
	PaymentProviderMethodKindBankTransfer PaymentProviderMethodKind = "bank_transfer"
	PaymentProviderMethodKindCrypto       PaymentProviderMethodKind = "crypto"
)

// PaymentProviderEnvironment is an environment a provider runs in.
type PaymentProviderEnvironment string

// Payment provider environments.
const (
	PaymentProviderEnvironmentProduction PaymentProviderEnvironment = "production"
	PaymentProviderEnvironmentSandbox    PaymentProviderEnvironment = "sandbox"
)

// PaymentProviderField is one credentials or options field of a provider.
type PaymentProviderField struct {
	// Key is the key of the field in credentials or options.
	Key   string `json:"key"`
	Label string `json:"label"`
	// Secret marks a value that is never returned: configs show it masked.
	Secret      bool     `json:"secret"`
	Required    bool     `json:"required"`
	HelpText    *string  `json:"help_text"`
	Placeholder *string  `json:"placeholder"`
	Order       *float64 `json:"order"`
}

// PaymentProviderCountries is where a provider serves: every country (Global) or the listed ISO 3166-1 alpha-2
// codes. The API sends the string "global" or an array.
type PaymentProviderCountries struct {
	Global bool
	Codes  []string
}

// UnmarshalJSON reads "global" or an array of country codes.
func (c *PaymentProviderCountries) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*c = PaymentProviderCountries{Global: s == "global"}
		if s != "global" {
			c.Codes = []string{s}
		}
		return nil
	}
	var codes []string
	if err := json.Unmarshal(data, &codes); err != nil {
		return err
	}
	*c = PaymentProviderCountries{Codes: codes}
	return nil
}

// MarshalJSON writes "global" or the array of codes.
func (c PaymentProviderCountries) MarshalJSON() ([]byte, error) {
	if c.Global {
		return []byte(`"global"`), nil
	}
	if c.Codes == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(c.Codes)
}

// Serves reports whether the provider serves country.
func (c PaymentProviderCountries) Serves(country string) bool {
	if c.Global {
		return true
	}
	for _, code := range c.Codes {
		if code == country {
			return true
		}
	}
	return false
}

// PaymentProvider is an entry of the provider catalog. The method data lives on the provider: MethodKinds,
// MethodKeys and Capabilities. Connect a provider with [PaymentProviderConfigsService.Create], using Identifier as
// ProviderIdentifier.
type PaymentProvider struct {
	// Object is always "payment_provider".
	Object string `json:"object"`
	// Identifier is the stable identifier, for example "stripe". Path parameter of Get.
	Identifier string `json:"identifier"`
	Name       string `json:"name"`
	// Family groups several identifiers.
	Family    string                   `json:"family"`
	Countries PaymentProviderCountries `json:"countries"`
	// Environments holds PaymentProviderEnvironment values.
	Environments []PaymentProviderEnvironment `json:"environments"`
	// DefinitionHash is the hash of the provider definition. Configs record the hash they were written against.
	DefinitionHash    string                 `json:"definition_hash"`
	CredentialsFields []PaymentProviderField `json:"credentials_fields"`
	OptionsFields     []PaymentProviderField `json:"options_fields"`
	// CredentialsSchema is the JSON Schema of credentials.
	CredentialsSchema map[string]any `json:"credentials_schema"`
	// OptionsSchema is the JSON Schema of options.
	OptionsSchema map[string]any `json:"options_schema"`
	// Ingest says how the provider sends notifications back.
	Ingest map[string]any `json:"ingest"`
	// MethodKinds holds PaymentProviderMethodKind values.
	MethodKinds []PaymentProviderMethodKind `json:"method_kinds"`
	// MethodKeys are for example "card:visa" or "wallet:cash_app_pay".
	MethodKeys []string `json:"method_keys"`
	// Capabilities is everything the provider can do, per method. Amounts in it (amountMinor) are decimal strings.
	Capabilities []json.RawMessage `json:"capabilities"`
	// SuggestedAllowedCapabilities is a starting point for a config's AllowedCapabilities: only the card flows the
	// provider gives to every merchant.
	SuggestedAllowedCapabilities []json.RawMessage `json:"suggested_allowed_capabilities"`
}

// PaymentProviderListParams searches the catalog. AccountID and SandboxMode pick the catalog mode the same way
// and the API refuses both together. With neither, providers of every environment are returned.
type PaymentProviderListParams struct {
	PageParams
	// AccountID returns the providers of the account's mode (a test account is sandbox). Not with SandboxMode.
	AccountID *string `query:"account_id"`
	// SandboxMode true returns sandbox providers only, false production only. Not with AccountID. It is sent as the
	// string "true" or "false".
	SandboxMode *bool `query:"-"`
	// Query matches identifier, name, family and method keys.
	Query      *string                    `query:"query"`
	MethodKind *PaymentProviderMethodKind `query:"method_kind"`
	// MethodKey is for example "card:visa".
	MethodKey *string `query:"method_key"`
	// Country returns providers that serve this country or every country.
	Country *string `query:"country"`
}

func (p *PaymentProviderListParams) validate(v *validation) {
	p.validatePage(v)
	paymentProvidersCatalogMode(v, p.AccountID, p.SandboxMode)
	if p.MethodKind != nil {
		v.oneOf("method_kind", string(*p.MethodKind), string(PaymentProviderMethodKindCard), string(PaymentProviderMethodKindWallet),
			string(PaymentProviderMethodKindBankDebit), string(PaymentProviderMethodKindBankTransfer), string(PaymentProviderMethodKindCrypto))
	}
}

// PaymentProviderGetParams picks the catalog mode of [PaymentProvidersService.Get].
type PaymentProviderGetParams struct {
	// AccountID reads the provider in the account's mode (a test account is sandbox). Not with SandboxMode.
	AccountID *string `query:"account_id"`
	// SandboxMode true reads the sandbox definition, false production. Not with AccountID.
	SandboxMode *bool `query:"-"`
}

func (p *PaymentProviderGetParams) validate(v *validation) {
	paymentProvidersCatalogMode(v, p.AccountID, p.SandboxMode)
}

func paymentProvidersCatalogMode(v *validation, accountID *string, sandboxMode *bool) {
	if accountID != nil && *accountID == "" {
		v.add("account_id", "must not be empty")
	}
	if accountID != nil && sandboxMode != nil {
		v.add("sandbox_mode", "send either account_id or sandbox_mode, not both")
	}
}

// paymentProvidersEncode encodes params and adds sandbox_mode as the string "true" or "false": the query encoder
// drops false, but false here means production only.
func paymentProvidersEncode(params any, sandboxMode *bool) (url.Values, error) {
	values, err := encodeQuery(params)
	if err != nil {
		return nil, err
	}
	if sandboxMode != nil {
		values.Set("sandbox_mode", strconv.FormatBool(*sandboxMode))
	}
	return values, nil
}

// PaymentProvidersService reads the provider catalog. Each entry lists the credentials and options a connection
// needs and the methods the provider supports. Connect a provider with [PaymentProviderConfigsService.Create].
type PaymentProvidersService struct{ b *backend }

func newPaymentProvidersService(b *backend) *PaymentProvidersService {
	return &PaymentProvidersService{b: b}
}

// List returns one page of the catalog, ordered by name.
func (s *PaymentProvidersService) List(ctx context.Context, params *PaymentProviderListParams, opts ...RequestOption) (*Page[PaymentProvider], error) {
	var sandbox *bool
	if params != nil {
		sandbox = params.SandboxMode
	}
	query, err := paymentProvidersEncode(params, sandbox)
	if err != nil {
		return nil, err
	}
	return callPage[PaymentProvider](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payment-providers"},
		query: query, params: params, label: "paymentProviders.list params",
	}, opts)
}

// ListAutoPaging iterates over every catalog entry from the page params selects, fetching pages as needed.
func (s *PaymentProvidersService) ListAutoPaging(ctx context.Context, params *PaymentProviderListParams, opts ...RequestOption) iter.Seq2[PaymentProvider, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[PaymentProvider], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Get returns one provider by its identifier, for example "stripe". params may be nil.
func (s *PaymentProvidersService) Get(ctx context.Context, identifier string, params *PaymentProviderGetParams, opts ...RequestOption) (*PaymentProvider, error) {
	var sandbox *bool
	if params != nil {
		sandbox = params.SandboxMode
	}
	query, err := paymentProvidersEncode(params, sandbox)
	if err != nil {
		return nil, err
	}
	return call[PaymentProvider](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payment-providers", identifier},
		query: query, params: params, label: "paymentProviders.retrieve params",
	}, opts)
}
