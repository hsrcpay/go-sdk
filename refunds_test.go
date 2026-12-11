package hsrcpay

import "testing"

const refundFixture = `{
  "object": "refund", "id": "ref_1", "charge_id": "ch_1", "status": "COMPLETED", "reason": "DEFAULT",
  "reason_other": null, "metadata": null, "amount": 2500, "currency": "TRY", "destination": null, "asset_amount": null,
  "rate": null, "provider_quote_id": null, "overpay_return": false,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

func TestRefunds(t *testing.T) {
	crypto := mustJSON(t, refundFixture)
	crypto["destination"] = map[string]any{"address": "So1ana", "network": "solana", "asset": "usdc"}
	crypto["asset_amount"] = "5.000000"
	crypto["overpay_return"] = true
	crypto["metadata"] = map[string]any{"ticket": "T-1"}
	m := newMockServer(t,
		okReply(mustJSON(t, refundFixture)),
		pageReply([]any{crypto}, map[string]int{"total": 1}),
	)
	client, _ := newTestClient(t, m)

	refund, err := client.Refunds.Get(ctx(), "ref_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/refunds/ref_1", map[string]string{})
	if refund.Status != RefundStatusCompleted || refund.Reason != RefundReasonDefault || refund.Metadata != nil || refund.Destination != nil || refund.Amount != 2500 {
		t.Fatalf("refund %+v", refund)
	}

	var got []Refund
	for r, err := range client.Refunds.ListAutoPaging(ctx(), &RefundListParams{PaymentID: String("pay_1"), ChargeID: String("ch_1")}) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	expectCall(t, m.Last(), "GET", "/v1/refunds", map[string]string{"payment_id": "pay_1", "charge_id": "ch_1", "page": "1"})
	if len(got) != 1 || !got[0].OverpayReturn || *got[0].Destination.Asset != "usdc" || got[0].Destination.Memo != nil || got[0].Metadata["ticket"] != "T-1" {
		t.Fatalf("refunds %+v", got)
	}

	_, err = client.Refunds.List(ctx(), &RefundListParams{PageParams: PageParams{Page: Int(-2)}})
	expectIssues(t, err, "page")
}
