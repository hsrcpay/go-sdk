package hsrcpay

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const chargeAttemptFixture = `{"charge_id": "ch_1", "attempt_no": 1, "attempt_reason": "INITIAL", "customer_action": "none",
  "three_ds_status": null, "decline_class": null, "decline_code": null, "provider_decline_code": null, "retryable": false}`

const chargeFixture = `{
  "object": "charge", "id": "ch_1", "payment_id": "pay_1", "payment_method_id": "pm_1", "customer_id": null,
  "account_id": "acc_1", "product_id": null, "price_id": null, "status": "CAPTURED", "amount": 2500,
  "authorized_amount": 2500, "captured_amount": 2500, "refunded_amount": 0, "currency": "TRY", "installments": 1,
  "security": null, "transaction": null, "exchanges": [], "details": {}, "performance": {"duration": 412},
  "metadata": {}, "routing_plan_id": "rp_1", "routing_origin": "AUTOPILOT", "attempt_no": 1, "previous_charge_id": null,
  "attempt_reason": "INITIAL", "decline_class": null, "provider_identifier": "iyzico", "payment_provider_config_id": "ppc_1",
  "method_key": "card:visa", "operation": "sale", "capture_mode": "native", "customer_action": "none",
  "definition_hash": "def_1", "execution": {"configId": "ppc_1", "methodKey": "card:visa"}, "quote": null,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z",
  "completed_at": "2026-01-01T00:00:01.000Z", "superseded_at": null,
  "attempt": ` + chargeAttemptFixture + `
}`

const paymentFixture = `{
  "object": "payment", "id": "pay_1", "account_id": "acc_1", "customer_id": null, "product_id": null, "price_id": null,
  "amount": 2500, "currency": "TRY", "status": "CREATED", "metadata": {"order": "42"},
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z", "checkout_session_id": null,
  "installments": null, "preferences": {"capture": "automatic", "card": {"authentication": "automatic"}},
  "next_action": null, "routing_origin": null
}`

const routingPlanFixture = `{
  "object": "routing_plan", "id": "rp_1", "account_id": "acc_1", "payment_id": "pay_1", "request_id": null,
  "trace_id": null, "current_index": 0, "routing_origin": "POLICY",
  "candidates": [
    {"configId": "ppc_1", "providerIdentifier": "iyzico", "family": "iyzico", "methodKey": "card:visa", "operation": "sale",
     "captureMode": "native", "customerAction": "three_ds", "cardFlow": "three_ds", "installments": null,
     "estimatedCostMinor": "75", "definitionHash": "def_1", "timeout": 30000},
    {"configId": "ppc_1", "providerIdentifier": "iyzico", "family": "iyzico", "methodKey": "card:visa", "operation": "sale",
     "captureMode": "native", "customerAction": "none", "cardFlow": "non_secure", "installments": null,
     "estimatedCostMinor": "75", "definitionHash": "def_1", "timeout": 30000, "preconditions": ["after_three_ds_unavailable"]}
  ],
  "metadata": {"rejected": [{"configId": "ppc_2", "reason": "currency_unsupported"}]},
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

// paymentWith returns the payment fixture with fields replaced.
func paymentWith(t *testing.T, overrides map[string]any) map[string]any {
	t.Helper()
	p := mustJSON(t, paymentFixture)
	for k, v := range overrides {
		p[k] = v
	}
	return p
}

func validationPaths(t *testing.T, err error) map[string]bool {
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

func expectIssues(t *testing.T, err error, want ...string) {
	t.Helper()
	paths := validationPaths(t, err)
	for _, p := range want {
		if !paths[p] {
			t.Errorf("missing issue for %q in %v", p, err)
		}
	}
}

var testCard = Card{Name: "Ada Lovelace", PAN: "4111 1111 1111 1111", Month: "12", Year: "2030", CVV: "123"}

func TestPaymentsCreate(t *testing.T) {
	full := paymentWith(t, map[string]any{
		"status": "SUCCEEDED", "routing_origin": "AUTOPILOT",
		"charges":        []any{mustJSON(t, chargeFixture)},
		"latest_attempt": mustJSON(t, chargeAttemptFixture),
		"routing_plans":  []any{mustJSON(t, routingPlanFixture)},
		"customer":       map[string]any{"id": "cus_1"},
		"events":         []any{map[string]any{"type": "payment.created"}},
		"preferences":    map[string]any{"capture": "manual", "card": map[string]any{"authentication": "required"}, "methodKinds": []any{"card"}, "configIds": []any{"ppc_1"}, "reuse": "merchant_initiated", "channel": "web"},
		"future_field":   true,
	})
	m := newMockServer(t, okReply(full))
	client, _ := newTestClient(t, m)
	payment, err := client.Payments.Create(ctx(), &PaymentCreateParams{
		AccountID:    String("acc_1"),
		Amount:       Int64(2500),
		Currency:     Ptr(CurrencyTRY),
		PriceID:      String("price_1"),
		Installments: Int(3),
		Preferences: &PaymentPreferencesParams{
			Capture:     Ptr(PaymentCaptureAutomatic),
			Card:        &PaymentPreferencesCardParams{Authentication: Ptr(CardAuthenticationRequired)},
			MethodKinds: []PreferredMethodKind{PreferredMethodKindCard},
			ConfigIDs:   []string{"ppc_1"},
		},
		Metadata: Metadata{"order": "42"},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/payments", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if _, leaked := body["account_id"]; leaked {
		t.Fatal("account_id belongs in the query")
	}
	if body["amount"] != float64(2500) || body["currency"] != "TRY" || body["price_id"] != "price_1" || body["installments"] != float64(3) {
		t.Fatalf("body %v", body)
	}
	prefs := body["preferences"].(map[string]any)
	if prefs["capture"] != "automatic" || prefs["card"].(map[string]any)["authentication"] != "required" ||
		prefs["methodKinds"].([]any)[0] != "card" || prefs["configIds"].([]any)[0] != "ppc_1" {
		t.Fatalf("preferences %v", prefs)
	}
	if _, sent := prefs["reuse"]; sent {
		t.Fatal("unset preference fields are left out")
	}
	for _, k := range []string{"customer_id", "product_id"} {
		if _, sent := body[k]; sent {
			t.Fatalf("%s must be left out", k)
		}
	}
	if call.Header.Get("Idempotency-Key") != "" {
		t.Fatal("no idempotency key by default")
	}

	if payment.ID != "pay_1" || payment.Status != PaymentStatusSucceeded || *payment.RoutingOrigin != RoutingOriginAutopilot {
		t.Fatalf("payment %+v", payment)
	}
	if payment.Preferences.Capture != PaymentCaptureManual || payment.Preferences.Card.Authentication != CardAuthenticationRequired ||
		*payment.Preferences.Reuse != PaymentReuseMerchantInitiated || payment.Preferences.ConfigIDs[0] != "ppc_1" {
		t.Fatalf("preferences %+v", payment.Preferences)
	}
	if len(payment.Charges) != 1 || payment.Charges[0].Performance == nil || *payment.Charges[0].Performance.Duration != 412 {
		t.Fatalf("charges %+v", payment.Charges)
	}
	if payment.LatestAttempt == nil || payment.LatestAttempt.AttemptReason != ChargeAttemptReasonInitial || payment.LatestAttempt.DeclineClass != nil {
		t.Fatalf("latest attempt %+v", payment.LatestAttempt)
	}
	if payment.Customer["id"] != "cus_1" || len(payment.Events) != 1 || payment.NextAction != nil || payment.Installments != nil {
		t.Fatalf("payment %+v", payment)
	}
	steps, err := payment.RoutingPlans[0].Steps()
	if err != nil || len(steps) != 2 || steps[1].Preconditions[0] != RoutingStepPreconditionAfterThreeDsUnavailable || *steps[0].Timeout != 30000 {
		t.Fatalf("steps %+v %v", steps, err)
	}
	if !payment.CreatedAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) || payment.Metadata["order"] != "42" {
		t.Fatalf("payment %+v", payment)
	}
}

func TestPaymentsCreateNilParamsSendsEmptyBody(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, paymentFixture)))
	client, _ := newTestClient(t, m)
	if _, err := client.Payments.Create(ctx(), nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/payments", map[string]string{})
	if string(m.Last().Body) != "{}" {
		t.Fatalf("body %s", m.Last().Body)
	}
}

func TestPaymentsCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	meta := Metadata{}
	for i := range 101 {
		meta[fmt.Sprintf("k%d", i)] = i
	}
	_, err := client.Payments.Create(ctx(), &PaymentCreateParams{
		Amount: Int64(5), Currency: Ptr(Currency("JPY")), CustomerID: String(""), Installments: Int(65),
		Preferences: &PaymentPreferencesParams{
			Capture:     Ptr(PaymentCaptureManual),
			MethodKinds: []PreferredMethodKind{"bnpl"},
			ConfigIDs:   []string{""},
			Card:        &PaymentPreferencesCardParams{Authentication: Ptr(CardAuthentication("sometimes"))},
		},
		Metadata: meta,
	})
	expectIssues(t, err, "amount", "currency", "customer_id", "installments", "preferences.capture",
		"preferences.methodKinds.0", "preferences.configIds.0", "preferences.card.authentication", "metadata")
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestPaymentsGetListAutoPaging(t *testing.T) {
	m := newMockServer(t,
		okReply(mustJSON(t, paymentFixture)),
		pageReply([]any{mustJSON(t, paymentFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1}),
		pageReply([]any{paymentWith(t, map[string]any{"id": "pay_2"})}, map[string]int{"total": 2, "pages": 2, "limit": 1, "page": 2}),
	)
	client, _ := newTestClient(t, m)

	if _, err := client.Payments.Get(ctx(), "pay_1", &PaymentRetrieveParams{AccountID: String("acc_1"), IncludeCharges: true, IncludeEvents: true}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payments/pay_1", map[string]string{"account_id": "acc_1", "include_charges": "true", "include_events": "true"})
	if m.Last().Body != nil {
		t.Fatal("GET sends no body")
	}

	var ids []string
	for payment, err := range client.Payments.ListAutoPaging(ctx(), &PaymentListParams{CustomerID: String("cus_1"), IncludeCustomer: true, PageParams: PageParams{Limit: Int(1)}}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, payment.ID)
	}
	if strings.Join(ids, ",") != "pay_1,pay_2" {
		t.Fatalf("ids %v", ids)
	}
	calls := m.Calls()
	expectCall(t, calls[1], "GET", "/v1/payments", map[string]string{"customer_id": "cus_1", "include_customer": "true", "limit": "1", "page": "1"})
	expectCall(t, calls[2], "GET", "/v1/payments", map[string]string{"customer_id": "cus_1", "include_customer": "true", "limit": "1", "page": "2"})

	_, err := client.Payments.List(ctx(), &PaymentListParams{PageParams: PageParams{Page: Int(0)}})
	expectIssues(t, err, "page")
}

const confirmFixture = `{
  "payment": %s,
  "confirmResult": {"ok": true, "results": [{"provider": "iyzico"}], "latestResult": {"status": "requires_action"},
    "paymentNextAction": {"type": "three_ds_form", "url": "https://api.hsrcpay.com/v1/l/abc"},
    "latest_attempt": %s}
}`

func confirmReply(t *testing.T) reply {
	t.Helper()
	payment := paymentWith(t, map[string]any{
		"status": "REQUIRES_ACTION", "next_action": map[string]any{"type": "three_ds_form", "url": "https://api.hsrcpay.com/v1/l/abc"},
	})
	raw, _ := json.Marshal(payment)
	return okReply(mustJSON(t, fmt.Sprintf(confirmFixture, raw, chargeAttemptFixture)))
}

func TestPaymentsConfirm(t *testing.T) {
	m := newMockServer(t, confirmReply(t))
	client, _ := newTestClient(t, m)
	result, err := client.Payments.Confirm(ctx(), "pay_1", &PaymentConfirmParams{
		PaymentMethod: CardPaymentMethod(testCard).WithSave(),
		Preferences: &PaymentPreferencesOverride{
			Card:      &PaymentPreferencesCardParams{Authentication: Ptr(CardAuthenticationOff)},
			ConfigIDs: []string{"ppc_9"},
		},
		PayerIdentity: &PayerIdentity{IPAddress: String("203.0.113.7"), UserAgent: String("Mozilla/5.0")},
	}, WithIdempotencyKey("confirm-1"))
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/payments/pay_1/confirm", map[string]string{})
	if call.Header.Get("Idempotency-Key") != "confirm-1" {
		t.Fatal("idempotency key header")
	}
	body := call.JSON(t)
	method := body["payment_method"].(map[string]any)
	data := method["data"].(map[string]any)
	if method["type"] != "card" || method["save"] != true || data["pan"] != "4111 1111 1111 1111" || data["cvv"] != "123" {
		t.Fatalf("payment_method %v", method)
	}
	if body["preferences"].(map[string]any)["configIds"].([]any)[0] != "ppc_9" {
		t.Fatalf("preferences %v", body["preferences"])
	}
	if pi := body["payer_identity"].(map[string]any); pi["ip_address"] != "203.0.113.7" || len(pi) != 2 {
		t.Fatalf("payer_identity %v", pi)
	}

	if !result.ConfirmResult.OK || result.Payment.Status != PaymentStatusRequiresAction {
		t.Fatalf("result %+v", result)
	}
	next := result.Payment.NextAction
	if next == nil || next.Type != PaymentNextActionTypeThreeDsForm || *next.URL != "https://api.hsrcpay.com/v1/l/abc" {
		t.Fatalf("next action %+v", next)
	}
	if result.ConfirmResult.PaymentNextAction.Type != PaymentNextActionTypeThreeDsForm || result.ConfirmResult.LatestAttempt.ChargeID != "ch_1" {
		t.Fatalf("confirm result %+v", result.ConfirmResult)
	}
	if string(result.ConfirmResult.LatestResult) != `{"status":"requires_action"}` || len(result.ConfirmResult.Results) != 1 {
		t.Fatalf("raw results %s", result.ConfirmResult.LatestResult)
	}
}

func TestPaymentsConfirmRetriesOnlyWithIdempotencyKey(t *testing.T) {
	m := newMockServer(t, errReply(503, "unavailable", nil), confirmReply(t))
	client, slept := newTestClient(t, m)
	params := &PaymentConfirmParams{PaymentMethod: SavedPaymentMethod("pm_1")}
	if _, err := client.Payments.Confirm(ctx(), "pay_1", params, WithIdempotencyKey("k1")); err != nil {
		t.Fatal(err)
	}
	if len(m.Calls()) != 2 || len(slept.list) != 1 {
		t.Fatalf("calls %d sleeps %d", len(m.Calls()), len(slept.list))
	}
	if string(m.Last().Body) != `{"payment_method":{"id":"pm_1"}}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	m2 := newMockServer(t, errReply(503, "unavailable", nil), confirmReply(t))
	client2, _ := newTestClient(t, m2)
	if _, err := client2.Payments.Confirm(ctx(), "pay_1", params); !IsKind(err, ErrorKindServer) {
		t.Fatalf("want the 503 without retry, got %v", err)
	}
	if len(m2.Calls()) != 1 {
		t.Fatalf("a confirm without a key is sent once, got %d", len(m2.Calls()))
	}
}

func TestPaymentMethodInputVariants(t *testing.T) {
	cases := []struct {
		name  string
		input PaymentMethodInput
		want  string
	}{
		{"saved", SavedPaymentMethod("pm_1"), `{"id":"pm_1"}`},
		{"hosted", HostedCardPaymentMethod(), `{"type":"card","hosted":true}`},
		{"card", CardPaymentMethod(Card{Name: "A", PAN: "4111111111111111", Month: "1", Year: "30"}),
			`{"type":"card","data":{"name":"A","pan":"4111111111111111","month":"1","year":"30"}}`},
		{"wallet", WalletPaymentMethod(WalletInput{Brand: WalletInputBrandCashAppPay, Cashtag: String("$ada")}).WithSave(),
			`{"type":"wallet","data":{"brand":"cash_app_pay","cashtag":"$ada"},"save":true}`},
		{"crypto", CryptoPaymentMethod(CryptoInput{Asset: "usdc", Network: "solana", RefundAddress: String("addr")}),
			`{"type":"crypto","data":{"asset":"usdc","network":"solana","refund_address":"addr"}}`},
	}
	for _, c := range cases {
		raw, err := json.Marshal(c.input)
		if err != nil || string(raw) != c.want {
			t.Errorf("%s: got %s (%v), want %s", c.name, raw, err, c.want)
		}
		var v validation
		c.input.validate(&v, "payment_method")
		if len(v.issues) != 0 {
			t.Errorf("%s: unexpected issues %v", c.name, v.issues)
		}
	}
	if _, err := json.Marshal(PaymentMethodInput{}); err == nil {
		t.Fatal("an empty method cannot be marshaled")
	}

	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	invalid := map[string]PaymentMethodInput{
		"payment_method":            {},
		"payment_method.save":       SavedPaymentMethod("pm_1").WithSave(),
		"payment_method.data.pan":   CardPaymentMethod(Card{PAN: "4111", Month: "12", Year: "30"}),
		"payment_method.data.month": CardPaymentMethod(Card{PAN: "4111111111111111", Month: "13", Year: "30"}),
		"payment_method.data.year":  CardPaymentMethod(Card{PAN: "4111111111111111", Month: "12", Year: "203"}),
		"payment_method.data.cvv":   CardPaymentMethod(Card{PAN: "4111111111111111", Month: "12", Year: "30", CVV: "12"}),
		"payment_method.data.brand": WalletPaymentMethod(WalletInput{Brand: "venmo"}),
		"payment_method.data.asset": CryptoPaymentMethod(CryptoInput{Network: "solana"}),
	}
	two := CardPaymentMethod(testCard)
	two.ID = "pm_1"
	invalid["payment_method "] = two
	for path, input := range invalid {
		_, err := client.Payments.Confirm(ctx(), "pay_1", &PaymentConfirmParams{PaymentMethod: input})
		expectIssues(t, err, strings.TrimSpace(path))
	}
	_, err := client.Payments.Confirm(ctx(), "pay_1", &PaymentConfirmParams{
		PaymentMethod: HostedCardPaymentMethod(),
		Preferences:   &PaymentPreferencesOverride{Card: &PaymentPreferencesCardParams{}},
	})
	expectIssues(t, err, "preferences.card.authentication")
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestCardStringHidesSecrets(t *testing.T) {
	for _, out := range []string{fmt.Sprint(testCard), fmt.Sprintf("%+v", &testCard), fmt.Sprintf("%#v", testCard),
		fmt.Sprintf("%v", CardPaymentMethod(testCard))} {
		if strings.Contains(out, "4111 1111") || strings.Contains(out, "123}") || strings.Contains(out, "CVV:123") {
			t.Fatalf("card leaks: %s", out)
		}
	}
	if !strings.Contains(fmt.Sprint(testCard), "****1111") {
		t.Fatalf("last four: %s", testCard)
	}
}

func TestPaymentsSettlement(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, paymentFixture)))
	client, _ := newTestClient(t, m)

	for _, c := range []struct {
		path string
		run  func() (*Payment, error)
	}{
		{"/v1/payments/pay_1/capture", func() (*Payment, error) { return client.Payments.Capture(ctx(), "pay_1") }},
		{"/v1/payments/pay_1/cancel", func() (*Payment, error) { return client.Payments.Cancel(ctx(), "pay_1") }},
		{"/v1/payments/pay_1/accept", func() (*Payment, error) { return client.Payments.Accept(ctx(), "pay_1") }},
	} {
		if _, err := c.run(); err != nil {
			t.Fatal(err)
		}
		expectCall(t, m.Last(), "POST", c.path, map[string]string{})
		if m.Last().Body != nil {
			t.Fatalf("%s sends no body", c.path)
		}
	}

	if _, err := client.Payments.Refund(ctx(), "pay_1", nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/payments/pay_1/refund", map[string]string{})
	if string(m.Last().Body) != "{}" {
		t.Fatalf("refund body %s", m.Last().Body)
	}

	if _, err := client.Payments.Refund(ctx(), "pay_1", &PaymentRefundParams{
		Reason: Ptr(RefundReasonCustomerRequest), OverpayReturn: Bool(true),
		Destination: &RefundDestination{Address: "So1ana", Network: "solana", Memo: String("42")},
	}); err != nil {
		t.Fatal(err)
	}
	body := m.Last().JSON(t)
	if body["reason"] != "CUSTOMER_REQUEST" || body["overpay_return"] != true || body["destination"].(map[string]any)["memo"] != "42" {
		t.Fatalf("refund body %v", body)
	}
	if _, sent := body["destination"].(map[string]any)["asset"]; sent {
		t.Fatal("unset asset is left out")
	}

	_, err := client.Payments.Refund(ctx(), "pay_1", &PaymentRefundParams{Reason: Ptr(RefundReason("ANGRY")), Destination: &RefundDestination{}})
	expectIssues(t, err, "reason", "destination.address", "destination.network")

	// Capture is a POST without an idempotency key: never retried.
	m2 := newMockServer(t, errReply(503, "down", nil), okReply(mustJSON(t, paymentFixture)))
	client2, _ := newTestClient(t, m2)
	if _, err := client2.Payments.Capture(ctx(), "pay_1", WithIdempotencyKey("k")); err == nil || len(m2.Calls()) != 1 {
		t.Fatalf("capture is sent once: %v, %d calls", err, len(m2.Calls()))
	}
}

const timelineFixture = `{"entries": [{"id": "evt_1", "type": "fallback.non_secure_started", "reason_code": null,
  "severity": "info", "actor": "system", "params": {}, "occurred_at": "2026-01-01T00:00:00.000Z",
  "refs": {"charge_id": "ch_1", "attempt_no": 1, "routing_plan_id": null, "ingest_event_id": null, "provider_identifier": "iyzico"},
  "default_text": {"title": "Retried without 3D Secure", "description": "The first attempt was declined."}}], "has_more": true}`

const methodsFixture = `{"methods": [
  {"method_key": "card:visa", "kind": "card", "label": "Visa", "customer_actions": ["three_ds", "none"], "customer_countries": null},
  {"method_key": "wallet:cash_app_pay", "kind": "wallet", "label": "Cash App Pay", "customer_actions": ["redirect", "qr"], "customer_countries": ["US"]}]}`

func TestPaymentsMethodsAndTimeline(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, methodsFixture)), okReply(mustJSON(t, timelineFixture)))
	client, _ := newTestClient(t, m)

	methods, err := client.Payments.Methods(ctx(), "pay_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payments/pay_1/methods", map[string]string{})
	if len(methods.Methods) != 2 || methods.Methods[0].CustomerCountries != nil || methods.Methods[1].Kind != PreferredMethodKindWallet {
		t.Fatalf("methods %+v", methods)
	}

	timeline, err := client.Payments.Timeline(ctx(), "pay_1", &PaymentTimelineParams{Limit: Int(10), StartingAfter: String("evt_0")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payments/pay_1/timeline", map[string]string{"limit": "10", "starting_after": "evt_0"})
	entry := timeline.Entries[0]
	if !timeline.HasMore || entry.Severity != TimelineEntrySeverityInfo || entry.Actor != TimelineEntryActorSystem ||
		*entry.Refs.AttemptNo != 1 || entry.Refs.RoutingPlanID != nil || entry.DefaultText.Title == "" {
		t.Fatalf("timeline %+v", timeline)
	}

	_, err = client.Payments.Timeline(ctx(), "pay_1", &PaymentTimelineParams{Limit: Int(101)})
	expectIssues(t, err, "limit")
}

func TestPaymentNextActionVariants(t *testing.T) {
	raw := `[{"type": "redirect", "url": "https://x"}, {"type": "qr", "data": "cashapp://pay/1", "expires_at": "2026-01-01T00:00:00.000Z"},
	  {"type": "push_transfer", "address": "So1anaAddr", "asset": "usdc", "network": "solana", "amount": "25.000000",
	   "expires_at": "2026-01-01T00:00:00.000Z", "memo": "42"}, {"type": "future_kind", "foo": 1}]`
	var actions []PaymentNextAction
	if err := json.Unmarshal([]byte(raw), &actions); err != nil {
		t.Fatal(err)
	}
	if *actions[0].URL != "https://x" || *actions[1].Data != "cashapp://pay/1" || actions[1].ExpiresAt == nil {
		t.Fatalf("actions %+v", actions)
	}
	push := actions[2]
	if push.Type != PaymentNextActionTypePushTransfer || *push.Amount != "25.000000" || *push.Memo != "42" || *push.Network != "solana" {
		t.Fatalf("push %+v", push)
	}
	if actions[3].Type != "future_kind" {
		t.Fatal("unknown types still decode")
	}
}

func TestPublicPayments(t *testing.T) {
	m := newMockServer(t,
		okReply(mustJSON(t, paymentFixture)),
		errReply(502, "bad gateway", nil), confirmReply(t),
		okReply(mustJSON(t, methodsFixture)),
		okReply(mustJSON(t, timelineFixture)),
	)
	client := newTestPublicClient(t, m)

	if _, err := client.Payments.Get(ctx(), "pay_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payments/pay_1", map[string]string{})
	if m.Last().Header.Get("Authorization") != "Bearer pk_test_123" {
		t.Fatal("publishable key")
	}

	if _, err := client.Payments.Confirm(ctx(), "pay_1", &PaymentConfirmParams{PaymentMethod: HostedCardPaymentMethod()}, WithIdempotencyKey("k2")); err != nil {
		t.Fatal(err)
	}
	calls := m.Calls()
	if len(calls) != 3 {
		t.Fatalf("confirm with a key is retried: %d calls", len(calls))
	}
	expectCall(t, calls[2], "POST", "/v1/payments/pay_1/confirm", map[string]string{})
	if string(calls[2].Body) != `{"payment_method":{"type":"card","hosted":true}}` || calls[2].Header.Get("Idempotency-Key") != "k2" {
		t.Fatalf("confirm %s", calls[2].Body)
	}

	if _, err := client.Payments.Methods(ctx(), "pay_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payments/pay_1/methods", map[string]string{})
	if _, err := client.Payments.Timeline(ctx(), "pay_1", nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payments/pay_1/timeline", map[string]string{})

	_, err := client.Payments.Confirm(ctx(), "pay_1", nil)
	expectIssues(t, err, "payment_method")
}
