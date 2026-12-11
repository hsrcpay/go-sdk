package hsrcpay

import "testing"

func TestTransactionsGet(t *testing.T) {
	transaction := map[string]any{
		"payment": paymentWith(t, map[string]any{"status": "SUCCEEDED", "routing_origin": "AUTOPILOT", "charges": []any{mustJSON(t, chargeFixture)}}),
		"payment_methods": []any{mustJSON(t, `{"object": "payment_method", "id": "pm_1", "account_id": "acc_1",
		  "customer_id": null, "kind": "card", "method_key": "card:visa", "display_brand": "visa", "display_suffix": "1111",
		  "status": "ACTIVE", "is_guest": true, "country": "TR",
		  "details": {"brand": "visa", "acceptance_networks": ["visa"], "funding": "credit", "exp_month": 12, "exp_year": 2030},
		  "metadata": {}, "deleted": false, "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}`)},
		"payment_provider_configs": []any{mustJSON(t, `{"object": "payment_provider_config", "id": "ppc_1", "account_id": "acc_1",
		  "name": "Iyzico TR", "provider_identifier": "iyzico", "status": "active", "deleted": false,
		  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}`)},
		"payment_providers": []any{map[string]any{"object": "payment_provider", "identifier": "iyzico", "name": "iyzico"}},
	}
	m := newMockServer(t, okReply(transaction))
	client, _ := newTestClient(t, m)

	got, err := client.Transactions.Get(ctx(), "pay_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/transactions/pay_1", map[string]string{})
	if got.Payment.Status != PaymentStatusSucceeded || len(got.Payment.Charges) != 1 {
		t.Fatalf("payment %+v", got.Payment)
	}
	pm := got.PaymentMethods[0]
	if pm.Kind != PreferredMethodKindCard || pm.Status != "ACTIVE" || *pm.DisplaySuffix != "1111" || pm.SavePreference != nil || pm.Details["funding"] != "credit" {
		t.Fatalf("method %+v", pm)
	}
	if got.PaymentProviderConfigs[0].Name != "Iyzico TR" || got.PaymentProviders[0].Identifier != "iyzico" {
		t.Fatalf("configs %+v providers %+v", got.PaymentProviderConfigs, got.PaymentProviders)
	}

	if _, err := client.Transactions.Get(ctx(), " "); !IsKind(err, ErrorKindValidation) {
		t.Fatalf("an empty id is rejected, got %v", err)
	}
}
