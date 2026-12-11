package hsrcpay

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
)

// BillingCollectionBehavior says how invoices are collected unless a subscription or invoice overrides it.
type BillingCollectionBehavior string

// Billing collection behaviors.
const (
	BillingCollectionBehaviorAutoCharge BillingCollectionBehavior = "auto_charge"
	BillingCollectionBehaviorEmail      BillingCollectionBehavior = "email"
	BillingCollectionBehaviorManual     BillingCollectionBehavior = "manual"
)

// BillingDunningEndAction is what happens when the payment retries are used up.
type BillingDunningEndAction string

// Dunning end actions.
const (
	// BillingDunningEndActionCancel cancels the subscription and marks the open invoice uncollectible.
	BillingDunningEndActionCancel BillingDunningEndAction = "cancel"
	// BillingDunningEndActionMarkUnpaid keeps the subscription but suspends it: no new invoices until the open one
	// is paid.
	BillingDunningEndActionMarkUnpaid BillingDunningEndAction = "mark_unpaid"
	// BillingDunningEndActionKeepPastDue stops retrying and leaves the subscription past_due.
	BillingDunningEndActionKeepPastDue BillingDunningEndAction = "keep_past_due"
)

// BillingTrialEndAction is what happens when a trial ends without a saved payment method.
type BillingTrialEndAction string

// Trial end actions.
const (
	BillingTrialEndActionCancel        BillingTrialEndAction = "cancel"
	BillingTrialEndActionCreateInvoice BillingTrialEndAction = "create_invoice"
)

// BillingProrationBehavior is the default proration of plan and quantity changes.
type BillingProrationBehavior string

// Billing proration behaviors.
const (
	BillingProrationBehaviorNone             BillingProrationBehavior = "none"
	BillingProrationBehaviorCreateProrations BillingProrationBehavior = "create_prorations"
	BillingProrationBehaviorAlwaysInvoice    BillingProrationBehavior = "always_invoice"
)

// BillingCollectionSettings say how invoices are collected.
type BillingCollectionSettings struct {
	DefaultBehavior BillingCollectionBehavior `json:"default_behavior"`
	// DaysUntilDue is the due date of invoices sent for payment, in days after finalization.
	DaysUntilDue int `json:"days_until_due"`
}

// BillingDunningSettings say how failed payments are retried.
type BillingDunningSettings struct {
	// RetryScheduleDays are the days to wait before each retry; the length is the retry count.
	RetryScheduleDays []int                   `json:"retry_schedule_days"`
	EndAction         BillingDunningEndAction `json:"end_action"`
	// RetryHardDeclines retries lost, stolen or closed cards with the same card.
	RetryHardDeclines bool `json:"retry_hard_declines"`
	// ContinueRenewalsWhilePastDue keeps generating renewal invoices while a subscription is past due.
	ContinueRenewalsWhilePastDue bool `json:"continue_renewals_while_past_due"`
}

// BillingTrialSettings say what happens around the end of a trial.
type BillingTrialSettings struct {
	EndWithoutPaymentMethod BillingTrialEndAction `json:"end_without_payment_method"`
	// ReminderDaysBefore is how many days before the trial end the customer is notified; 0 disables it.
	ReminderDaysBefore int `json:"reminder_days_before"`
}

// BillingRenewalSettings say when renewal reminders are sent.
type BillingRenewalSettings struct {
	// ReminderDaysBefore is how many days before a renewal the customer is notified; 0 disables it. Only for
	// periods of three months or more.
	ReminderDaysBefore int `json:"reminder_days_before"`
}

// BillingProrationSettings hold the default proration.
type BillingProrationSettings struct {
	DefaultBehavior BillingProrationBehavior `json:"default_behavior"`
}

// BillingInvoiceSettings say how invoices are numbered.
type BillingInvoiceSettings struct {
	// NumberPrefix prefixes sequential invoice numbers, for example INV gives INV-000042.
	NumberPrefix string `json:"number_prefix"`
}

// BillingCustomerEmailSettings switch the billing emails sent to the merchant's customers.
type BillingCustomerEmailSettings struct {
	// Enabled is the master switch for all billing emails.
	Enabled              bool `json:"enabled"`
	InvoiceSent          bool `json:"invoice_sent"`
	PaymentFailed        bool `json:"payment_failed"`
	Receipt              bool `json:"receipt"`
	TrialEnding          bool `json:"trial_ending"`
	UpcomingRenewal      bool `json:"upcoming_renewal"`
	SubscriptionCanceled bool `json:"subscription_canceled"`
}

// BillingSettings is the billing behavior of an account.
type BillingSettings struct {
	Collection     BillingCollectionSettings    `json:"collection"`
	Dunning        BillingDunningSettings       `json:"dunning"`
	Trial          BillingTrialSettings         `json:"trial"`
	Renewal        BillingRenewalSettings       `json:"renewal"`
	Proration      BillingProrationSettings     `json:"proration"`
	Invoice        BillingInvoiceSettings       `json:"invoice"`
	CustomerEmails BillingCustomerEmailSettings `json:"customer_emails"`
}

// BillingSettingsRetrieveParams selects the account whose settings are read.
type BillingSettingsRetrieveParams struct {
	// AccountID defaults to the key's account.
	AccountID *string `query:"account_id"`
}

// BillingCollectionSettingsParams change the collection section.
type BillingCollectionSettingsParams struct {
	DefaultBehavior *BillingCollectionBehavior `json:"default_behavior,omitempty"`
	// DaysUntilDue is 0 to 365.
	DaysUntilDue *int `json:"days_until_due,omitempty"`
}

// BillingDunningSettingsParams change the dunning section.
type BillingDunningSettingsParams struct {
	// RetryScheduleDays holds at most 8 values of 1 to 60 days. An empty, non-nil slice turns retries off.
	RetryScheduleDays            []int                    `json:"retry_schedule_days,omitzero"`
	EndAction                    *BillingDunningEndAction `json:"end_action,omitempty"`
	RetryHardDeclines            *bool                    `json:"retry_hard_declines,omitempty"`
	ContinueRenewalsWhilePastDue *bool                    `json:"continue_renewals_while_past_due,omitempty"`
}

// BillingTrialSettingsParams change the trial section.
type BillingTrialSettingsParams struct {
	EndWithoutPaymentMethod *BillingTrialEndAction `json:"end_without_payment_method,omitempty"`
	// ReminderDaysBefore is 0 to 30.
	ReminderDaysBefore *int `json:"reminder_days_before,omitempty"`
}

// BillingRenewalSettingsParams change the renewal section.
type BillingRenewalSettingsParams struct {
	// ReminderDaysBefore is 0 to 60.
	ReminderDaysBefore *int `json:"reminder_days_before,omitempty"`
}

// BillingProrationSettingsParams change the proration section.
type BillingProrationSettingsParams struct {
	DefaultBehavior *BillingProrationBehavior `json:"default_behavior,omitempty"`
}

// BillingInvoiceSettingsParams change the invoice section.
type BillingInvoiceSettingsParams struct {
	// NumberPrefix is 1 to 12 characters of A-Z, 0-9 and "-", not starting with "-".
	NumberPrefix *string `json:"number_prefix,omitempty"`
}

// BillingCustomerEmailSettingsParams change the customer email section.
type BillingCustomerEmailSettingsParams struct {
	Enabled              *bool `json:"enabled,omitempty"`
	InvoiceSent          *bool `json:"invoice_sent,omitempty"`
	PaymentFailed        *bool `json:"payment_failed,omitempty"`
	Receipt              *bool `json:"receipt,omitempty"`
	TrialEnding          *bool `json:"trial_ending,omitempty"`
	UpcomingRenewal      *bool `json:"upcoming_renewal,omitempty"`
	SubscriptionCanceled *bool `json:"subscription_canceled,omitempty"`
}

// BillingSettingsUpdateParams is a partial update: omitted sections keep their current values. Inside a section
// you send, give every field you want to keep: the API currently resets the fields left out of a sent section to
// their defaults.
type BillingSettingsUpdateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID      *string                             `json:"-" query:"account_id"`
	Collection     *BillingCollectionSettingsParams    `json:"collection,omitempty"`
	Dunning        *BillingDunningSettingsParams       `json:"dunning,omitempty"`
	Trial          *BillingTrialSettingsParams         `json:"trial,omitempty"`
	Renewal        *BillingRenewalSettingsParams       `json:"renewal,omitempty"`
	Proration      *BillingProrationSettingsParams     `json:"proration,omitempty"`
	Invoice        *BillingInvoiceSettingsParams       `json:"invoice,omitempty"`
	CustomerEmails *BillingCustomerEmailSettingsParams `json:"customer_emails,omitempty"`
}

var billingNumberPrefixPattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{0,11}$`)

// billingMaxDunningRetries is the most entries of a retry schedule.
const billingMaxDunningRetries = 8

func (p *BillingSettingsUpdateParams) validate(v *validation) {
	if c := p.Collection; c != nil {
		if c.DefaultBehavior != nil {
			v.oneOf("collection.default_behavior", string(*c.DefaultBehavior),
				string(BillingCollectionBehaviorAutoCharge), string(BillingCollectionBehaviorEmail), string(BillingCollectionBehaviorManual))
		}
		billingValidateRange(v, "collection.days_until_due", c.DaysUntilDue, 0, 365)
	}
	if d := p.Dunning; d != nil {
		if len(d.RetryScheduleDays) > billingMaxDunningRetries {
			v.add("dunning.retry_schedule_days", "must hold at most 8 entries")
		}
		for i, days := range d.RetryScheduleDays {
			billingValidateRange(v, indexPath("dunning.retry_schedule_days", i, ""), &days, 1, 60)
		}
		if d.EndAction != nil {
			v.oneOf("dunning.end_action", string(*d.EndAction),
				string(BillingDunningEndActionCancel), string(BillingDunningEndActionMarkUnpaid), string(BillingDunningEndActionKeepPastDue))
		}
	}
	if t := p.Trial; t != nil {
		if t.EndWithoutPaymentMethod != nil {
			v.oneOf("trial.end_without_payment_method", string(*t.EndWithoutPaymentMethod),
				string(BillingTrialEndActionCancel), string(BillingTrialEndActionCreateInvoice))
		}
		billingValidateRange(v, "trial.reminder_days_before", t.ReminderDaysBefore, 0, 30)
	}
	if r := p.Renewal; r != nil {
		billingValidateRange(v, "renewal.reminder_days_before", r.ReminderDaysBefore, 0, 60)
	}
	if pr := p.Proration; pr != nil && pr.DefaultBehavior != nil {
		v.oneOf("proration.default_behavior", string(*pr.DefaultBehavior),
			string(BillingProrationBehaviorNone), string(BillingProrationBehaviorCreateProrations), string(BillingProrationBehaviorAlwaysInvoice))
	}
	if inv := p.Invoice; inv != nil && inv.NumberPrefix != nil && !billingNumberPrefixPattern.MatchString(*inv.NumberPrefix) {
		v.add("invoice.number_prefix", "must be 1 to 12 characters of A-Z, 0-9 and -, not starting with -")
	}
}

// BillingSettingsService reads and changes the billing behavior of an account: collection, dunning, trials,
// reminders, invoice numbering and customer emails.
type BillingSettingsService struct {
	b *backend
}

func newBillingSettingsService(b *backend) *BillingSettingsService {
	return &BillingSettingsService{b: b}
}

// Get returns the billing settings. params may be nil.
func (s *BillingSettingsService) Get(ctx context.Context, params *BillingSettingsRetrieveParams, opts ...RequestOption) (*BillingSettings, error) {
	return call[BillingSettings](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "billing", "settings"},
		query: params, label: "billingSettings.retrieve params",
	}, opts)
}

// Update changes the billing settings and returns them in full. Omitted sections are kept, but the API resets the
// fields left out of a sent section to their defaults, so send each changed section in full.
func (s *BillingSettingsService) Update(ctx context.Context, params *BillingSettingsUpdateParams, opts ...RequestOption) (*BillingSettings, error) {
	if params == nil {
		params = &BillingSettingsUpdateParams{}
	}
	return call[BillingSettings](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "billing", "settings"},
		query: params, body: params, params: params, label: "billingSettings.update params",
	}, opts)
}

func billingValidateRange(v *validation, path string, value *int, minimum, maximum int) {
	if value != nil && (*value < minimum || *value > maximum) {
		v.add(path, "must be between "+strconv.Itoa(minimum)+" and "+strconv.Itoa(maximum))
	}
}
