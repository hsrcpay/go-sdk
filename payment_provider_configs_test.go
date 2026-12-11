package hsrcpay

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const providerConfigFixture = `{
  "object": "payment_provider_config", "id": "ppc_1", "account_id": "acc_1", "name": "Main account",
  "provider_identifier": "test_psp", "status": "active", "webhook_url": "https://api.hsrcpay.com/v1/ingest/ppc_1",
  "credentials": {"api_key": {"secret": true, "set": true, "hint": "9f2a"}},
  "options": {"statement_descriptor": "ACME"},
  "allowed_capabilities": [{"method": "card:visa", "charge": {"amountMinor": {"min": "100", "max": "10000000"}}}],
  "definition_hash_at_write": "sha256:abc",
  "definition_issues": [{"path": "credentials.api_key", "code": "required", "message": "Required"}],
  "metadata": {}, "deleted": false,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z",
  "fee_rules": [{"object": "payment_provider_config_fee_rule", "id": "fr_1", "payment_provider_config_id": "ppc_1",
    "method_key": "card:visa", "installments": null, "card_origin": "domestic", "currency": "TRY",
    "percent_bps": 290, "fixed_minor": "25", "fixed_currency": "TRY",
    "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}]
}`

const feeRuleViewFixture = `{
  "object": "payment_provider_config_fee_rule", "id": "fr_1", "payment_provider_config_id": "ppc_1",
  "method_key": null, "installments": 3, "card_origin": null, "currency": null,
  "percent_bps": 290, "fixed_minor": "9007199254740993", "fixed_currency": "TRY",
  "method_label": "Any method", "method_kind": null, "installments_label": "3 installments", "percent": "2.90",
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const feeRuleOptionsFixture = `{
  "object": "payment_provider_config_fee_rule_options",
  "methods": [{"method_key": "card:visa", "label": "Visa", "kind": "card", "supports_installments": true,
    "installment_counts": [2, 3, 6], "card_origin_applicable": true}],
  "supports_installments": true, "card_origins": ["domestic", "international"],
  "currencies": ["USD", "TRY", "EUR", "GBP"], "percent_bps": {"min": 0, "max": 10000}
}`

const configRoutingFixture = `{
  "config_id": "ppc_1", "policy": {"id": "rpol_1", "version": 3}, "referenced": true,
  "references": [{"policy_id": "rpol_1", "policy_version": 3, "rule_id": "rprl_1", "priority": 10, "position": 1,
    "strategy": "ordered"}]
}`

func TestPaymentProviderConfigsCreate(t *testing.T) {
	m := newMockServer(t, reply{status: 201, body: okReply(mustJSON(t, providerConfigFixture)).body})
	client, _ := newTestClient(t, m)
	params := &PaymentProviderConfigCreateParams{
		AccountID:           "acc_1",
		ProviderIdentifier:  "test_psp",
		Credentials:         ProviderCredentials{"api_key": "sk_live_secret_value"},
		AllowedCapabilities: []map[string]any{{"method": "card:visa"}},
		Status:              Ptr(PaymentProviderConfigStatusActive),
	}
	config, err := client.PaymentProviderConfigs.Create(ctx(), params)
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/payment-provider-configs", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if _, leaked := body["account_id"]; leaked {
		t.Fatal("account_id belongs in the query")
	}
	creds := body["credentials"].(map[string]any)
	if creds["api_key"] != "sk_live_secret_value" || body["provider_identifier"] != "test_psp" || body["status"] != "active" {
		t.Fatalf("body %v", body)
	}
	if _, sent := body["name"]; sent {
		t.Fatal("name is left out so the server default applies")
	}
	if len(config.FeeRules) != 1 || config.FeeRules[0].FixedMinor != 25 || *config.FeeRules[0].CardOrigin != FeeRuleCardOriginDomestic {
		t.Fatalf("fee rules %+v", config.FeeRules)
	}
	if *config.WebhookURL == "" || config.DefinitionIssues[0].Path != "credentials.api_key" || len(config.AllowedCapabilities) != 1 {
		t.Fatalf("decoded %+v", config)
	}
	if masked := config.Credentials["api_key"].(map[string]any); masked["hint"] != "9f2a" {
		t.Fatalf("masked credentials %v", config.Credentials)
	}
}

func TestPaymentProviderConfigsCredentialsAreNotPrinted(t *testing.T) {
	params := &PaymentProviderConfigCreateParams{Credentials: ProviderCredentials{"api_key": "sk_live_secret_value"}}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if out := fmt.Sprintf(format, params); strings.Contains(out, "sk_live_secret_value") {
			t.Fatalf("%s prints the secret: %s", format, out)
		}
	}
	update := PaymentProviderConfigUpdateParams{Credentials: ProviderCredentials{"api_key": "sk_live_secret_value"}}
	if out := fmt.Sprintf("%+v", update); strings.Contains(out, "sk_live_secret_value") {
		t.Fatalf("update prints the secret: %s", out)
	}
}

func TestPaymentProviderConfigsCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.PaymentProviderConfigs.Create(ctx(), &PaymentProviderConfigCreateParams{Status: Ptr(PaymentProviderConfigStatus("paused"))})
	paymentMethodsExpectIssues(t, m, err, "account_id", "provider_identifier", "credentials", "allowed_capabilities", "status")
	var valErr *ValidationError
	_, err = client.PaymentProviderConfigs.Create(ctx(), &PaymentProviderConfigCreateParams{
		AccountID: "acc_1", ProviderIdentifier: "test_psp", AllowedCapabilities: []map[string]any{},
		Credentials: ProviderCredentials{"api_key": "sk_live_secret_value"}, Metadata: paymentProviderConfigsBigMetadata(),
	})
	paymentMethodsExpectIssues(t, m, err, "metadata")
	if errors.As(err, &valErr) && strings.Contains(valErr.Error(), "sk_live_secret_value") {
		t.Fatal("a validation error never carries a credential value")
	}
	_, err = client.PaymentProviderConfigs.Update(ctx(), "ppc_1", &PaymentProviderConfigUpdateParams{Status: Ptr(PaymentProviderConfigStatus("x"))})
	paymentMethodsExpectIssues(t, m, err, "status")
}

func paymentProviderConfigsBigMetadata() Metadata {
	meta := Metadata{}
	for i := range 101 {
		meta[fmt.Sprintf("k%d", i)] = i
	}
	return meta
}

func TestPaymentProviderConfigsReadUpdateDeleteRouting(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, providerConfigFixture)}, nil),
		okReply(mustJSON(t, providerConfigFixture)),
		okReply(mustJSON(t, providerConfigFixture)),
		okReply(true),
		okReply(mustJSON(t, configRoutingFixture)),
	)
	client, _ := newTestClient(t, m)

	if _, err := client.PaymentProviderConfigs.List(ctx(), &PaymentProviderConfigListParams{AccountID: String("acc_1")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-provider-configs", map[string]string{"account_id": "acc_1"})

	if _, err := client.PaymentProviderConfigs.Get(ctx(), "ppc_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-provider-configs/ppc_1", map[string]string{})

	if _, err := client.PaymentProviderConfigs.Update(ctx(), "ppc_1", &PaymentProviderConfigUpdateParams{
		Name: String("Backup"), Credentials: ProviderCredentials{"api_key": "sk_live_new"},
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PUT", "/v1/payment-provider-configs/ppc_1", map[string]string{})
	if body := m.Last().JSON(t); len(body) != 2 || body["name"] != "Backup" {
		t.Fatalf("only the set fields are sent: %v", body)
	}

	if err := client.PaymentProviderConfigs.Delete(ctx(), "ppc_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/payment-provider-configs/ppc_1", map[string]string{})

	routing, err := client.PaymentProviderConfigs.Routing(ctx(), "ppc_1", nil)
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-provider-configs/ppc_1/routing", map[string]string{})
	if !routing.Referenced || routing.Policy.Version != 3 || routing.References[0].Strategy != PaymentProviderConfigRoutingStrategyOrdered {
		t.Fatalf("routing %+v", routing)
	}
}

func TestPaymentProviderConfigsUpdateRetriesLikeAPut(t *testing.T) {
	m := newMockServer(t, errReply(503, "unavailable", nil), okReply(mustJSON(t, providerConfigFixture)))
	client, _ := newTestClient(t, m)
	if _, err := client.PaymentProviderConfigs.Update(ctx(), "ppc_1", &PaymentProviderConfigUpdateParams{Name: String("A")}); err != nil {
		t.Fatal(err)
	}
	if len(m.Calls()) != 2 {
		t.Fatalf("a PUT is retried by default, got %d calls", len(m.Calls()))
	}
}

func TestPaymentProviderConfigsListAutoPaging(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, providerConfigFixture)}, map[string]int{"page": 1, "pages": 2, "total": 2, "limit": 1}),
		pageReply([]any{mustJSON(t, providerConfigFixture)}, map[string]int{"page": 2, "pages": 2, "total": 2, "limit": 1}),
	)
	client, _ := newTestClient(t, m)
	count := 0
	for _, err := range client.PaymentProviderConfigs.ListAutoPaging(ctx(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("count %d", count)
	}
}

func TestPaymentProviderConfigFeeRules(t *testing.T) {
	m := newMockServer(t,
		okReply([]any{mustJSON(t, feeRuleViewFixture)}),
		reply{status: 201, body: okReply(mustJSON(t, feeRuleViewFixture)).body},
		okReply(mustJSON(t, feeRuleViewFixture)),
		okReply(true),
		okReply(mustJSON(t, feeRuleOptionsFixture)),
	)
	client, _ := newTestClient(t, m)
	rules := client.PaymentProviderConfigs.FeeRules

	list, err := rules.List(ctx(), "ppc_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-provider-configs/ppc_1/fee-rules", map[string]string{})
	if rule := list[0]; rule.FixedMinor != 9007199254740993 || rule.MethodKey != nil || *rule.Installments != 3 || rule.MethodLabel != "Any method" || rule.Percent != "2.90" || rule.MethodKind != nil {
		t.Fatalf("rule %+v", rule)
	}

	if _, err := rules.Create(ctx(), "ppc_1", &PaymentProviderConfigFeeRuleCreateParams{
		MethodKey: String("card:visa"), PercentBps: 0, FixedMinor: 25, FixedCurrency: CurrencyTRY,
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/payment-provider-configs/ppc_1/fee-rules", map[string]string{})
	body := m.Last().JSON(t)
	if body["fixed_minor"] != "25" || body["percent_bps"] != float64(0) || body["fixed_currency"] != "TRY" || body["method_key"] != "card:visa" {
		t.Fatalf("body %v", body)
	}
	if _, sent := body["installments"]; sent {
		t.Fatal("match fields left out are not sent")
	}

	if _, err := rules.Update(ctx(), "ppc_1", "fr_1", &PaymentProviderConfigFeeRuleUpdateParams{
		MethodKey: Null[string](), Installments: Value(6), FixedMinor: Int64(0),
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PUT", "/v1/payment-provider-configs/ppc_1/fee-rules/fr_1", map[string]string{})
	if raw := string(m.Last().Body); raw != `{"method_key":null,"installments":6,"fixed_minor":"0"}` {
		t.Fatalf("body %s", raw)
	}

	if err := rules.Delete(ctx(), "ppc_1", "fr_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/payment-provider-configs/ppc_1/fee-rules/fr_1", map[string]string{})

	options, err := rules.Options(ctx(), "ppc_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-provider-configs/ppc_1/fee-rules/options", map[string]string{})
	if options.PercentBps.Max != 10000 || options.Methods[0].InstallmentCounts[2] != 6 || options.CardOrigins[1] != FeeRuleCardOriginInternational {
		t.Fatalf("options %+v", options)
	}
}

func TestPaymentProviderConfigFeeRulesValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.PaymentProviderConfigs.FeeRules.Create(ctx(), "ppc_1", &PaymentProviderConfigFeeRuleCreateParams{
		MethodKey: String(""), Installments: Int(1), CardOrigin: Ptr(FeeRuleCardOrigin("local")), PercentBps: 10001, FixedMinor: -1,
	})
	paymentMethodsExpectIssues(t, m, err, "method_key", "installments", "card_origin", "percent_bps", "fixed_minor", "fixed_currency")
	_, err = client.PaymentProviderConfigs.FeeRules.Update(ctx(), "ppc_1", "fr_1", &PaymentProviderConfigFeeRuleUpdateParams{
		Installments: Value(0), PercentBps: Int(-1),
	})
	paymentMethodsExpectIssues(t, m, err, "installments", "percent_bps")
}
