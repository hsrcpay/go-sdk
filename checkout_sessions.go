package hsrcpay

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// CheckoutSessionStatus is the lifecycle state of a checkout session.
type CheckoutSessionStatus string

// Checkout session statuses.
const (
	CheckoutSessionStatusPending    CheckoutSessionStatus = "PENDING"
	CheckoutSessionStatusProcessing CheckoutSessionStatus = "PROCESSING"
	CheckoutSessionStatusCompleted  CheckoutSessionStatus = "COMPLETED"
	CheckoutSessionStatusExpired    CheckoutSessionStatus = "EXPIRED"
	CheckoutSessionStatusCancelled  CheckoutSessionStatus = "CANCELLED"
	CheckoutSessionStatusFailed     CheckoutSessionStatus = "FAILED"
)

// AmountMode says how the amount of a checkout session is set.
type AmountMode string

// Amount modes.
const (
	AmountModeFixed         AmountMode = "FIXED"
	AmountModeCustomerInput AmountMode = "CUSTOMER_INPUT"
	AmountModeLineItems     AmountMode = "LINE_ITEMS"
)

// CollectAddress says which addresses the hosted checkout asks for.
type CollectAddress string

// Address collection modes.
const (
	CollectAddressNone    CollectAddress = "NONE"
	CollectAddressBilling CollectAddress = "BILLING"
	CollectAddressBoth    CollectAddress = "BOTH"
)

// AfterCompletionType says what the payer sees after paying.
type AfterCompletionType string

// After-completion types.
const (
	AfterCompletionTypeHostedPage AfterCompletionType = "HOSTED_PAGE"
	AfterCompletionTypeMessage    AfterCompletionType = "MESSAGE"
	AfterCompletionTypeRedirect   AfterCompletionType = "REDIRECT"
)

// LineItemSourceType tells catalog line items from custom ones.
type LineItemSourceType string

// Line item source types.
const (
	LineItemSourceTypeCustom       LineItemSourceType = "CUSTOM"
	LineItemSourceTypeProductPrice LineItemSourceType = "PRODUCT_PRICE"
)

// CheckoutCustomFieldType is the input type of a custom field on the hosted checkout.
type CheckoutCustomFieldType string

// Custom field types.
const (
	CheckoutCustomFieldTypeText     CheckoutCustomFieldType = "TEXT"
	CheckoutCustomFieldTypeNumber   CheckoutCustomFieldType = "NUMBER"
	CheckoutCustomFieldTypeDropdown CheckoutCustomFieldType = "DROPDOWN"
	CheckoutCustomFieldTypeCheckbox CheckoutCustomFieldType = "CHECKBOX"
)

// CheckoutCatalogInterval is the billing period of a catalog price on a line item. Upper case, unlike the interval
// of a price.
type CheckoutCatalogInterval string

// Catalog intervals.
const (
	CheckoutCatalogIntervalDay   CheckoutCatalogInterval = "DAY"
	CheckoutCatalogIntervalWeek  CheckoutCatalogInterval = "WEEK"
	CheckoutCatalogIntervalMonth CheckoutCatalogInterval = "MONTH"
	CheckoutCatalogIntervalYear  CheckoutCatalogInterval = "YEAR"
)

// CheckoutLineItemCatalogProduct is the catalog product a line item sells, as shown on the hosted checkout.
type CheckoutLineItemCatalogProduct struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description *string  `json:"description"`
	Images      []string `json:"images"`
	// MarketingFeatures are plain bullet texts.
	MarketingFeatures []string `json:"marketing_features"`
	UnitLabel         *string  `json:"unit_label"`
	URL               *string  `json:"url"`
}

// CheckoutLineItemCatalogPrice is the catalog price a line item sells, as shown on the hosted checkout.
type CheckoutLineItemCatalogPrice struct {
	ID   string    `json:"id"`
	Type PriceType `json:"type"`
	// Interval is nil for one-time prices.
	Interval        *CheckoutCatalogInterval `json:"interval"`
	IntervalCount   int                      `json:"interval_count"`
	UsageType       PriceUsageType           `json:"usage_type"`
	TrialPeriodDays *int                     `json:"trial_period_days"`
}

// CheckoutLineItemCatalog is the display snapshot of the catalog product and price of a line item.
type CheckoutLineItemCatalog struct {
	Product *CheckoutLineItemCatalogProduct `json:"product"`
	Price   *CheckoutLineItemCatalogPrice   `json:"price"`
}

// CheckoutCustomField is a custom field the hosted checkout asks for, copied from the payment link.
type CheckoutCustomField struct {
	// Key is the key of the answer in CheckoutSession.CustomFieldsValues.
	Key          string                  `json:"key"`
	Label        string                  `json:"label"`
	Type         CheckoutCustomFieldType `json:"type"`
	Required     bool                    `json:"required"`
	Placeholder  *string                 `json:"placeholder"`
	DisplayOrder *int                    `json:"display_order"`
}

// CheckoutPaymentMethod is a payment method the payer can use on a session.
type CheckoutPaymentMethod struct {
	// MethodKey is for example "card:visa" or "wallet:cash_app_pay".
	MethodKey string `json:"method_key"`
	// Kind is "card", "wallet", "bank_debit", "bank_transfer" or "crypto".
	Kind string `json:"kind"`
	// Label is the display name, for example "Cash App Pay".
	Label string `json:"label"`
	// CustomerActions are what the payer may have to do: "redirect", "qr", "three_ds", ...
	CustomerActions []string `json:"customer_actions"`
	// CustomerCountries are the ISO 3166-1 alpha-2 countries the method is limited to; nil for any country.
	CustomerCountries []string `json:"customer_countries"`
}

// CheckoutPaymentNextAction is what the payer does next. Type is "three_ds_form" or "redirect" (URL set), "qr"
// (Data and maybe ExpiresAt set) or "push_transfer" (Address, Asset, Network, Amount, ExpiresAt and maybe Memo set).
type CheckoutPaymentNextAction struct {
	Type string  `json:"type"`
	URL  *string `json:"url,omitempty"`
	Data *string `json:"data,omitempty"`
	// ExpiresAt is an ISO-8601 timestamp.
	ExpiresAt *string `json:"expires_at,omitempty"`
	Address   *string `json:"address,omitempty"`
	Asset     *string `json:"asset,omitempty"`
	Network   *string `json:"network,omitempty"`
	// Amount is the asset amount as a decimal string.
	Amount *string `json:"amount,omitempty"`
	Memo   *string `json:"memo,omitempty"`
}

// CheckoutSessionPayment is the current payment of a session, on hosted checkout reads.
type CheckoutSessionPayment struct {
	ID         string                     `json:"id"`
	Status     PaymentStatus              `json:"status"`
	NextAction *CheckoutPaymentNextAction `json:"next_action"`
	WalletID   *string                    `json:"wallet_id"`
	// WalletAmount is what the customer's wallet pays, in minor units; the rest is charged to a payment method.
	WalletAmount int64 `json:"wallet_amount"`
}

// CheckoutSessionWallet is an attached wallet that can pay something now.
type CheckoutSessionWallet struct {
	ID       string   `json:"id"`
	Name     *string  `json:"name"`
	Currency Currency `json:"currency"`
	// Available is what a payment can take from the wallet now, in minor units.
	Available int64 `json:"available"`
}

// CheckoutSessionLineItem is one line of a checkout session. Amounts are minor units.
type CheckoutSessionLineItem struct {
	Object            string             `json:"object"`
	ID                string             `json:"id"`
	CheckoutSessionID string             `json:"checkout_session_id"`
	SourceType        LineItemSourceType `json:"source_type"`
	ProductID         *string            `json:"product_id"`
	PriceID           *string            `json:"price_id"`
	Name              string             `json:"name"`
	Description       *string            `json:"description"`
	UnitAmount        int64              `json:"unit_amount"`
	Currency          Currency           `json:"currency"`
	Quantity          int64              `json:"quantity"`
	Subtotal          int64              `json:"subtotal"`
	DisplayOrder      *int               `json:"display_order"`
	CreatedAt         time.Time          `json:"created_at"`
	// Catalog is the display snapshot of the catalog product and price on hosted-checkout reads; nil for custom
	// lines.
	Catalog *CheckoutLineItemCatalog `json:"catalog"`
}

// CheckoutSession is a hosted checkout. Amounts are minor units.
type CheckoutSession struct {
	Object          string                `json:"object"`
	ID              string                `json:"id"`
	AccountID       string                `json:"account_id"`
	PaymentLinkID   *string               `json:"payment_link_id"`
	BusinessLogoURL *string               `json:"business_logo_url"`
	BusinessName    *string               `json:"business_name"`
	Status          CheckoutSessionStatus `json:"status"`
	Currency        Currency              `json:"currency"`
	// Token is the public token of the hosted checkout; pass it to [PublicCheckoutSessionsService].
	Token                  string                `json:"token"`
	AmountMode             AmountMode            `json:"amount_mode"`
	FixedAmount            *int64                `json:"fixed_amount"`
	CustomerInputMin       *int64                `json:"customer_input_min"`
	CustomerInputMax       *int64                `json:"customer_input_max"`
	CustomerInputPreset    *int64                `json:"customer_input_preset"`
	CustomerEnteredAmount  *int64                `json:"customer_entered_amount"`
	FinalAmount            *int64                `json:"final_amount"`
	CollectAddress         CollectAddress        `json:"collect_address"`
	CollectName            bool                  `json:"collect_name"`
	CollectPhone           bool                  `json:"collect_phone"`
	AfterCompletionType    AfterCompletionType   `json:"after_completion_type"`
	AfterCompletionURL     *string               `json:"after_completion_url"`
	AfterCompletionMessage *string               `json:"after_completion_message"`
	CustomFieldsSchema     []CheckoutCustomField `json:"custom_fields_schema"`
	// CustomFieldsValues are the answers to the custom fields by key: strings, numbers (float64) or booleans.
	CustomFieldsValues map[string]any `json:"custom_fields_values"`
	PayerName          *string        `json:"payer_name"`
	PayerEmail         *string        `json:"payer_email"`
	PayerPhone         *string        `json:"payer_phone"`
	PayerIPAddress     *string        `json:"payer_ip_address"`
	PayerUserAgent     *string        `json:"payer_user_agent"`
	PayerLocale        *string        `json:"payer_locale"`
	BillingAddress     map[string]any `json:"billing_address"`
	ShippingAddress    map[string]any `json:"shipping_address"`
	CustomerID         *string        `json:"customer_id"`
	PaymentID          *string        `json:"payment_id"`
	ExpiresAt          *time.Time     `json:"expires_at"`
	CompletedAt        *time.Time     `json:"completed_at"`
	CancelledAt        *time.Time     `json:"cancelled_at"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	Metadata           Metadata       `json:"metadata"`
	// WalletIDs are the wallets the payer may pay with, attached by your server at Create.
	WalletIDs []string `json:"wallet_ids"`
	// TopUpWalletID is the wallet this session fills once it is paid; nil for a normal sale.
	TopUpWalletID *string `json:"top_up_wallet_id"`
	// Wallets is set on hosted checkout reads only: the attached wallets that can pay something now. Absent when they
	// could not be read.
	Wallets []CheckoutSessionWallet `json:"wallets"`
	// LineItems is present only where the API loads the lines.
	LineItems   []CheckoutSessionLineItem `json:"line_items"`
	SandboxMode *bool                     `json:"sandbox_mode"`
	// PaymentMethodTypes is set on hosted checkout reads only (GetByToken, UpdateAmount): the method kinds the
	// account takes for this session's currency and amount, in the order card, wallet, bank_debit, bank_transfer,
	// crypto. Absent when the lookup failed.
	PaymentMethodTypes []string `json:"payment_method_types"`
	// PaymentMethods is set on hosted checkout reads only: each available method once. Absent when the lookup
	// failed.
	PaymentMethods []CheckoutPaymentMethod `json:"payment_methods"`
	// Payment is set on hosted checkout reads only: the session's current payment; nil before Prepare.
	Payment *CheckoutSessionPayment `json:"payment"`
}

// PreparedCheckoutPayment is the payment Prepare created or reused.
type PreparedCheckoutPayment struct {
	ID string `json:"id"`
}

// PreparedCheckout is the result of Prepare. Confirm Payment with the payments API.
type PreparedCheckout struct {
	CheckoutSession CheckoutSession         `json:"checkout_session"`
	Payment         PreparedCheckoutPayment `json:"payment"`
}

// CheckoutSessionLineItemInput is a catalog price to sell in a new checkout session.
type CheckoutSessionLineItemInput struct {
	PriceID string `json:"price_id"`
	// Quantity defaults to 1.
	Quantity *int64 `json:"quantity,omitempty"`
}

// CheckoutSessionCreateParams creates a checkout session. Give LineItems, or both Amount and URL.
type CheckoutSessionCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID  *string `json:"-" query:"account_id"`
	CustomerID *string `json:"customer_id,omitempty"`
	// Amount in minor units. Required unless LineItems is given.
	Amount   *int64   `json:"amount,omitempty"`
	Currency Currency `json:"currency"`
	// URL is the hosted page the payer opens. Required unless LineItems is given.
	URL *string `json:"url,omitempty"`
	// LineItems are catalog prices to sell. The total is their sum; a paid recurring price becomes a subscription.
	LineItems  []CheckoutSessionLineItemInput `json:"line_items,omitempty"`
	SuccessURL *string                        `json:"success_url,omitempty"`
	CancelURL  *string                        `json:"cancel_url,omitempty"`
	ReturnURL  *string                        `json:"return_url,omitempty"`
	Metadata   Metadata                       `json:"metadata,omitempty"`
	// WalletIDs are 1 to 5 wallets the payer may pay with, in the session currency. Attach only wallets of the
	// customer you signed in: whoever opens the session can spend them.
	WalletIDs []string `json:"wallet_ids,omitempty"`
	// TopUpWalletID fills this wallet with Amount once the session is paid. Not with LineItems or WalletIDs.
	TopUpWalletID *string `json:"top_up_wallet_id,omitempty"`
	// ExpiresAt is sent as an ISO-8601 UTC timestamp.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// MarshalJSON sends ExpiresAt in UTC: the API accepts only the "Z" form.
func (p CheckoutSessionCreateParams) MarshalJSON() ([]byte, error) {
	type plain CheckoutSessionCreateParams
	out := plain(p)
	if out.ExpiresAt != nil {
		out.ExpiresAt = Ptr(out.ExpiresAt.UTC())
	}
	return json.Marshal(out)
}

func (p *CheckoutSessionCreateParams) validate(v *validation) {
	checkoutValidateCurrency(v, "currency", p.Currency, true)
	v.positive("amount", p.Amount)
	if p.LineItems != nil && len(p.LineItems) == 0 {
		v.add("line_items", "must contain at least one item")
	}
	if p.LineItems == nil && (p.Amount == nil || p.URL == nil) {
		v.add("line_items", "provide line_items, or both amount and url")
	}
	for i, item := range p.LineItems {
		v.required(indexPath("line_items", i, "price_id"), item.PriceID)
		if item.Quantity != nil && *item.Quantity < 1 {
			v.add(indexPath("line_items", i, "quantity"), "must be at least 1")
		}
	}
	if p.CustomerID != nil {
		v.required("customer_id", *p.CustomerID)
	}
	checkoutValidateURL(v, "url", p.URL)
	checkoutValidateURL(v, "success_url", p.SuccessURL)
	checkoutValidateURL(v, "cancel_url", p.CancelURL)
	checkoutValidateURL(v, "return_url", p.ReturnURL)
	if len(p.WalletIDs) > 5 {
		v.add("wallet_ids", "must contain at most 5 wallets")
	}
	for i, id := range p.WalletIDs {
		v.required(indexPath("wallet_ids", i, ""), id)
	}
	if p.TopUpWalletID != nil {
		v.required("top_up_wallet_id", *p.TopUpWalletID)
		if p.LineItems != nil || len(p.WalletIDs) > 0 {
			v.add("top_up_wallet_id", "cannot be combined with line_items or wallet_ids")
		}
	}
}

// CheckoutSessionListParams selects a page of checkout sessions.
type CheckoutSessionListParams struct {
	PageParams
	// AccountID defaults to the key's account.
	AccountID *string `query:"account_id"`
}

func (p *CheckoutSessionListParams) validate(v *validation) { p.validatePage(v) }

// CheckoutSessionUpdateParams changes a session before its payment is confirmed.
type CheckoutSessionUpdateParams struct {
	Status   *CheckoutSessionStatus `json:"status,omitempty"`
	Metadata Metadata               `json:"metadata,omitempty"`
}

func (p *CheckoutSessionUpdateParams) validate(v *validation) {
	if p.Status != nil {
		checkoutValidateStatus(v, "status", *p.Status)
	}
}

// CheckoutSessionSearchParams searches the sessions of one account. Both fields are required.
type CheckoutSessionSearchParams struct {
	Q         string `json:"-" query:"q"`
	AccountID string `json:"-" query:"account_id"`
}

func (p *CheckoutSessionSearchParams) validate(v *validation) {
	v.required("q", p.Q)
	v.required("account_id", p.AccountID)
}

// CheckoutAmountUpdateParams sets the amount of a session whose AmountMode is CUSTOMER_INPUT.
type CheckoutAmountUpdateParams struct {
	// Amount in minor units, within the session bounds.
	Amount int64 `json:"amount"`
}

func (p *CheckoutAmountUpdateParams) validate(v *validation) {
	v.positive("amount", &p.Amount)
}

// CheckoutUseWalletParams puts one of the session's wallets on its payment.
type CheckoutUseWalletParams struct {
	// WalletID is one of the session's Wallets. Nil takes the wallet off the payment.
	WalletID *string `json:"wallet_id"`
	// Confirm pays now with the wallet alone. Refused when the wallet does not cover the payment.
	Confirm *bool `json:"confirm,omitempty"`
}

func (p *CheckoutUseWalletParams) validate(v *validation) {
	paymentsNonEmpty(v, "wallet_id", p.WalletID)
}

// CheckoutPayer is the payer snapshot stored by Prepare.
type CheckoutPayer struct {
	Name            *string        `json:"name,omitempty"`
	Email           *string        `json:"email,omitempty"`
	Phone           *string        `json:"phone,omitempty"`
	Locale          *string        `json:"locale,omitempty"`
	BillingAddress  map[string]any `json:"billing_address,omitempty"`
	ShippingAddress map[string]any `json:"shipping_address,omitempty"`
	// CustomFieldsValues are the answers to the session's custom fields, by key.
	CustomFieldsValues map[string]any `json:"custom_fields_values,omitempty"`
}

// CheckoutPrepareParams prepares a hosted checkout for payment.
type CheckoutPrepareParams struct {
	Payer *CheckoutPayer `json:"payer,omitempty"`
}

func (p *CheckoutPrepareParams) validate(v *validation) {
	if p.Payer != nil && p.Payer.Email != nil && !looksLikeEmail(*p.Payer.Email) {
		v.add("payer.email", "must be an email address")
	}
}

// CheckoutSessionsService manages checkout sessions with a secret key.
type CheckoutSessionsService struct {
	b *backend
}

func newCheckoutSessionsService(b *backend) *CheckoutSessionsService {
	return &CheckoutSessionsService{b: b}
}

// Create creates a checkout session. The result carries the Token of the payer URL.
func (s *CheckoutSessionsService) Create(ctx context.Context, params *CheckoutSessionCreateParams, opts ...RequestOption) (*CheckoutSession, error) {
	if params == nil {
		params = &CheckoutSessionCreateParams{}
	}
	return call[CheckoutSession](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "checkout-sessions"},
		query: params, body: params, params: params, label: "checkoutSessions.create params",
	}, opts)
}

// Get returns a checkout session by id.
func (s *CheckoutSessionsService) Get(ctx context.Context, sessionID string, opts ...RequestOption) (*CheckoutSession, error) {
	return call[CheckoutSession](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "checkout-sessions", sessionID}}, opts)
}

// List returns one page of checkout sessions.
func (s *CheckoutSessionsService) List(ctx context.Context, params *CheckoutSessionListParams, opts ...RequestOption) (*Page[CheckoutSession], error) {
	return callPage[CheckoutSession](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "checkout-sessions"},
		query: params, params: params, label: "checkoutSessions.list params",
	}, opts)
}

// ListAutoPaging iterates over every checkout session from the page params selects, fetching pages as needed.
func (s *CheckoutSessionsService) ListAutoPaging(ctx context.Context, params *CheckoutSessionListParams, opts ...RequestOption) iter.Seq2[CheckoutSession, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[CheckoutSession], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Update changes the status and metadata of a session before its payment is confirmed. It is a PUT.
func (s *CheckoutSessionsService) Update(ctx context.Context, sessionID string, params *CheckoutSessionUpdateParams, opts ...RequestOption) (*CheckoutSession, error) {
	if params == nil {
		params = &CheckoutSessionUpdateParams{}
	}
	return call[CheckoutSession](ctx, s.b, &request{
		method: http.MethodPut, segments: []string{"v1", "checkout-sessions", sessionID},
		body: params, params: params, label: "checkoutSessions.update params",
	}, opts)
}

// Expire immediately expires a pending session. A session that cannot expire answers 422 with ErrorCode
// "checkout_session_not_expirable".
func (s *CheckoutSessionsService) Expire(ctx context.Context, sessionID string, opts ...RequestOption) (*CheckoutSession, error) {
	return call[CheckoutSession](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "checkout-sessions", sessionID, "expire"},
	}, opts)
}

// Search finds sessions of one account. The reply is a plain list, not a page.
func (s *CheckoutSessionsService) Search(ctx context.Context, params *CheckoutSessionSearchParams, opts ...RequestOption) ([]CheckoutSession, error) {
	if params == nil {
		params = &CheckoutSessionSearchParams{}
	}
	return callList[CheckoutSession](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "checkout-sessions", "search"},
		query: params, params: params, label: "checkoutSessions.search params",
	}, opts)
}

// PublicCheckoutSessionsService runs the hosted-checkout steps open to a publishable key. Every call is identified
// by the session token.
type PublicCheckoutSessionsService struct {
	b *backend
}

func newPublicCheckoutSessionsService(b *backend) *PublicCheckoutSessionsService {
	return &PublicCheckoutSessionsService{b: b}
}

// GetByToken returns the session plus the hosted-checkout fields PaymentMethodTypes, PaymentMethods, Payment and
// the line item Catalog.
func (s *PublicCheckoutSessionsService) GetByToken(ctx context.Context, token string, opts ...RequestOption) (*CheckoutSession, error) {
	return call[CheckoutSession](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "checkout-sessions", "token", token},
	}, opts)
}

// UpdateAmount sets the customer-entered amount of a session whose AmountMode is CUSTOMER_INPUT and recomputes
// FinalAmount. Call it before Prepare. An amount out of bounds or a session in a terminal status answers 422.
func (s *PublicCheckoutSessionsService) UpdateAmount(ctx context.Context, token string, params *CheckoutAmountUpdateParams, opts ...RequestOption) (*CheckoutSession, error) {
	if params == nil {
		params = &CheckoutAmountUpdateParams{}
	}
	return call[CheckoutSession](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "checkout-sessions", "token", token, "amount"},
		body: params, params: params, label: "checkoutSessions.updateAmount params",
	}, opts)
}

// UseWallet pays the session's payment, or a part of it, with an attached wallet. Call it after Prepare.
func (s *PublicCheckoutSessionsService) UseWallet(ctx context.Context, token string, params *CheckoutUseWalletParams, opts ...RequestOption) (*CheckoutSession, error) {
	if params == nil {
		params = &CheckoutUseWalletParams{}
	}
	return call[CheckoutSession](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "checkout-sessions", "token", token, "wallet"},
		body: params, params: params, label: "checkoutSessions.useWallet params",
	}, opts)
}

// Prepare stores the payer snapshot, moves the session to PROCESSING and creates (or reuses) the payment to
// confirm. A session that is not ready answers 422 with the reasons in Details.
func (s *PublicCheckoutSessionsService) Prepare(ctx context.Context, token string, params *CheckoutPrepareParams, opts ...RequestOption) (*PreparedCheckout, error) {
	if params == nil {
		params = &CheckoutPrepareParams{}
	}
	return call[PreparedCheckout](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "checkout-sessions", "token", token, "prepare"},
		body: params, params: params, label: "checkoutSessions.prepare params",
	}, opts)
}

// checkoutValidateCurrency checks a currency code. required reports a missing value.
func checkoutValidateCurrency(v *validation, path string, c Currency, required bool) {
	if c == "" {
		if required {
			v.add(path, "is required")
		}
		return
	}
	v.oneOf(path, string(c), string(CurrencyUSD), string(CurrencyTRY), string(CurrencyEUR), string(CurrencyGBP))
}

// checkoutValidateURL checks that an optional value is an absolute http or https URL.
func checkoutValidateURL(v *validation, path string, value *string) {
	if value == nil {
		return
	}
	parsed, err := url.Parse(strings.TrimSpace(*value))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		v.add(path, "must be an absolute http or https URL")
	}
}

func checkoutValidateStatus(v *validation, path string, status CheckoutSessionStatus) {
	v.oneOf(path, string(status),
		string(CheckoutSessionStatusPending), string(CheckoutSessionStatusProcessing),
		string(CheckoutSessionStatusCompleted), string(CheckoutSessionStatusExpired),
		string(CheckoutSessionStatusCancelled), string(CheckoutSessionStatusFailed))
}
