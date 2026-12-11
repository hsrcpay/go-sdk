package hsrcpay

import "testing"

const paymentsSummaryFixture = `{
  "start": "2026-01-01", "end": "2026-01-01",
  "currencies": [{"currency": "USD", "gross_volume": 5000, "payment_count": 4, "refunded_amount": 1000,
    "refund_count": 1, "disputed_amount": 0, "dispute_count": 0, "dispute_lost_amount": 0, "net_volume": 4000,
    "series": [{"date": "2026-01-01", "gross_volume": 5000, "refunded_amount": 1000, "net_volume": 4000, "payment_count": 4}]}]
}`

const reportExportFixture = `{
  "type": "payments", "filename": "payments-2026-01-01.csv", "content_type": "text/csv",
  "content": "id,amount\npay_1,1000\n", "row_count": 1
}`

func TestReportsPaymentsSummary(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, paymentsSummaryFixture)))
	client, _ := newTestClient(t, m)

	if _, err := client.Reports.PaymentsSummary(ctx(), nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/reports/payments-summary", map[string]string{})

	summary, err := client.Reports.PaymentsSummary(ctx(), &ReportPaymentsSummaryParams{
		AccountID: String("acc_1"), From: String("2026-01-01"), To: String("2026-01-31"), Currency: Ptr(CurrencyUSD),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/reports/payments-summary", map[string]string{
		"account_id": "acc_1", "from": "2026-01-01", "to": "2026-01-31", "currency": "USD",
	})
	usd := summary.Currencies[0]
	if summary.Start != "2026-01-01" || usd.Currency != CurrencyUSD || usd.NetVolume != 4000 || usd.Series[0].PaymentCount != 4 {
		t.Fatalf("summary %+v", summary)
	}
}

func TestReportsExport(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, reportExportFixture)))
	client, _ := newTestClient(t, m)
	export, err := client.Reports.Export(ctx(), &ReportExportParams{AccountID: String("acc_1"), Type: ReportTypePayments, From: String("2026-01-01")})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/reports/export", map[string]string{"account_id": "acc_1"})
	if body := call.JSON(t); len(body) != 2 || body["type"] != "payments" || body["from"] != "2026-01-01" {
		t.Fatalf("account_id belongs in the query: %v", body)
	}
	if export.RowCount != 1 || export.Type != ReportTypePayments || export.Content == "" {
		t.Fatalf("export %+v", export)
	}
}

func TestReportsValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Reports.Export(ctx(), &ReportExportParams{Type: "invoices", From: String("2026-02-01"), To: String("2026-01-01")})
	paymentMethodsExpectIssues(t, m, err, "type", "from")
	_, err = client.Reports.PaymentsSummary(ctx(), &ReportPaymentsSummaryParams{
		From: String("2025-01-01"), To: String("2026-01-02"), Currency: Ptr(Currency("JPY")),
	})
	paymentMethodsExpectIssues(t, m, err, "to", "currency")
	_, err = client.Reports.PaymentsSummary(ctx(), &ReportPaymentsSummaryParams{From: String("01/02/2026")})
	paymentMethodsExpectIssues(t, m, err, "from")
	// 366 days, both ends included, is the longest range.
	m2 := newMockServer(t, okReply(mustJSON(t, paymentsSummaryFixture)))
	client2, _ := newTestClient(t, m2)
	if _, err := client2.Reports.PaymentsSummary(ctx(), &ReportPaymentsSummaryParams{From: String("2024-01-01"), To: String("2024-12-31")}); err != nil {
		t.Fatalf("366 days are allowed: %v", err)
	}
}
