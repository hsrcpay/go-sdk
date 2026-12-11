package hsrcpay

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"time"
)

// RoutingStepPrecondition says when a later step of a plan may run: it runs when ANY of its preconditions holds for
// the previous attempt.
type RoutingStepPrecondition string

// Routing step preconditions.
const (
	// RoutingStepPreconditionAfterThreeDsUnavailable: the 3D Secure step could not authenticate at all.
	RoutingStepPreconditionAfterThreeDsUnavailable RoutingStepPrecondition = "after_three_ds_unavailable"
	// RoutingStepPreconditionAfterVerifiedThreeDsSoftDecline: 3D Secure was verified, then the issuer soft declined.
	RoutingStepPreconditionAfterVerifiedThreeDsSoftDecline RoutingStepPrecondition = "after_verified_three_ds_soft_decline"
)

// RoutingExecutionStep is one execution step of a routing plan or a routing simulation: a provider config and how
// it runs. The API sends its keys in camelCase.
type RoutingExecutionStep struct {
	ConfigID           string `json:"configId"`
	ProviderIdentifier string `json:"providerIdentifier"`
	Family             string `json:"family"`
	// MethodKey is the method key with the processing network, for example `card:visa`.
	MethodKey      string               `json:"methodKey"`
	Operation      ChargeOperation      `json:"operation"`
	CaptureMode    ChargeCaptureMode    `json:"captureMode"`
	CustomerAction ChargeCustomerAction `json:"customerAction"`
	// CardFlow is `non_secure`, `three_ds`, `three_ds_pay`, `hosted_three_ds` or `hosted_non_secure` on cards.
	CardFlow     *string `json:"cardFlow"`
	Installments *int    `json:"installments"`
	// EstimatedCostMinor is the estimated cost in minor units, as a decimal string.
	EstimatedCostMinor *string `json:"estimatedCostMinor"`
	// DefinitionHash is the hash of the provider definition the step was planned with.
	DefinitionHash string                    `json:"definitionHash"`
	Preconditions  []RoutingStepPrecondition `json:"preconditions"`
	// Crypto holds the finality and tolerances a crypto charge is judged by.
	Crypto map[string]any `json:"crypto"`
	// Timeout is the provider call budget in milliseconds.
	Timeout *int `json:"timeout"`
}

// RoutingRejectedConfig is a provider config left out of a plan, with the reason (for example
// `currency_unsupported`).
type RoutingRejectedConfig struct {
	ConfigID string `json:"configId"`
	Reason   string `json:"reason"`
}

// RoutingPlanMetadata is the `metadata` of a routing plan.
type RoutingPlanMetadata struct {
	Rejected []RoutingRejectedConfig `json:"rejected"`
}

// RoutingPlanCore is the provider routing decision of one confirm, as embedded on payments. Candidates and Metadata
// are kept raw because plans stored before the current step shape still exist; read them with Steps and
// RejectedConfigs.
type RoutingPlanCore struct {
	// Object is always "routing_plan".
	Object        string        `json:"object"`
	ID            string        `json:"id"`
	AccountID     string        `json:"account_id"`
	PaymentID     string        `json:"payment_id"`
	RequestID     *string       `json:"request_id"`
	TraceID       *string       `json:"trace_id"`
	CurrentIndex  int           `json:"current_index"`
	RoutingOrigin RoutingOrigin `json:"routing_origin"`
	// Candidates are the execution steps in run order, as sent. A step with preconditions is a 3D Secure fallback.
	Candidates json.RawMessage `json:"candidates"`
	// Metadata lists the configs left out of the plan, as sent.
	Metadata  json.RawMessage `json:"metadata"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// Steps decodes Candidates into execution steps. It fails on plans stored in an older shape.
func (p *RoutingPlanCore) Steps() ([]RoutingExecutionStep, error) {
	var steps []RoutingExecutionStep
	if len(p.Candidates) == 0 {
		return steps, nil
	}
	if err := json.Unmarshal(p.Candidates, &steps); err != nil {
		return nil, err
	}
	return steps, nil
}

// RejectedConfigs decodes Metadata and returns the configs left out of the plan.
func (p *RoutingPlanCore) RejectedConfigs() ([]RoutingRejectedConfig, error) {
	var meta RoutingPlanMetadata
	if len(p.Metadata) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(p.Metadata, &meta); err != nil {
		return nil, err
	}
	return meta.Rejected, nil
}

// RoutingPlanPayment is a payment as embedded in a routing plan (core fields only).
type RoutingPlanPayment struct {
	// Object is always "payment".
	Object            string         `json:"object"`
	ID                string         `json:"id"`
	AccountID         *string        `json:"account_id"`
	CustomerID        *string        `json:"customer_id"`
	Amount            int64          `json:"amount"`
	Currency          Currency       `json:"currency"`
	Status            PaymentStatus  `json:"status"`
	Metadata          Metadata       `json:"metadata"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	CheckoutSessionID *string        `json:"checkout_session_id"`
	Installments      *int           `json:"installments"`
	RoutingOrigin     *RoutingOrigin `json:"routing_origin"`
}

// RoutingPlan is the provider routing decision of one payment, with its charges and payment when requested.
type RoutingPlan struct {
	RoutingPlanCore
	// Charges is present with IncludeCharges.
	Charges []Charge `json:"charges"`
	// Payment is present with IncludePayment.
	Payment *RoutingPlanPayment `json:"payment"`
}

// RoutingPlanListParams filters the routing plan list.
type RoutingPlanListParams struct {
	PageParams
	// AccountID defaults to the account of the API key.
	AccountID *string `query:"account_id"`
	// IncludeAttempts is accepted by the API, but the plan does not show attempts today; use IncludeCharges.
	IncludeAttempts bool `query:"include_attempts"`
	IncludeCharges  bool `query:"include_charges"`
	IncludePayment  bool `query:"include_payment"`
}

func (p *RoutingPlanListParams) validate(v *validation) { p.validatePage(v) }

// RoutingPlanRetrieveParams selects the expansions of [RoutingPlansService.Get].
type RoutingPlanRetrieveParams struct {
	// IncludeAttempts is accepted by the API, but the plan does not show attempts today; use IncludeCharges.
	IncludeAttempts bool `query:"include_attempts"`
	IncludeCharges  bool `query:"include_charges"`
	IncludePayment  bool `query:"include_payment"`
}

// RoutingPlansService reads the routing decisions of payments.
type RoutingPlansService struct{ b *backend }

func newRoutingPlansService(b *backend) *RoutingPlansService { return &RoutingPlansService{b: b} }

// List returns one page of routing plans.
func (s *RoutingPlansService) List(ctx context.Context, params *RoutingPlanListParams, opts ...RequestOption) (*Page[RoutingPlan], error) {
	return callPage[RoutingPlan](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "routing-plans"},
		query: params, params: params, label: "routingPlans.list params",
	}, opts)
}

// ListAutoPaging iterates over every routing plan from the page params selects, fetching pages as needed.
func (s *RoutingPlansService) ListAutoPaging(ctx context.Context, params *RoutingPlanListParams, opts ...RequestOption) iter.Seq2[RoutingPlan, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[RoutingPlan], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Get returns a routing plan. params may be nil.
func (s *RoutingPlansService) Get(ctx context.Context, routingPlanID string, params *RoutingPlanRetrieveParams, opts ...RequestOption) (*RoutingPlan, error) {
	return call[RoutingPlan](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "routing-plans", routingPlanID},
		query: params, params: params, label: "routingPlans.retrieve params",
	}, opts)
}
