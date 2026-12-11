package hsrcpay

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// PaymentLinkStatus is the state of a payment link.
type PaymentLinkStatus string

// Payment link statuses. EXPIRED is set by the platform and cannot be written.
const (
	PaymentLinkStatusActive   PaymentLinkStatus = "ACTIVE"
	PaymentLinkStatusInactive PaymentLinkStatus = "INACTIVE"
	PaymentLinkStatusArchived PaymentLinkStatus = "ARCHIVED"
	PaymentLinkStatusExpired  PaymentLinkStatus = "EXPIRED"
)

// PaymentLinkAmountMode says how the amount of a payment link is set.
type PaymentLinkAmountMode string

// Payment link amount modes.
const (
	PaymentLinkAmountModeFixed         PaymentLinkAmountMode = "FIXED"
	PaymentLinkAmountModeCustomerInput PaymentLinkAmountMode = "CUSTOMER_INPUT"
	PaymentLinkAmountModeLineItems     PaymentLinkAmountMode = "LINE_ITEMS"
)

// PaymentLinkCollectAddress says which addresses the checkout of a link asks for.
type PaymentLinkCollectAddress string

// Payment link address collection modes.
const (
	PaymentLinkCollectAddressNone    PaymentLinkCollectAddress = "NONE"
	PaymentLinkCollectAddressBilling PaymentLinkCollectAddress = "BILLING"
	PaymentLinkCollectAddressBoth    PaymentLinkCollectAddress = "BOTH"
)

// PaymentLinkAfterCompletionType says what the payer sees after paying through a link.
type PaymentLinkAfterCompletionType string

// Payment link after-completion types.
const (
	PaymentLinkAfterCompletionTypeHostedPage PaymentLinkAfterCompletionType = "HOSTED_PAGE"
	PaymentLinkAfterCompletionTypeMessage    PaymentLinkAfterCompletionType = "MESSAGE"
	PaymentLinkAfterCompletionTypeRedirect   PaymentLinkAfterCompletionType = "REDIRECT"
)

// PaymentLinkCustomFieldType is the input type of a custom field of a payment link.
type PaymentLinkCustomFieldType string

// Payment link custom field types.
const (
	PaymentLinkCustomFieldTypeText     PaymentLinkCustomFieldType = "TEXT"
	PaymentLinkCustomFieldTypeNumber   PaymentLinkCustomFieldType = "NUMBER"
	PaymentLinkCustomFieldTypeDropdown PaymentLinkCustomFieldType = "DROPDOWN"
	PaymentLinkCustomFieldTypeCheckbox PaymentLinkCustomFieldType = "CHECKBOX"
)

// PaymentLinkLineItem is one line of a LINE_ITEMS payment link. Amounts are minor units.
type PaymentLinkLineItem struct {
	Object        string    `json:"object"`
	ID            string    `json:"id"`
	PaymentLinkID string    `json:"payment_link_id"`
	ProductID     *string   `json:"product_id"`
	PriceID       *string   `json:"price_id"`
	Name          string    `json:"name"`
	Description   *string   `json:"description"`
	UnitAmount    int64     `json:"unit_amount"`
	Currency      Currency  `json:"currency"`
	Quantity      int64     `json:"quantity"`
	DisplayOrder  int       `json:"display_order"`
	CreatedAt     time.Time `json:"created_at"`
}

// PaymentLinkCustomField is a custom field the checkout of a link asks for.
type PaymentLinkCustomField struct {
	Object        string                     `json:"object"`
	ID            string                     `json:"id"`
	PaymentLinkID string                     `json:"payment_link_id"`
	Key           string                     `json:"key"`
	Label         string                     `json:"label"`
	Type          PaymentLinkCustomFieldType `json:"type"`
	Required      bool                       `json:"required"`
	Placeholder   *string                    `json:"placeholder"`
	DisplayOrder  int                        `json:"display_order"`
}

// PaymentLink is a shareable link that opens a checkout session. Amounts are minor units.
type PaymentLink struct {
	Object                 string                         `json:"object"`
	ID                     string                         `json:"id"`
	AccountID              string                         `json:"account_id"`
	Name                   string                         `json:"name"`
	Status                 PaymentLinkStatus              `json:"status"`
	Currency               Currency                       `json:"currency"`
	AmountMode             PaymentLinkAmountMode          `json:"amount_mode"`
	FixedAmount            *int64                         `json:"fixed_amount"`
	CustomerInputMin       *int64                         `json:"customer_input_min"`
	CustomerInputMax       *int64                         `json:"customer_input_max"`
	CustomerInputPreset    *int64                         `json:"customer_input_preset"`
	CollectAddress         PaymentLinkCollectAddress      `json:"collect_address"`
	CollectPhone           bool                           `json:"collect_phone"`
	AfterCompletionType    PaymentLinkAfterCompletionType `json:"after_completion_type"`
	AfterCompletionURL     *string                        `json:"after_completion_url"`
	AfterCompletionMessage *string                        `json:"after_completion_message"`
	ExpiresAt              *time.Time                     `json:"expires_at"`
	Metadata               Metadata                       `json:"metadata"`
	CreatedAt              time.Time                      `json:"created_at"`
	UpdatedAt              time.Time                      `json:"updated_at"`
	// LineItems is present only where the API loads it.
	LineItems []PaymentLinkLineItem `json:"line_items"`
	// CustomFields is present only where the API loads it.
	CustomFields []PaymentLinkCustomField `json:"custom_fields"`
}

// PaymentLinkRevenue is the revenue of a link in one currency.
type PaymentLinkRevenue struct {
	Currency string `json:"currency"`
	// AmountMinor is a decimal string of minor units.
	AmountMinor string `json:"amount_minor"`
}

// PaymentLinkRecentPayment is a recent payment made through a link.
type PaymentLinkRecentPayment struct {
	ID string `json:"id"`
	// AmountMinor is a decimal string of minor units.
	AmountMinor       string    `json:"amount_minor"`
	Currency          string    `json:"currency"`
	Status            string    `json:"status"`
	CheckoutSessionID *string   `json:"checkout_session_id"`
	CustomerLabel     *string   `json:"customer_label"`
	CreatedAt         time.Time `json:"created_at"`
}

// PaymentLinkStats are the payment counts, revenue and recent payments of a link.
type PaymentLinkStats struct {
	Object             string                     `json:"object"`
	PaymentLinkID      string                     `json:"payment_link_id"`
	TotalPayments      int                        `json:"total_payments"`
	SuccessfulPayments int                        `json:"successful_payments"`
	FailedPayments     int                        `json:"failed_payments"`
	PendingPayments    int                        `json:"pending_payments"`
	SuccessRate        float64                    `json:"success_rate"`
	RevenueByCurrency  []PaymentLinkRevenue       `json:"revenue_by_currency"`
	RecentPayments     []PaymentLinkRecentPayment `json:"recent_payments"`
}

// PaymentLinkOpenResult is the checkout session a link opened and the URL to send the payer to.
type PaymentLinkOpenResult struct {
	CheckoutSession CheckoutSession `json:"checkout_session"`
	RedirectURL     string          `json:"redirect_url"`
}

// PaymentLinkCreateParams creates a payment link. Amounts are minor units; the SDK sends them as the decimal
// strings the API reads.
//
// FIXED needs FixedAmount and no customer input fields. CUSTOMER_INPUT needs CustomerInputMin or CustomerInputMax
// and no FixedAmount. LINE_ITEMS takes no amount fields.
type PaymentLinkCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID  *string               `json:"-" query:"account_id"`
	Name       string                `json:"name"`
	Currency   Currency              `json:"currency"`
	AmountMode PaymentLinkAmountMode `json:"amount_mode"`
	// FixedAmount must be positive.
	FixedAmount *int64 `json:"fixed_amount,omitempty,string"`
	// CustomerInputMin must not be negative.
	CustomerInputMin *int64 `json:"customer_input_min,omitempty,string"`
	// CustomerInputMax must be positive.
	CustomerInputMax *int64 `json:"customer_input_max,omitempty,string"`
	// CustomerInputPreset must be positive.
	CustomerInputPreset *int64 `json:"customer_input_preset,omitempty,string"`
	// CollectAddress defaults to NONE.
	CollectAddress *PaymentLinkCollectAddress `json:"collect_address,omitempty"`
	// CollectPhone defaults to false.
	CollectPhone *bool `json:"collect_phone,omitempty"`
	// AfterCompletionType defaults to HOSTED_PAGE. REDIRECT needs AfterCompletionURL, MESSAGE needs
	// AfterCompletionMessage.
	AfterCompletionType    *PaymentLinkAfterCompletionType `json:"after_completion_type,omitempty"`
	AfterCompletionURL     *string                         `json:"after_completion_url,omitempty"`
	AfterCompletionMessage *string                         `json:"after_completion_message,omitempty"`
	// ExpiresAt must be in the future. It is sent in UTC; Null means no expiry.
	ExpiresAt Nullable[time.Time] `json:"expires_at,omitzero"`
	Metadata  Metadata            `json:"metadata,omitempty"`
}

// MarshalJSON sends ExpiresAt in UTC: the API accepts only the "Z" form.
func (p PaymentLinkCreateParams) MarshalJSON() ([]byte, error) {
	type plain PaymentLinkCreateParams
	out := plain(p)
	out.ExpiresAt = paymentLinkUTC(out.ExpiresAt)
	return json.Marshal(out)
}

func (p *PaymentLinkCreateParams) validate(v *validation) {
	paymentLinkValidateName(v, &p.Name)
	checkoutValidateCurrency(v, "currency", p.Currency, true)
	v.required("amount_mode", string(p.AmountMode))
	paymentLinkValidateAmountMode(v, p.AmountMode)
	paymentLinkValidateAmounts(v, p.FixedAmount, p.CustomerInputMin, p.CustomerInputMax, p.CustomerInputPreset)
	hasCustomerInput := p.CustomerInputMin != nil || p.CustomerInputMax != nil || p.CustomerInputPreset != nil
	switch p.AmountMode {
	case PaymentLinkAmountModeFixed:
		if p.FixedAmount == nil {
			v.add("fixed_amount", "is required when amount_mode is FIXED")
		}
		if hasCustomerInput {
			v.add("amount_mode", "customer_input fields are not allowed when amount_mode is FIXED")
		}
	case PaymentLinkAmountModeCustomerInput:
		if p.FixedAmount != nil {
			v.add("fixed_amount", "is not allowed when amount_mode is CUSTOMER_INPUT")
		}
		if p.CustomerInputMin == nil && p.CustomerInputMax == nil {
			v.add("customer_input_min", "customer_input_min or customer_input_max is required when amount_mode is CUSTOMER_INPUT")
		}
	case PaymentLinkAmountModeLineItems:
		if p.FixedAmount != nil || hasCustomerInput {
			v.add("amount_mode", "amount fields are not allowed when amount_mode is LINE_ITEMS")
		}
	}
	paymentLinkValidateCompletion(v, p.CollectAddress, p.AfterCompletionType)
	if p.AfterCompletionType != nil {
		switch *p.AfterCompletionType {
		case PaymentLinkAfterCompletionTypeRedirect:
			if p.AfterCompletionURL == nil || strings.TrimSpace(*p.AfterCompletionURL) == "" {
				v.add("after_completion_url", "is required when after_completion_type is REDIRECT")
			}
		case PaymentLinkAfterCompletionTypeMessage:
			if p.AfterCompletionMessage == nil || strings.TrimSpace(*p.AfterCompletionMessage) == "" {
				v.add("after_completion_message", "is required when after_completion_type is MESSAGE")
			}
		}
	}
}

// PaymentLinkUpdateParams changes a payment link. Every field is optional; at least one must be set. Amounts follow
// the rules of create.
type PaymentLinkUpdateParams struct {
	Name *string `json:"name,omitempty"`
	// Status is ACTIVE, INACTIVE or ARCHIVED; EXPIRED cannot be written.
	Status                 *PaymentLinkStatus              `json:"status,omitempty"`
	Currency               *Currency                       `json:"currency,omitempty"`
	AmountMode             *PaymentLinkAmountMode          `json:"amount_mode,omitempty"`
	FixedAmount            *int64                          `json:"fixed_amount,omitempty,string"`
	CustomerInputMin       *int64                          `json:"customer_input_min,omitempty,string"`
	CustomerInputMax       *int64                          `json:"customer_input_max,omitempty,string"`
	CustomerInputPreset    *int64                          `json:"customer_input_preset,omitempty,string"`
	CollectAddress         *PaymentLinkCollectAddress      `json:"collect_address,omitempty"`
	CollectPhone           *bool                           `json:"collect_phone,omitempty"`
	AfterCompletionType    *PaymentLinkAfterCompletionType `json:"after_completion_type,omitempty"`
	AfterCompletionURL     Nullable[string]                `json:"after_completion_url,omitzero"`
	AfterCompletionMessage Nullable[string]                `json:"after_completion_message,omitzero"`
	// ExpiresAt must be in the future. Null removes the expiry.
	ExpiresAt Nullable[time.Time] `json:"expires_at,omitzero"`
	Metadata  Metadata            `json:"metadata,omitempty"`
}

// MarshalJSON sends ExpiresAt in UTC: the API accepts only the "Z" form.
func (p PaymentLinkUpdateParams) MarshalJSON() ([]byte, error) {
	type plain PaymentLinkUpdateParams
	out := plain(p)
	out.ExpiresAt = paymentLinkUTC(out.ExpiresAt)
	return json.Marshal(out)
}

func (p *PaymentLinkUpdateParams) validate(v *validation) {
	if p.Name == nil && p.Status == nil && p.Currency == nil && p.AmountMode == nil && p.FixedAmount == nil &&
		p.CustomerInputMin == nil && p.CustomerInputMax == nil && p.CustomerInputPreset == nil &&
		p.CollectAddress == nil && p.CollectPhone == nil && p.AfterCompletionType == nil &&
		p.AfterCompletionURL.IsZero() && p.AfterCompletionMessage.IsZero() && p.ExpiresAt.IsZero() && p.Metadata == nil {
		v.add("", "must contain at least one field to update")
	}
	if p.Name != nil {
		paymentLinkValidateName(v, p.Name)
	}
	if p.Status != nil {
		v.oneOf("status", string(*p.Status), string(PaymentLinkStatusActive), string(PaymentLinkStatusInactive), string(PaymentLinkStatusArchived))
	}
	if p.Currency != nil {
		checkoutValidateCurrency(v, "currency", *p.Currency, true)
	}
	if p.AmountMode != nil {
		paymentLinkValidateAmountMode(v, *p.AmountMode)
	}
	paymentLinkValidateAmounts(v, p.FixedAmount, p.CustomerInputMin, p.CustomerInputMax, p.CustomerInputPreset)
	paymentLinkValidateCompletion(v, p.CollectAddress, p.AfterCompletionType)
}

// PaymentLinkListParams selects a page of payment links.
type PaymentLinkListParams struct {
	PageParams
	// AccountID defaults to the key's account.
	AccountID *string `query:"account_id"`
}

func (p *PaymentLinkListParams) validate(v *validation) { p.validatePage(v) }

// PaymentLinkOpenParams opens a checkout session from a link.
type PaymentLinkOpenParams struct {
	// CheckoutBaseURL is the origin of the hosted checkout app. Optional when the platform sets it.
	CheckoutBaseURL *string `json:"checkout_base_url,omitempty"`
}

func (p *PaymentLinkOpenParams) validate(v *validation) {
	checkoutValidateURL(v, "checkout_base_url", p.CheckoutBaseURL)
}

// PaymentLinksService manages payment links.
type PaymentLinksService struct {
	b *backend
}

func newPaymentLinksService(b *backend) *PaymentLinksService { return &PaymentLinksService{b: b} }

// Create creates a payment link.
func (s *PaymentLinksService) Create(ctx context.Context, params *PaymentLinkCreateParams, opts ...RequestOption) (*PaymentLink, error) {
	if params == nil {
		params = &PaymentLinkCreateParams{}
	}
	return call[PaymentLink](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payment-links"},
		query: params, body: params, params: params, label: "paymentLinks.create params",
	}, opts)
}

// Get returns a payment link.
func (s *PaymentLinksService) Get(ctx context.Context, paymentLinkID string, opts ...RequestOption) (*PaymentLink, error) {
	return call[PaymentLink](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "payment-links", paymentLinkID}}, opts)
}

// List returns one page of payment links.
func (s *PaymentLinksService) List(ctx context.Context, params *PaymentLinkListParams, opts ...RequestOption) (*Page[PaymentLink], error) {
	return callPage[PaymentLink](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payment-links"},
		query: params, params: params, label: "paymentLinks.list params",
	}, opts)
}

// ListAutoPaging iterates over every payment link from the page params selects, fetching pages as needed.
func (s *PaymentLinksService) ListAutoPaging(ctx context.Context, params *PaymentLinkListParams, opts ...RequestOption) iter.Seq2[PaymentLink, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[PaymentLink], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Update changes a payment link.
func (s *PaymentLinksService) Update(ctx context.Context, paymentLinkID string, params *PaymentLinkUpdateParams, opts ...RequestOption) (*PaymentLink, error) {
	if params == nil {
		params = &PaymentLinkUpdateParams{}
	}
	return call[PaymentLink](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "payment-links", paymentLinkID},
		body: params, params: params, label: "paymentLinks.update params",
	}, opts)
}

// Archive stops new checkouts. The link stays readable.
func (s *PaymentLinksService) Archive(ctx context.Context, paymentLinkID string, opts ...RequestOption) (*PaymentLink, error) {
	return call[PaymentLink](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payment-links", paymentLinkID, "archive"},
	}, opts)
}

// Open creates a checkout session from an active link and returns the URL to send the payer to. The link must be
// ACTIVE, not expired, and FIXED or CUSTOMER_INPUT.
func (s *PaymentLinksService) Open(ctx context.Context, paymentLinkID string, params *PaymentLinkOpenParams, opts ...RequestOption) (*PaymentLinkOpenResult, error) {
	if params == nil {
		params = &PaymentLinkOpenParams{}
	}
	return call[PaymentLinkOpenResult](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payment-links", paymentLinkID, "open"},
		body: params, params: params, label: "paymentLinks.open params",
	}, opts)
}

// Stats returns the payment counts, revenue by currency and recent payments of a link.
func (s *PaymentLinksService) Stats(ctx context.Context, paymentLinkID string, opts ...RequestOption) (*PaymentLinkStats, error) {
	return call[PaymentLinkStats](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payment-links", paymentLinkID, "stats"},
	}, opts)
}

func paymentLinkUTC(n Nullable[time.Time]) Nullable[time.Time] {
	if t, ok := n.Get(); ok {
		return Value(t.UTC())
	}
	return n
}

func paymentLinkValidateName(v *validation, name *string) {
	length := utf8.RuneCountInString(*name)
	if length == 0 {
		v.add("name", "must not be empty")
	} else if length > 255 {
		v.add("name", "must not exceed 255 characters")
	}
}

func paymentLinkValidateAmountMode(v *validation, mode PaymentLinkAmountMode) {
	v.oneOf("amount_mode", string(mode), string(PaymentLinkAmountModeFixed), string(PaymentLinkAmountModeCustomerInput), string(PaymentLinkAmountModeLineItems))
}

func paymentLinkValidateAmounts(v *validation, fixed, minimum, maximum, preset *int64) {
	v.positive("fixed_amount", fixed)
	v.nonNegative("customer_input_min", minimum)
	v.positive("customer_input_max", maximum)
	v.positive("customer_input_preset", preset)
}

func paymentLinkValidateCompletion(v *validation, collect *PaymentLinkCollectAddress, completion *PaymentLinkAfterCompletionType) {
	if collect != nil {
		v.oneOf("collect_address", string(*collect), string(PaymentLinkCollectAddressNone), string(PaymentLinkCollectAddressBilling), string(PaymentLinkCollectAddressBoth))
	}
	if completion != nil {
		v.oneOf("after_completion_type", string(*completion), string(PaymentLinkAfterCompletionTypeHostedPage), string(PaymentLinkAfterCompletionTypeMessage), string(PaymentLinkAfterCompletionTypeRedirect))
	}
}
