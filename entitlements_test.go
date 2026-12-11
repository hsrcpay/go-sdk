package hsrcpay

import (
	"testing"
	"time"
)

const entitlementsGrantFixture = `{
  "id": "grant_1", "account_id": "acc_1", "customer_id": "cus_1", "feature_id": "feat_1",
  "value": {"type": "boolean"}, "mode": "add", "reason": "trial", "starts_at": "2026-01-01T00:00:00.000Z",
  "expires_at": null, "created_by": null, "created_at": "2026-01-01T00:00:00.000Z",
  "updated_at": "2026-01-01T00:00:00.000Z"
}`

const creditLedgerEntryFixture = `{
  "id": "cle_1", "account_id": "acc_1", "customer_id": "cus_1", "feature_id": "feat_credit", "type": "GRANT",
  "amount": "100", "period_start": null, "expires_at": null, "source_type": "grant", "source_id": "grant_2",
  "idempotency_key": "grant_2", "created_at": "2026-01-01T00:00:00.000Z"
}`

func TestEntitlementsCheck(t *testing.T) {
	m := newMockServer(t,
		okReply(mustJSON(t, `{"allowed": true, "effective": {"type": "capacity", "limit": 5}, "usage": 2, "warning": "near_limit"}`)),
		okReply(mustJSON(t, `{"allowed": false, "code": "insufficient_credits", "effective": {"type": "credit", "amount": "10", "grant": "once"}, "usage": "0.5"}`)),
		okReply(mustJSON(t, `{"allowed": false, "code": "not_entitled", "effective": null, "usage": null}`)),
	)
	client, _ := newTestClient(t, m)

	result, err := client.Entitlements.Check(ctx(), &EntitlementCheckParams{
		AccountID: String("acc_1"), CustomerID: String("cus_1"), LookupKey: "seats", CurrentUsage: Int64(0),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/entitlements/check", map[string]string{"account_id": "acc_1"})
	if string(m.Last().Body) != `{"customer_id":"cus_1","lookup_key":"seats","current_usage":0}` {
		t.Fatalf("body %s", m.Last().Body)
	}
	if !result.Allowed || result.Code != nil || *result.Usage != "2" || *result.Warning != EntitlementWarningNearLimit ||
		*result.Effective.Limit.Count != 5 {
		t.Fatalf("decoded %+v", result)
	}

	result, err = client.Entitlements.Check(ctx(), &EntitlementCheckParams{
		CustomerExternalReference: String("u-42"), LookupKey: "ai-credits", Consume: Bool(true), IdempotencyKey: String("req-1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if body := m.Last().JSON(t); body["consume"] != true || body["idempotency_key"] != "req-1" || body["customer_external_reference"] != "u-42" {
		t.Fatalf("body %v", body)
	}
	if result.Allowed || *result.Code != EntitlementCheckCodeInsufficientCredits || *result.Usage != "0.5" || *result.Effective.Amount != "10" {
		t.Fatalf("decoded %+v", result)
	}

	result, err = client.Entitlements.Check(ctx(), &EntitlementCheckParams{CustomerID: String("cus_1"), LookupKey: "x"})
	if err != nil || result.Effective != nil || result.Usage != nil || *result.Code != EntitlementCheckCodeNotEntitled {
		t.Fatalf("decoded %+v %v", result, err)
	}

	_, err = client.Entitlements.Check(ctx(), &EntitlementCheckParams{
		CustomerID: String("cus_1"), CustomerExternalReference: String("u-42"), Quantity: Int64(0), CurrentUsage: Int64(-1), Consume: Bool(true),
	})
	billingCatalogExpectPaths(t, err, "customer_id", "lookup_key", "quantity", "current_usage", "idempotency_key")
	_, err = client.Entitlements.Check(ctx(), &EntitlementCheckParams{LookupKey: "x"})
	billingCatalogExpectPaths(t, err, "customer_id")
	if len(m.Calls()) != 3 {
		t.Fatal("invalid checks are not sent")
	}
}

func TestCustomerEntitlementsActive(t *testing.T) {
	resolved := map[string]any{
		"feature":   mustJSON(t, featuresFeatureFixture),
		"effective": map[string]any{"type": "boolean"},
		"sources":   []any{map[string]any{"type": "grant", "id": "grant_1", "value": map[string]any{"type": "boolean"}}},
	}
	m := newMockServer(t, okReply([]any{resolved}))
	client, _ := newTestClient(t, m)
	list, err := client.Customers.Entitlements.Active(ctx(), "cus_1", nil)
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/customers/cus_1/active-entitlements", map[string]string{})
	if len(list) != 1 || list[0].Feature.LookupKey != "seats" || list[0].Effective.Type != FeatureTypeBoolean ||
		list[0].Sources[0].Type != EntitlementSourceTypeGrant {
		t.Fatalf("decoded %+v", list)
	}
}

func TestEntitlementGrants(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, entitlementsGrantFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1}),
		pageReply([]any{mustJSON(t, entitlementsGrantFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1, "page": 2}),
		reply{status: 201, body: string(billingCatalogMarshal(t, map[string]any{"data": mustJSON(t, entitlementsGrantFixture)}))},
		okReply(mustJSON(t, entitlementsGrantFixture)),
	)
	client, _ := newTestClient(t, m)

	count := 0
	for grant, err := range client.Customers.Entitlements.Grants.ListAutoPaging(ctx(), "cus_1", &EntitlementGrantListParams{
		AccountID: String("acc_1"), PageParams: PageParams{Limit: Int(1)},
	}) {
		if err != nil {
			t.Fatal(err)
		}
		if grant.Mode != EntitlementGrantModeAdd || *grant.Reason != "trial" || grant.ExpiresAt != nil || grant.CreatedBy != nil {
			t.Fatalf("grant %+v", grant)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("got %d grants", count)
	}
	expectCall(t, m.Last(), "GET", "/v1/customers/cus_1/entitlement-grants", map[string]string{"account_id": "acc_1", "limit": "1", "page": "2"})

	starts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	expires := starts.Add(24 * time.Hour)
	_, err := client.Customers.Entitlements.Grants.Create(ctx(), "cus_1", &EntitlementGrantCreateParams{
		AccountID: String("acc_1"), FeatureID: "feat_1", Value: CreditEntitlement("50", CreditGrantOnce),
		Mode: Ptr(EntitlementGrantModeReplace), StartsAt: &starts, ExpiresAt: &expires,
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/customers/cus_1/entitlement-grants", map[string]string{"account_id": "acc_1"})
	want := `{"feature_id":"feat_1","value":{"type":"credit","amount":"50","grant":"once"},"mode":"replace","starts_at":"2026-01-01T00:00:00Z","expires_at":"2026-01-02T00:00:00Z"}`
	if string(m.Last().Body) != want {
		t.Fatalf("body %s", m.Last().Body)
	}

	if _, err := client.Customers.Entitlements.Grants.Revoke(ctx(), "cus_1", "grant_1", &CustomerEntitlementScopeParams{AccountID: String("acc_1")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/customers/cus_1/entitlement-grants/grant_1", map[string]string{"account_id": "acc_1"})
	if m.Last().Body != nil {
		t.Fatal("revoke sends no body")
	}

	_, err = client.Customers.Entitlements.Grants.Create(ctx(), "cus_1", &EntitlementGrantCreateParams{
		Value: EntitlementValue{Type: FeatureTypeCredit, Amount: String("1")}, Mode: Ptr(EntitlementGrantMode("merge")),
		Reason: String(""), StartsAt: &expires, ExpiresAt: &starts,
	})
	billingCatalogExpectPaths(t, err, "feature_id", "value.grant", "mode", "reason", "expires_at")
}

func TestCreditLedger(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, creditLedgerEntryFixture)}, nil),
		reply{status: 201, body: `{"success": true, "data": {"entries": [{"id": "cle_2", "amount": "-5", "source_id": null, "idempotency_key": "adj-1", "created_at": "2026-01-01T00:00:00.000Z"}], "balance": "95", "replayed": false}}`},
	)
	client, _ := newTestClient(t, m)

	page, err := client.Customers.Entitlements.CreditLedger.List(ctx(), "cus_1", &CreditLedgerListParams{Feature: String("ai-credits"), PageParams: PageParams{Limit: Int(100)}})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/customers/cus_1/credit-ledger", map[string]string{"feature": "ai-credits", "limit": "100"})
	if entry := page.Data[0]; entry.Amount != "100" || entry.Type != CreditLedgerEntryTypeGrant || *entry.SourceID != "grant_2" || entry.PeriodStart != nil {
		t.Fatalf("entry %+v", entry)
	}

	adjustment, err := client.Customers.Entitlements.CreditLedger.Adjust(ctx(), "cus_1", &CreditLedgerAdjustParams{
		AccountID: String("acc_1"), Feature: "ai-credits", Amount: "-5", Reason: "support refund", IdempotencyKey: "adj-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/customers/cus_1/credit-ledger/adjustments", map[string]string{"account_id": "acc_1"})
	if string(m.Last().Body) != `{"feature":"ai-credits","amount":"-5","reason":"support refund","idempotency_key":"adj-1"}` {
		t.Fatalf("body %s", m.Last().Body)
	}
	if adjustment.Balance != "95" || adjustment.Replayed || adjustment.Entries[0].Amount != "-5" || adjustment.Entries[0].SourceID != nil {
		t.Fatalf("adjustment %+v", adjustment)
	}

	_, err = client.Customers.Entitlements.CreditLedger.List(ctx(), "cus_1", &CreditLedgerListParams{Feature: String(""), PageParams: PageParams{Limit: Int(101)}})
	billingCatalogExpectPaths(t, err, "feature", "limit")
	for _, amount := range []string{"0", "-0.000", "1.0000000001", "abc", ""} {
		_, err = client.Customers.Entitlements.CreditLedger.Adjust(ctx(), "cus_1", &CreditLedgerAdjustParams{
			Feature: "f", Amount: amount, Reason: "valid reason", IdempotencyKey: "k",
		})
		billingCatalogExpectPaths(t, err, "amount")
	}
	_, err = client.Customers.Entitlements.CreditLedger.Adjust(ctx(), "cus_1", &CreditLedgerAdjustParams{Amount: "1", Reason: "  a ", IdempotencyKey: "has space"})
	billingCatalogExpectPaths(t, err, "feature", "reason", "idempotency_key")
	if len(m.Calls()) != 2 {
		t.Fatal("invalid calls are not sent")
	}
}
