package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"strings"
	"time"
)

// DisputeStatus is the state of a dispute.
type DisputeStatus string

// Dispute statuses.
const (
	DisputeStatusNeedsResponse DisputeStatus = "needs_response"
	DisputeStatusUnderReview   DisputeStatus = "under_review"
	DisputeStatusWon           DisputeStatus = "won"
	DisputeStatusLost          DisputeStatus = "lost"
)

// DisputeReason is why the cardholder disputes a payment.
type DisputeReason string

// Dispute reasons.
const (
	DisputeReasonFraudulent           DisputeReason = "fraudulent"
	DisputeReasonDuplicate            DisputeReason = "duplicate"
	DisputeReasonProductNotReceived   DisputeReason = "product_not_received"
	DisputeReasonProductUnacceptable  DisputeReason = "product_unacceptable"
	DisputeReasonSubscriptionCanceled DisputeReason = "subscription_canceled"
	DisputeReasonCreditNotProcessed   DisputeReason = "credit_not_processed"
	DisputeReasonUnrecognized         DisputeReason = "unrecognized"
	DisputeReasonGeneral              DisputeReason = "general"
)

// DisputeOutcome is the decision played on a test dispute.
type DisputeOutcome string

// Dispute outcomes.
const (
	DisputeOutcomeWon  DisputeOutcome = "won"
	DisputeOutcomeLost DisputeOutcome = "lost"
)

// Evidence length limits.
const (
	// DisputeEvidenceTextMax is the upper bound of each free-text evidence field.
	DisputeEvidenceTextMax = 5000
	// DisputeEvidenceReferenceMax is the upper bound of each evidence reference (tracking number, date, name).
	DisputeEvidenceReferenceMax = 500
)

// DisputeEvidence is the merchant's answer to a dispute, as stored.
type DisputeEvidence struct {
	ProductDescription     *string `json:"product_description"`
	CustomerName           *string `json:"customer_name"`
	CustomerEmail          *string `json:"customer_email"`
	CustomerCommunication  *string `json:"customer_communication"`
	ShippingCarrier        *string `json:"shipping_carrier"`
	ShippingTrackingNumber *string `json:"shipping_tracking_number"`
	ShippingDate           *string `json:"shipping_date"`
	RefundPolicy           *string `json:"refund_policy"`
	CancellationPolicy     *string `json:"cancellation_policy"`
	UncategorizedText      *string `json:"uncategorized_text"`
}

// Dispute is a chargeback on a payment. Amount is in minor units.
type Dispute struct {
	ID        string          `json:"id"`
	AccountID string          `json:"account_id"`
	PaymentID string          `json:"payment_id"`
	ChargeID  string          `json:"charge_id"`
	Amount    int64           `json:"amount"`
	Currency  Currency        `json:"currency"`
	Reason    DisputeReason   `json:"reason"`
	Status    DisputeStatus   `json:"status"`
	Evidence  DisputeEvidence `json:"evidence"`
	// EvidenceDueBy is the instant the merchant must respond before.
	EvidenceDueBy     time.Time         `json:"evidence_due_by"`
	ProviderReference *string           `json:"provider_reference"`
	Metadata          map[string]string `json:"metadata"`
	SubmittedAt       *time.Time        `json:"submitted_at"`
	ClosedAt          *time.Time        `json:"closed_at"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

// DisputeEvidenceParams is the merchant's answer to a dispute. Every field is optional; a pointer to an empty string
// clears a saved field. Free-text fields take up to [DisputeEvidenceTextMax] characters, references up to
// [DisputeEvidenceReferenceMax].
type DisputeEvidenceParams struct {
	ProductDescription     *string `json:"product_description,omitempty"`
	CustomerName           *string `json:"customer_name,omitempty"`
	CustomerEmail          *string `json:"customer_email,omitempty"`
	CustomerCommunication  *string `json:"customer_communication,omitempty"`
	ShippingCarrier        *string `json:"shipping_carrier,omitempty"`
	ShippingTrackingNumber *string `json:"shipping_tracking_number,omitempty"`
	ShippingDate           *string `json:"shipping_date,omitempty"`
	RefundPolicy           *string `json:"refund_policy,omitempty"`
	CancellationPolicy     *string `json:"cancellation_policy,omitempty"`
	UncategorizedText      *string `json:"uncategorized_text,omitempty"`
}

func (p *DisputeEvidenceParams) validate(v *validation, path string) {
	check := func(field string, value *string, max int) {
		if value != nil {
			paymentsMaxLen(v, path+"."+field, strings.TrimSpace(*value), max)
		}
	}
	check("product_description", p.ProductDescription, DisputeEvidenceTextMax)
	check("customer_name", p.CustomerName, DisputeEvidenceReferenceMax)
	check("customer_email", p.CustomerEmail, DisputeEvidenceReferenceMax)
	check("customer_communication", p.CustomerCommunication, DisputeEvidenceTextMax)
	check("shipping_carrier", p.ShippingCarrier, DisputeEvidenceReferenceMax)
	check("shipping_tracking_number", p.ShippingTrackingNumber, DisputeEvidenceReferenceMax)
	check("shipping_date", p.ShippingDate, DisputeEvidenceReferenceMax)
	check("refund_policy", p.RefundPolicy, DisputeEvidenceTextMax)
	check("cancellation_policy", p.CancellationPolicy, DisputeEvidenceTextMax)
	check("uncategorized_text", p.UncategorizedText, DisputeEvidenceTextMax)
}

func disputesValidateReason(v *validation, path string, reason DisputeReason) {
	v.required(path, string(reason))
	v.oneOf(path, string(reason), string(DisputeReasonFraudulent), string(DisputeReasonDuplicate),
		string(DisputeReasonProductNotReceived), string(DisputeReasonProductUnacceptable),
		string(DisputeReasonSubscriptionCanceled), string(DisputeReasonCreditNotProcessed),
		string(DisputeReasonUnrecognized), string(DisputeReasonGeneral))
}

// DisputeListParams filters the dispute list.
type DisputeListParams struct {
	PageParams
	// AccountID can be left out with an API key (it is the key's account).
	AccountID *string        `query:"account_id"`
	Status    *DisputeStatus `query:"status"`
	PaymentID *string        `query:"payment_id"`
}

func (p *DisputeListParams) validate(v *validation) {
	p.validatePage(v)
	if p.Status != nil {
		v.required("status", string(*p.Status))
		v.oneOf("status", string(*p.Status), string(DisputeStatusNeedsResponse), string(DisputeStatusUnderReview),
			string(DisputeStatusWon), string(DisputeStatusLost))
	}
}

// DisputeAccountParams narrows an id-based dispute call to an account. The account comes from the dispute; the
// optional AccountID only narrows it.
type DisputeAccountParams struct {
	AccountID *string `query:"account_id"`
}

// DisputeUpdateParams saves evidence and metadata of a dispute.
type DisputeUpdateParams struct {
	// AccountID is sent as a query parameter.
	AccountID *string                `json:"-" query:"account_id"`
	Evidence  *DisputeEvidenceParams `json:"evidence,omitempty"`
	Metadata  map[string]string      `json:"metadata,omitempty"`
	// Submit sends the evidence to the issuer: the dispute moves to `under_review` and the evidence locks.
	Submit *bool `json:"submit,omitempty"`
}

func (p *DisputeUpdateParams) validate(v *validation) {
	if p.Evidence != nil {
		p.Evidence.validate(v, "evidence")
	}
}

// DisputeCreateTestParams opens a test dispute. Test keys only.
type DisputeCreateTestParams struct {
	// AccountID is sent as a query parameter.
	AccountID *string `json:"-" query:"account_id"`
	// PaymentID is the captured payment to dispute. Required.
	PaymentID string         `json:"payment_id"`
	Reason    *DisputeReason `json:"reason,omitempty"`
	// Amount is in minor units and defaults to the captured amount still held on the payment.
	Amount   *int64            `json:"amount,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

func (p *DisputeCreateTestParams) validate(v *validation) {
	v.required("payment_id", p.PaymentID)
	if p.Reason != nil {
		disputesValidateReason(v, "reason", *p.Reason)
	}
	v.positive("amount", p.Amount)
}

// DisputeCloseTestParams plays the issuer's decision on a test dispute. Test keys only.
type DisputeCloseTestParams struct {
	// AccountID is sent as a query parameter.
	AccountID *string `json:"-" query:"account_id"`
	// Outcome is required.
	Outcome DisputeOutcome `json:"outcome"`
}

func (p *DisputeCloseTestParams) validate(v *validation) {
	v.required("outcome", string(p.Outcome))
	v.oneOf("outcome", string(p.Outcome), string(DisputeOutcomeWon), string(DisputeOutcomeLost))
}

// DisputesService manages disputes (chargebacks).
type DisputesService struct{ b *backend }

func newDisputesService(b *backend) *DisputesService { return &DisputesService{b: b} }

// List returns one page of disputes, newest first.
func (s *DisputesService) List(ctx context.Context, params *DisputeListParams, opts ...RequestOption) (*Page[Dispute], error) {
	return callPage[Dispute](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "disputes"},
		query: params, params: params, label: "disputes.list params",
	}, opts)
}

// ListAutoPaging iterates over every dispute from the page params selects, fetching pages as needed.
func (s *DisputesService) ListAutoPaging(ctx context.Context, params *DisputeListParams, opts ...RequestOption) iter.Seq2[Dispute, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Dispute], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Get returns a dispute with its evidence. params may be nil.
func (s *DisputesService) Get(ctx context.Context, disputeID string, params *DisputeAccountParams, opts ...RequestOption) (*Dispute, error) {
	return call[Dispute](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "disputes", disputeID},
		query: params, params: params, label: "disputes.retrieve params",
	}, opts)
}

// Update saves evidence and metadata while the dispute needs a response. Evidence fields merge and an empty string
// clears one. With Submit the evidence goes to the issuer. Answers 409 with ErrorCode
// "dispute_evidence_window_closed" after the due date, "dispute_not_awaiting_response" once submitted, and 400
// "dispute_evidence_missing" when submitting without evidence.
func (s *DisputesService) Update(ctx context.Context, disputeID string, params *DisputeUpdateParams, opts ...RequestOption) (*Dispute, error) {
	if params == nil {
		params = &DisputeUpdateParams{}
	}
	return call[Dispute](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "disputes", disputeID},
		query: params, body: params, params: params, label: "disputes.update params",
	}, opts)
}

// Accept concedes without evidence. The dispute closes as `lost` and cannot be reopened. params may be nil.
func (s *DisputesService) Accept(ctx context.Context, disputeID string, params *DisputeAccountParams, opts ...RequestOption) (*Dispute, error) {
	return call[Dispute](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "disputes", disputeID, "accept"},
		query: params, body: struct{}{}, params: params, label: "disputes.accept params",
	}, opts)
}

// CreateTest opens a dispute on a captured payment so dispute handling can be rehearsed. Test keys only: a live key
// gets 403 with ErrorCode "dispute_test_mode_only". One open dispute per charge (409 "dispute_already_open").
func (s *DisputesService) CreateTest(ctx context.Context, params *DisputeCreateTestParams, opts ...RequestOption) (*Dispute, error) {
	if params == nil {
		params = &DisputeCreateTestParams{}
	}
	return call[Dispute](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "disputes"},
		query: params, body: params, params: params, label: "disputes.createTest params",
	}, opts)
}

// CloseTest plays the issuer's decision on an open test dispute. Test keys only.
func (s *DisputesService) CloseTest(ctx context.Context, disputeID string, params *DisputeCloseTestParams, opts ...RequestOption) (*Dispute, error) {
	if params == nil {
		params = &DisputeCloseTestParams{}
	}
	return call[Dispute](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "disputes", disputeID, "close"},
		query: params, body: params, params: params, label: "disputes.closeTest params",
	}, opts)
}
