package hsrcpay

import (
	"encoding/json"
	"testing"
)

const walletFixture = `{
  "object": "wallet", "id": "wal_1", "account_id": "acc_1", "customer_id": "cus_1", "currency": "TRY", "name": null,
  "status": "active", "balance": "5000", "held": "1000", "available": "4000", "granted": "500", "sequence": 3,
  "metadata": {}, "archived_at": null, "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

func TestWalletIsDecoded(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, walletFixture)))
	wallet, err := newTestClient(t, m).Wallets.Retrieve(ctx(), "wal_1")
	if err != nil {
		t.Fatal(err)
	}
	if wallet.Status != WalletStatusActive || wallet.Available != "4000" || wallet.Currency != CurrencyTry ||
		wallet.CustomerID == nil || *wallet.CustomerID != "cus_1" || wallet.Name != nil {
		t.Fatalf("wallet %+v", wallet)
	}
}

func TestWalletAmountsMustBePositive(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client := newTestClient(t, m)
	calls := map[string]func() error{
		"credit": func() error {
			_, err := client.Wallets.Credit(ctx(), "wal_1", &CreditWalletParams{Amount: 0, IdempotencyKey: "k"})
			return err
		},
		"debit": func() error {
			_, err := client.Wallets.Debit(ctx(), "wal_1", &DebitWalletParams{Amount: -1, IdempotencyKey: "k"})
			return err
		},
		"hold": func() error {
			_, err := client.Wallets.Holds.Create(ctx(), "wal_1", &CreateWalletHoldParams{Amount: 0, IdempotencyKey: "k"})
			return err
		},
		"refund": func() error {
			_, err := client.Payments.Refund(ctx(), "pay_1", &RefundPaymentParams{Amount: Ptr[int64](0)})
			return err
		},
		"missing key": func() error {
			_, err := client.Wallets.Credit(ctx(), "wal_1", &CreditWalletParams{Amount: 100})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); KindOf(err) != ErrorKindValidation {
			t.Errorf("%s: want a validation error, got %v", name, err)
		}
	}
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestPublicClientUsesASessionWallet(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{"id": "cs_1"}))
	client := newTestPublicClient(t, m)
	for body, params := range map[string]*UseCheckoutWalletParams{
		`{"wallet_id":"wal_1","confirm":true}`: {WalletID: Ptr("wal_1"), Confirm: Ptr(true)},
		`{"wallet_id":null}`:                   {},
	} {
		if _, err := client.CheckoutSessions.UseWallet(ctx(), "tok_1", params); err != nil {
			t.Fatal(err)
		}
		expectCall(t, m.Last(), "POST", "/v1/checkout-sessions/token/tok_1/wallet", map[string]string{})
		if string(m.Last().Body) != body {
			t.Errorf("body %s, want %s", m.Last().Body, body)
		}
	}
}

func TestNullable(t *testing.T) {
	type body struct {
		A Nullable[string] `json:"a,omitzero"`
		B Nullable[string] `json:"b,omitzero"`
		C Nullable[int64]  `json:"c,omitzero"`
	}
	raw, err := json.Marshal(body{B: Null[string](), C: NullableOf[int64](5)})
	if err != nil || string(raw) != `{"b":null,"c":5}` {
		t.Fatalf("got %s, %v", raw, err)
	}
	var back body
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !back.A.IsZero() || back.B.IsZero() || back.B.Valid || back.C.Value != 5 {
		t.Fatalf("round trip %+v", back)
	}
}

func TestPaymentMethodDetailsAreReadByType(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{
		"id": "pm_1", "details": map[string]any{"brand": "visa", "acceptance_networks": []string{"visa"}, "exp_year": 2030},
	}))
	method, err := newTestClient(t, m).PaymentMethods.Retrieve(ctx(), "pm_1")
	if err != nil {
		t.Fatal(err)
	}
	card, err := method.Details.AsCardDetails()
	if err != nil || card.Brand == nil || *card.Brand != "visa" || *card.ExpYear != 2030 {
		t.Fatalf("card %+v, %v", card, err)
	}
}
