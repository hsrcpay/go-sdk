package hsrcpay

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// hostedCheckoutSessionFixture is what GetByToken returns: the session plus the hosted-checkout fields.
const hostedCheckoutSessionFixture = `{
  "object": "checkout_session", "id": "cs_1", "account_id": "acc_1", "payment_link_id": "pl_1",
  "business_logo_url": null, "business_name": "Acme", "status": "PENDING", "currency": "USD", "token": "tok_abc",
  "amount_mode": "LINE_ITEMS", "fixed_amount": null, "customer_input_min": null, "customer_input_max": null,
  "customer_input_preset": null, "customer_entered_amount": null, "final_amount": 2900,
  "collect_address": "NONE", "collect_name": false, "collect_phone": false, "after_completion_type": "HOSTED_PAGE",
  "after_completion_url": null, "after_completion_message": null,
  "custom_fields_schema": [
    {"key": "company", "label": "Company", "type": "TEXT", "required": true, "placeholder": null, "display_order": 0},
    {"key": "newsletter", "label": "Newsletter", "type": "CHECKBOX", "required": false}
  ],
  "custom_fields_values": {"company": "Acme", "newsletter": true, "seats": 3},
  "payer_name": null, "payer_email": null, "payer_phone": null, "payer_ip_address": null, "payer_user_agent": null,
  "payer_locale": null, "billing_address": null, "shipping_address": null, "customer_id": null, "payment_id": "pay_1",
  "expires_at": "2026-01-02T00:00:00.000Z", "completed_at": null, "cancelled_at": null,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z", "metadata": {"order": "o-1"},
  "line_items": [
    {"object": "checkout_session_line_item", "id": "csli_1", "checkout_session_id": "cs_1", "source_type": "PRODUCT_PRICE",
     "product_id": "prod_1", "price_id": "price_1", "name": "Pro plan", "description": null, "unit_amount": 2900,
     "currency": "USD", "quantity": 1, "subtotal": 2900, "display_order": 0, "created_at": "2026-01-01T00:00:00.000Z",
     "catalog": {
       "product": {"id": "prod_1", "name": "Pro plan", "description": "Everything in Pro",
         "images": ["https://cdn.example.com/pro.png"], "marketing_features": ["Unlimited projects"], "unit_label": "seat", "url": null},
       "price": {"id": "price_1", "type": "recurring", "interval": "MONTH", "interval_count": 1, "usage_type": "licensed", "trial_period_days": 14}
     }},
    {"object": "checkout_session_line_item", "id": "csli_2", "checkout_session_id": "cs_1", "source_type": "CUSTOM",
     "product_id": null, "price_id": null, "name": "Setup", "description": null, "unit_amount": 0, "currency": "USD",
     "quantity": 1, "subtotal": 0, "display_order": 1, "created_at": "2026-01-01T00:00:00.000Z", "catalog": null}
  ],
  "sandbox_mode": true,
  "payment_method_types": ["card", "wallet"],
  "payment_methods": [
    {"method_key": "card:visa", "kind": "card", "label": "Visa", "customer_actions": ["three_ds"], "customer_countries": null},
    {"method_key": "wallet:cash_app_pay", "kind": "wallet", "label": "Cash App Pay", "customer_actions": ["redirect"], "customer_countries": ["US"]}
  ],
  "payment": {"id": "pay_1", "status": "REQUIRES_ACTION", "next_action": {"type": "redirect", "url": "https://pay.example.com/r/1"}},
  "future_field": 1
}`

// checkoutSessionFixture is a plain secret-key read: no hosted fields, no line items.
const checkoutSessionFixture = `{
  "object": "checkout_session", "id": "cs_1", "account_id": "acc_1", "status": "PENDING", "currency": "TRY",
  "token": "tok_abc", "amount_mode": "FIXED", "fixed_amount": 2500, "final_amount": 2500, "collect_address": "NONE",
  "collect_name": false, "collect_phone": false, "after_completion_type": "HOSTED_PAGE",
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z", "metadata": {}, "sandbox_mode": false
}`

// checkoutIssuePaths returns the issue paths of a validation error, failing the test for any other error.
func checkoutIssuePaths(t *testing.T, err error) map[string]bool {
	t.Helper()
	var valErr *ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	paths := map[string]bool{}
	for _, issue := range valErr.Issues {
		paths[issue.Path] = true
	}
	return paths
}

func TestCheckoutSessionsCreate(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, checkoutSessionFixture)))
	client, _ := newTestClient(t, m)
	istanbul := time.FixedZone("TRT", 3*60*60)
	session, err := client.CheckoutSessions.Create(ctx(), &CheckoutSessionCreateParams{
		AccountID: String("acc_1"),
		Currency:  CurrencyTRY,
		LineItems: []CheckoutSessionLineItemInput{{PriceID: "price_1", Quantity: Int64(2)}},
		Metadata:  Metadata{"order": "o-1"},
		ExpiresAt: Ptr(time.Date(2026, 1, 2, 3, 0, 0, 0, istanbul)),
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/checkout-sessions", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if _, leaked := body["account_id"]; leaked {
		t.Fatal("account_id belongs in the query")
	}
	if body["currency"] != "TRY" || body["expires_at"] != "2026-01-02T00:00:00Z" {
		t.Fatalf("body %v", body)
	}
	items := body["line_items"].([]any)
	if item := items[0].(map[string]any); item["price_id"] != "price_1" || item["quantity"] != float64(2) {
		t.Fatalf("line items %v", items)
	}
	for _, absent := range []string{"amount", "url", "customer_id", "success_url"} {
		if _, sent := body[absent]; sent {
			t.Fatalf("%s must be left out: %v", absent, body)
		}
	}
	if session.Token != "tok_abc" || *session.FixedAmount != 2500 || session.Payment != nil || session.LineItems != nil {
		t.Fatalf("decoded %+v", session)
	}

	// Amount and URL instead of line items.
	if _, err := client.CheckoutSessions.Create(ctx(), &CheckoutSessionCreateParams{
		Currency: CurrencyUSD, Amount: Int64(1000), URL: String("https://pay.example.com/c"),
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/checkout-sessions", map[string]string{})
	if body := m.Last().JSON(t); body["amount"] != float64(1000) || body["url"] != "https://pay.example.com/c" {
		t.Fatalf("body %v", body)
	}
}

func TestCheckoutSessionsCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.CheckoutSessions.Create(ctx(), &CheckoutSessionCreateParams{
		Currency: "JPY", Amount: Int64(0), SuccessURL: String("not a url"),
	})
	paths := checkoutIssuePaths(t, err)
	for _, p := range []string{"currency", "amount", "line_items", "success_url"} {
		if !paths[p] {
			t.Errorf("missing issue for %s in %v", p, paths)
		}
	}
	_, err = client.CheckoutSessions.Create(ctx(), &CheckoutSessionCreateParams{
		Currency: CurrencyUSD, LineItems: []CheckoutSessionLineItemInput{{PriceID: " ", Quantity: Int64(0)}},
	})
	paths = checkoutIssuePaths(t, err)
	if !paths["line_items.0.price_id"] || !paths["line_items.0.quantity"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestCheckoutSessionsCreateIsNotRetried(t *testing.T) {
	m := newMockServer(t, errReply(503, "unavailable", nil))
	client, _ := newTestClient(t, m)
	_, err := client.CheckoutSessions.Create(ctx(), &CheckoutSessionCreateParams{Currency: CurrencyUSD, Amount: Int64(1), URL: String("https://x.example")},
		WithIdempotencyKey("key-1"))
	if !IsKind(err, ErrorKindServer) || len(m.Calls()) != 1 {
		t.Fatalf("create does not honor Idempotency-Key and is sent once: %v, %d calls", err, len(m.Calls()))
	}
}

func TestCheckoutSessionsReadUpdateExpireSearch(t *testing.T) {
	session := mustJSON(t, checkoutSessionFixture)
	m := newMockServer(t,
		okReply(session),
		pageReply([]any{session}, map[string]int{"total": 2, "pages": 2, "limit": 1}),
		okReply(session),
		okReply(session),
		okReply([]any{session, session}),
	)
	client, _ := newTestClient(t, m)

	if _, err := client.CheckoutSessions.Get(ctx(), "cs_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/checkout-sessions/cs_1", map[string]string{})

	page, err := client.CheckoutSessions.List(ctx(), &CheckoutSessionListParams{AccountID: String("acc_1"), PageParams: PageParams{Limit: Int(1)}})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/checkout-sessions", map[string]string{"account_id": "acc_1", "limit": "1"})
	if !page.HasMore() || page.Data[0].ID != "cs_1" {
		t.Fatalf("page %+v", page)
	}

	if _, err := client.CheckoutSessions.Update(ctx(), "cs_1", &CheckoutSessionUpdateParams{Status: Ptr(CheckoutSessionStatusCancelled)}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PUT", "/v1/checkout-sessions/cs_1", nil)
	if body := m.Last().JSON(t); len(body) != 1 || body["status"] != "CANCELLED" {
		t.Fatalf("body %v", body)
	}

	if _, err := client.CheckoutSessions.Expire(ctx(), "cs_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/checkout-sessions/cs_1/expire", map[string]string{})
	if m.Last().Body != nil {
		t.Fatalf("expire sends no body, got %s", m.Last().Body)
	}

	found, err := client.CheckoutSessions.Search(ctx(), &CheckoutSessionSearchParams{Q: "ada", AccountID: "acc_1"})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/checkout-sessions/search", map[string]string{"q": "ada", "account_id": "acc_1"})
	if len(found) != 2 {
		t.Fatalf("found %d", len(found))
	}

	calls := len(m.Calls())
	_, err = client.CheckoutSessions.Search(ctx(), &CheckoutSessionSearchParams{Q: "ada"})
	if paths := checkoutIssuePaths(t, err); !paths["account_id"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.CheckoutSessions.Update(ctx(), "cs_1", &CheckoutSessionUpdateParams{Status: Ptr(CheckoutSessionStatus("DONE"))})
	if paths := checkoutIssuePaths(t, err); !paths["status"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != calls {
		t.Fatal("invalid params are not sent")
	}
}

func TestCheckoutSessionsListAutoPaging(t *testing.T) {
	first := mustJSON(t, checkoutSessionFixture)
	second := mustJSON(t, checkoutSessionFixture)
	second["id"] = "cs_2"
	m := newMockServer(t,
		pageReply([]any{first}, map[string]int{"page": 1, "pages": 2, "total": 2, "limit": 1}),
		pageReply([]any{second}, map[string]int{"page": 2, "pages": 2, "total": 2, "limit": 1}),
	)
	client, _ := newTestClient(t, m)
	var ids []string
	for session, err := range client.CheckoutSessions.ListAutoPaging(ctx(), &CheckoutSessionListParams{PageParams: PageParams{Limit: Int(1)}}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, session.ID)
	}
	if len(ids) != 2 || ids[1] != "cs_2" {
		t.Fatalf("ids %v", ids)
	}
	if calls := m.Calls(); calls[1].Query["page"] != "2" || calls[1].Query["limit"] != "1" {
		t.Fatalf("second page query %v", calls[1].Query)
	}
}

func TestPublicCheckoutSessionsGetByToken(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, hostedCheckoutSessionFixture)))
	client := newTestPublicClient(t, m)
	session, err := client.CheckoutSessions.GetByToken(ctx(), "tok_abc")
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "GET", "/v1/checkout-sessions/token/tok_abc", map[string]string{})
	if call.Header.Get("Authorization") != "Bearer pk_test_123" {
		t.Fatal("publishable key")
	}
	if session.AmountMode != AmountModeLineItems || *session.FinalAmount != 2900 || !*session.SandboxMode {
		t.Fatalf("session %+v", session)
	}
	if session.Payment.Status != PaymentStatusRequiresAction || session.Payment.NextAction.Type != "redirect" ||
		*session.Payment.NextAction.URL != "https://pay.example.com/r/1" {
		t.Fatalf("payment %+v", session.Payment)
	}
	if len(session.PaymentMethods) != 2 || session.PaymentMethods[0].CustomerCountries != nil || session.PaymentMethods[1].CustomerCountries[0] != "US" {
		t.Fatalf("methods %+v", session.PaymentMethods)
	}
	catalog := session.LineItems[0].Catalog
	if catalog.Price.Type != PriceTypeRecurring || *catalog.Price.Interval != CheckoutCatalogIntervalMonth || *catalog.Price.TrialPeriodDays != 14 {
		t.Fatalf("catalog %+v", catalog.Price)
	}
	if session.LineItems[1].Catalog != nil || session.LineItems[1].SourceType != LineItemSourceTypeCustom {
		t.Fatal("custom line has no catalog")
	}
	if session.CustomFieldsSchema[1].DisplayOrder != nil || session.CustomFieldsValues["seats"] != float64(3) {
		t.Fatalf("custom fields %+v %v", session.CustomFieldsSchema, session.CustomFieldsValues)
	}
	if !session.ExpiresAt.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) || session.CompletedAt != nil {
		t.Fatal("timestamps")
	}
}

func TestPublicCheckoutSessionsUpdateAmountAndPrepare(t *testing.T) {
	session := mustJSON(t, hostedCheckoutSessionFixture)
	m := newMockServer(t,
		okReply(session),
		okReply(map[string]any{"checkout_session": session, "payment": map[string]any{"id": "pay_9", "status": "CREATED"}}),
	)
	client := newTestPublicClient(t, m)

	if _, err := client.CheckoutSessions.UpdateAmount(ctx(), "tok_abc", &CheckoutAmountUpdateParams{Amount: 1500}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/checkout-sessions/token/tok_abc/amount", map[string]string{})
	if string(m.Last().Body) != `{"amount":1500}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	prepared, err := client.CheckoutSessions.Prepare(ctx(), "tok_abc", nil)
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/checkout-sessions/token/tok_abc/prepare", map[string]string{})
	if string(m.Last().Body) != "{}" {
		t.Fatalf("prepare always sends a body, got %s", m.Last().Body)
	}
	if prepared.Payment.ID != "pay_9" || prepared.CheckoutSession.ID != "cs_1" {
		t.Fatalf("prepared %+v", prepared)
	}

	if _, err := client.CheckoutSessions.Prepare(ctx(), "tok_abc", &CheckoutPrepareParams{Payer: &CheckoutPayer{
		Name: String("Ada"), Email: String("ada@example.com"), CustomFieldsValues: map[string]any{"company": "Acme"},
	}}); err != nil {
		t.Fatal(err)
	}
	payer := m.Last().JSON(t)["payer"].(map[string]any)
	if payer["email"] != "ada@example.com" || payer["custom_fields_values"].(map[string]any)["company"] != "Acme" {
		t.Fatalf("payer %v", payer)
	}
	if _, sent := payer["phone"]; sent {
		t.Fatal("unset payer fields are left out")
	}

	calls := len(m.Calls())
	_, err = client.CheckoutSessions.UpdateAmount(ctx(), "tok_abc", &CheckoutAmountUpdateParams{Amount: 0})
	if paths := checkoutIssuePaths(t, err); !paths["amount"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.CheckoutSessions.Prepare(ctx(), "tok_abc", &CheckoutPrepareParams{Payer: &CheckoutPayer{Email: String("nope")}})
	if paths := checkoutIssuePaths(t, err); !paths["payer.email"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != calls {
		t.Fatal("invalid params are not sent")
	}
}

func TestCheckoutPaymentNextActionVariants(t *testing.T) {
	var payment CheckoutSessionPayment
	err := json.Unmarshal([]byte(`{"id": "pay_1", "status": "REQUIRES_ACTION", "next_action": {"type": "push_transfer",
	  "address": "0xabc", "asset": "USDC", "network": "base", "amount": "12.5", "expires_at": "2026-01-01T01:00:00.000Z",
	  "memo": "m-1"}}`), &payment)
	if err != nil {
		t.Fatal(err)
	}
	action := payment.NextAction
	if action.Type != "push_transfer" || *action.Amount != "12.5" || *action.Memo != "m-1" || action.URL != nil {
		t.Fatalf("action %+v", action)
	}
}
