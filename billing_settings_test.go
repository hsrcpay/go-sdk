package hsrcpay

import "testing"

// billingSettingsFixture is the backend default (BillingSettingsSchema.parse({})).
const billingSettingsFixture = `{
  "collection": {"default_behavior": "auto_charge", "days_until_due": 7},
  "dunning": {"retry_schedule_days": [3, 5, 7], "end_action": "cancel", "retry_hard_declines": false,
    "continue_renewals_while_past_due": false},
  "trial": {"end_without_payment_method": "create_invoice", "reminder_days_before": 3},
  "renewal": {"reminder_days_before": 7},
  "proration": {"default_behavior": "create_prorations"},
  "invoice": {"number_prefix": "INV"},
  "customer_emails": {"enabled": true, "invoice_sent": true, "payment_failed": true, "receipt": true,
    "trial_ending": true, "upcoming_renewal": true, "subscription_canceled": true}
}`

func TestBillingSettingsGet(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, billingSettingsFixture)))
	client, _ := newTestClient(t, m)

	settings, err := client.BillingSettings.Get(ctx(), nil)
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/billing/settings", map[string]string{})
	if settings.Collection.DefaultBehavior != BillingCollectionBehaviorAutoCharge || len(settings.Dunning.RetryScheduleDays) != 3 ||
		settings.Trial.EndWithoutPaymentMethod != BillingTrialEndActionCreateInvoice || settings.Invoice.NumberPrefix != "INV" ||
		!settings.CustomerEmails.SubscriptionCanceled || settings.Renewal.ReminderDaysBefore != 7 {
		t.Fatalf("settings %+v", settings)
	}

	if _, err := client.BillingSettings.Get(ctx(), &BillingSettingsRetrieveParams{AccountID: String("acc_1")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/billing/settings", map[string]string{"account_id": "acc_1"})
}

func TestBillingSettingsUpdate(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, billingSettingsFixture)))
	client, _ := newTestClient(t, m)
	if _, err := client.BillingSettings.Update(ctx(), &BillingSettingsUpdateParams{
		AccountID: String("acc_1"),
		Dunning: &BillingDunningSettingsParams{
			RetryScheduleDays: []int{}, EndAction: Ptr(BillingDunningEndActionMarkUnpaid), RetryHardDeclines: Bool(false),
		},
		Invoice: &BillingInvoiceSettingsParams{NumberPrefix: String("ACME-2026")},
	}); err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "PATCH", "/v1/billing/settings", map[string]string{"account_id": "acc_1"})
	want := `{"dunning":{"retry_schedule_days":[],"end_action":"mark_unpaid","retry_hard_declines":false},"invoice":{"number_prefix":"ACME-2026"}}`
	if string(call.Body) != want {
		t.Fatalf("body %s", call.Body)
	}

	_, err := client.BillingSettings.Update(ctx(), &BillingSettingsUpdateParams{
		Collection:     &BillingCollectionSettingsParams{DefaultBehavior: Ptr(BillingCollectionBehavior("cash")), DaysUntilDue: Int(400)},
		Dunning:        &BillingDunningSettingsParams{RetryScheduleDays: []int{1, 2, 3, 4, 5, 6, 7, 61, 9}, EndAction: Ptr(BillingDunningEndAction("stop"))},
		Trial:          &BillingTrialSettingsParams{ReminderDaysBefore: Int(31), EndWithoutPaymentMethod: Ptr(BillingTrialEndAction("x"))},
		Renewal:        &BillingRenewalSettingsParams{ReminderDaysBefore: Int(-1)},
		Proration:      &BillingProrationSettingsParams{DefaultBehavior: Ptr(BillingProrationBehavior("half"))},
		Invoice:        &BillingInvoiceSettingsParams{NumberPrefix: String("-inv")},
		CustomerEmails: &BillingCustomerEmailSettingsParams{Enabled: Bool(false)},
	})
	paths := checkoutIssuePaths(t, err)
	for _, p := range []string{
		"collection.default_behavior", "collection.days_until_due", "dunning.retry_schedule_days",
		"dunning.retry_schedule_days.7", "dunning.end_action", "trial.reminder_days_before",
		"trial.end_without_payment_method", "renewal.reminder_days_before", "proration.default_behavior", "invoice.number_prefix",
	} {
		if !paths[p] {
			t.Errorf("missing issue for %s in %v", p, paths)
		}
	}
	if len(m.Calls()) != 1 {
		t.Fatal("invalid params are not sent")
	}
}
