package hsrcpay

import (
	"encoding/json"
	"testing"
	"time"
)

const walletFixture = `{
  "object": "wallet", "id": "wal_1", "account_id": "acc_1", "customer_id": "cus_1", "currency": "TRY", "name": null,
  "status": "active", "balance": "5000", "held": "1000", "available": "4000", "granted": "500", "sequence": 3,
  "metadata": {}, "archived_at": null, "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const walletTransactionFixture = `{
  "object": "wallet_transaction", "id": "wtx_1", "wallet_id": "wal_1", "sequence": 4, "type": "credit",
  "amount": "1000", "balance_after": "6000", "held_after": "1000", "hold_id": null, "reverses_transaction_id": null,
  "allocations": [{"grant_id": "wgr_1", "amount": "500"}], "origin": "api", "customer_id": "cus_1",
  "idempotency_key": "order-1", "source_type": null, "source_id": null, "description": null, "metadata": {},
  "created_at": "2026-01-01T00:00:00.000Z"
}`

const walletGrantFixture = `{
  "object": "wallet_grant", "id": "wgr_1", "wallet_id": "wal_1", "kind": "promotion", "amount": "500",
  "remaining": "200", "expires_at": null, "created_at": "2026-01-01T00:00:00.000Z"
}`

const walletHoldFixture = `{
  "object": "wallet_hold", "id": "who_1", "wallet_id": "wal_1", "amount": "1000", "captured_amount": "600",
  "status": "captured", "origin": "api", "idempotency_key": "booking-1", "source_type": null, "source_id": null,
  "description": null, "metadata": {}, "expires_at": null, "closed_at": "2026-01-01T00:00:00.000Z",
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const walletAutoTopUpFixture = `{
  "object": "wallet_auto_top_up", "id": "wat_1", "wallet_id": "wal_1", "account_id": "acc_1",
  "payment_method_id": "pm_1", "threshold": "1000", "amount": "5000", "monthly_limit": null,
  "charged_this_month": "0", "status": "active", "failure_count": 0, "failure_code": null, "next_attempt_at": null,
  "payment_id": null, "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const walletStatementFixture = `{
  "object": "wallet_statement", "wallet_id": "wal_1", "currency": "TRY", "from": "2026-01-01T00:00:00.000Z",
  "to": null, "opening_balance": "0", "closing_balance": "5000", "credited": "6000", "debited": "1000",
  "expired": "0", "reversed": "0", "transaction_count": 2
}`

const walletGiftCodeFixture = `{
  "object": "wallet_gift_code", "id": "wgc_1", "account_id": "acc_1", "code": "ABCD-EFGH-9XYZ", "code_last4": "9XYZ",
  "currency": "TRY", "amount": "1000", "grant_kind": null, "credit_expires_at": null, "expires_at": null,
  "status": "active", "redeemed_wallet_id": null, "redeemed_at": null, "metadata": {},
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

func TestWalletRoutes(t *testing.T) {
	credit := &WalletCreditParams{Amount: 1000, IdempotencyKey: "order-1", Grant: &WalletGrantParams{Kind: WalletGrantKindPromotion}}
	cases := []struct {
		name, fixture, method, path, body string
		call                              func(c *Client) error
	}{
		{"get", walletFixture, "GET", "/v1/wallets/wal_1", "", func(c *Client) error {
			_, err := c.Wallets.Get(ctx(), "wal_1")
			return err
		}},
		{"update", walletFixture, "PATCH", "/v1/wallets/wal_1", `{"name":null}`, func(c *Client) error {
			_, err := c.Wallets.Update(ctx(), "wal_1", &WalletUpdateParams{Name: Null[string]()})
			return err
		}},
		{"freeze", walletFixture, "POST", "/v1/wallets/wal_1/freeze", "", func(c *Client) error {
			_, err := c.Wallets.Freeze(ctx(), "wal_1")
			return err
		}},
		{"unfreeze", walletFixture, "POST", "/v1/wallets/wal_1/unfreeze", "", func(c *Client) error {
			_, err := c.Wallets.Unfreeze(ctx(), "wal_1")
			return err
		}},
		{"archive", walletFixture, "POST", "/v1/wallets/wal_1/archive", "", func(c *Client) error {
			_, err := c.Wallets.Archive(ctx(), "wal_1")
			return err
		}},
		{"credit", walletTransactionFixture, "POST", "/v1/wallets/wal_1/credit", `{"amount":1000,"idempotency_key":"order-1","grant":{"kind":"promotion"}}`, func(c *Client) error {
			_, err := c.Wallets.Credit(ctx(), "wal_1", credit)
			return err
		}},
		{"debit", walletTransactionFixture, "POST", "/v1/wallets/wal_1/debit", `{"amount":1000,"idempotency_key":"order-1"}`, func(c *Client) error {
			_, err := c.Wallets.Debit(ctx(), "wal_1", &WalletDebitParams{Amount: 1000, IdempotencyKey: "order-1"})
			return err
		}},
		{"redeem", walletTransactionFixture, "POST", "/v1/wallets/wal_1/redeem", `{"code":"ABCD"}`, func(c *Client) error {
			_, err := c.Wallets.Redeem(ctx(), "wal_1", &WalletRedeemParams{Code: "ABCD"})
			return err
		}},
		{"transfer credits", walletTransactionFixture, "POST", "/v1/wallets/wal_1/transfer-credits", `{"amount":1000,"idempotency_key":"move-1"}`, func(c *Client) error {
			_, err := c.Wallets.TransferCredits(ctx(), "wal_1", &WalletTransferCreditsParams{Amount: 1000, IdempotencyKey: "move-1"})
			return err
		}},
		{"reverse", walletTransactionFixture, "POST", "/v1/wallets/wal_1/transactions/wtx_1/reverse", `{"amount":400,"idempotency_key":"undo-1"}`, func(c *Client) error {
			_, err := c.Wallets.Transactions.Reverse(ctx(), "wal_1", "wtx_1", &WalletTransactionReverseParams{Amount: Int64(400), IdempotencyKey: "undo-1"})
			return err
		}},
		{"hold create", walletHoldFixture, "POST", "/v1/wallets/wal_1/holds", `{"amount":1000,"idempotency_key":"booking-1"}`, func(c *Client) error {
			_, err := c.Wallets.Holds.Create(ctx(), "wal_1", &WalletHoldCreateParams{Amount: 1000, IdempotencyKey: "booking-1"})
			return err
		}},
		{"hold get", walletHoldFixture, "GET", "/v1/wallets/wal_1/holds/who_1", "", func(c *Client) error {
			_, err := c.Wallets.Holds.Get(ctx(), "wal_1", "who_1")
			return err
		}},
		{"hold capture", walletHoldFixture, "POST", "/v1/wallets/wal_1/holds/who_1/capture", `{"amount":600}`, func(c *Client) error {
			_, err := c.Wallets.Holds.Capture(ctx(), "wal_1", "who_1", &WalletHoldCaptureParams{Amount: Int64(600)})
			return err
		}},
		{"hold release", walletHoldFixture, "POST", "/v1/wallets/wal_1/holds/who_1/release", "", func(c *Client) error {
			_, err := c.Wallets.Holds.Release(ctx(), "wal_1", "who_1")
			return err
		}},
		{"auto top-up get", walletAutoTopUpFixture, "GET", "/v1/wallets/wal_1/auto-top-up", "", func(c *Client) error {
			_, err := c.Wallets.AutoTopUp.Get(ctx(), "wal_1")
			return err
		}},
		{"auto top-up update", walletAutoTopUpFixture, "PUT", "/v1/wallets/wal_1/auto-top-up", `{"payment_method_id":"pm_1","threshold":1000,"amount":5000}`, func(c *Client) error {
			_, err := c.Wallets.AutoTopUp.Update(ctx(), "wal_1", &WalletAutoTopUpUpdateParams{PaymentMethodID: "pm_1", Threshold: 1000, Amount: 5000})
			return err
		}},
		{"auto top-up delete", walletAutoTopUpFixture, "DELETE", "/v1/wallets/wal_1/auto-top-up", "", func(c *Client) error {
			_, err := c.Wallets.AutoTopUp.Delete(ctx(), "wal_1")
			return err
		}},
		{"gift code disable", walletGiftCodeFixture, "POST", "/v1/wallet-gift-codes/wgc_1/disable", "", func(c *Client) error {
			_, err := c.WalletGiftCodes.Disable(ctx(), "wgc_1")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newMockServer(t, okReply(mustJSON(t, tc.fixture)))
			client, _ := newTestClient(t, m)
			if err := tc.call(client); err != nil {
				t.Fatal(err)
			}
			expectCall(t, m.Last(), tc.method, tc.path, map[string]string{})
			if string(m.Last().Body) != tc.body {
				t.Fatalf("body %s, want %s", m.Last().Body, tc.body)
			}
		})
	}
}

func TestWalletReads(t *testing.T) {
	m := newMockServer(t,
		reply{status: 201, body: string(billingCatalogMarshal(t, map[string]any{"data": mustJSON(t, walletFixture)}))},
		pageReply([]any{mustJSON(t, walletFixture)}, nil),
		pageReply([]any{mustJSON(t, walletTransactionFixture)}, nil),
		pageReply([]any{mustJSON(t, walletHoldFixture)}, nil),
		okReply([]any{mustJSON(t, walletGrantFixture)}),
		okReply(mustJSON(t, walletStatementFixture)),
	)
	client, _ := newTestClient(t, m)

	wallet, err := client.Wallets.Create(ctx(), &WalletCreateParams{AccountID: String("acc_1"), Currency: CurrencyTRY, CustomerID: String("cus_1")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/wallets", map[string]string{"account_id": "acc_1"})
	if string(m.Last().Body) != `{"currency":"TRY","customer_id":"cus_1"}` {
		t.Fatalf("body %s", m.Last().Body)
	}
	if wallet.Balance != 5000 || wallet.Available != 4000 || wallet.Status != WalletStatusActive || wallet.Name != nil {
		t.Fatalf("wallet %+v", wallet)
	}

	for _, err := range client.Wallets.ListAutoPaging(ctx(), &WalletListParams{CustomerID: String("cus_1"), IncludeArchived: Bool(true)}) {
		if err != nil {
			t.Fatal(err)
		}
	}
	expectCall(t, m.Last(), "GET", "/v1/wallets", map[string]string{"customer_id": "cus_1", "include_archived": "true", "page": "1"})

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for row, err := range client.Wallets.Transactions.ListAutoPaging(ctx(), "wal_1", &WalletTransactionListParams{From: &from}) {
		if err != nil {
			t.Fatal(err)
		}
		if row.Amount != 1000 || row.Allocations[0].Amount != 500 || row.Type != WalletTransactionTypeCredit {
			t.Fatalf("row %+v", row)
		}
	}
	expectCall(t, m.Last(), "GET", "/v1/wallets/wal_1/transactions", map[string]string{"from": "2026-01-01T00:00:00Z", "page": "1"})

	for hold, err := range client.Wallets.Holds.ListAutoPaging(ctx(), "wal_1", &WalletHoldListParams{Status: Ptr(WalletHoldStatusCaptured)}) {
		if err != nil {
			t.Fatal(err)
		}
		if hold.CapturedAmount != 600 || hold.ClosedAt == nil {
			t.Fatalf("hold %+v", hold)
		}
	}
	expectCall(t, m.Last(), "GET", "/v1/wallets/wal_1/holds", map[string]string{"status": "captured", "page": "1"})

	grants, err := client.Wallets.Grants.List(ctx(), "wal_1")
	if err != nil || len(grants) != 1 || grants[0].Remaining != 200 {
		t.Fatalf("grants %+v, %v", grants, err)
	}

	statement, err := client.Wallets.Statement(ctx(), "wal_1", &WalletStatementParams{From: &from})
	if err != nil || statement.ClosingBalance != 5000 || statement.To != nil || statement.TransactionCount != 2 {
		t.Fatalf("statement %+v, %v", statement, err)
	}
	expectCall(t, m.Last(), "GET", "/v1/wallets/wal_1/statement", map[string]string{"from": "2026-01-01T00:00:00Z"})
}

func TestWalletAutoTopUpMonthlyLimit(t *testing.T) {
	limited := mustJSON(t, walletAutoTopUpFixture)
	limited["monthly_limit"] = "20000"
	m := newMockServer(t, okReply(mustJSON(t, walletAutoTopUpFixture)), okReply(limited))
	client, _ := newTestClient(t, m)
	unlimited, err := client.Wallets.AutoTopUp.Get(ctx(), "wal_1")
	if err != nil || unlimited.MonthlyLimit != nil {
		t.Fatalf("no limit %+v, %v", unlimited, err)
	}
	withLimit, err := client.Wallets.AutoTopUp.Get(ctx(), "wal_1")
	if err != nil || withLimit.MonthlyLimit == nil || *withLimit.MonthlyLimit != 20000 {
		t.Fatalf("limit %+v, %v", withLimit, err)
	}
}

func TestWalletGiftCodes(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, walletGiftCodeFixture)), pageReply([]any{mustJSON(t, walletGiftCodeFixture)}, nil))
	client, _ := newTestClient(t, m)
	issued, err := client.WalletGiftCodes.Create(ctx(), &WalletGiftCodeCreateParams{Currency: CurrencyTRY, Amount: 1000})
	if err != nil || issued.Code == nil || *issued.Code != "ABCD-EFGH-9XYZ" || issued.Amount != 1000 {
		t.Fatalf("issued %+v, %v", issued, err)
	}
	if string(m.Last().Body) != `{"currency":"TRY","amount":1000}` {
		t.Fatalf("body %s", m.Last().Body)
	}
	for _, err := range client.WalletGiftCodes.ListAutoPaging(ctx(), &WalletGiftCodeListParams{Status: Ptr(WalletGiftCodeStatusActive)}) {
		if err != nil {
			t.Fatal(err)
		}
	}
	expectCall(t, m.Last(), "GET", "/v1/wallet-gift-codes", map[string]string{"status": "active", "page": "1"})
}

func TestWalletsRefuseInvalidParams(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, walletFixture)))
	client, _ := newTestClient(t, m)
	_, err := client.Wallets.Create(ctx(), nil)
	billingCatalogExpectPaths(t, err, "currency")
	_, err = client.Wallets.Credit(ctx(), "wal_1", &WalletCreditParams{Grant: &WalletGrantParams{Kind: "gift"}})
	billingCatalogExpectPaths(t, err, "amount", "idempotency_key", "grant.kind")
	_, err = client.Wallets.Holds.Capture(ctx(), "wal_1", "who_1", &WalletHoldCaptureParams{Amount: Int64(0)})
	billingCatalogExpectPaths(t, err, "amount")
	_, err = client.Wallets.AutoTopUp.Update(ctx(), "wal_1", nil)
	billingCatalogExpectPaths(t, err, "payment_method_id", "threshold", "amount")
	_, err = client.Payments.ApplyWallet(ctx(), "pay_1", nil)
	billingCatalogExpectPaths(t, err, "wallet_id")
	_, err = client.Payments.Refund(ctx(), "pay_1", &PaymentRefundParams{Amount: Int64(0), RefundTo: Ptr(RefundTarget("bank"))})
	billingCatalogExpectPaths(t, err, "amount", "refund_to")
	_, err = client.CheckoutSessions.Create(ctx(), &CheckoutSessionCreateParams{
		Currency: CurrencyTRY, Amount: Int64(1000), URL: String("https://example.com"),
		WalletIDs: []string{"wal_1"}, TopUpWalletID: String("wal_1"),
	})
	billingCatalogExpectPaths(t, err, "top_up_wallet_id")
	if len(m.Calls()) != 0 {
		t.Fatal("invalid params are not sent")
	}
}

func TestWalletInPaymentsAndRefunds(t *testing.T) {
	var paid map[string]any
	if err := json.Unmarshal([]byte(`{"object": "payment", "id": "pay_1", "amount": 2500, "currency": "TRY",
	  "status": "SUCCEEDED", "refunded_amount": 500, "purpose": "payment", "wallet_id": "wal_1", "wallet_amount": 2000}`), &paid); err != nil {
		t.Fatal(err)
	}
	toWallet := mustJSON(t, refundFixture)
	toWallet["charge_id"], toWallet["payment_id"], toWallet["target"], toWallet["wallet_id"] = nil, "pay_1", "wallet", "wal_1"
	m := newMockServer(t, okReply(paid), okReply(paid), okReply(paid), okReply(toWallet))
	client, _ := newTestClient(t, m)

	payment, err := client.Payments.ApplyWallet(ctx(), "pay_1", &PaymentApplyWalletParams{WalletID: "wal_1", Amount: Int64(2000)})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/payments/pay_1/wallet", map[string]string{})
	if string(m.Last().Body) != `{"wallet_id":"wal_1","amount":2000}` {
		t.Fatalf("body %s", m.Last().Body)
	}
	if payment.WalletAmount != 2000 || payment.RefundedAmount != 500 || payment.Purpose != PaymentPurposePayment {
		t.Fatalf("payment %+v", payment)
	}

	if _, err := client.Payments.RemoveWallet(ctx(), "pay_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/payments/pay_1/wallet", map[string]string{})

	if _, err := client.Payments.Refund(ctx(), "pay_1", &PaymentRefundParams{Amount: Int64(500), RefundTo: Ptr(RefundTargetWallet), WalletID: String("wal_1")}); err != nil {
		t.Fatal(err)
	}
	if string(m.Last().Body) != `{"amount":500,"refund_to":"wallet","wallet_id":"wal_1"}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	refund, err := client.Refunds.Get(ctx(), "ref_1")
	if err != nil || refund.ChargeID != "" || refund.Target != RefundTargetWallet || *refund.WalletID != "wal_1" {
		t.Fatalf("refund %+v, %v", refund, err)
	}
}

func TestInvoicePay(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{
		"invoice": mustJSON(t, invoiceFixture), "charged": false, "payment_id": nil, "failure_code": "wallet_insufficient_balance",
	}))
	client, _ := newTestClient(t, m)
	result, err := client.Invoices.Pay(ctx(), "inv_1", &InvoicePayParams{AccountID: String("acc_1"), WalletID: String("wal_1")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/invoices/inv_1/pay", map[string]string{"account_id": "acc_1"})
	if string(m.Last().Body) != `{"wallet_id":"wal_1"}` {
		t.Fatalf("body %s", m.Last().Body)
	}
	if result.Charged || result.PaymentID != nil || *result.FailureCode != "wallet_insufficient_balance" || result.Invoice.ID == "" {
		t.Fatalf("result %+v", result)
	}
}

func TestPublicCheckoutUseWallet(t *testing.T) {
	session := mustJSON(t, checkoutSessionFixture)
	session["wallet_ids"] = []any{"wal_1"}
	session["wallets"] = []any{map[string]any{"id": "wal_1", "name": nil, "currency": "TRY", "available": 4000}}
	m := newMockServer(t, okReply(session))
	client := newTestPublicClient(t, m)
	got, err := client.CheckoutSessions.UseWallet(ctx(), "tok_abc", &CheckoutUseWalletParams{WalletID: String("wal_1"), Confirm: Bool(true)})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/checkout-sessions/token/tok_abc/wallet", map[string]string{})
	if string(m.Last().Body) != `{"wallet_id":"wal_1","confirm":true}` {
		t.Fatalf("body %s", m.Last().Body)
	}
	if len(got.Wallets) != 1 || got.Wallets[0].Available != 4000 {
		t.Fatalf("wallets %+v", got.Wallets)
	}
	if _, err := client.CheckoutSessions.UseWallet(ctx(), "tok_abc", nil); err != nil {
		t.Fatal(err)
	}
	if string(m.Last().Body) != `{"wallet_id":null}` {
		t.Fatalf("body %s", m.Last().Body)
	}
}
