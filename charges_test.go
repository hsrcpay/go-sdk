package hsrcpay

import (
	"testing"
)

const attemptDetailsFixture = `{
  "authorizations": [{"object": "charge_authorization", "id": "auth_1", "payment_id": "pay_1", "charge_id": "ch_1",
    "status": "AUTHORIZED", "amount": 2500, "currency": "TRY", "error": null,
    "auth_code": "123456", "rrn": "000111", "stan": "222", "host_response_code": "00", "response_code": "00",
    "response_message": "Approved", "provider_reference": "ref_1", "eci": "05", "cavv": null, "xid": null,
    "md_status": "1", "transaction_id": null, "ds_trans_id": null, "acs_trans_id": null, "three_ds_version": "2.2.0",
    "trans_status": "Y", "authentication_value": null, "liability_shift": true, "enrolled": "Y",
    "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}],
  "captures": [{"object": "charge_capture", "id": "cap_1", "payment_id": "pay_1", "charge_id": "ch_1", "amount": 2500,
    "currency": "TRY", "status": "COMPLETED", "authorization_id": "auth_1", "auth_code": "123456", "rrn": "000111",
    "stan": "222", "host_response_code": "00", "response_code": "00", "response_message": "Approved",
    "provider_reference": "ref_1", "eci": "05", "cavv": null, "xid": null, "md_status": "1", "transaction_id": null,
    "ds_trans_id": null, "acs_trans_id": null, "three_ds_version": "2.2.0", "trans_status": "Y",
    "authentication_value": null, "liability_shift": true, "enrolled": null,
    "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}],
  "three_ds_challenges": [{"object": "charge_three_ds_challenge", "id": "tds_1", "payment_id": "pay_1", "charge_id": "ch_1",
    "status": "AUTHENTICATED", "error_code": null, "error_message": null, "hsrcpay_comment": null,
    "provider_reference": "ref_1", "eci": "05", "cavv": null, "xid": null, "md_status": "1", "transaction_id": null,
    "ds_trans_id": null, "acs_trans_id": null, "three_ds_version": "2.2.0", "trans_status": "Y",
    "authentication_value": null, "liability_shift": true, "enrolled": "Y",
    "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}]
}`

func TestChargesGet(t *testing.T) {
	detailed := mustJSON(t, chargeFixture)
	detailed["attempt_details"] = mustJSON(t, attemptDetailsFixture)
	crypto := mustJSON(t, chargeFixture)
	crypto["status"] = "UNDERPAID"
	crypto["decline_class"] = "soft"
	crypto["quote"] = map[string]any{"asset": "usdc", "network": "solana", "asset_amount": "25.000000", "rate": "1.00",
		"expires_at": "2026-01-01T00:00:00.000Z", "provider_quote_id": "q_1", "received_amount": "20.000000"}
	m := newMockServer(t, okReply(detailed), okReply(crypto))
	client, _ := newTestClient(t, m)

	charge, err := client.Charges.Get(ctx(), "ch_1", &ChargeRetrieveParams{IncludeAttemptDetails: true})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/charges/ch_1", map[string]string{"include_attempt_details": "true"})
	if charge.Status != ChargeStatusCaptured || charge.Operation != ChargeOperationSale || charge.CaptureMode != ChargeCaptureModeNative ||
		*charge.RoutingOrigin != RoutingOriginAutopilot || charge.Security != nil || charge.Quote != nil || charge.SupersededAt != nil {
		t.Fatalf("charge %+v", charge)
	}
	if charge.Execution["configId"] != "ppc_1" || charge.Attempt.Retryable || charge.CompletedAt == nil {
		t.Fatalf("charge %+v", charge)
	}
	details := charge.AttemptDetails
	if details == nil || details.Authorizations[0].AuthCode == nil || *details.Authorizations[0].AuthCode != "123456" ||
		!*details.Authorizations[0].LiabilityShift || *details.Authorizations[0].Amount != 2500 {
		t.Fatalf("details %+v", details)
	}
	if details.Captures[0].Status != "COMPLETED" || *details.Captures[0].AuthorizationID != "auth_1" || details.ThreeDsChallenges[0].Status != "AUTHENTICATED" {
		t.Fatalf("details %+v", details)
	}

	charge, err = client.Charges.Get(ctx(), "ch_1", nil)
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/charges/ch_1", map[string]string{})
	if charge.Status != ChargeStatusUnderpaid || *charge.DeclineClass != DeclineClassSoft || *charge.Quote.ReceivedAmount != "20.000000" || charge.AttemptDetails != nil {
		t.Fatalf("crypto charge %+v", charge)
	}
}

func TestChargesList(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, chargeFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1}),
		pageReply([]any{mustJSON(t, chargeFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1, "page": 2}),
	)
	client, _ := newTestClient(t, m)
	count := 0
	for _, err := range client.Charges.ListAutoPaging(ctx(), &ChargeListParams{AccountID: String("acc_1"), PageParams: PageParams{Limit: Int(1)}}) {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("count %d", count)
	}
	expectCall(t, m.Last(), "GET", "/v1/charges", map[string]string{"account_id": "acc_1", "limit": "1", "page": "2"})

	_, err := client.Charges.List(ctx(), &ChargeListParams{PageParams: PageParams{Limit: Int(-1)}})
	expectIssues(t, err, "limit")
}
