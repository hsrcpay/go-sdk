package hsrcpay

import "testing"

const customerCreditBalanceFixture = `{
  "id": "ccb_1", "customer_id": "cus_1", "currency": "USD", "amount": "1500",
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const customerCreditTransactionFixture = `{
  "id": "cct_1", "customer_id": "cus_1", "credit_balance_id": "ccb_1", "currency": "USD", "amount": "-500",
  "type": "APPLY", "reason": null, "subscription_change_id": null, "invoice_id": "inv_1",
  "invoice_line_item_id": "ili_1", "metadata": {}, "created_at": "2026-01-01T00:00:00.000Z"
}`

func TestCustomerCreditsReads(t *testing.T) {
	m := newMockServer(t,
		okReply([]any{mustJSON(t, customerCreditBalanceFixture)}),
		pageReply([]any{mustJSON(t, customerCreditTransactionFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1}),
		pageReply([]any{mustJSON(t, customerCreditTransactionFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1, "page": 2}),
	)
	client, _ := newTestClient(t, m)

	balances, err := client.Customers.Credits.Balance(ctx(), "cus_1", &CustomerCreditBalanceParams{Currency: Ptr(CurrencyUSD)})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/customers/cus_1/credits/balance", map[string]string{"currency": "USD"})
	if len(balances) != 1 || balances[0].Amount != 1500 || balances[0].Currency != CurrencyUSD {
		t.Fatalf("balances %+v", balances)
	}

	count := 0
	for transaction, err := range client.Customers.Credits.TransactionsAutoPaging(ctx(), "cus_1", &CustomerCreditTransactionListParams{
		Type: Ptr(CustomerCreditTransactionTypeApply), PageParams: PageParams{Limit: Int(1)},
	}) {
		if err != nil {
			t.Fatal(err)
		}
		if transaction.Amount != -500 || transaction.Reason != nil || *transaction.InvoiceID != "inv_1" || transaction.Type != CustomerCreditTransactionTypeApply {
			t.Fatalf("transaction %+v", transaction)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("got %d transactions", count)
	}
	expectCall(t, m.Last(), "GET", "/v1/customers/cus_1/credits/transactions", map[string]string{"type": "APPLY", "limit": "1", "page": "2"})

	_, err = client.Customers.Credits.Balance(ctx(), "cus_1", &CustomerCreditBalanceParams{Currency: Ptr(Currency("JPY"))})
	billingCatalogExpectPaths(t, err, "currency")
	_, err = client.Customers.Credits.Transactions(ctx(), "cus_1", &CustomerCreditTransactionListParams{Type: Ptr(CustomerCreditTransactionType("REFUND"))})
	billingCatalogExpectPaths(t, err, "type")
}

func TestCustomerCreditsMutations(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, customerCreditTransactionFixture)))
	client, _ := newTestClient(t, m)

	_, err := client.Customers.Credits.Issue(ctx(), "cus_1", &CustomerCreditIssueParams{
		Currency: CurrencyUSD, Amount: 500, Reason: CustomerCreditReasonManual, Metadata: Metadata{"note": "goodwill"},
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/customers/cus_1/credits/issue", map[string]string{})
	if string(m.Last().Body) != `{"currency":"USD","amount":500,"reason":"MANUAL","metadata":{"note":"goodwill"}}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	if _, err := client.Customers.Credits.Apply(ctx(), "cus_1", &CustomerCreditApplyParams{InvoiceID: "inv_1", MaxAmount: Int64(300)}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/customers/cus_1/credits/apply", nil)
	if string(m.Last().Body) != `{"invoice_id":"inv_1","max_amount":300}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	if _, err := client.Customers.Credits.Adjust(ctx(), "cus_1", &CustomerCreditAdjustParams{Currency: CurrencyTRY, Amount: -100}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/customers/cus_1/credits/adjust", nil)
	if string(m.Last().Body) != `{"currency":"TRY","amount":-100}` {
		t.Fatalf("body %s", m.Last().Body)
	}
	if len(m.Calls()) != 3 {
		t.Fatal("one call each")
	}
}

func TestCustomerCreditsMutationsAreNotRetried(t *testing.T) {
	m := newMockServer(t, errReply(503, "unavailable", nil))
	client, _ := newTestClient(t, m)
	_, err := client.Customers.Credits.Issue(ctx(), "cus_1", &CustomerCreditIssueParams{Currency: CurrencyUSD, Amount: 1, Reason: CustomerCreditReasonManual},
		WithIdempotencyKey("k1"))
	if Classify(err).StatusCode != 503 || len(m.Calls()) != 1 {
		t.Fatalf("issue does not honor Idempotency-Key, so it is sent once: %v, %d calls", err, len(m.Calls()))
	}
}

func TestCustomerCreditsValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Customers.Credits.Issue(ctx(), "cus_1", &CustomerCreditIssueParams{Currency: "JPY", Amount: 0, SubscriptionChangeID: String("")})
	billingCatalogExpectPaths(t, err, "currency", "amount", "reason", "subscription_change_id")
	_, err = client.Customers.Credits.Apply(ctx(), "cus_1", &CustomerCreditApplyParams{MaxAmount: Int64(0)})
	billingCatalogExpectPaths(t, err, "invoice_id", "max_amount")
	_, err = client.Customers.Credits.Adjust(ctx(), "cus_1", &CustomerCreditAdjustParams{Reason: Ptr(CustomerCreditReason("GIFT"))})
	billingCatalogExpectPaths(t, err, "currency", "amount", "reason")
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}
