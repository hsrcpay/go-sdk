package hsrcpay

import (
	"testing"
	"time"
)

const subscriptionFixture = `{
  "id": "sub_1", "account_id": "acc_1", "customer_id": "cus_1", "payment_method_id": null, "currency": "TRY",
  "status": "past_due", "start_date": "2026-01-01T00:00:00.000Z", "end_date": null, "trial_start_at": null,
  "trial_end_at": null, "billing_cycle_anchor": "2026-01-01T00:00:00.000Z", "collection_behavior": "email",
  "days_until_due": 7, "trial_will_end_notified_at": null, "renewal_reminder_sent_for": null,
  "cancel_at_period_end": false, "canceled_at": null, "canceled_reason": null, "metadata": {},
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z",
  "items": [{"id": "si_1", "subscription_id": "sub_1", "price_id": "price_1", "status": "active", "quantity": 1,
    "period_start": "2026-01-01T00:00:00.000Z", "period_end": "2026-02-01T00:00:00.000Z", "replaced_by_item_id": null,
    "replaced_at": null, "canceled_at": null, "canceled_reason": null, "metadata": {},
    "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}],
  "dunning_state": {"id": "dun_1", "subscription_id": "sub_1", "status": "active", "attempt_count": 1, "max_attempts": 4,
    "next_retry_at": "2026-01-03T00:00:00.000Z", "last_attempt_at": "2026-01-01T00:00:00.000Z",
    "last_failure_code": "insufficient_funds", "last_decline_type": "soft", "invoice_id": "inv_1",
    "last_payment_id": "pay_1", "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}
}`

const subscriptionChangeFixture = `{
  "id": "sc_1", "subscription_id": "sub_1", "change_type": "replace_item", "old_item_id": "si_1",
  "old_price_id": "price_1", "new_price_id": "price_2", "old_quantity": 1, "new_quantity": 1,
  "effective_at": "2026-01-01T00:00:00.000Z", "expires_at": null, "proration_behavior": "create_prorations",
  "proration_amount": 500, "payment_behavior": "pending_if_incomplete", "currency": "TRY", "invoice_id": null,
  "status": "applied", "canceled_at": null, "canceled_reason": null, "superseded_by_id": null,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const subscriptionChangePreviewFixture = `{
  "subscription_id": "sub_1", "change_type": "replace_item", "effective_at": "2026-01-01T00:00:00.000Z",
  "proration_behavior": "create_prorations", "currency": "TRY", "amount_due_now": 500, "credit_amount": 0
}`

func TestSubscriptionsCreate(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, subscriptionFixture)))
	client, _ := newTestClient(t, m)
	sub, err := client.Subscriptions.Create(ctx(), &SubscriptionCreateParams{
		AccountID:          String("acc_1"),
		CustomerID:         "cus_1",
		Currency:           CurrencyTRY,
		Items:              []SubscriptionItemParams{{PriceID: "price_1", Quantity: Int64(3)}},
		TrialPeriodDays:    Int(14),
		CollectionBehavior: Ptr(InvoiceCollectionBehaviorEmail),
		DaysUntilDue:       Int(0),
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/subscriptions", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if _, leaked := body["account_id"]; leaked {
		t.Fatal("account_id belongs in the query")
	}
	if body["customer_id"] != "cus_1" || body["trial_period_days"] != float64(14) || body["days_until_due"] != float64(0) ||
		body["collection_behavior"] != "email" {
		t.Fatalf("body %v", body)
	}
	if _, sent := body["payment_method_id"]; sent {
		t.Fatal("unset optional fields are left out")
	}
	if sub.Status != SubscriptionStatusPastDue || *sub.DaysUntilDue != 7 || *sub.CollectionBehavior != InvoiceCollectionBehaviorEmail {
		t.Fatalf("decoded %+v", sub)
	}
	if sub.Items[0].PeriodEnd.Month() != time.February || sub.DunningState.Status != DunningStatusActive ||
		*sub.DunningState.LastDeclineType != PaymentDeclineTypeSoft || sub.BillingCycleAnchor == nil {
		t.Fatalf("items/dunning %+v %+v", sub.Items, sub.DunningState)
	}
}

func TestSubscriptionsCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Subscriptions.Create(ctx(), &SubscriptionCreateParams{
		Currency: CurrencyUSD, TrialPeriodDays: Int(731), DaysUntilDue: Int(366), CollectionBehavior: Ptr(InvoiceCollectionBehavior("fax")),
	})
	paths := checkoutIssuePaths(t, err)
	for _, p := range []string{"customer_id", "items", "trial_period_days", "days_until_due", "collection_behavior"} {
		if !paths[p] {
			t.Errorf("missing issue for %s in %v", p, paths)
		}
	}
	items := make([]SubscriptionItemParams, 21)
	_, err = client.Subscriptions.Create(ctx(), &SubscriptionCreateParams{CustomerID: "cus_1", Currency: CurrencyUSD, Items: items})
	if paths := checkoutIssuePaths(t, err); !paths["items"] || !paths["items.0.price_id"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestSubscriptionsReadUpdateCancelResume(t *testing.T) {
	sub := mustJSON(t, subscriptionFixture)
	m := newMockServer(t, okReply(sub), pageReply([]any{sub}, nil), okReply(sub))
	client, _ := newTestClient(t, m)

	if _, err := client.Subscriptions.Get(ctx(), "sub_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/subscriptions/sub_1", map[string]string{})

	if _, err := client.Subscriptions.List(ctx(), &SubscriptionListParams{CustomerID: String("cus_1"), Status: Ptr(SubscriptionStatusActive)}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/subscriptions", map[string]string{"customer_id": "cus_1", "status": "active"})

	if _, err := client.Subscriptions.Update(ctx(), "sub_1", &SubscriptionUpdateParams{
		PaymentMethodID: Null[string](), DaysUntilDue: Value(10),
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/subscriptions/sub_1", nil)
	if string(m.Last().Body) != `{"subscription":{"payment_method_id":null,"days_until_due":10}}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	if _, err := client.Subscriptions.Cancel(ctx(), "sub_1", &SubscriptionCancelParams{Prorate: Bool(true), CanceledReason: String("too expensive")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/subscriptions/sub_1/cancel", map[string]string{})
	if string(m.Last().Body) != `{"cancel":{"canceled_reason":"too expensive","prorate":true}}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	if _, err := client.Subscriptions.Cancel(ctx(), "sub_1", nil); err != nil {
		t.Fatal(err)
	}
	if string(m.Last().Body) != `{"cancel":{}}` {
		t.Fatalf("the cancel object is always sent, got %s", m.Last().Body)
	}

	if _, err := client.Subscriptions.Resume(ctx(), "sub_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/subscriptions/sub_1/resume", map[string]string{})
	if m.Last().Body != nil {
		t.Fatal("resume sends no body")
	}

	calls := len(m.Calls())
	_, err := client.Subscriptions.Cancel(ctx(), "sub_1", &SubscriptionCancelParams{CancelAtPeriodEnd: Bool(true), Prorate: Bool(true)})
	if paths := checkoutIssuePaths(t, err); !paths["prorate"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.Subscriptions.Update(ctx(), "sub_1", &SubscriptionUpdateParams{DaysUntilDue: Value(-1)})
	if paths := checkoutIssuePaths(t, err); !paths["days_until_due"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.Subscriptions.List(ctx(), &SubscriptionListParams{Status: Ptr(SubscriptionStatus("gone"))})
	if paths := checkoutIssuePaths(t, err); !paths["status"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != calls {
		t.Fatal("invalid params are not sent")
	}
}

func TestSubscriptionsListAutoPaging(t *testing.T) {
	first := mustJSON(t, subscriptionFixture)
	second := mustJSON(t, subscriptionFixture)
	second["id"] = "sub_2"
	m := newMockServer(t,
		pageReply([]any{first}, map[string]int{"page": 1, "pages": 2, "total": 2, "limit": 1}),
		pageReply([]any{second}, map[string]int{"page": 2, "pages": 2, "total": 2, "limit": 1}),
	)
	client, _ := newTestClient(t, m)
	var ids []string
	for sub, err := range client.Subscriptions.ListAutoPaging(ctx(), &SubscriptionListParams{Status: Ptr(SubscriptionStatusActive)}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sub.ID)
	}
	if len(ids) != 2 || m.Calls()[1].Query["status"] != "active" || m.Calls()[1].Query["page"] != "2" {
		t.Fatalf("ids %v, calls %v", ids, m.Calls())
	}
}

func TestSubscriptionChanges(t *testing.T) {
	change := mustJSON(t, subscriptionChangeFixture)
	m := newMockServer(t,
		okReply([]any{change}),
		okReply(change),
		okReply(mustJSON(t, subscriptionChangePreviewFixture)),
		okReply(change),
	)
	client, _ := newTestClient(t, m)

	changes, err := client.Subscriptions.Changes.List(ctx(), "sub_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/subscriptions/sub_1/changes", map[string]string{})
	if len(changes) != 1 || changes[0].ProrationAmount != 500 || changes[0].PaymentBehavior != SubscriptionChangePaymentBehaviorPendingIfIncomplete {
		t.Fatalf("changes %+v", changes)
	}

	params := &SubscriptionChangeParams{
		ChangeType: SubscriptionChangeTypeReplaceItem, ItemID: String("si_1"), PriceID: String("price_2"),
		Timing: Ptr(SubscriptionChangeTimingImmediate), PaymentBehavior: Ptr(SubscriptionChangePaymentBehaviorAllowIncomplete),
	}
	if _, err := client.Subscriptions.Changes.Schedule(ctx(), "sub_1", params); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/subscriptions/sub_1/changes", map[string]string{})
	body := m.Last().JSON(t)
	if len(body) != 5 || body["change_type"] != "replace_item" || body["payment_behavior"] != "allow_incomplete" {
		t.Fatalf("body %v", body)
	}

	preview, err := client.Subscriptions.Changes.Preview(ctx(), "sub_1", params)
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/subscriptions/sub_1/changes/preview", map[string]string{})
	if preview.AmountDueNow != 500 || preview.CreditAmount != 0 || preview.ProrationBehavior != ProrationBehaviorCreateProrations {
		t.Fatalf("preview %+v", preview)
	}

	if _, err := client.Subscriptions.Changes.Cancel(ctx(), "sub_1", "sc_1", nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/subscriptions/sub_1/changes/sc_1/cancel", map[string]string{})
	if string(m.Last().Body) != "{}" {
		t.Fatalf("body %s", m.Last().Body)
	}

	calls := len(m.Calls())
	_, err = client.Subscriptions.Changes.Schedule(ctx(), "sub_1", &SubscriptionChangeParams{
		ChangeType: "swap", Quantity: Int64(MaxSubscriptionItemQuantity + 1), Timing: Ptr(SubscriptionChangeTiming("later")),
		ProrationBehavior: Ptr(ProrationBehavior("some")),
	})
	paths := checkoutIssuePaths(t, err)
	for _, p := range []string{"change_type", "quantity", "timing", "proration_behavior"} {
		if !paths[p] {
			t.Errorf("missing issue for %s in %v", p, paths)
		}
	}
	long := make([]byte, 501)
	for i := range long {
		long[i] = 'a'
	}
	_, err = client.Subscriptions.Changes.Cancel(ctx(), "sub_1", "sc_1", &SubscriptionChangeCancelParams{CanceledReason: String(string(long))})
	if paths := checkoutIssuePaths(t, err); !paths["canceled_reason"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != calls {
		t.Fatal("invalid params are not sent")
	}
}
