package hsrcpay

import (
	"strings"
	"testing"
	"time"
)

const disputeFixture = `{
  "id": "dp_1", "account_id": "acc_1", "payment_id": "pay_1", "charge_id": "ch_1", "amount": 2500, "currency": "TRY",
  "reason": "general", "status": "needs_response", "evidence": {"customer_name": "Ada"},
  "evidence_due_by": "2026-01-08T00:00:00.000Z", "provider_reference": null, "metadata": {"case": "7"},
  "submitted_at": null, "closed_at": null,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

func TestDisputesReadAndList(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, disputeFixture)}, nil),
		okReply(mustJSON(t, disputeFixture)),
	)
	client, _ := newTestClient(t, m)

	count := 0
	for d, err := range client.Disputes.ListAutoPaging(ctx(), &DisputeListParams{Status: Ptr(DisputeStatusNeedsResponse), PaymentID: String("pay_1")}) {
		if err != nil {
			t.Fatal(err)
		}
		if d.Reason != DisputeReasonGeneral {
			t.Fatalf("dispute %+v", d)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("count %d", count)
	}
	expectCall(t, m.Last(), "GET", "/v1/disputes", map[string]string{"status": "needs_response", "payment_id": "pay_1", "page": "1"})

	dispute, err := client.Disputes.Get(ctx(), "dp_1", &DisputeAccountParams{AccountID: String("acc_1")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/disputes/dp_1", map[string]string{"account_id": "acc_1"})
	if dispute.Status != DisputeStatusNeedsResponse || *dispute.Evidence.CustomerName != "Ada" || dispute.Evidence.ShippingDate != nil ||
		dispute.Metadata["case"] != "7" || !dispute.EvidenceDueBy.Equal(time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)) || dispute.SubmittedAt != nil {
		t.Fatalf("dispute %+v", dispute)
	}

	_, err = client.Disputes.List(ctx(), &DisputeListParams{Status: Ptr(DisputeStatus("open"))})
	expectIssues(t, err, "status")
}

func TestDisputesUpdateAccept(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, disputeFixture)))
	client, _ := newTestClient(t, m)

	if _, err := client.Disputes.Update(ctx(), "dp_1", &DisputeUpdateParams{
		AccountID: String("acc_1"),
		Evidence:  &DisputeEvidenceParams{ShippingCarrier: String("UPS"), RefundPolicy: String("")},
		Metadata:  map[string]string{"case": "7"},
		Submit:    Bool(true),
	}); err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "PATCH", "/v1/disputes/dp_1", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	evidence := body["evidence"].(map[string]any)
	if _, leaked := body["account_id"]; leaked || body["submit"] != true || evidence["shipping_carrier"] != "UPS" || evidence["refund_policy"] != "" || len(evidence) != 2 {
		t.Fatalf("body %v", body)
	}

	if _, err := client.Disputes.Accept(ctx(), "dp_1", nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/disputes/dp_1/accept", map[string]string{})
	if string(m.Last().Body) != "{}" {
		t.Fatalf("accept sends {}: %s", m.Last().Body)
	}

	_, err := client.Disputes.Update(ctx(), "dp_1", &DisputeUpdateParams{Evidence: &DisputeEvidenceParams{
		CustomerName:       String(strings.Repeat("a", DisputeEvidenceReferenceMax+1)),
		UncategorizedText:  String(strings.Repeat("b", DisputeEvidenceTextMax+1)),
		ProductDescription: String("  " + strings.Repeat("c", DisputeEvidenceTextMax) + "  "),
	}})
	paths := validationPaths(t, err)
	if !paths["evidence.customer_name"] || !paths["evidence.uncategorized_text"] || paths["evidence.product_description"] {
		t.Fatalf("issues %v", err)
	}
}

func TestDisputesTestMode(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, disputeFixture)))
	client, _ := newTestClient(t, m)

	if _, err := client.Disputes.CreateTest(ctx(), &DisputeCreateTestParams{
		AccountID: String("acc_1"), PaymentID: "pay_1", Reason: Ptr(DisputeReasonFraudulent), Amount: Int64(1000),
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/disputes", map[string]string{"account_id": "acc_1"})
	body := m.Last().JSON(t)
	if _, leaked := body["account_id"]; leaked || body["payment_id"] != "pay_1" || body["reason"] != "fraudulent" || body["amount"] != float64(1000) {
		t.Fatalf("body %v", body)
	}

	if _, err := client.Disputes.CloseTest(ctx(), "dp_1", &DisputeCloseTestParams{Outcome: DisputeOutcomeWon}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/disputes/dp_1/close", map[string]string{})
	if string(m.Last().Body) != `{"outcome":"won"}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	_, err := client.Disputes.CreateTest(ctx(), &DisputeCreateTestParams{Reason: Ptr(DisputeReason("bored")), Amount: Int64(0)})
	expectIssues(t, err, "payment_id", "reason", "amount")
	_, err = client.Disputes.CloseTest(ctx(), "dp_1", nil)
	expectIssues(t, err, "outcome")
	_, err = client.Disputes.CloseTest(ctx(), "dp_1", &DisputeCloseTestParams{Outcome: "draw"})
	expectIssues(t, err, "outcome")
}
