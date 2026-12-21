package hsrcpay

import (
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

// PreferredMethodKind is a method kind a payment may be paid with.
type PreferredMethodKind string

// Preferred method kinds.
const (
	PreferredMethodKindCard         PreferredMethodKind = "card"
	PreferredMethodKindWallet       PreferredMethodKind = "wallet"
	PreferredMethodKindBankDebit    PreferredMethodKind = "bank_debit"
	PreferredMethodKindBankTransfer PreferredMethodKind = "bank_transfer"
	PreferredMethodKindCrypto       PreferredMethodKind = "crypto"
)

// PaymentCapture says when a payment is captured: `automatic` on success, `manual` only authorizes (capture later
// with [PaymentsService.Capture]).
type PaymentCapture string

// Payment capture modes.
const (
	PaymentCaptureAutomatic PaymentCapture = "automatic"
	PaymentCaptureManual    PaymentCapture = "manual"
)

// CardAuthentication is the 3D Secure use of card attempts: `required` only 3D Secure, `off` only non-3D Secure,
// `automatic` 3D Secure first, then non-3D Secure under the fallback rules.
type CardAuthentication string

// Card authentication modes.
const (
	CardAuthenticationRequired  CardAuthentication = "required"
	CardAuthenticationAutomatic CardAuthentication = "automatic"
	CardAuthenticationOff       CardAuthentication = "off"
)

// PaymentReuse says who initiates a payment with a saved method.
type PaymentReuse string

// Payment reuse values.
const (
	PaymentReuseCustomerInitiated PaymentReuse = "customer_initiated"
	PaymentReuseMerchantInitiated PaymentReuse = "merchant_initiated"
)

// PaymentChannel is where the customer pays. It picks a redirect or a QR code for wallets.
type PaymentChannel string

// Payment channels.
const (
	PaymentChannelWeb       PaymentChannel = "web"
	PaymentChannelMobileApp PaymentChannel = "mobile_app"
)

// PaymentCardPreferences is the card part of [PaymentPreferences].
type PaymentCardPreferences struct {
	Authentication CardAuthentication `json:"authentication"`
}

// PaymentPreferences is what a payment asks for, as the API returns it. Capture and Card are always filled in.
type PaymentPreferences struct {
	// MethodKinds are the allowed method kinds; empty means every kind the account can use.
	MethodKinds []PreferredMethodKind  `json:"methodKinds"`
	Capture     PaymentCapture         `json:"capture"`
	Card        PaymentCardPreferences `json:"card"`
	Reuse       *PaymentReuse          `json:"reuse"`
	Channel     *PaymentChannel        `json:"channel"`
	// ConfigIDs are pinned provider configs; the account routing policy is skipped.
	ConfigIDs []string `json:"configIds"`
}

// PaymentPreferencesCardParams is the card part of the preferences of a create or confirm.
type PaymentPreferencesCardParams struct {
	// Authentication is optional on create (the API fills in `automatic`) and required in a confirm override.
	Authentication *CardAuthentication `json:"authentication,omitempty"`
}

// PaymentPreferencesParams is `preferences` of [PaymentsService.Create]. Every field is optional; the API fills in
// `automatic` for capture and 3D Secure.
type PaymentPreferencesParams struct {
	// MethodKinds are the allowed method kinds; leave empty for every kind the account can use.
	MethodKinds []PreferredMethodKind         `json:"methodKinds,omitempty"`
	Capture     *PaymentCapture               `json:"capture,omitempty"`
	Card        *PaymentPreferencesCardParams `json:"card,omitempty"`
	Reuse       *PaymentReuse                 `json:"reuse,omitempty"`
	Channel     *PaymentChannel               `json:"channel,omitempty"`
	// ConfigIDs pins provider configs; the account routing policy is skipped.
	ConfigIDs []string `json:"configIds,omitempty"`
}

func (p *PaymentPreferencesParams) validate(v *validation, path string) {
	paymentsValidatePreferenceFields(v, path, p.MethodKinds, p.Capture, p.Reuse, p.Channel, p.ConfigIDs)
	if p.Card != nil && p.Card.Authentication != nil {
		paymentsValidateCardAuthentication(v, path+".card.authentication", *p.Card.Authentication)
	}
}

// PaymentPreferencesOverride is `preferences` of a confirm: it overrides the payment's preferences for this confirm.
// Left-out fields keep their value. When Card is set, its Authentication is required.
type PaymentPreferencesOverride struct {
	MethodKinds []PreferredMethodKind         `json:"methodKinds,omitempty"`
	Capture     *PaymentCapture               `json:"capture,omitempty"`
	Card        *PaymentPreferencesCardParams `json:"card,omitempty"`
	Reuse       *PaymentReuse                 `json:"reuse,omitempty"`
	Channel     *PaymentChannel               `json:"channel,omitempty"`
	// ConfigIDs pins provider configs for this confirm.
	ConfigIDs []string `json:"configIds,omitempty"`
}

func (p *PaymentPreferencesOverride) validate(v *validation, path string) {
	paymentsValidatePreferenceFields(v, path, p.MethodKinds, p.Capture, p.Reuse, p.Channel, p.ConfigIDs)
	if p.Card != nil {
		if p.Card.Authentication == nil {
			v.add(path+".card.authentication", "is required")
		} else {
			paymentsValidateCardAuthentication(v, path+".card.authentication", *p.Card.Authentication)
		}
	}
}

func paymentsValidatePreferenceFields(v *validation, path string, kinds []PreferredMethodKind, capture *PaymentCapture,
	reuse *PaymentReuse, channel *PaymentChannel, configIDs []string) {
	for i, kind := range kinds {
		paymentsValidateMethodKind(v, indexPath(path+".methodKinds", i, ""), kind)
	}
	if capture != nil {
		v.required(path+".capture", string(*capture))
		v.oneOf(path+".capture", string(*capture), string(PaymentCaptureAutomatic), string(PaymentCaptureManual))
	}
	if reuse != nil {
		v.required(path+".reuse", string(*reuse))
		v.oneOf(path+".reuse", string(*reuse), string(PaymentReuseCustomerInitiated), string(PaymentReuseMerchantInitiated))
	}
	if channel != nil {
		v.required(path+".channel", string(*channel))
		v.oneOf(path+".channel", string(*channel), string(PaymentChannelWeb), string(PaymentChannelMobileApp))
	}
	for i, id := range configIDs {
		v.required(indexPath(path+".configIds", i, ""), id)
	}
}

func paymentsValidateMethodKind(v *validation, path string, kind PreferredMethodKind) {
	v.required(path, string(kind))
	v.oneOf(path, string(kind), string(PreferredMethodKindCard), string(PreferredMethodKindWallet),
		string(PreferredMethodKindBankDebit), string(PreferredMethodKindBankTransfer), string(PreferredMethodKindCrypto))
}

func paymentsValidateCardAuthentication(v *validation, path string, value CardAuthentication) {
	v.required(path, string(value))
	v.oneOf(path, string(value), string(CardAuthenticationRequired), string(CardAuthenticationAutomatic), string(CardAuthenticationOff))
}

// paymentsNonEmpty flags an optional id or string that is set but empty.
func paymentsNonEmpty(v *validation, path string, value *string) {
	if value != nil && strings.TrimSpace(*value) == "" {
		v.add(path, "must not be empty")
	}
}

// paymentsMaxLen flags a string longer than max characters.
func paymentsMaxLen(v *validation, path, value string, max int) {
	if utf8.RuneCountInString(value) > max {
		v.add(path, fmt.Sprintf("must be at most %d characters", max))
	}
}

// PaymentNextActionType tells the variants of [PaymentNextAction] apart.
type PaymentNextActionType string

// Next action types.
const (
	PaymentNextActionTypeThreeDsForm  PaymentNextActionType = "three_ds_form"
	PaymentNextActionTypeRedirect     PaymentNextActionType = "redirect"
	PaymentNextActionTypeQR           PaymentNextActionType = "qr"
	PaymentNextActionTypePushTransfer PaymentNextActionType = "push_transfer"
)

// PaymentNextAction is what the customer does next while the payment is `REQUIRES_ACTION`: open a 3D Secure form or
// a redirect (one-time URL), scan a QR code (Data), or send a crypto push transfer. Type says which fields are set.
type PaymentNextAction struct {
	Type PaymentNextActionType `json:"type"`
	// URL is the one-time link of `three_ds_form` and `redirect`.
	URL *string `json:"url"`
	// Data is the QR code content of `qr`.
	Data *string `json:"data"`
	// ExpiresAt is when a `qr` code (optional) or a `push_transfer` deposit expires.
	ExpiresAt *time.Time `json:"expires_at"`
	// Address is the deposit address of `push_transfer`.
	Address *string `json:"address"`
	// Asset is the asset code of `push_transfer`, for example `usdc`.
	Asset *string `json:"asset"`
	// Network is the network of `push_transfer`, for example `solana`.
	Network *string `json:"network"`
	// Amount is the asset amount of `push_transfer`, as a decimal string.
	Amount *string `json:"amount"`
	// Memo is the memo or destination tag some networks need (`push_transfer`).
	Memo *string `json:"memo"`
}

// PaymentPurpose says what a payment is for.
type PaymentPurpose string

// Payment purposes.
const (
	PaymentPurposePayment PaymentPurpose = "payment"
	// PaymentPurposeWalletTopUp adds the payment's amount to WalletID once it is paid.
	PaymentPurposeWalletTopUp PaymentPurpose = "wallet_top_up"
)

// Payment is a payment. Amounts are integers in minor units.
type Payment struct {
	// Object is always "payment".
	Object     string        `json:"object"`
	ID         string        `json:"id"`
	AccountID  *string       `json:"account_id"`
	CustomerID *string       `json:"customer_id"`
	ProductID  *string       `json:"product_id"`
	PriceID    *string       `json:"price_id"`
	Amount     int64         `json:"amount"`
	Currency   Currency      `json:"currency"`
	Status     PaymentStatus `json:"status"`
	Metadata   Metadata      `json:"metadata"`
	CreatedAt  time.Time     `json:"created_at"`
	UpdatedAt  time.Time     `json:"updated_at"`
	// CheckoutSessionID is the checkout session that created the payment.
	CheckoutSessionID *string            `json:"checkout_session_id"`
	Installments      *int               `json:"installments"`
	Preferences       PaymentPreferences `json:"preferences"`
	// NextAction is set while the payment is `REQUIRES_ACTION`; nil otherwise.
	NextAction *PaymentNextAction `json:"next_action"`
	// RoutingOrigin is the origin of the last confirm's routing plan, when set.
	RoutingOrigin *RoutingOrigin `json:"routing_origin"`
	// RefundedAmount is the sum of completed refunds.
	RefundedAmount int64          `json:"refunded_amount"`
	Purpose        PaymentPurpose `json:"purpose"`
	// WalletID is the wallet that pays a part of this payment, or the wallet a top-up credits.
	WalletID *string `json:"wallet_id"`
	// WalletAmount is the part paid from the wallet; the rest is charged to the payment method. 0 for a top-up.
	WalletAmount int64 `json:"wallet_amount"`
	// Charges is present with IncludeCharges.
	Charges []Charge `json:"charges"`
	// LatestAttempt is the outcome of the active charge; present when charges are expanded.
	LatestAttempt *ChargeAttempt `json:"latest_attempt"`
	// Customer is the linked customer record; present with IncludeCustomer.
	Customer map[string]any `json:"customer"`
	// RoutingPlans is present with IncludeRoutingPlans.
	RoutingPlans []RoutingPlanCore `json:"routing_plans"`
	// Events are the timeline events; present with IncludeEvents.
	Events []map[string]any `json:"events"`
}

// ConfirmResult is the orchestrator summary of a confirm.
type ConfirmResult struct {
	OK bool `json:"ok"`
	// Results are the per-strategy outcomes, as sent.
	Results []any `json:"results"`
	// LatestResult is the latest strategy result, as sent.
	LatestResult json.RawMessage `json:"latestResult"`
	// PaymentNextAction is what the customer does next (3D Secure, redirect, QR, push transfer); nil when nothing
	// is needed.
	PaymentNextAction *PaymentNextAction `json:"paymentNextAction"`
	// LatestAttempt is the outcome of the last attempt of this confirm.
	LatestAttempt *ChargeAttempt `json:"latest_attempt"`
}

// ConfirmedPayment is the result of a confirm: the updated payment and the orchestrator summary.
type ConfirmedPayment struct {
	Payment       Payment       `json:"payment"`
	ConfirmResult ConfirmResult `json:"confirmResult"`
}

// AvailablePaymentMethod is one way to pay a payment, once per method key however many provider configs take it.
type AvailablePaymentMethod struct {
	// MethodKey is for example `card:visa` or `wallet:cash_app_pay`.
	MethodKey string              `json:"method_key"`
	Kind      PreferredMethodKind `json:"kind"`
	// Label is the display name, for example `Cash App Pay`.
	Label string `json:"label"`
	// CustomerActions is what the customer may have to do: `redirect`, `qr`, `three_ds`, ...
	CustomerActions []string `json:"customer_actions"`
	// CustomerCountries are the customer countries (ISO 3166-1 alpha-2) the method is limited to; nil means any.
	CustomerCountries []string `json:"customer_countries"`
}

// AvailablePaymentMethods lists the methods a payment can be paid with.
type AvailablePaymentMethods struct {
	Methods []AvailablePaymentMethod `json:"methods"`
}

// TimelineEntrySeverity is the severity of a timeline entry.
type TimelineEntrySeverity string

// Timeline entry severities.
const (
	TimelineEntrySeverityNeutral TimelineEntrySeverity = "neutral"
	TimelineEntrySeverityInfo    TimelineEntrySeverity = "info"
	TimelineEntrySeveritySuccess TimelineEntrySeverity = "success"
	TimelineEntrySeverityWarning TimelineEntrySeverity = "warning"
	TimelineEntrySeverityDanger  TimelineEntrySeverity = "danger"
)

// TimelineEntryActor says who caused a timeline entry.
type TimelineEntryActor string

// Timeline entry actors.
const (
	TimelineEntryActorSystem   TimelineEntryActor = "system"
	TimelineEntryActorProvider TimelineEntryActor = "provider"
	TimelineEntryActorMerchant TimelineEntryActor = "merchant"
	TimelineEntryActorCustomer TimelineEntryActor = "customer"
)

// TimelineEntryRefs links a timeline entry to the records it is about.
type TimelineEntryRefs struct {
	ChargeID           *string `json:"charge_id"`
	AttemptNo          *int    `json:"attempt_no"`
	RoutingPlanID      *string `json:"routing_plan_id"`
	IngestEventID      *string `json:"ingest_event_id"`
	ProviderIdentifier *string `json:"provider_identifier"`
}

// TimelineEntryText is the English default text of a timeline entry.
type TimelineEntryText struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// TimelineEntry is one entry of a payment timeline.
type TimelineEntry struct {
	ID string `json:"id"`
	// Type is the stable event type, for example `fallback.non_secure_started`.
	Type       string                `json:"type"`
	ReasonCode *string               `json:"reason_code"`
	Severity   TimelineEntrySeverity `json:"severity"`
	Actor      TimelineEntryActor    `json:"actor"`
	// Params are the whitelisted values of the message.
	Params      map[string]any    `json:"params"`
	OccurredAt  time.Time         `json:"occurred_at"`
	Refs        TimelineEntryRefs `json:"refs"`
	DefaultText TimelineEntryText `json:"default_text"`
}

// PaymentTimeline is one page of a payment timeline, oldest first.
type PaymentTimeline struct {
	Entries []TimelineEntry `json:"entries"`
	HasMore bool            `json:"has_more"`
}

// PaymentCreateParams creates a payment in `CREATED` state.
type PaymentCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID *string `json:"-" query:"account_id"`
	// Amount is in minor units, at least 10. Leave it out when PriceID sets the amount; with neither, the API
	// charges 100.
	Amount *int64 `json:"amount,omitempty"`
	// Currency defaults to the account's default currency.
	Currency   *Currency `json:"currency,omitempty"`
	CustomerID *string   `json:"customer_id,omitempty"`
	ProductID  *string   `json:"product_id,omitempty"`
	// PriceID implies its product; the currency must match.
	PriceID *string `json:"price_id,omitempty"`
	// Preferences sets capture, card authentication, method kinds, reuse, channel and pinned configs.
	Preferences *PaymentPreferencesParams `json:"preferences,omitempty"`
	// TopUpWalletID makes the payment fill this wallet: its amount is credited once the payment succeeds.
	TopUpWalletID *string `json:"top_up_wallet_id,omitempty"`
	// Installments is 1 to 64 and needs automatic capture.
	Installments *int     `json:"installments,omitempty"`
	Metadata     Metadata `json:"metadata,omitempty"`
}

func (p *PaymentCreateParams) validate(v *validation) {
	if p.Amount != nil && *p.Amount < 10 {
		v.add("amount", "must be at least 10 (minor units, 10 = 0.10)")
	}
	if p.Currency != nil {
		paymentsValidateCurrency(v, "currency", *p.Currency)
	}
	paymentsNonEmpty(v, "customer_id", p.CustomerID)
	paymentsNonEmpty(v, "product_id", p.ProductID)
	paymentsNonEmpty(v, "price_id", p.PriceID)
	paymentsNonEmpty(v, "top_up_wallet_id", p.TopUpWalletID)
	if p.Preferences != nil {
		p.Preferences.validate(v, "preferences")
	}
	if p.Installments != nil && (*p.Installments < 1 || *p.Installments > 64) {
		v.add("installments", "must be between 1 and 64")
	}
	if p.Preferences != nil && p.Preferences.Capture != nil && *p.Preferences.Capture == PaymentCaptureManual &&
		p.Installments != nil && *p.Installments > 0 {
		v.add("preferences.capture", "capture must be automatic for installment payments")
	}
	v.metadata("metadata", p.Metadata)
}

func paymentsValidateCurrency(v *validation, path string, c Currency) {
	v.required(path, string(c))
	v.oneOf(path, string(c), string(CurrencyUSD), string(CurrencyTRY), string(CurrencyEUR), string(CurrencyGBP))
}

// PaymentRetrieveParams selects the account and the expansions of [PaymentsService.Get].
type PaymentRetrieveParams struct {
	// AccountID must match the payment's account when set.
	AccountID *string `query:"account_id"`
	// IncludeCharges embeds Charges and LatestAttempt.
	IncludeCharges bool `query:"include_charges"`
	// IncludeRoutingPlans embeds RoutingPlans.
	IncludeRoutingPlans bool `query:"include_routing_plans"`
	// IncludeEvents embeds the timeline Events.
	IncludeEvents bool `query:"include_events"`
	// IncludeCustomer embeds the linked Customer.
	IncludeCustomer bool `query:"include_customer"`
	// IncludePaymentProviderDetails is reserved by the API and has no effect; provider snapshots are on the charges
	// with IncludeCharges.
	IncludePaymentProviderDetails bool `query:"include_payment_provider_details"`
}

// PaymentListParams filters the payment list.
type PaymentListParams struct {
	PageParams
	AccountID *string `query:"account_id"`
	// CustomerID returns only payments of this customer.
	CustomerID *string `query:"customer_id"`
	// ProductID returns only payments that sold this catalog product.
	ProductID                     *string `query:"product_id"`
	IncludeCharges                bool    `query:"include_charges"`
	IncludeRoutingPlans           bool    `query:"include_routing_plans"`
	IncludeEvents                 bool    `query:"include_events"`
	IncludeCustomer               bool    `query:"include_customer"`
	IncludePaymentProviderDetails bool    `query:"include_payment_provider_details"`
}

func (p *PaymentListParams) validate(v *validation) {
	p.validatePage(v)
}

// Card is raw card data of a confirm. The API removes spaces and dashes from PAN. Its String method hides the
// card number and the CVV, so the value is safe to log.
type Card struct {
	Name string `json:"name"`
	// PAN is the card number: 12 to 19 digits, spaces and dashes allowed between them.
	PAN string `json:"pan"`
	// Month is the expiry month, 1 to 12 (one or two digits).
	Month string `json:"month"`
	// Year is the expiry year, two or four digits.
	Year string `json:"year"`
	// CVV is the security code, 3 or 4 digits. Optional: some flows send none.
	CVV string `json:"cvv,omitempty"`
}

// String hides the card number (all but the last four digits) and the CVV.
func (c Card) String() string {
	digits := make([]rune, 0, len(c.PAN))
	for _, r := range c.PAN {
		if r >= '0' && r <= '9' {
			digits = append(digits, r)
		}
	}
	pan := "****"
	if len(digits) >= 12 {
		pan += string(digits[len(digits)-4:])
	}
	cvv := ""
	if c.CVV != "" {
		cvv = "***"
	}
	return fmt.Sprintf("Card{Name:%q PAN:%s Month:%s Year:%s CVV:%s}", c.Name, pan, c.Month, c.Year, cvv)
}

// GoString hides the card number and the CVV in %#v output too.
func (c Card) GoString() string { return "hsrcpay." + c.String() }

var (
	paymentsPANChars = regexp.MustCompile(`^[\d\s-]+$`)
	paymentsPAN      = regexp.MustCompile(`^\d{12,19}$`)
	paymentsMonth    = regexp.MustCompile(`^(0?[1-9]|1[0-2])$`)
	paymentsYear     = regexp.MustCompile(`^(\d{2}|\d{4})$`)
	paymentsCVV      = regexp.MustCompile(`^(\d{3,4})?$`)
	paymentsPANStrip = strings.NewReplacer(" ", "", "\t", "", "\n", "", "\r", "", "-", "")
)

func (c *Card) validate(v *validation, path string) {
	if !paymentsPANChars.MatchString(c.PAN) || !paymentsPAN.MatchString(paymentsPANStrip.Replace(c.PAN)) {
		v.add(path+".pan", "card number must be 12 to 19 digits")
	}
	if !paymentsMonth.MatchString(c.Month) {
		v.add(path+".month", "expiry month must be 1 to 12")
	}
	if !paymentsYear.MatchString(c.Year) {
		v.add(path+".year", "expiry year must be 2 or 4 digits")
	}
	if !paymentsCVV.MatchString(c.CVV) {
		v.add(path+".cvv", "CVV must be 3 or 4 digits")
	}
}

// WalletInputBrand is a wallet brand the customer can pay with.
type WalletInputBrand string

// Wallet brands.
const (
	WalletInputBrandCashAppPay WalletInputBrand = "cash_app_pay"
	WalletInputBrandPapara     WalletInputBrand = "papara"
	WalletInputBrandPaypal     WalletInputBrand = "paypal"
)

// WalletInput is a wallet the customer pays with.
type WalletInput struct {
	Brand WalletInputBrand `json:"brand"`
	// Handle names the customer's account in the brand's own form (cashtag, Papara number, account email); at most
	// 254 characters, stored masked.
	Handle *string `json:"handle,omitempty"`
	// Cashtag is Cash App's name for the handle; at most 21 characters.
	Cashtag *string `json:"cashtag,omitempty"`
}

func (w *WalletInput) validate(v *validation, path string) {
	v.required(path+".brand", string(w.Brand))
	v.oneOf(path+".brand", string(w.Brand), string(WalletInputBrandCashAppPay), string(WalletInputBrandPapara), string(WalletInputBrandPaypal))
	if w.Handle != nil {
		paymentsMaxLen(v, path+".handle", *w.Handle, 254)
	}
	if w.Cashtag != nil {
		paymentsMaxLen(v, path+".cashtag", *w.Cashtag, 21)
	}
}

// CryptoInput is a crypto (asset, network) pair the customer pays with, for example usdc on solana.
type CryptoInput struct {
	// Asset is 1 to 32 characters, for example `usdc`.
	Asset string `json:"asset"`
	// Network is 1 to 32 characters, for example `solana`.
	Network string `json:"network"`
	// PayerAddress is the address the customer pays from, when known (at most 128 characters).
	PayerAddress *string `json:"payer_address,omitempty"`
	// RefundAddress is where an overpay return or a refund goes (at most 128 characters).
	RefundAddress *string `json:"refund_address,omitempty"`
}

func (c *CryptoInput) validate(v *validation, path string) {
	if c.Asset == "" {
		v.add(path+".asset", "is required")
	}
	paymentsMaxLen(v, path+".asset", c.Asset, 32)
	if c.Network == "" {
		v.add(path+".network", "is required")
	}
	paymentsMaxLen(v, path+".network", c.Network, 32)
	if c.PayerAddress != nil {
		paymentsMaxLen(v, path+".payer_address", *c.PayerAddress, 128)
	}
	if c.RefundAddress != nil {
		paymentsMaxLen(v, path+".refund_address", *c.RefundAddress, 128)
	}
}

// PaymentMethodInput is the method a confirm charges. Build it with one of [CardPaymentMethod],
// [WalletPaymentMethod], [CryptoPaymentMethod], [HostedCardPaymentMethod] or [SavedPaymentMethod]; set exactly one
// variant when you fill the fields yourself.
type PaymentMethodInput struct {
	// ID is a saved payment method: sent as `{ "id": ... }`.
	ID string
	// Card is inline card data.
	Card *Card
	// Wallet is an inline wallet.
	Wallet *WalletInput
	// Crypto is an inline crypto asset.
	Crypto *CryptoInput
	// HostedCard is a card that the provider's own page collects: the request carries no card data and the card is
	// never saved.
	HostedCard bool
	// Save keeps an inline card, wallet or crypto method for later payments. Not allowed with ID or HostedCard.
	Save bool
}

// CardPaymentMethod charges inline card data.
func CardPaymentMethod(card Card) PaymentMethodInput { return PaymentMethodInput{Card: &card} }

// WalletPaymentMethod charges a wallet such as Cash App Pay or Papara.
func WalletPaymentMethod(wallet WalletInput) PaymentMethodInput {
	return PaymentMethodInput{Wallet: &wallet}
}

// CryptoPaymentMethod charges a crypto asset on a network.
func CryptoPaymentMethod(crypto CryptoInput) PaymentMethodInput {
	return PaymentMethodInput{Crypto: &crypto}
}

// HostedCardPaymentMethod lets the payment provider's own page collect the card.
func HostedCardPaymentMethod() PaymentMethodInput { return PaymentMethodInput{HostedCard: true} }

// SavedPaymentMethod charges a saved payment method by id.
func SavedPaymentMethod(paymentMethodID string) PaymentMethodInput {
	return PaymentMethodInput{ID: paymentMethodID}
}

// WithSave returns a copy that asks the API to save the inline card, wallet or crypto method for later payments.
func (m PaymentMethodInput) WithSave() PaymentMethodInput {
	m.Save = true
	return m
}

func (m *PaymentMethodInput) variants() int {
	n := 0
	if m.ID != "" {
		n++
	}
	if m.Card != nil {
		n++
	}
	if m.Wallet != nil {
		n++
	}
	if m.Crypto != nil {
		n++
	}
	if m.HostedCard {
		n++
	}
	return n
}

func (m *PaymentMethodInput) validate(v *validation, path string) {
	if m.variants() != 1 {
		v.add(path, "set exactly one of ID, Card, Wallet, Crypto or HostedCard")
		return
	}
	switch {
	case m.ID != "":
		if strings.TrimSpace(m.ID) == "" {
			v.add(path+".id", "must not be empty")
		}
		if m.Save {
			v.add(path+".save", "only an inline card, wallet or crypto method can be saved")
		}
	case m.HostedCard:
		if m.Save {
			v.add(path+".save", "a hosted card is never saved")
		}
	case m.Card != nil:
		m.Card.validate(v, path+".data")
	case m.Wallet != nil:
		m.Wallet.validate(v, path+".data")
	case m.Crypto != nil:
		m.Crypto.validate(v, path+".data")
	}
}

// MarshalJSON writes the variant in the API's shape.
func (m PaymentMethodInput) MarshalJSON() ([]byte, error) {
	type inline struct {
		Type string `json:"type"`
		Data any    `json:"data"`
		Save bool   `json:"save,omitempty"`
	}
	switch {
	case m.variants() != 1:
		return nil, fmt.Errorf("hsrcpay: payment method: set exactly one of ID, Card, Wallet, Crypto or HostedCard")
	case m.ID != "":
		return json.Marshal(struct {
			ID string `json:"id"`
		}{m.ID})
	case m.HostedCard:
		return json.Marshal(struct {
			Type   string `json:"type"`
			Hosted bool   `json:"hosted"`
		}{"card", true})
	case m.Card != nil:
		return json.Marshal(inline{"card", m.Card, m.Save})
	case m.Wallet != nil:
		return json.Marshal(inline{"wallet", m.Wallet, m.Save})
	default:
		return json.Marshal(inline{"crypto", m.Crypto, m.Save})
	}
}

// PayerIdentity is fraud and 3D Secure context of a confirm.
type PayerIdentity struct {
	IPAddress *string `json:"ip_address,omitempty"`
	UserAgent *string `json:"user_agent,omitempty"`
	// IPAddressDetails is enrichment data of the IP address, at most 100 keys.
	IPAddressDetails map[string]any `json:"ip_address_details,omitempty"`
}

// PaymentConfirmParams confirms a payment.
type PaymentConfirmParams struct {
	// PaymentMethod is required. Build it with [CardPaymentMethod], [WalletPaymentMethod], [CryptoPaymentMethod],
	// [HostedCardPaymentMethod] or [SavedPaymentMethod].
	PaymentMethod PaymentMethodInput `json:"payment_method"`
	// Preferences overrides the payment's preferences for this confirm; ConfigIDs pins provider configs.
	Preferences   *PaymentPreferencesOverride `json:"preferences,omitempty"`
	PayerIdentity *PayerIdentity              `json:"payer_identity,omitempty"`
}

func (p *PaymentConfirmParams) validate(v *validation) {
	p.PaymentMethod.validate(v, "payment_method")
	if p.Preferences != nil {
		p.Preferences.validate(v, "preferences")
	}
	if p.PayerIdentity != nil {
		v.metadata("payer_identity.ip_address_details", p.PayerIdentity.IPAddressDetails)
	}
}

// PaymentRefundParams refunds a payment. Every field is optional.
type PaymentRefundParams struct {
	// Amount in minor units. Everything not refunded yet when nil. Repeat the call to refund in parts, where the
	// provider takes partial refunds.
	Amount *int64 `json:"amount,omitempty"`
	// RefundTo is RefundTargetOriginal by default.
	RefundTo *RefundTarget `json:"refund_to,omitempty"`
	// WalletID is the wallet that gets the money, with RefundTargetWallet only. Defaults to the wallet that paid part
	// of the payment.
	WalletID *string       `json:"wallet_id,omitempty"`
	Reason   *RefundReason `json:"reason,omitempty"`
	// ReasonOther is free text, with the reason `OTHER`.
	ReasonOther *string  `json:"reason_other,omitempty"`
	Metadata    Metadata `json:"metadata,omitempty"`
	// Destination is where a crypto refund goes; required when the provider refunds to an address. Its Network
	// must match the payment's network.
	Destination *RefundDestination `json:"destination,omitempty"`
	// OverpayReturn refunds only the overpaid difference of a crypto payment. Needs a Destination.
	OverpayReturn *bool `json:"overpay_return,omitempty"`
}

func (p *PaymentRefundParams) validate(v *validation) {
	v.positive("amount", p.Amount)
	if p.RefundTo != nil {
		v.required("refund_to", string(*p.RefundTo))
		v.oneOf("refund_to", string(*p.RefundTo), string(RefundTargetOriginal), string(RefundTargetWallet))
	}
	paymentsNonEmpty(v, "wallet_id", p.WalletID)
	if p.Reason != nil {
		refundsValidateReason(v, "reason", *p.Reason)
	}
	if p.Destination != nil {
		v.required("destination.address", p.Destination.Address)
		v.required("destination.network", p.Destination.Network)
	}
}

// PaymentApplyWalletParams pays a payment from a wallet of the same account and currency.
type PaymentApplyWalletParams struct {
	WalletID string `json:"wallet_id"`
	// Amount the wallet pays, in minor units. As much as the wallet has, up to the payment amount, when nil.
	Amount *int64 `json:"amount,omitempty"`
	// Confirm pays the whole payment with the wallet now. Refused when the wallet does not cover it.
	Confirm *bool `json:"confirm,omitempty"`
}

func (p *PaymentApplyWalletParams) validate(v *validation) {
	v.required("wallet_id", p.WalletID)
	v.positive("amount", p.Amount)
}

// PaymentTimelineParams selects a page of a payment timeline.
type PaymentTimelineParams struct {
	// Limit is the number of entries per page, 1 to 100 (default 50).
	Limit *int `query:"limit"`
	// StartingAfter is the entry id the page starts after (the cursor).
	StartingAfter *string `query:"starting_after"`
}

func (p *PaymentTimelineParams) validate(v *validation) {
	if p.Limit != nil && (*p.Limit < 1 || *p.Limit > 100) {
		v.add("limit", "must be between 1 and 100")
	}
	paymentsNonEmpty(v, "starting_after", p.StartingAfter)
}

// PaymentsService manages payments with a secret key.
type PaymentsService struct{ b *backend }

func newPaymentsService(b *backend) *PaymentsService { return &PaymentsService{b: b} }

// Create creates a payment in `CREATED` state.
func (s *PaymentsService) Create(ctx context.Context, params *PaymentCreateParams, opts ...RequestOption) (*Payment, error) {
	if params == nil {
		params = &PaymentCreateParams{}
	}
	return call[Payment](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payments"},
		query: params, body: params, params: params, label: "payments.create params",
	}, opts)
}

// Get returns a payment. params may be nil; its Include flags expand relations.
func (s *PaymentsService) Get(ctx context.Context, paymentID string, params *PaymentRetrieveParams, opts ...RequestOption) (*Payment, error) {
	return call[Payment](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payments", paymentID},
		query: params, params: params, label: "payments.retrieve params",
	}, opts)
}

// List returns one page of payments.
func (s *PaymentsService) List(ctx context.Context, params *PaymentListParams, opts ...RequestOption) (*Page[Payment], error) {
	return callPage[Payment](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payments"},
		query: params, params: params, label: "payments.list params",
	}, opts)
}

// ListAutoPaging iterates over every payment from the page params selects, fetching pages as needed.
func (s *PaymentsService) ListAutoPaging(ctx context.Context, params *PaymentListParams, opts ...RequestOption) iter.Seq2[Payment, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Payment], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Confirm attaches a payment method and runs the confirmation. Pass [WithIdempotencyKey]: the same key on the same
// payment returns the first result instead of confirming again, and only then is the call retried automatically.
// A key that is still running answers 409 with ErrorCode "idempotency_key_in_use"; a key reused with another body
// answers "idempotency_key_reused".
func (s *PaymentsService) Confirm(ctx context.Context, paymentID string, params *PaymentConfirmParams, opts ...RequestOption) (*ConfirmedPayment, error) {
	return paymentsConfirm(ctx, s.b, paymentID, params, opts)
}

// Capture captures an authorized payment in full.
func (s *PaymentsService) Capture(ctx context.Context, paymentID string, opts ...RequestOption) (*Payment, error) {
	return call[Payment](ctx, s.b, &request{method: http.MethodPost, segments: []string{"v1", "payments", paymentID, "capture"}}, opts)
}

// Cancel voids an authorized payment before capture.
func (s *PaymentsService) Cancel(ctx context.Context, paymentID string, opts ...RequestOption) (*Payment, error) {
	return call[Payment](ctx, s.b, &request{method: http.MethodPost, segments: []string{"v1", "payments", paymentID, "cancel"}}, opts)
}

// Refund refunds all of a succeeded payment, or params.Amount of it. On a crypto payment in `REQUIRES_REVIEW` it returns everything
// received and cancels the payment; crypto refunds take a Destination. params may be nil.
func (s *PaymentsService) Refund(ctx context.Context, paymentID string, params *PaymentRefundParams, opts ...RequestOption) (*Payment, error) {
	if params == nil {
		params = &PaymentRefundParams{}
	}
	return call[Payment](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payments", paymentID, "refund"},
		body: params, params: params, label: "payments.refund params",
	}, opts)
}

// ApplyWallet holds an amount of a wallet for the payment; the rest is charged to a payment method on Confirm.
func (s *PaymentsService) ApplyWallet(ctx context.Context, paymentID string, params *PaymentApplyWalletParams, opts ...RequestOption) (*Payment, error) {
	if params == nil {
		params = &PaymentApplyWalletParams{}
	}
	return call[Payment](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payments", paymentID, "wallet"},
		body: params, params: params, label: "payments.applyWallet params",
	}, opts)
}

// RemoveWallet frees the held amount; the whole payment is left to charge. No change when the payment has no wallet
// part.
func (s *PaymentsService) RemoveWallet(ctx context.Context, paymentID string, opts ...RequestOption) (*Payment, error) {
	return call[Payment](ctx, s.b, &request{method: http.MethodDelete, segments: []string{"v1", "payments", paymentID, "wallet"}}, opts)
}

// Accept accepts the received funds of a crypto payment in `REQUIRES_REVIEW` (underpaid or overpaid outside the
// quote tolerance); the payment succeeds. Return an overpaid part with Refund, OverpayReturn and a Destination.
// Answers 409 with ErrorCode "payment_not_in_review" when the payment is not in review.
func (s *PaymentsService) Accept(ctx context.Context, paymentID string, opts ...RequestOption) (*Payment, error) {
	return call[Payment](ctx, s.b, &request{method: http.MethodPost, segments: []string{"v1", "payments", paymentID, "accept"}}, opts)
}

// Methods returns the methods this payment can be paid with, once per method key.
func (s *PaymentsService) Methods(ctx context.Context, paymentID string, opts ...RequestOption) (*AvailablePaymentMethods, error) {
	return paymentsMethods(ctx, s.b, paymentID, opts)
}

// Timeline returns the routing, attempts, 3D Secure and fallbacks of a payment, oldest first. The merchant can
// switch the timeline off for API keys (`timeline.api_enabled`); the API then answers 403. params may be nil.
func (s *PaymentsService) Timeline(ctx context.Context, paymentID string, params *PaymentTimelineParams, opts ...RequestOption) (*PaymentTimeline, error) {
	return paymentsTimeline(ctx, s.b, paymentID, params, opts)
}

// PublicPaymentsService is the payment calls open to a publishable key: read and confirm only. Creating,
// capturing, cancelling and refunding need a secret key. The payment id comes from the checkout session prepare
// step.
type PublicPaymentsService struct{ b *backend }

func newPublicPaymentsService(b *backend) *PublicPaymentsService { return &PublicPaymentsService{b: b} }

// Get returns a payment.
func (s *PublicPaymentsService) Get(ctx context.Context, paymentID string, opts ...RequestOption) (*Payment, error) {
	return call[Payment](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "payments", paymentID}}, opts)
}

// Confirm attaches the payer's payment method. Pass [WithIdempotencyKey] so the call can be retried safely.
func (s *PublicPaymentsService) Confirm(ctx context.Context, paymentID string, params *PaymentConfirmParams, opts ...RequestOption) (*ConfirmedPayment, error) {
	return paymentsConfirm(ctx, s.b, paymentID, params, opts)
}

// Methods returns the methods the payer can choose from, once per method key.
func (s *PublicPaymentsService) Methods(ctx context.Context, paymentID string, opts ...RequestOption) (*AvailablePaymentMethods, error) {
	return paymentsMethods(ctx, s.b, paymentID, opts)
}

// Timeline returns the payment timeline. The merchant can switch it off for API keys (`timeline.api_enabled`); the
// API then answers 403. params may be nil.
func (s *PublicPaymentsService) Timeline(ctx context.Context, paymentID string, params *PaymentTimelineParams, opts ...RequestOption) (*PaymentTimeline, error) {
	return paymentsTimeline(ctx, s.b, paymentID, params, opts)
}

func paymentsConfirm(ctx context.Context, b *backend, paymentID string, params *PaymentConfirmParams, opts []RequestOption) (*ConfirmedPayment, error) {
	if params == nil {
		params = &PaymentConfirmParams{}
	}
	return call[ConfirmedPayment](ctx, b, &request{
		method: http.MethodPost, segments: []string{"v1", "payments", paymentID, "confirm"},
		body: params, params: params, label: "payments.confirm params", honorsIdempotencyKey: true,
	}, opts)
}

func paymentsMethods(ctx context.Context, b *backend, paymentID string, opts []RequestOption) (*AvailablePaymentMethods, error) {
	return call[AvailablePaymentMethods](ctx, b, &request{
		method: http.MethodGet, segments: []string{"v1", "payments", paymentID, "methods"},
	}, opts)
}

func paymentsTimeline(ctx context.Context, b *backend, paymentID string, params *PaymentTimelineParams, opts []RequestOption) (*PaymentTimeline, error) {
	return call[PaymentTimeline](ctx, b, &request{
		method: http.MethodGet, segments: []string{"v1", "payments", paymentID, "timeline"},
		query: params, params: params, label: "payments.timeline params",
	}, opts)
}
