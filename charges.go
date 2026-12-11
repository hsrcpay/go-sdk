package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"time"
)

// ChargeStatus is the state of one provider attempt.
type ChargeStatus string

// Charge statuses.
const (
	ChargeStatusCreated           ChargeStatus = "CREATED"
	ChargeStatusRequiresAction    ChargeStatus = "REQUIRES_ACTION"
	ChargeStatusAuthorized        ChargeStatus = "AUTHORIZED"
	ChargeStatusRequiresCapture   ChargeStatus = "REQUIRES_CAPTURE"
	ChargeStatusPartiallyCaptured ChargeStatus = "PARTIALLY_CAPTURED"
	ChargeStatusCaptured          ChargeStatus = "CAPTURED"
	ChargeStatusCanceled          ChargeStatus = "CANCELED"
	ChargeStatusFailed            ChargeStatus = "FAILED"
	ChargeStatusRefunded          ChargeStatus = "REFUNDED"
	ChargeStatusExpired           ChargeStatus = "EXPIRED"
	ChargeStatusDeclined          ChargeStatus = "DECLINED"
	// ChargeStatusProcessing: async methods; the provider saw the payment and it is not final yet.
	ChargeStatusProcessing ChargeStatus = "PROCESSING"
	// ChargeStatusUnderpaid: crypto; received less than the quote, outside the tolerance.
	ChargeStatusUnderpaid ChargeStatus = "UNDERPAID"
	// ChargeStatusOverpaid: crypto; received more than the quote, outside the tolerance.
	ChargeStatusOverpaid ChargeStatus = "OVERPAID"
)

// ChargeAttemptReason says why a charge attempt was made.
type ChargeAttemptReason string

// Charge attempt reasons.
const (
	ChargeAttemptReasonInitial                          ChargeAttemptReason = "INITIAL"
	ChargeAttemptReasonRoutingNextCandidate             ChargeAttemptReason = "ROUTING_NEXT_CANDIDATE"
	ChargeAttemptReasonThreeDsVerifiedNonSecureFallback ChargeAttemptReason = "THREE_DS_VERIFIED_NON_SECURE_FALLBACK"
	ChargeAttemptReasonClientRetry                      ChargeAttemptReason = "CLIENT_RETRY"
)

// RoutingOrigin is what decided the provider order of a routing plan: `PINNED` (preferences ConfigIDs), `POLICY` (a
// rule of the account routing policy) or `AUTOPILOT` (no policy or no matching rule: cost order).
type RoutingOrigin string

// Routing origins.
const (
	RoutingOriginAutopilot RoutingOrigin = "AUTOPILOT"
	RoutingOriginPolicy    RoutingOrigin = "POLICY"
	RoutingOriginPinned    RoutingOrigin = "PINNED"
)

// ChargeCustomerAction is what the customer did on an attempt. `three_ds` is 3D Secure, `none` a server-to-server
// charge.
type ChargeCustomerAction string

// Charge customer actions.
const (
	ChargeCustomerActionNone         ChargeCustomerAction = "none"
	ChargeCustomerActionThreeDs      ChargeCustomerAction = "three_ds"
	ChargeCustomerActionRedirect     ChargeCustomerAction = "redirect"
	ChargeCustomerActionQR           ChargeCustomerAction = "qr"
	ChargeCustomerActionPushTransfer ChargeCustomerAction = "push_transfer"
)

// ChargeOperation is the provider operation of a charge: `sale` captures at once, `authorize` only reserves funds.
type ChargeOperation string

// Charge operations.
const (
	ChargeOperationSale      ChargeOperation = "sale"
	ChargeOperationAuthorize ChargeOperation = "authorize"
)

// ChargeCaptureMode is how a charge is captured: by the provider (`native`), by the platform (`emulated`), or not
// at all (`none`).
type ChargeCaptureMode string

// Charge capture modes.
const (
	ChargeCaptureModeNative   ChargeCaptureMode = "native"
	ChargeCaptureModeEmulated ChargeCaptureMode = "emulated"
	ChargeCaptureModeNone     ChargeCaptureMode = "none"
)

// DeclineClass is why an attempt failed. Unknown values from the API decode as they are.
type DeclineClass string

// Known decline classes.
const (
	DeclineClassHard                   DeclineClass = "hard"
	DeclineClassSoft                   DeclineClass = "soft"
	DeclineClassProviderError          DeclineClass = "provider_error"
	DeclineClassIndeterminate          DeclineClass = "indeterminate"
	DeclineClassAuthenticationRequired DeclineClass = "authentication_required"
)

// ChargeAttempt is the outcome summary of one provider attempt.
type ChargeAttempt struct {
	ChargeID      string              `json:"charge_id"`
	AttemptNo     *int                `json:"attempt_no"`
	AttemptReason ChargeAttemptReason `json:"attempt_reason"`
	// CustomerAction is what the customer did; `three_ds` means the attempt ran with 3D Secure.
	CustomerAction ChargeCustomerAction `json:"customer_action"`
	ThreeDsStatus  *string              `json:"three_ds_status"`
	// DeclineClass is one of the DeclineClass constants; nil when the attempt did not fail.
	DeclineClass        *DeclineClass `json:"decline_class"`
	DeclineCode         *string       `json:"decline_code"`
	ProviderDeclineCode *string       `json:"provider_decline_code"`
	// Retryable is true when another confirm can make sense (soft declines, provider errors, authentication
	// required).
	Retryable bool `json:"retryable"`
}

// ChargeThreeDsFields are the 3D Secure fields shared by authorizations, captures and challenges.
type ChargeThreeDsFields struct {
	ProviderReference   *string `json:"provider_reference"`
	ECI                 *string `json:"eci"`
	CAVV                *string `json:"cavv"`
	XID                 *string `json:"xid"`
	MDStatus            *string `json:"md_status"`
	TransactionID       *string `json:"transaction_id"`
	DSTransID           *string `json:"ds_trans_id"`
	ACSTransID          *string `json:"acs_trans_id"`
	ThreeDsVersion      *string `json:"three_ds_version"`
	TransStatus         *string `json:"trans_status"`
	AuthenticationValue *string `json:"authentication_value"`
	LiabilityShift      *bool   `json:"liability_shift"`
	Enrolled            *string `json:"enrolled"`
}

// ChargeNetworkFields are the network response fields of authorizations and captures.
type ChargeNetworkFields struct {
	AuthCode         *string `json:"auth_code"`
	RRN              *string `json:"rrn"`
	STAN             *string `json:"stan"`
	HostResponseCode *string `json:"host_response_code"`
	ResponseCode     *string `json:"response_code"`
	ResponseMessage  *string `json:"response_message"`
}

// ChargeAuthorization is a provider authorization record of an attempt.
type ChargeAuthorization struct {
	// Object is always "charge_authorization".
	Object    string `json:"object"`
	ID        string `json:"id"`
	PaymentID string `json:"payment_id"`
	ChargeID  string `json:"charge_id"`
	// Status is `AUTHORIZED` or `DECLINED`.
	Status   string    `json:"status"`
	Amount   *int64    `json:"amount"`
	Currency *Currency `json:"currency"`
	Error    *string   `json:"error"`
	ChargeNetworkFields
	ChargeThreeDsFields
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChargeCapture is a provider capture record of an attempt.
type ChargeCapture struct {
	// Object is always "charge_capture".
	Object    string   `json:"object"`
	ID        string   `json:"id"`
	PaymentID string   `json:"payment_id"`
	ChargeID  string   `json:"charge_id"`
	Amount    int64    `json:"amount"`
	Currency  Currency `json:"currency"`
	// Status is `COMPLETED` or `FAILED`.
	Status          string  `json:"status"`
	AuthorizationID *string `json:"authorization_id"`
	ChargeNetworkFields
	ChargeThreeDsFields
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChargeThreeDsChallenge is a 3D Secure challenge record of an attempt.
type ChargeThreeDsChallenge struct {
	// Object is always "charge_three_ds_challenge".
	Object    string `json:"object"`
	ID        string `json:"id"`
	PaymentID string `json:"payment_id"`
	ChargeID  string `json:"charge_id"`
	// Status is `INITIATED`, `AUTHENTICATED` or `FAILED`.
	Status         string  `json:"status"`
	ErrorCode      *string `json:"error_code"`
	ErrorMessage   *string `json:"error_message"`
	HsrcpayComment *string `json:"hsrcpay_comment"`
	ChargeThreeDsFields
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChargeAttemptDetails are the provider-level records of one attempt.
type ChargeAttemptDetails struct {
	Authorizations    []ChargeAuthorization    `json:"authorizations"`
	Captures          []ChargeCapture          `json:"captures"`
	ThreeDsChallenges []ChargeThreeDsChallenge `json:"three_ds_challenges"`
}

// ChargeCryptoQuote is the provider quote of a crypto charge and what arrived on chain. Amounts and rates are
// decimal strings.
type ChargeCryptoQuote struct {
	Asset       string `json:"asset"`
	Network     string `json:"network"`
	AssetAmount string `json:"asset_amount"`
	// Rate is presentment currency units per asset unit.
	Rate            string    `json:"rate"`
	ExpiresAt       time.Time `json:"expires_at"`
	ProviderQuoteID *string   `json:"provider_quote_id"`
	// ReceivedAmount is nil until the provider sees funds.
	ReceivedAmount *string `json:"received_amount"`
}

// ChargePerformance holds timing of an attempt.
type ChargePerformance struct {
	// Duration is in milliseconds.
	Duration *int64 `json:"duration"`
}

// Charge is one provider attempt of a payment. Amounts are integers in minor units.
type Charge struct {
	// Object is always "charge".
	Object           string         `json:"object"`
	ID               string         `json:"id"`
	PaymentID        *string        `json:"payment_id"`
	PaymentMethodID  *string        `json:"payment_method_id"`
	CustomerID       *string        `json:"customer_id"`
	AccountID        *string        `json:"account_id"`
	ProductID        *string        `json:"product_id"`
	PriceID          *string        `json:"price_id"`
	Status           ChargeStatus   `json:"status"`
	Amount           int64          `json:"amount"`
	AuthorizedAmount int64          `json:"authorized_amount"`
	CapturedAmount   int64          `json:"captured_amount"`
	RefundedAmount   int64          `json:"refunded_amount"`
	Currency         Currency       `json:"currency"`
	Installments     int            `json:"installments"`
	Security         map[string]any `json:"security"`
	Transaction      map[string]any `json:"transaction"`
	Exchanges        []any          `json:"exchanges"`
	Details          map[string]any `json:"details"`
	// Performance is nil when the provider call was not timed.
	Performance   *ChargePerformance `json:"performance"`
	Metadata      Metadata           `json:"metadata"`
	RoutingPlanID *string            `json:"routing_plan_id"`
	RoutingOrigin *RoutingOrigin     `json:"routing_origin"`
	// AttemptNo is the monotonic attempt number within the payment.
	AttemptNo        *int                 `json:"attempt_no"`
	PreviousChargeID *string              `json:"previous_charge_id"`
	AttemptReason    *ChargeAttemptReason `json:"attempt_reason"`
	// DeclineClass is one of the DeclineClass constants; nil when the attempt did not fail.
	DeclineClass *DeclineClass `json:"decline_class"`
	// ProviderIdentifier is the provider the attempt ran on, for example `stripe`.
	ProviderIdentifier      string `json:"provider_identifier"`
	PaymentProviderConfigID string `json:"payment_provider_config_id"`
	// MethodKey is the method key with the processing network, for example `card:visa`.
	MethodKey      string               `json:"method_key"`
	Operation      ChargeOperation      `json:"operation"`
	CaptureMode    ChargeCaptureMode    `json:"capture_mode"`
	CustomerAction ChargeCustomerAction `json:"customer_action"`
	// DefinitionHash is the hash of the provider definition the attempt was planned with.
	DefinitionHash string `json:"definition_hash"`
	// Execution is a snapshot of the routing step the attempt ran (never credentials).
	Execution map[string]any `json:"execution"`
	// Quote is set on crypto charges only.
	Quote     *ChargeCryptoQuote `json:"quote"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
	// CompletedAt is when the attempt reached an outcome (authorized, captured, declined, failed, canceled).
	CompletedAt *time.Time `json:"completed_at"`
	// SupersededAt is set when a newer attempt replaced this one.
	SupersededAt *time.Time     `json:"superseded_at"`
	Attempt      *ChargeAttempt `json:"attempt"`
	// AttemptDetails is present with IncludeAttemptDetails.
	AttemptDetails *ChargeAttemptDetails `json:"attempt_details"`
}

// ChargeListParams filters the charge list.
type ChargeListParams struct {
	PageParams
	AccountID *string `query:"account_id"`
}

func (p *ChargeListParams) validate(v *validation) { p.validatePage(v) }

// ChargeRetrieveParams selects the expansions of [ChargesService.Get].
type ChargeRetrieveParams struct {
	// IncludeAttemptDetails embeds the authorizations, captures and 3D Secure challenges.
	IncludeAttemptDetails bool `query:"include_attempt_details"`
}

// ChargesService reads charges: the provider attempts of payments.
type ChargesService struct{ b *backend }

func newChargesService(b *backend) *ChargesService { return &ChargesService{b: b} }

// Get returns a charge. params may be nil.
func (s *ChargesService) Get(ctx context.Context, chargeID string, params *ChargeRetrieveParams, opts ...RequestOption) (*Charge, error) {
	return call[Charge](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "charges", chargeID},
		query: params, params: params, label: "charges.retrieve params",
	}, opts)
}

// List returns one page of charges.
func (s *ChargesService) List(ctx context.Context, params *ChargeListParams, opts ...RequestOption) (*Page[Charge], error) {
	return callPage[Charge](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "charges"},
		query: params, params: params, label: "charges.list params",
	}, opts)
}

// ListAutoPaging iterates over every charge from the page params selects, fetching pages as needed.
func (s *ChargesService) ListAutoPaging(ctx context.Context, params *ChargeListParams, opts ...RequestOption) iter.Seq2[Charge, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Charge], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}
