package hsrcpay

import (
	"errors"
	"testing"
)

// paymentMethodsExpectIssues checks that err is a ValidationError naming every path, and that nothing was sent.
func paymentMethodsExpectIssues(t *testing.T, m *mockServer, err error, paths ...string) {
	t.Helper()
	var valErr *ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	got := map[string]bool{}
	for _, issue := range valErr.Issues {
		got[issue.Path] = true
	}
	for _, p := range paths {
		if !got[p] {
			t.Errorf("missing issue for %q in %v", p, valErr.Issues)
		}
	}
	if len(m.Calls()) != 0 {
		t.Fatalf("nothing is sent on a validation error, got %d calls", len(m.Calls()))
	}
}

const paymentMethodFixture = `{
  "object": "payment_method", "id": "pm_1", "account_id": "acc_1", "customer_id": "cus_1", "kind": "card",
  "method_key": "card:visa", "display_brand": "visa", "display_suffix": "1111", "status": "ACTIVE",
  "is_guest": false, "country": "TR",
  "details": {"brand": "visa", "acceptance_networks": ["visa"], "funding": "credit", "issuer": "Test Bank",
    "iin": 411111, "exp_month": 12, "exp_year": 2030, "holder_name_masked": "A*** L****"},
  "save_preference": {"requested": true, "affected": true},
  "fingerprint": "fp_1", "second_fingerprint": null, "metadata": {"order": "42"}, "deleted": false,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const cryptoPaymentMethodFixture = `{
  "object": "payment_method", "id": "pm_2", "account_id": "acc_1", "customer_id": null, "kind": "crypto",
  "method_key": "crypto:usdc@solana", "display_brand": "usdc", "display_suffix": "x9Qa", "status": "ACTIVE",
  "is_guest": false, "country": null,
  "details": {"asset": "usdc", "network": "solana", "payer_address": null, "refund_address": "So1x9Qa"},
  "fingerprint": null, "second_fingerprint": null, "metadata": {}, "deleted": false,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

func TestPaymentMethodsCreateWallet(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, cryptoPaymentMethodFixture)))
	client, _ := newTestClient(t, m)
	params := NewWalletPaymentMethod(WalletBrandCashAppPay)
	params.Cashtag = String("$ada")
	params.AccountID = String("acc_1")
	params.CustomerID = String("cus_1")
	if _, err := client.PaymentMethods.Create(ctx(), params); err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/payment-methods", map[string]string{})
	body := call.JSON(t)
	if body["kind"] != "wallet" || body["brand"] != "cash_app_pay" || body["cashtag"] != "$ada" || body["account_id"] != "acc_1" {
		t.Fatalf("account_id goes in the body here: %v", body)
	}
	for _, absent := range []string{"asset", "network", "handle", "metadata"} {
		if _, sent := body[absent]; sent {
			t.Fatalf("%s must not be sent: %v", absent, body)
		}
	}
}

func TestPaymentMethodsCreateCrypto(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, cryptoPaymentMethodFixture)))
	client, _ := newTestClient(t, m)
	params := NewCryptoPaymentMethod("usdc", "solana")
	params.RefundAddress = String("So1x9Qa")
	pm, err := client.PaymentMethods.Create(ctx(), params)
	if err != nil {
		t.Fatal(err)
	}
	body := m.Last().JSON(t)
	if len(body) != 4 || body["kind"] != "crypto" || body["asset"] != "usdc" || body["network"] != "solana" {
		t.Fatalf("body %v", body)
	}
	crypto, ok := pm.Crypto()
	if !ok || crypto.Asset != "usdc" || crypto.PayerAddress != nil || *crypto.RefundAddress != "So1x9Qa" {
		t.Fatalf("crypto details %+v", crypto)
	}
	if _, ok := pm.Card(); ok {
		t.Fatal("a crypto method has no card details")
	}
	if pm.SavePreference != nil || pm.CustomerID != nil {
		t.Fatalf("decoded %+v", pm)
	}
}

func TestPaymentMethodsCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)

	wallet := NewWalletPaymentMethod("venmo")
	wallet.Asset = "usdc"
	wallet.Cashtag = String("$0123456789012345678901")
	_, err := client.PaymentMethods.Create(ctx(), wallet)
	paymentMethodsExpectIssues(t, m, err, "brand", "asset", "cashtag")

	crypto := NewCryptoPaymentMethod("", "solana-mainnet-beta-with-a-very-long-name")
	crypto.Brand = WalletBrandPapara
	_, err = client.PaymentMethods.Create(ctx(), crypto)
	paymentMethodsExpectIssues(t, m, err, "asset", "network", "brand")

	_, err = client.PaymentMethods.Create(ctx(), &PaymentMethodCreateParams{Kind: PaymentMethodKindCard})
	paymentMethodsExpectIssues(t, m, err, "kind")

	_, err = client.PaymentMethods.Create(ctx(), nil)
	paymentMethodsExpectIssues(t, m, err, "kind")
}

func TestPaymentMethodsReadAndLifecycle(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, paymentMethodFixture)}, map[string]int{"total": 3, "pages": 3, "limit": 1}),
		okReply(mustJSON(t, paymentMethodFixture)),
		okReply(mustJSON(t, paymentMethodFixture)),
		okReply(mustJSON(t, paymentMethodFixture)),
		okReply(nil),
	)
	client, _ := newTestClient(t, m)

	page, err := client.PaymentMethods.List(ctx(), &PaymentMethodListParams{CustomerID: String("cus_1"), AccountID: String("acc_1"), PageParams: PageParams{Limit: Int(1)}})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-methods", map[string]string{"customer_id": "cus_1", "account_id": "acc_1", "limit": "1"})
	if !page.HasMore() || len(page.Data) != 1 {
		t.Fatalf("page %+v", page)
	}
	card, ok := page.Data[0].Card()
	if !ok || *card.Brand != CardNetworkVisa || card.AcceptanceNetworks[0] != CardNetworkVisa || *card.Funding != CardFundingCredit || *card.IIN != 411111 {
		t.Fatalf("card details %+v", card)
	}
	if pm := page.Data[0]; *pm.SavePreference.Requested != true || pm.SavePreference.Failed != nil || pm.Status != PaymentMethodStatusActive {
		t.Fatalf("decoded %+v", pm)
	}

	if _, err := client.PaymentMethods.Get(ctx(), "pm_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-methods/pm_1", map[string]string{})

	if _, err := client.PaymentMethods.Attach(ctx(), "pm_1", &PaymentMethodAttachParams{CustomerID: "cus_2"}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/payment-methods/pm_1/attach", map[string]string{})
	if body := m.Last().JSON(t); len(body) != 1 || body["customer_id"] != "cus_2" {
		t.Fatalf("body %v", body)
	}

	if _, err := client.PaymentMethods.Detach(ctx(), "pm_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/payment-methods/pm_1/detach", map[string]string{})
	if string(m.Last().Body) != "{}" {
		t.Fatalf("detach sends an empty object, got %s", m.Last().Body)
	}

	if err := client.PaymentMethods.Delete(ctx(), "pm_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/payment-methods/pm_1", map[string]string{})
	if m.Last().Body != nil {
		t.Fatal("delete sends no body")
	}
}

func TestPaymentMethodsValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.PaymentMethods.Attach(ctx(), "pm_1", &PaymentMethodAttachParams{})
	paymentMethodsExpectIssues(t, m, err, "customer_id")
	_, err = client.PaymentMethods.List(ctx(), &PaymentMethodListParams{CustomerID: String(""), PageParams: PageParams{Page: Int(0)}})
	paymentMethodsExpectIssues(t, m, err, "customer_id", "page")
}

func TestPaymentMethodsListAutoPaging(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, paymentMethodFixture)}, map[string]int{"total": 2, "page": 1, "pages": 2, "limit": 1}),
		pageReply([]any{mustJSON(t, cryptoPaymentMethodFixture)}, map[string]int{"total": 2, "page": 2, "pages": 2, "limit": 1}),
	)
	client, _ := newTestClient(t, m)
	var ids []string
	for pm, err := range client.PaymentMethods.ListAutoPaging(ctx(), &PaymentMethodListParams{PageParams: PageParams{Limit: Int(1)}}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, pm.ID)
	}
	if len(ids) != 2 || ids[0] != "pm_1" || ids[1] != "pm_2" {
		t.Fatalf("ids %v", ids)
	}
	if m.Calls()[1].Query["page"] != "2" {
		t.Fatalf("second call %v", m.Calls()[1].Query)
	}
}

func TestPaymentMethodsPostIsNotRetried(t *testing.T) {
	m := newMockServer(t, errReply(503, "unavailable", nil))
	client, _ := newTestClient(t, m)
	_, err := client.PaymentMethods.Detach(ctx(), "pm_1")
	if err == nil || len(m.Calls()) != 1 {
		t.Fatalf("a POST is sent once: err %v, calls %d", err, len(m.Calls()))
	}
}
