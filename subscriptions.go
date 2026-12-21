package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"time"
	"unicode/utf8"
)

// SubscriptionStatus is the lifecycle state of a subscription.
type SubscriptionStatus string

// Subscription statuses.
const (
	SubscriptionStatusActive   SubscriptionStatus = "active"
	SubscriptionStatusTrialing SubscriptionStatus = "trialing"
	SubscriptionStatusPending  SubscriptionStatus = "pending"
	SubscriptionStatusPastDue  SubscriptionStatus = "past_due"
	// SubscriptionStatusUnpaid: dunning ended, service suspended, no new invoices until the open one is paid.
	SubscriptionStatusUnpaid     SubscriptionStatus = "unpaid"
	SubscriptionStatusCanceled   SubscriptionStatus = "canceled"
	SubscriptionStatusIncomplete SubscriptionStatus = "incomplete"
	SubscriptionStatusExpired    SubscriptionStatus = "expired"
)

// SubscriptionItemStatus is the state of one subscription item.
type SubscriptionItemStatus string

// Subscription item statuses.
const (
	SubscriptionItemStatusActive            SubscriptionItemStatus = "active"
	SubscriptionItemStatusReplaced          SubscriptionItemStatus = "replaced"
	SubscriptionItemStatusCanceled          SubscriptionItemStatus = "canceled"
	SubscriptionItemStatusPendingActivation SubscriptionItemStatus = "pending_activation"
	SubscriptionItemStatusScheduled         SubscriptionItemStatus = "scheduled"
)

// DunningStatus is the state of the payment retries of a subscription.
type DunningStatus string

// Dunning statuses.
const (
	DunningStatusNone      DunningStatus = "none"
	DunningStatusActive    DunningStatus = "active"
	DunningStatusExhausted DunningStatus = "exhausted"
)

// PaymentDeclineType tells retryable declines from final ones.
type PaymentDeclineType string

// Payment decline types.
const (
	// PaymentDeclineTypeSoft is retryable: insufficient funds, issuer unavailable, timeouts.
	PaymentDeclineTypeSoft PaymentDeclineType = "soft"
	// PaymentDeclineTypeHard is not retryable with the same card: lost, stolen, closed or invalid card.
	PaymentDeclineTypeHard PaymentDeclineType = "hard"
)

// InvoiceCollectionBehavior says how an invoice is collected. Shared by subscriptions and invoices.
type InvoiceCollectionBehavior string

// Invoice collection behaviors.
const (
	InvoiceCollectionBehaviorAutoCharge InvoiceCollectionBehavior = "auto_charge"
	InvoiceCollectionBehaviorEmail      InvoiceCollectionBehavior = "email"
	InvoiceCollectionBehaviorManual     InvoiceCollectionBehavior = "manual"
)

// SubscriptionChangeType is the kind of a plan or quantity change.
type SubscriptionChangeType string

// Subscription change types.
const (
	SubscriptionChangeTypeReplaceItem    SubscriptionChangeType = "replace_item"
	SubscriptionChangeTypeAddItem        SubscriptionChangeType = "add_item"
	SubscriptionChangeTypeRemoveItem     SubscriptionChangeType = "remove_item"
	SubscriptionChangeTypeQuantityChange SubscriptionChangeType = "quantity_change"
)

// SubscriptionChangeStatus is the state of a subscription change.
type SubscriptionChangeStatus string

// Subscription change statuses.
const (
	// SubscriptionChangeStatusPendingPayment: not applied yet, waiting for its effective date or for its proration
	// invoice to be paid.
	SubscriptionChangeStatusPendingPayment SubscriptionChangeStatus = "pending_payment"
	SubscriptionChangeStatusApplied        SubscriptionChangeStatus = "applied"
	SubscriptionChangeStatusPaymentFailed  SubscriptionChangeStatus = "payment_failed"
	SubscriptionChangeStatusExpired        SubscriptionChangeStatus = "expired"
	SubscriptionChangeStatusCanceled       SubscriptionChangeStatus = "canceled"
	SubscriptionChangeStatusSuperseded     SubscriptionChangeStatus = "superseded"
)

// SubscriptionChangeTiming says when a plan or quantity change takes effect.
type SubscriptionChangeTiming string

// Subscription change timings.
const (
	// SubscriptionChangeTimingImmediate applies now, with proration for the rest of the current period.
	SubscriptionChangeTimingImmediate SubscriptionChangeTiming = "immediate"
	// SubscriptionChangeTimingPeriodEnd applies at the end of the current period, before it renews.
	SubscriptionChangeTimingPeriodEnd SubscriptionChangeTiming = "period_end"
)

// ProrationBehavior says how a change is prorated.
type ProrationBehavior string

// Proration behaviors.
const (
	ProrationBehaviorNone             ProrationBehavior = "none"
	ProrationBehaviorCreateProrations ProrationBehavior = "create_prorations"
	ProrationBehaviorAlwaysInvoice    ProrationBehavior = "always_invoice"
)

// SubscriptionChangePaymentBehavior says what an immediate change that owes a proration does before its invoice is
// paid.
type SubscriptionChangePaymentBehavior string

// Subscription change payment behaviors.
const (
	// SubscriptionChangePaymentBehaviorPendingIfIncomplete waits for the invoice: applied once paid, ended when the
	// invoice fails or the payment window ends. The default.
	SubscriptionChangePaymentBehaviorPendingIfIncomplete SubscriptionChangePaymentBehavior = "pending_if_incomplete"
	// SubscriptionChangePaymentBehaviorAllowIncomplete applies at once; an unpaid invoice goes through collection
	// and dunning.
	SubscriptionChangePaymentBehaviorAllowIncomplete SubscriptionChangePaymentBehavior = "allow_incomplete"
)

// MaxSubscriptionItemQuantity is the largest quantity of one subscription item.
const MaxSubscriptionItemQuantity = 1_000_000

// SubscriptionItem is one recurring price of a subscription.
type SubscriptionItem struct {
	ID               string                 `json:"id"`
	SubscriptionID   string                 `json:"subscription_id"`
	PriceID          string                 `json:"price_id"`
	Status           SubscriptionItemStatus `json:"status"`
	Quantity         int64                  `json:"quantity"`
	PeriodStart      time.Time              `json:"period_start"`
	PeriodEnd        time.Time              `json:"period_end"`
	ReplacedByItemID *string                `json:"replaced_by_item_id"`
	ReplacedAt       *time.Time             `json:"replaced_at"`
	CanceledAt       *time.Time             `json:"canceled_at"`
	CanceledReason   *string                `json:"canceled_reason"`
	Metadata         Metadata               `json:"metadata"`
	CreatedAt        time.Time              `json:"created_at"`
	UpdatedAt        time.Time              `json:"updated_at"`
}

// SubscriptionDunningState is the payment retry state of a subscription.
type SubscriptionDunningState struct {
	ID              string              `json:"id"`
	SubscriptionID  string              `json:"subscription_id"`
	Status          DunningStatus       `json:"status"`
	AttemptCount    int                 `json:"attempt_count"`
	MaxAttempts     int                 `json:"max_attempts"`
	NextRetryAt     *time.Time          `json:"next_retry_at"`
	LastAttemptAt   *time.Time          `json:"last_attempt_at"`
	LastFailureCode *string             `json:"last_failure_code"`
	LastDeclineType *PaymentDeclineType `json:"last_decline_type"`
	InvoiceID       *string             `json:"invoice_id"`
	LastPaymentID   *string             `json:"last_payment_id"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
}

// Subscription is a recurring billing agreement with a customer.
type Subscription struct {
	ID              string  `json:"id"`
	AccountID       string  `json:"account_id"`
	CustomerID      string  `json:"customer_id"`
	PaymentMethodID *string `json:"payment_method_id"`
	// WalletID is the wallet invoices are paid from first.
	WalletID               *string                    `json:"wallet_id"`
	Currency               Currency                   `json:"currency"`
	Status                 SubscriptionStatus         `json:"status"`
	StartDate              time.Time                  `json:"start_date"`
	EndDate                *time.Time                 `json:"end_date"`
	TrialStartAt           *time.Time                 `json:"trial_start_at"`
	TrialEndAt             *time.Time                 `json:"trial_end_at"`
	BillingCycleAnchor     *time.Time                 `json:"billing_cycle_anchor"`
	CollectionBehavior     *InvoiceCollectionBehavior `json:"collection_behavior"`
	DaysUntilDue           *int                       `json:"days_until_due"`
	TrialWillEndNotifiedAt *time.Time                 `json:"trial_will_end_notified_at"`
	RenewalReminderSentFor *time.Time                 `json:"renewal_reminder_sent_for"`
	CancelAtPeriodEnd      bool                       `json:"cancel_at_period_end"`
	CanceledAt             *time.Time                 `json:"canceled_at"`
	CanceledReason         *string                    `json:"canceled_reason"`
	Metadata               Metadata                   `json:"metadata"`
	CreatedAt              time.Time                  `json:"created_at"`
	UpdatedAt              time.Time                  `json:"updated_at"`
	Items                  []SubscriptionItem         `json:"items"`
	DunningState           *SubscriptionDunningState  `json:"dunning_state"`
}

// SubscriptionChange is an applied, scheduled or canceled plan or quantity change.
type SubscriptionChange struct {
	ID             string                 `json:"id"`
	SubscriptionID string                 `json:"subscription_id"`
	ChangeType     SubscriptionChangeType `json:"change_type"`
	OldItemID      *string                `json:"old_item_id"`
	OldPriceID     *string                `json:"old_price_id"`
	NewPriceID     *string                `json:"new_price_id"`
	OldQuantity    *int64                 `json:"old_quantity"`
	NewQuantity    *int64                 `json:"new_quantity"`
	EffectiveAt    time.Time              `json:"effective_at"`
	// ExpiresAt is when a change waiting for its proration invoice ends unpaid.
	ExpiresAt         *time.Time        `json:"expires_at"`
	ProrationBehavior ProrationBehavior `json:"proration_behavior"`
	// ProrationAmount is in minor units.
	ProrationAmount int64                             `json:"proration_amount"`
	PaymentBehavior SubscriptionChangePaymentBehavior `json:"payment_behavior"`
	Currency        Currency                          `json:"currency"`
	InvoiceID       *string                           `json:"invoice_id"`
	Status          SubscriptionChangeStatus          `json:"status"`
	CanceledAt      *time.Time                        `json:"canceled_at"`
	CanceledReason  *string                           `json:"canceled_reason"`
	SupersededByID  *string                           `json:"superseded_by_id"`
	CreatedAt       time.Time                         `json:"created_at"`
	UpdatedAt       time.Time                         `json:"updated_at"`
}

// SubscriptionChangePreview is what a change would charge or credit now.
type SubscriptionChangePreview struct {
	SubscriptionID    string                 `json:"subscription_id"`
	ChangeType        SubscriptionChangeType `json:"change_type"`
	EffectiveAt       time.Time              `json:"effective_at"`
	ProrationBehavior ProrationBehavior      `json:"proration_behavior"`
	Currency          Currency               `json:"currency"`
	// AmountDueNow is charged right away on a new invoice, in minor units.
	AmountDueNow int64 `json:"amount_due_now"`
	// CreditAmount is added to the customer's credit balance, in minor units.
	CreditAmount int64 `json:"credit_amount"`
}

// SubscriptionItemParams is a recurring price of a new subscription.
type SubscriptionItemParams struct {
	PriceID string `json:"price_id"`
	// Quantity defaults to 1.
	Quantity *int64   `json:"quantity,omitempty"`
	Metadata Metadata `json:"metadata,omitempty"`
}

// SubscriptionCreateParams creates a subscription. The billing API sets no limit on metadata keys.
// billing_cycle_anchor is not offered: the API types it as a date object, which a JSON body cannot carry.
type SubscriptionCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID       *string `json:"-" query:"account_id"`
	CustomerID      string  `json:"customer_id"`
	PaymentMethodID *string `json:"payment_method_id,omitempty"`
	// WalletID is the wallet invoices are paid from first; the payment method pays the rest.
	WalletID *string  `json:"wallet_id,omitempty"`
	Currency Currency `json:"currency"`
	// Items are 1 to 20 recurring items sharing one billing cadence.
	Items    []SubscriptionItemParams `json:"items"`
	Metadata Metadata                 `json:"metadata,omitempty"`
	// TrialPeriodDays is the trial length in days (1 to 730); leave it nil for no trial.
	TrialPeriodDays *int `json:"trial_period_days,omitempty"`
	// CollectionBehavior overrides the account's default for this subscription's invoices.
	CollectionBehavior *InvoiceCollectionBehavior `json:"collection_behavior,omitempty"`
	// DaysUntilDue is 0 to 365.
	DaysUntilDue *int `json:"days_until_due,omitempty"`
}

func (p *SubscriptionCreateParams) validate(v *validation) {
	v.required("customer_id", p.CustomerID)
	checkoutValidateCurrency(v, "currency", p.Currency, true)
	if len(p.Items) < 1 || len(p.Items) > 20 {
		v.add("items", "must contain 1 to 20 items")
	}
	for i, item := range p.Items {
		v.required(indexPath("items", i, "price_id"), item.PriceID)
		if item.Quantity != nil && *item.Quantity < 1 {
			v.add(indexPath("items", i, "quantity"), "must be at least 1")
		}
	}
	if p.PaymentMethodID != nil {
		v.required("payment_method_id", *p.PaymentMethodID)
	}
	paymentsNonEmpty(v, "wallet_id", p.WalletID)
	if p.TrialPeriodDays != nil && (*p.TrialPeriodDays < 1 || *p.TrialPeriodDays > 730) {
		v.add("trial_period_days", "must be between 1 and 730")
	}
	if p.CollectionBehavior != nil {
		subscriptionValidateCollection(v, "collection_behavior", *p.CollectionBehavior)
	}
	if p.DaysUntilDue != nil {
		subscriptionValidateDaysUntilDue(v, *p.DaysUntilDue)
	}
}

// SubscriptionListParams filters the subscription list.
type SubscriptionListParams struct {
	PageParams
	// AccountID defaults to the key's account.
	AccountID  *string             `query:"account_id"`
	CustomerID *string             `query:"customer_id"`
	Status     *SubscriptionStatus `query:"status"`
}

func (p *SubscriptionListParams) validate(v *validation) {
	p.validatePage(v)
	if p.Status != nil {
		subscriptionValidateStatus(v, *p.Status)
	}
}

// SubscriptionUpdateParams changes the payment method, metadata, collection behavior or days until due. The SDK
// sends them as the `subscription` object the API reads.
type SubscriptionUpdateParams struct {
	// PaymentMethodID changed while in dunning schedules an immediate retry with the new method. Null removes it.
	PaymentMethodID Nullable[string] `json:"payment_method_id,omitzero"`
	// WalletID is the wallet invoices are paid from first. Null removes it.
	WalletID           Nullable[string]                    `json:"wallet_id,omitzero"`
	Metadata           Metadata                            `json:"metadata,omitempty"`
	CollectionBehavior Nullable[InvoiceCollectionBehavior] `json:"collection_behavior,omitzero"`
	DaysUntilDue       Nullable[int]                       `json:"days_until_due,omitzero"`
}

func (p *SubscriptionUpdateParams) validate(v *validation) {
	if id, ok := p.PaymentMethodID.Get(); ok {
		v.required("payment_method_id", id)
	}
	if id, ok := p.WalletID.Get(); ok {
		v.required("wallet_id", id)
	}
	if behavior, ok := p.CollectionBehavior.Get(); ok {
		subscriptionValidateCollection(v, "collection_behavior", behavior)
	}
	if days, ok := p.DaysUntilDue.Get(); ok {
		subscriptionValidateDaysUntilDue(v, days)
	}
}

// SubscriptionCancelParams cancels a subscription. The SDK sends them as the `cancel` object the API reads.
type SubscriptionCancelParams struct {
	// CancelAtPeriodEnd flags the subscription and lets the period-end job end it. Default: cancel immediately.
	CancelAtPeriodEnd *bool `json:"cancel_at_period_end,omitempty"`
	// CanceledReason is at most 500 characters.
	CanceledReason *string `json:"canceled_reason,omitempty"`
	// Prorate (immediate cancel only) credits the customer for the unused part of the paid period.
	Prorate *bool `json:"prorate,omitempty"`
}

func (p *SubscriptionCancelParams) validate(v *validation) {
	subscriptionValidateReason(v, p.CanceledReason)
	if p.CancelAtPeriodEnd != nil && *p.CancelAtPeriodEnd && p.Prorate != nil && *p.Prorate {
		v.add("prorate", "is only supported for immediate cancellation")
	}
}

// SubscriptionChangeParams describes a plan, quantity or item change.
type SubscriptionChangeParams struct {
	ChangeType SubscriptionChangeType `json:"change_type"`
	// ItemID is the item being replaced, removed or re-quantified.
	ItemID *string `json:"item_id,omitempty"`
	// PriceID is the new price (add or replace).
	PriceID *string `json:"price_id,omitempty"`
	// Quantity (1 to MaxSubscriptionItemQuantity) defaults to 1 on add and to the current quantity on replace.
	Quantity *int64 `json:"quantity,omitempty"`
	// Timing defaults to immediate.
	Timing *SubscriptionChangeTiming `json:"timing,omitempty"`
	// ProrationBehavior defaults to the account's billing settings. Ignored for period-end changes and during a
	// trial.
	ProrationBehavior *ProrationBehavior `json:"proration_behavior,omitempty"`
	// PaymentBehavior defaults to pending_if_incomplete: an immediate change that owes money waits for its invoice
	// to be paid.
	PaymentBehavior *SubscriptionChangePaymentBehavior `json:"payment_behavior,omitempty"`
}

func (p *SubscriptionChangeParams) validate(v *validation) {
	v.required("change_type", string(p.ChangeType))
	v.oneOf("change_type", string(p.ChangeType),
		string(SubscriptionChangeTypeReplaceItem), string(SubscriptionChangeTypeAddItem),
		string(SubscriptionChangeTypeRemoveItem), string(SubscriptionChangeTypeQuantityChange))
	if p.ItemID != nil {
		v.required("item_id", *p.ItemID)
	}
	if p.PriceID != nil {
		v.required("price_id", *p.PriceID)
	}
	if p.Quantity != nil && (*p.Quantity < 1 || *p.Quantity > MaxSubscriptionItemQuantity) {
		v.add("quantity", "must be between 1 and 1000000")
	}
	if p.Timing != nil {
		v.oneOf("timing", string(*p.Timing), string(SubscriptionChangeTimingImmediate), string(SubscriptionChangeTimingPeriodEnd))
	}
	if p.ProrationBehavior != nil {
		subscriptionValidateProration(v, "proration_behavior", *p.ProrationBehavior)
	}
	if p.PaymentBehavior != nil {
		v.oneOf("payment_behavior", string(*p.PaymentBehavior),
			string(SubscriptionChangePaymentBehaviorPendingIfIncomplete), string(SubscriptionChangePaymentBehaviorAllowIncomplete))
	}
}

// SubscriptionChangeCancelParams cancels a pending change.
type SubscriptionChangeCancelParams struct {
	// CanceledReason is at most 500 characters.
	CanceledReason *string `json:"canceled_reason,omitempty"`
}

func (p *SubscriptionChangeCancelParams) validate(v *validation) {
	subscriptionValidateReason(v, p.CanceledReason)
}

// SubscriptionsService manages subscriptions.
type SubscriptionsService struct {
	b *backend
	// Changes manages the plan, quantity and item changes of one subscription.
	Changes *SubscriptionChangesService
}

func newSubscriptionsService(b *backend) *SubscriptionsService {
	return &SubscriptionsService{b: b, Changes: &SubscriptionChangesService{b: b}}
}

// Create creates a subscription.
func (s *SubscriptionsService) Create(ctx context.Context, params *SubscriptionCreateParams, opts ...RequestOption) (*Subscription, error) {
	if params == nil {
		params = &SubscriptionCreateParams{}
	}
	return call[Subscription](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "subscriptions"},
		query: params, body: params, params: params, label: "subscriptions.create params",
	}, opts)
}

// Get returns a subscription. The subscription id identifies the account.
func (s *SubscriptionsService) Get(ctx context.Context, subscriptionID string, opts ...RequestOption) (*Subscription, error) {
	return call[Subscription](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "subscriptions", subscriptionID}}, opts)
}

// List returns one page of subscriptions.
func (s *SubscriptionsService) List(ctx context.Context, params *SubscriptionListParams, opts ...RequestOption) (*Page[Subscription], error) {
	return callPage[Subscription](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "subscriptions"},
		query: params, params: params, label: "subscriptions.list params",
	}, opts)
}

// ListAutoPaging iterates over every subscription from the page params selects, fetching pages as needed.
func (s *SubscriptionsService) ListAutoPaging(ctx context.Context, params *SubscriptionListParams, opts ...RequestOption) iter.Seq2[Subscription, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Subscription], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Update changes the payment method, metadata, collection behavior or days until due.
func (s *SubscriptionsService) Update(ctx context.Context, subscriptionID string, params *SubscriptionUpdateParams, opts ...RequestOption) (*Subscription, error) {
	if params == nil {
		params = &SubscriptionUpdateParams{}
	}
	return call[Subscription](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "subscriptions", subscriptionID},
		body: struct {
			Subscription *SubscriptionUpdateParams `json:"subscription"`
		}{params},
		params: params, label: "subscriptions.update params",
	}, opts)
}

// Cancel cancels immediately (the default) or at the end of the current period. Automatic collection stops; open
// invoices stay open and payable until they are paid or voided with [InvoicesService.Void]. An immediate cancel
// also bills a closing invoice for the final partial period and, with Prorate, credits the unused part of the paid
// period when no invoice was open. Prorate with CancelAtPeriodEnd is rejected.
func (s *SubscriptionsService) Cancel(ctx context.Context, subscriptionID string, params *SubscriptionCancelParams, opts ...RequestOption) (*Subscription, error) {
	if params == nil {
		params = &SubscriptionCancelParams{}
	}
	return call[Subscription](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "subscriptions", subscriptionID, "cancel"},
		body: struct {
			Cancel *SubscriptionCancelParams `json:"cancel"`
		}{params},
		params: params, label: "subscriptions.cancel params",
	}, opts)
}

// Resume clears CancelAtPeriodEnd on a subscription scheduled to cancel.
func (s *SubscriptionsService) Resume(ctx context.Context, subscriptionID string, opts ...RequestOption) (*Subscription, error) {
	return call[Subscription](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "subscriptions", subscriptionID, "resume"},
	}, opts)
}

// SubscriptionChangesService manages the plan, quantity and item changes of one subscription. The subscription id
// identifies the account.
type SubscriptionChangesService struct {
	b *backend
}

// List returns the applied, scheduled and canceled changes. The reply is a plain list, not a page.
func (s *SubscriptionChangesService) List(ctx context.Context, subscriptionID string, opts ...RequestOption) ([]SubscriptionChange, error) {
	return callList[SubscriptionChange](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "subscriptions", subscriptionID, "changes"},
	}, opts)
}

// Schedule upgrades, downgrades, changes a quantity, or adds or removes an item. An immediate change is prorated
// right away. When it owes an amount it is invoiced first: with pending_if_incomplete (the default) it stays
// pending_payment until that invoice is paid and ends expired or payment_failed when it is not; with
// allow_incomplete it applies at once. Other immediate changes apply right away; a period_end change applies before
// the next renewal.
func (s *SubscriptionChangesService) Schedule(ctx context.Context, subscriptionID string, params *SubscriptionChangeParams, opts ...RequestOption) (*SubscriptionChange, error) {
	if params == nil {
		params = &SubscriptionChangeParams{}
	}
	return call[SubscriptionChange](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "subscriptions", subscriptionID, "changes"},
		body: params, params: params, label: "subscriptions.changes.schedule params",
	}, opts)
}

// Preview shows what a change would charge or credit now, without applying it.
func (s *SubscriptionChangesService) Preview(ctx context.Context, subscriptionID string, params *SubscriptionChangeParams, opts ...RequestOption) (*SubscriptionChangePreview, error) {
	if params == nil {
		params = &SubscriptionChangeParams{}
	}
	return call[SubscriptionChangePreview](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "subscriptions", subscriptionID, "changes", "preview"},
		body: params, params: params, label: "subscriptions.changes.preview params",
	}, opts)
}

// Cancel cancels a pending change: one scheduled for the end of the period, or an immediate one waiting in
// pending_payment for its proration invoice. That invoice is voided, or credited back to the customer when it was
// paid meanwhile. When the invoice is already paid the change is applied instead and the call answers 409. A change
// that is already canceled is returned as is; other statuses answer 409.
func (s *SubscriptionChangesService) Cancel(ctx context.Context, subscriptionID, changeID string, params *SubscriptionChangeCancelParams, opts ...RequestOption) (*SubscriptionChange, error) {
	if params == nil {
		params = &SubscriptionChangeCancelParams{}
	}
	return call[SubscriptionChange](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "subscriptions", subscriptionID, "changes", changeID, "cancel"},
		body: params, params: params, label: "subscriptions.changes.cancel params",
	}, opts)
}

func subscriptionValidateStatus(v *validation, status SubscriptionStatus) {
	v.oneOf("status", string(status),
		string(SubscriptionStatusActive), string(SubscriptionStatusTrialing), string(SubscriptionStatusPending),
		string(SubscriptionStatusPastDue), string(SubscriptionStatusUnpaid), string(SubscriptionStatusCanceled),
		string(SubscriptionStatusIncomplete), string(SubscriptionStatusExpired))
}

func subscriptionValidateCollection(v *validation, path string, behavior InvoiceCollectionBehavior) {
	v.oneOf(path, string(behavior),
		string(InvoiceCollectionBehaviorAutoCharge), string(InvoiceCollectionBehaviorEmail), string(InvoiceCollectionBehaviorManual))
}

func subscriptionValidateProration(v *validation, path string, behavior ProrationBehavior) {
	v.oneOf(path, string(behavior),
		string(ProrationBehaviorNone), string(ProrationBehaviorCreateProrations), string(ProrationBehaviorAlwaysInvoice))
}

func subscriptionValidateDaysUntilDue(v *validation, days int) {
	if days < 0 || days > 365 {
		v.add("days_until_due", "must be between 0 and 365")
	}
}

func subscriptionValidateReason(v *validation, reason *string) {
	if reason != nil && utf8.RuneCountInString(*reason) > 500 {
		v.add("canceled_reason", "must be at most 500 characters")
	}
}
