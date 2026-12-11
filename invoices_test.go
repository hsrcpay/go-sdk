package hsrcpay

import (
	"errors"
	"testing"
)

const invoiceLineFixture = `{
  "id": "il_1", "invoice_id": "inv_1", "type": "usage", "description": "API calls", "quantity": null,
  "quantity_decimal": "1.5", "unit_amount": 1000, "amount": 1500, "currency": "TRY", "subscription_id": "sub_1",
  "subscription_item_id": "si_1", "price_id": "price_1", "period_start": "2026-01-01T00:00:00.000Z",
  "period_end": "2026-02-01T00:00:00.000Z", "meter_id": "mtr_1", "usage_quantity": 1500000000,
  "usage_period_start": "2026-01-01T00:00:00.000Z", "usage_period_end": "2026-02-01T00:00:00.000Z",
  "metadata": {}, "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const invoiceFixture = `{
  "id": "inv_1", "account_id": "acc_1", "customer_id": "cus_1", "subscription_id": null, "status": "open",
  "reason": "manual", "currency": "TRY", "subtotal": 1500, "tax_amount": 0, "discount_amount": -100,
  "credit_amount": 0, "total": 1400, "amount_due": 1400, "amount_paid": 0, "amount_remaining": 1400,
  "due_at": "2026-01-08T00:00:00.000Z", "finalized_at": "2026-01-01T00:00:00.000Z", "paid_at": null, "voided_at": null,
  "expired_at": null, "public_token": "pit_1", "hosted_url": "https://pay.example/i/pit_1", "pdf_url": null,
  "number": "INV-000001", "description": null, "collection_behavior": null, "overdue_at": null,
  "idempotency_key": null, "customer_snapshot": {"name": "Ada"}, "metadata": {},
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z", "lines": []
}`

func TestInvoicesCreate(t *testing.T) {
	inv := mustJSON(t, invoiceFixture)
	inv["lines"] = []any{mustJSON(t, invoiceLineFixture)}
	m := newMockServer(t, okReply(inv))
	client, _ := newTestClient(t, m)
	invoice, err := client.Invoices.Create(ctx(), &InvoiceCreateParams{
		AccountID:  String("acc_1"),
		CustomerID: "cus_1",
		Currency:   CurrencyTRY,
		Lines: []InvoiceLineItemCreateParams{
			{Type: InvoiceLineItemTypeCustom, Description: "Setup", Amount: 1500, Currency: CurrencyTRY},
			{Type: InvoiceLineItemTypeDiscount, Description: "Promo", Amount: -100, Currency: CurrencyTRY, Quantity: Int64(1)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/invoices", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if _, leaked := body["account_id"]; leaked {
		t.Fatal("account_id belongs in the query")
	}
	lines := body["lines"].([]any)
	first := lines[0].(map[string]any)
	if len(lines) != 2 || first["amount"] != float64(1500) || first["type"] != "custom" {
		t.Fatalf("lines %v", lines)
	}
	if _, sent := first["quantity"]; sent {
		t.Fatal("unset quantity is left out")
	}
	if invoice.DiscountAmount != -100 || *invoice.Number != "INV-000001" || invoice.CustomerSnapshot["name"] != "Ada" {
		t.Fatalf("decoded %+v", invoice)
	}
	line := invoice.Lines[0]
	if line.Quantity != nil || *line.QuantityDecimal != "1.5" || *line.UsageQuantity != 1500000000 || *line.MeterID != "mtr_1" {
		t.Fatalf("line %+v", line)
	}
}

func TestInvoicesCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Invoices.Create(ctx(), &InvoiceCreateParams{
		Reason: Ptr(InvoiceReason("gift")),
		Lines:  []InvoiceLineItemCreateParams{{Type: "fee", Currency: "ABC"}},
	})
	paths := checkoutIssuePaths(t, err)
	for _, p := range []string{"customer_id", "currency", "reason", "lines.0.type", "lines.0.currency"} {
		if !paths[p] {
			t.Errorf("missing issue for %s in %v", p, paths)
		}
	}
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestInvoicesReadUpdateDeleteTransitions(t *testing.T) {
	inv := mustJSON(t, invoiceFixture)
	m := newMockServer(t, okReply(inv), pageReply([]any{inv}, nil), okReply(inv))
	client, _ := newTestClient(t, m)

	if _, err := client.Invoices.Get(ctx(), "inv_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/invoices/inv_1", map[string]string{})

	if _, err := client.Invoices.List(ctx(), &InvoiceListParams{Status: Ptr(InvoiceStatusOpen), AccountID: String("acc_1")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/invoices", map[string]string{"status": "open", "account_id": "acc_1"})

	if _, err := client.Invoices.Update(ctx(), "inv_1", &InvoiceUpdateParams{
		Description: Value("January"), CollectionBehavior: Null[InvoiceCollectionBehavior](),
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/invoices/inv_1", nil)
	if string(m.Last().Body) != `{"invoice":{"description":"January","collection_behavior":null}}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	for _, tc := range []struct {
		name string
		run  func() (*Invoice, error)
		path string
	}{
		{"finalize", func() (*Invoice, error) { return client.Invoices.Finalize(ctx(), "inv_1") }, "/v1/invoices/inv_1/finalize"},
		{"mark-paid", func() (*Invoice, error) { return client.Invoices.MarkPaid(ctx(), "inv_1") }, "/v1/invoices/inv_1/mark-paid"},
		{"mark-uncollectible", func() (*Invoice, error) { return client.Invoices.MarkUncollectible(ctx(), "inv_1") }, "/v1/invoices/inv_1/mark-uncollectible"},
		{"void", func() (*Invoice, error) { return client.Invoices.Void(ctx(), "inv_1") }, "/v1/invoices/inv_1/void"},
	} {
		if _, err := tc.run(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		expectCall(t, m.Last(), "POST", tc.path, map[string]string{})
		if m.Last().Body != nil {
			t.Fatalf("%s sends no body", tc.name)
		}
	}

	calls := len(m.Calls())
	_, err := client.Invoices.Update(ctx(), "inv_1", &InvoiceUpdateParams{CollectionBehavior: Value(InvoiceCollectionBehavior("post"))})
	if paths := checkoutIssuePaths(t, err); !paths["collection_behavior"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.Invoices.List(ctx(), &InvoiceListParams{Status: Ptr(InvoiceStatus("late"))})
	if paths := checkoutIssuePaths(t, err); !paths["status"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != calls {
		t.Fatal("invalid params are not sent")
	}
}

func TestInvoicesDeleteAnswers204(t *testing.T) {
	m := newMockServer(t, reply{status: 204})
	client, _ := newTestClient(t, m)
	if err := client.Invoices.Delete(ctx(), "inv_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/invoices/inv_1", map[string]string{})
}

func TestInvoicesListAutoPaging(t *testing.T) {
	first := mustJSON(t, invoiceFixture)
	second := mustJSON(t, invoiceFixture)
	second["id"] = "inv_2"
	m := newMockServer(t,
		pageReply([]any{first}, map[string]int{"page": 1, "pages": 2, "total": 2, "limit": 1}),
		pageReply([]any{second}, map[string]int{"page": 2, "pages": 2, "total": 2, "limit": 1}),
	)
	client, _ := newTestClient(t, m)
	var ids []string
	for invoice, err := range client.Invoices.ListAutoPaging(ctx(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, invoice.ID)
	}
	if len(ids) != 2 || ids[1] != "inv_2" {
		t.Fatalf("ids %v", ids)
	}
}

func TestInvoiceLines(t *testing.T) {
	line := mustJSON(t, invoiceLineFixture)
	m := newMockServer(t, okReply(line), okReply(line), reply{status: 204})
	client, _ := newTestClient(t, m)

	added, err := client.Invoices.Lines.Add(ctx(), "inv_1", &InvoiceLineItemParams{
		Type: InvoiceLineItemTypeTax, Description: "VAT", Amount: 200, Currency: CurrencyTRY, UnitAmount: Int64(200),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/invoices/inv_1/lines", map[string]string{})
	body := m.Last().JSON(t)
	if body["type"] != "tax" || body["unit_amount"] != float64(200) || len(body) != 5 {
		t.Fatalf("body %v", body)
	}
	if added.ID != "il_1" {
		t.Fatalf("added %+v", added)
	}

	if _, err := client.Invoices.Lines.Update(ctx(), "inv_1", "il_1", &InvoiceLineItemUpdateParams{
		Description: String("VAT 20%"), Amount: Int64(240), PriceID: Null[string](), Quantity: Value(int64(2)),
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/invoices/inv_1/lines/il_1", map[string]string{})
	if string(m.Last().Body) != `{"line":{"description":"VAT 20%","quantity":2,"amount":240,"price_id":null}}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	if err := client.Invoices.Lines.Remove(ctx(), "inv_1", "il_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/invoices/inv_1/lines/il_1", map[string]string{})

	calls := len(m.Calls())
	_, err = client.Invoices.Lines.Add(ctx(), "inv_1", &InvoiceLineItemParams{Description: "x"})
	if paths := checkoutIssuePaths(t, err); !paths["type"] || !paths["currency"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.Invoices.Lines.Update(ctx(), "inv_1", "il_1", &InvoiceLineItemUpdateParams{Type: Ptr(InvoiceLineItemType("fee"))})
	if paths := checkoutIssuePaths(t, err); !paths["type"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != calls {
		t.Fatal("invalid params are not sent")
	}
}

func TestInvoiceLineRefusalBareCode(t *testing.T) {
	m := newMockServer(t, reply{status: 409, body: `{"code":"invoice_not_draft"}`})
	client, _ := newTestClient(t, m)
	err := client.Invoices.Lines.Remove(ctx(), "inv_1", "il_1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 409 || apiErr.ErrorCode != "invoice_not_draft" {
		t.Fatalf("want a 409 invoice_not_draft, got %v", err)
	}
	if len(m.Calls()) != 1 {
		t.Fatal("a 409 is not retried")
	}
}
