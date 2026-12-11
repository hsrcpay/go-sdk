package hsrcpay

import (
	"testing"
	"time"
)

const paymentLinkFixture = `{
  "object": "payment_link", "id": "pl_1", "account_id": "acc_1", "name": "Pro monthly", "status": "ACTIVE",
  "currency": "USD", "amount_mode": "FIXED", "fixed_amount": 1000, "customer_input_min": null, "customer_input_max": null,
  "customer_input_preset": null, "collect_address": "NONE", "collect_phone": false, "after_completion_type": "HOSTED_PAGE",
  "after_completion_url": null, "after_completion_message": null, "expires_at": "2027-01-01T00:00:00.000Z",
  "metadata": {"plan": "pro"}, "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z",
  "line_items": [{"object": "payment_link_line_item", "id": "plli_1", "payment_link_id": "pl_1", "product_id": "prod_1",
    "price_id": "price_1", "name": "Pro plan", "description": null, "unit_amount": 2900, "currency": "USD", "quantity": 1,
    "display_order": 0, "created_at": "2026-01-01T00:00:00.000Z"}],
  "custom_fields": [{"object": "payment_link_custom_field", "id": "plcf_1", "payment_link_id": "pl_1", "key": "company",
    "label": "Company", "type": "TEXT", "required": true, "placeholder": null, "display_order": 0}]
}`

const paymentLinkStatsFixture = `{
  "object": "payment_link_stats", "payment_link_id": "pl_1", "total_payments": 3, "successful_payments": 2,
  "failed_payments": 1, "pending_payments": 0, "success_rate": 0.6667,
  "revenue_by_currency": [{"currency": "USD", "amount_minor": "2000"}],
  "recent_payments": [{"id": "pay_1", "amount_minor": "1000", "currency": "USD", "status": "SUCCEEDED",
    "checkout_session_id": "cs_1", "customer_label": null, "created_at": "2026-01-01T00:00:00.000Z"}]
}`

func TestPaymentLinksCreate(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, paymentLinkFixture)))
	client, _ := newTestClient(t, m)
	link, err := client.PaymentLinks.Create(ctx(), &PaymentLinkCreateParams{
		AccountID:           String("acc_1"),
		Name:                "Pro monthly",
		Currency:            CurrencyUSD,
		AmountMode:          PaymentLinkAmountModeFixed,
		FixedAmount:         Int64(1000),
		AfterCompletionType: Ptr(PaymentLinkAfterCompletionTypeRedirect),
		AfterCompletionURL:  String("https://shop.example/thanks"),
		ExpiresAt:           Value(time.Date(2027, 1, 1, 2, 0, 0, 0, time.FixedZone("CET", 2*60*60))),
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/payment-links", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if _, leaked := body["account_id"]; leaked {
		t.Fatal("account_id belongs in the query")
	}
	if body["fixed_amount"] != "1000" {
		t.Fatalf("amounts are sent as decimal strings: %v", body["fixed_amount"])
	}
	if body["expires_at"] != "2027-01-01T00:00:00Z" || body["after_completion_type"] != "REDIRECT" {
		t.Fatalf("body %v", body)
	}
	for _, absent := range []string{"customer_input_min", "collect_phone", "metadata", "collect_address"} {
		if _, sent := body[absent]; sent {
			t.Fatalf("%s must be left out: %v", absent, body)
		}
	}
	if *link.FixedAmount != 1000 || link.LineItems[0].UnitAmount != 2900 || link.CustomFields[0].Type != PaymentLinkCustomFieldTypeText {
		t.Fatalf("decoded %+v", link)
	}
	if !link.ExpiresAt.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expires_at")
	}

	if _, err := client.PaymentLinks.Create(ctx(), &PaymentLinkCreateParams{
		Name: "Tip jar", Currency: CurrencyTRY, AmountMode: PaymentLinkAmountModeCustomerInput,
		CustomerInputMin: Int64(0), CustomerInputMax: Int64(50000), ExpiresAt: Null[time.Time](),
	}); err != nil {
		t.Fatal(err)
	}
	body = m.Last().JSON(t)
	if body["customer_input_min"] != "0" || body["customer_input_max"] != "50000" || body["expires_at"] != nil {
		t.Fatalf("body %v", body)
	}
	if _, sent := body["expires_at"]; !sent {
		t.Fatal("an explicit null is sent")
	}
}

func TestPaymentLinksCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	cases := []struct {
		params PaymentLinkCreateParams
		paths  []string
	}{
		{PaymentLinkCreateParams{Currency: CurrencyUSD, AmountMode: PaymentLinkAmountModeFixed, CustomerInputMax: Int64(5)},
			[]string{"name", "fixed_amount", "amount_mode"}},
		{PaymentLinkCreateParams{Name: "x", Currency: CurrencyUSD, AmountMode: PaymentLinkAmountModeCustomerInput, FixedAmount: Int64(5)},
			[]string{"fixed_amount", "customer_input_min"}},
		{PaymentLinkCreateParams{Name: "x", Currency: CurrencyUSD, AmountMode: PaymentLinkAmountModeLineItems, CustomerInputPreset: Int64(1)},
			[]string{"amount_mode"}},
		{PaymentLinkCreateParams{Name: "x", Currency: "XXX", AmountMode: "BAD"}, []string{"currency", "amount_mode"}},
		{PaymentLinkCreateParams{Name: "x", Currency: CurrencyUSD, AmountMode: PaymentLinkAmountModeFixed, FixedAmount: Int64(0),
			AfterCompletionType: Ptr(PaymentLinkAfterCompletionTypeMessage)}, []string{"fixed_amount", "after_completion_message"}},
		{PaymentLinkCreateParams{Name: "x", Currency: CurrencyUSD, AmountMode: PaymentLinkAmountModeCustomerInput,
			CustomerInputMin: Int64(-1), AfterCompletionType: Ptr(PaymentLinkAfterCompletionTypeRedirect)},
			[]string{"customer_input_min", "after_completion_url"}},
	}
	for i, tc := range cases {
		_, err := client.PaymentLinks.Create(ctx(), &tc.params)
		paths := checkoutIssuePaths(t, err)
		for _, p := range tc.paths {
			if !paths[p] {
				t.Errorf("case %d: missing issue for %s in %v", i, p, paths)
			}
		}
	}
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestPaymentLinksReadUpdateArchiveOpenStats(t *testing.T) {
	link := mustJSON(t, paymentLinkFixture)
	m := newMockServer(t,
		okReply(link),
		pageReply([]any{link}, nil),
		okReply(link),
		okReply(link),
		okReply(map[string]any{"checkout_session": mustJSON(t, checkoutSessionFixture), "redirect_url": "https://checkout.example/c/tok_abc?pk=pk_1"}),
		okReply(mustJSON(t, paymentLinkStatsFixture)),
	)
	client, _ := newTestClient(t, m)

	if _, err := client.PaymentLinks.Get(ctx(), "pl_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-links/pl_1", map[string]string{})

	if _, err := client.PaymentLinks.List(ctx(), &PaymentLinkListParams{AccountID: String("acc_1"), PageParams: PageParams{Page: Int(2)}}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-links", map[string]string{"account_id": "acc_1", "page": "2"})

	if _, err := client.PaymentLinks.Update(ctx(), "pl_1", &PaymentLinkUpdateParams{
		Status: Ptr(PaymentLinkStatusInactive), CustomerInputPreset: Int64(700), AfterCompletionURL: Null[string](),
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/payment-links/pl_1", nil)
	body := m.Last().JSON(t)
	if len(body) != 3 || body["status"] != "INACTIVE" || body["customer_input_preset"] != "700" || body["after_completion_url"] != nil {
		t.Fatalf("body %v", body)
	}

	if _, err := client.PaymentLinks.Archive(ctx(), "pl_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/payment-links/pl_1/archive", map[string]string{})
	if m.Last().Body != nil {
		t.Fatal("archive sends no body")
	}

	opened, err := client.PaymentLinks.Open(ctx(), "pl_1", nil)
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/payment-links/pl_1/open", map[string]string{})
	if string(m.Last().Body) != "{}" {
		t.Fatalf("open always sends a body, got %s", m.Last().Body)
	}
	if opened.CheckoutSession.Token != "tok_abc" || opened.RedirectURL == "" {
		t.Fatalf("opened %+v", opened)
	}

	stats, err := client.PaymentLinks.Stats(ctx(), "pl_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-links/pl_1/stats", map[string]string{})
	if stats.SuccessfulPayments != 2 || stats.SuccessRate != 0.6667 || stats.RevenueByCurrency[0].AmountMinor != "2000" ||
		stats.RecentPayments[0].CustomerLabel != nil || *stats.RecentPayments[0].CheckoutSessionID != "cs_1" {
		t.Fatalf("stats %+v", stats)
	}

	calls := len(m.Calls())
	_, err = client.PaymentLinks.Update(ctx(), "pl_1", &PaymentLinkUpdateParams{})
	if paths := checkoutIssuePaths(t, err); !paths[""] {
		t.Fatalf("an empty update is refused: %v", paths)
	}
	_, err = client.PaymentLinks.Update(ctx(), "pl_1", &PaymentLinkUpdateParams{Status: Ptr(PaymentLinkStatusExpired), Name: String("")})
	if paths := checkoutIssuePaths(t, err); !paths["status"] || !paths["name"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.PaymentLinks.Open(ctx(), "pl_1", &PaymentLinkOpenParams{CheckoutBaseURL: String("localhost:3065")})
	if paths := checkoutIssuePaths(t, err); !paths["checkout_base_url"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != calls {
		t.Fatal("invalid params are not sent")
	}
}

func TestPaymentLinksListAutoPaging(t *testing.T) {
	first := mustJSON(t, paymentLinkFixture)
	second := mustJSON(t, paymentLinkFixture)
	second["id"] = "pl_2"
	m := newMockServer(t,
		pageReply([]any{first}, map[string]int{"page": 3, "pages": 4, "total": 4, "limit": 1}),
		pageReply([]any{second}, map[string]int{"page": 4, "pages": 4, "total": 4, "limit": 1}),
	)
	client, _ := newTestClient(t, m)
	var ids []string
	for link, err := range client.PaymentLinks.ListAutoPaging(ctx(), &PaymentLinkListParams{PageParams: PageParams{Page: Int(3)}}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, link.ID)
	}
	if len(ids) != 2 || ids[1] != "pl_2" || m.Calls()[0].Query["page"] != "3" || m.Calls()[1].Query["page"] != "4" {
		t.Fatalf("ids %v, calls %v", ids, m.Calls())
	}
}
