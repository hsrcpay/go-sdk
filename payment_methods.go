package hsrcpay

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"
)

// PaymentMethodKind says what a payment method is. The Details of a method have the shape of its kind.
type PaymentMethodKind string

// Payment method kinds.
const (
	PaymentMethodKindCard         PaymentMethodKind = "card"
	PaymentMethodKindWallet       PaymentMethodKind = "wallet"
	PaymentMethodKindBankDebit    PaymentMethodKind = "bank_debit"
	PaymentMethodKindBankTransfer PaymentMethodKind = "bank_transfer"
	PaymentMethodKindCrypto       PaymentMethodKind = "crypto"
)

// CardNetwork is a card network, lowercase.
type CardNetwork string

// Card networks.
const (
	CardNetworkVisa       CardNetwork = "visa"
	CardNetworkMastercard CardNetwork = "mastercard"
	CardNetworkTroy       CardNetwork = "troy"
	CardNetworkAmex       CardNetwork = "amex"
	CardNetworkDiscover   CardNetwork = "discover"
	CardNetworkMaestro    CardNetwork = "maestro"
	CardNetworkUnionpay   CardNetwork = "unionpay"
	CardNetworkDiners     CardNetwork = "diners"
	CardNetworkJcb        CardNetwork = "jcb"
)

// CardFunding says how a card is funded.
type CardFunding string

// Card fundings.
const (
	CardFundingCredit  CardFunding = "credit"
	CardFundingDebit   CardFunding = "debit"
	CardFundingPrepaid CardFunding = "prepaid"
)

// WalletBrand is the brand of a wallet payment method.
type WalletBrand string

// Wallet brands.
const (
	WalletBrandCashAppPay WalletBrand = "cash_app_pay"
	WalletBrandPapara     WalletBrand = "papara"
	WalletBrandPaypal     WalletBrand = "paypal"
)

// BankDebitScheme is the scheme of a bank debit method.
type BankDebitScheme string

// Bank debit schemes.
const (
	BankDebitSchemeSepa BankDebitScheme = "sepa"
	BankDebitSchemeAch  BankDebitScheme = "ach"
)

// BankTransferRail is the rail of a bank transfer method.
type BankTransferRail string

// Bank transfer rails.
const (
	BankTransferRailEft   BankTransferRail = "eft"
	BankTransferRailFast  BankTransferRail = "fast"
	BankTransferRailSwift BankTransferRail = "swift"
)

// PaymentMethodStatus says whether a payment method can be used.
type PaymentMethodStatus string

// Payment method statuses.
const (
	PaymentMethodStatusActive   PaymentMethodStatus = "ACTIVE"
	PaymentMethodStatusInactive PaymentMethodStatus = "INACTIVE"
)

// PaymentMethodSavePreference is the result of the last attempt to save the method for the customer.
type PaymentMethodSavePreference struct {
	Requested *bool   `json:"requested"`
	Affected  *bool   `json:"affected"`
	Planned   *bool   `json:"planned"`
	Failed    *bool   `json:"failed"`
	Error     *string `json:"error"`
}

// CardDetails are the details of a card method. Never a card number, CVV or vault reference.
type CardDetails struct {
	// Brand is the printed brand. Nil while a provider-hosted card page has not reported it yet.
	Brand *CardNetwork `json:"brand"`
	// AcceptanceNetworks lists every network that can process the card, printed brand first. Empty exactly when
	// Brand is nil.
	AcceptanceNetworks []CardNetwork `json:"acceptance_networks"`
	Funding            *CardFunding  `json:"funding"`
	Issuer             *string       `json:"issuer"`
	IIN                *int64        `json:"iin"`
	ExpMonth           *int          `json:"exp_month"`
	ExpYear            *int          `json:"exp_year"`
	HolderNameMasked   *string       `json:"holder_name_masked"`
}

// WalletDetails are the details of a wallet method.
type WalletDetails struct {
	Brand WalletBrand `json:"brand"`
	// MaskedHandle is the masked account handle, for example a masked cashtag.
	MaskedHandle *string `json:"masked_handle"`
}

// BankDebitDetails are the details of a bank debit method.
type BankDebitDetails struct {
	Scheme              BankDebitScheme `json:"scheme"`
	BankName            *string         `json:"bank_name"`
	AccountHolderMasked *string         `json:"account_holder_masked"`
	// MandateReference is the mandate reference at the provider, when the scheme uses one.
	MandateReference *string `json:"mandate_reference"`
}

// BankTransferDetails are the details of a bank transfer method.
type BankTransferDetails struct {
	Rail                BankTransferRail `json:"rail"`
	BankName            *string          `json:"bank_name"`
	AccountHolderMasked *string          `json:"account_holder_masked"`
}

// CryptoDetails are the details of a crypto method.
type CryptoDetails struct {
	// Asset is lowercase, for example "usdc".
	Asset string `json:"asset"`
	// Network is lowercase, for example "solana".
	Network       string  `json:"network"`
	PayerAddress  *string `json:"payer_address"`
	RefundAddress *string `json:"refund_address"`
}

// PaymentMethod is tokenized method data. The card number, CVV and vault reference are never returned.
type PaymentMethod struct {
	// Object is always "payment_method".
	Object     string            `json:"object"`
	ID         string            `json:"id"`
	AccountID  string            `json:"account_id"`
	CustomerID *string           `json:"customer_id"`
	Kind       PaymentMethodKind `json:"kind"`
	// MethodKey is the stable method key: "card:visa", "wallet:cash_app_pay", "crypto:usdc@solana", "bank_debit:sepa".
	MethodKey string `json:"method_key"`
	// DisplayBrand is for example "visa", "cash_app_pay" or "usdc".
	DisplayBrand *string `json:"display_brand"`
	// DisplaySuffix is the card last 4, or the end of a masked handle or of a wallet address.
	DisplaySuffix *string             `json:"display_suffix"`
	Status        PaymentMethodStatus `json:"status"`
	IsGuest       bool                `json:"is_guest"`
	Country       *string             `json:"country"`
	// Details holds the kind-specific fields as sent. Read them with [PaymentMethod.Card], [PaymentMethod.Wallet],
	// [PaymentMethod.BankDebit], [PaymentMethod.BankTransfer] or [PaymentMethod.Crypto].
	Details json.RawMessage `json:"details"`
	// SavePreference is nil when nothing was recorded.
	SavePreference    *PaymentMethodSavePreference `json:"save_preference"`
	Fingerprint       *string                      `json:"fingerprint"`
	SecondFingerprint *string                      `json:"second_fingerprint"`
	Metadata          Metadata                     `json:"metadata"`
	Deleted           bool                         `json:"deleted"`
	CreatedAt         time.Time                    `json:"created_at"`
	UpdatedAt         time.Time                    `json:"updated_at"`
}

func paymentMethodDetails[T any](pm *PaymentMethod, kind PaymentMethodKind) (*T, bool) {
	if pm == nil || pm.Kind != kind || len(pm.Details) == 0 {
		return nil, false
	}
	out := new(T)
	if err := json.Unmarshal(pm.Details, out); err != nil {
		return nil, false
	}
	return out, true
}

// Card returns the details of a card method. ok is false for another kind.
func (pm *PaymentMethod) Card() (details *CardDetails, ok bool) {
	return paymentMethodDetails[CardDetails](pm, PaymentMethodKindCard)
}

// Wallet returns the details of a wallet method. ok is false for another kind.
func (pm *PaymentMethod) Wallet() (details *WalletDetails, ok bool) {
	return paymentMethodDetails[WalletDetails](pm, PaymentMethodKindWallet)
}

// BankDebit returns the details of a bank debit method. ok is false for another kind.
func (pm *PaymentMethod) BankDebit() (details *BankDebitDetails, ok bool) {
	return paymentMethodDetails[BankDebitDetails](pm, PaymentMethodKindBankDebit)
}

// BankTransfer returns the details of a bank transfer method. ok is false for another kind.
func (pm *PaymentMethod) BankTransfer() (details *BankTransferDetails, ok bool) {
	return paymentMethodDetails[BankTransferDetails](pm, PaymentMethodKindBankTransfer)
}

// Crypto returns the details of a crypto method. ok is false for another kind.
func (pm *PaymentMethod) Crypto() (details *CryptoDetails, ok bool) {
	return paymentMethodDetails[CryptoDetails](pm, PaymentMethodKindCrypto)
}

// PaymentMethodListParams filters the payment method list.
type PaymentMethodListParams struct {
	PageParams
	// AccountID defaults to the account of the API key.
	AccountID *string `query:"account_id"`
	// CustomerID returns only methods attached to this customer.
	CustomerID *string `query:"customer_id"`
}

func (p *PaymentMethodListParams) validate(v *validation) {
	p.validatePage(v)
	paymentMethodsOptionalID(v, "account_id", p.AccountID)
	paymentMethodsOptionalID(v, "customer_id", p.CustomerID)
}

// PaymentMethodCreateParams creates a wallet or crypto payment method. Card methods are saved by confirming a
// payment with save set. Build it with [NewWalletPaymentMethod] or [NewCryptoPaymentMethod], or set Kind and the
// fields of that kind yourself.
type PaymentMethodCreateParams struct {
	// AccountID is sent in the body, unlike other calls. Leave it empty with an API key.
	AccountID *string `json:"account_id,omitempty"`
	// CustomerID is the customer that owns the method. A method with a customer is saved for later use.
	CustomerID *string  `json:"customer_id,omitempty"`
	Metadata   Metadata `json:"metadata,omitempty"`
	// Kind is PaymentMethodKindWallet or PaymentMethodKindCrypto.
	Kind PaymentMethodKind `json:"kind"`

	// Brand is required for a wallet method.
	Brand WalletBrand `json:"brand,omitempty"`
	// Handle is the customer's account at the wallet, in the brand's own form (at most 254 characters). Wallet only.
	// Stored masked only.
	Handle *string `json:"handle,omitempty"`
	// Cashtag is Cash App's name for its handle (at most 21 characters). Wallet only. Stored masked only.
	Cashtag *string `json:"cashtag,omitempty"`

	// Asset is required for a crypto method, for example "usdc" (1 to 32 characters).
	Asset string `json:"asset,omitempty"`
	// Network is required for a crypto method, for example "solana" (1 to 32 characters).
	Network string `json:"network,omitempty"`
	// PayerAddress is the address the customer pays from, when known (at most 128 characters). Crypto only.
	PayerAddress *string `json:"payer_address,omitempty"`
	// RefundAddress is where an overpayment return or a refund goes (at most 128 characters). Crypto only.
	RefundAddress *string `json:"refund_address,omitempty"`
}

// NewWalletPaymentMethod returns params that create a wallet method of brand.
func NewWalletPaymentMethod(brand WalletBrand) *PaymentMethodCreateParams {
	return &PaymentMethodCreateParams{Kind: PaymentMethodKindWallet, Brand: brand}
}

// NewCryptoPaymentMethod returns params that create a crypto method for asset on network, for example "usdc" on
// "solana".
func NewCryptoPaymentMethod(asset, network string) *PaymentMethodCreateParams {
	return &PaymentMethodCreateParams{Kind: PaymentMethodKindCrypto, Asset: asset, Network: network}
}

func (p *PaymentMethodCreateParams) validate(v *validation) {
	paymentMethodsOptionalID(v, "account_id", p.AccountID)
	paymentMethodsOptionalID(v, "customer_id", p.CustomerID)
	v.metadata("metadata", p.Metadata)
	switch p.Kind {
	case PaymentMethodKindWallet:
		v.required("brand", string(p.Brand))
		v.oneOf("brand", string(p.Brand), string(WalletBrandCashAppPay), string(WalletBrandPapara), string(WalletBrandPaypal))
		paymentMethodsMaxLen(v, "handle", p.Handle, 254)
		paymentMethodsMaxLen(v, "cashtag", p.Cashtag, 21)
		paymentMethodsForbid(v, "is only for a crypto method", []paymentMethodsField{
			{"asset", p.Asset != ""}, {"network", p.Network != ""},
			{"payer_address", p.PayerAddress != nil}, {"refund_address", p.RefundAddress != nil},
		})
	case PaymentMethodKindCrypto:
		v.required("asset", p.Asset)
		v.required("network", p.Network)
		paymentMethodsMaxLen(v, "asset", &p.Asset, 32)
		paymentMethodsMaxLen(v, "network", &p.Network, 32)
		paymentMethodsMaxLen(v, "payer_address", p.PayerAddress, 128)
		paymentMethodsMaxLen(v, "refund_address", p.RefundAddress, 128)
		paymentMethodsForbid(v, "is only for a wallet method", []paymentMethodsField{
			{"brand", p.Brand != ""}, {"handle", p.Handle != nil}, {"cashtag", p.Cashtag != nil},
		})
	case "":
		v.add("kind", "is required")
	default:
		v.add("kind", "must be one of wallet, crypto (card methods are saved by confirming a payment)")
	}
}

// PaymentMethodAttachParams attaches a method to a customer.
type PaymentMethodAttachParams struct {
	// CustomerID must be a non-guest customer of the same account.
	CustomerID string `json:"customer_id"`
}

func (p *PaymentMethodAttachParams) validate(v *validation) {
	v.required("customer_id", p.CustomerID)
}

func paymentMethodsOptionalID(v *validation, path string, value *string) {
	if value != nil && *value == "" {
		v.add(path, "must not be empty")
	}
}

func paymentMethodsMaxLen(v *validation, path string, value *string, limit int) {
	if value != nil && utf8.RuneCountInString(*value) > limit {
		v.add(path, "must be at most "+strconv.Itoa(limit)+" characters")
	}
}

// paymentMethodsField is a field of another method kind and whether it is set.
type paymentMethodsField struct {
	path string
	set  bool
}

func paymentMethodsForbid(v *validation, message string, fields []paymentMethodsField) {
	for _, f := range fields {
		if f.set {
			v.add(f.path, message)
		}
	}
}

// PaymentMethodsService manages saved payment methods. The method id identifies the account, so Get, Delete,
// Attach and Detach take no account id.
type PaymentMethodsService struct{ b *backend }

func newPaymentMethodsService(b *backend) *PaymentMethodsService { return &PaymentMethodsService{b: b} }

// Create creates a wallet or crypto method. Unlike the other calls, the account id goes in the body; leave it
// empty with an API key. Card methods are saved by confirming a payment with save set.
func (s *PaymentMethodsService) Create(ctx context.Context, params *PaymentMethodCreateParams, opts ...RequestOption) (*PaymentMethod, error) {
	if params == nil {
		params = &PaymentMethodCreateParams{}
	}
	return call[PaymentMethod](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payment-methods"},
		body: params, params: params, label: "paymentMethods.create params",
	}, opts)
}

// List returns one page of payment methods.
func (s *PaymentMethodsService) List(ctx context.Context, params *PaymentMethodListParams, opts ...RequestOption) (*Page[PaymentMethod], error) {
	return callPage[PaymentMethod](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "payment-methods"},
		query: params, params: params, label: "paymentMethods.list params",
	}, opts)
}

// ListAutoPaging iterates over every payment method from the page params selects, fetching pages as needed.
func (s *PaymentMethodsService) ListAutoPaging(ctx context.Context, params *PaymentMethodListParams, opts ...RequestOption) iter.Seq2[PaymentMethod, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[PaymentMethod], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Get returns a payment method.
func (s *PaymentMethodsService) Get(ctx context.Context, paymentMethodID string, opts ...RequestOption) (*PaymentMethod, error) {
	return call[PaymentMethod](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "payment-methods", paymentMethodID}}, opts)
}

// Delete detaches the method from its customer and removes it.
func (s *PaymentMethodsService) Delete(ctx context.Context, paymentMethodID string, opts ...RequestOption) error {
	return callVoid(ctx, s.b, &request{method: http.MethodDelete, segments: []string{"v1", "payment-methods", paymentMethodID}}, opts)
}

// Attach attaches the method to a customer. Only an active, non-guest method can be attached, and only to a
// non-guest customer of the same account.
func (s *PaymentMethodsService) Attach(ctx context.Context, paymentMethodID string, params *PaymentMethodAttachParams, opts ...RequestOption) (*PaymentMethod, error) {
	if params == nil {
		params = &PaymentMethodAttachParams{}
	}
	return call[PaymentMethod](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payment-methods", paymentMethodID, "attach"},
		body: params, params: params, label: "paymentMethods.attach params",
	}, opts)
}

// Detach takes the method off its current customer.
func (s *PaymentMethodsService) Detach(ctx context.Context, paymentMethodID string, opts ...RequestOption) (*PaymentMethod, error) {
	return call[PaymentMethod](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "payment-methods", paymentMethodID, "detach"},
		body: struct{}{},
	}, opts)
}
