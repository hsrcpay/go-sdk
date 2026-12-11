package hsrcpay

import (
	"encoding/json"
	"testing"
)

const paymentProviderFixture = `{
  "object": "payment_provider", "identifier": "test_psp", "name": "Test PSP", "family": "test",
  "countries": ["TR"], "environments": ["production", "sandbox"], "definition_hash": "sha256:abc",
  "credentials_fields": [{"key": "api_key", "label": "API key", "secret": true, "required": true,
    "help_text": null, "placeholder": "sk_live_...", "order": 1}],
  "options_fields": [{"key": "statement_descriptor", "label": "Descriptor", "secret": false, "required": false,
    "help_text": null, "placeholder": null, "order": null}],
  "credentials_schema": {"type": "object", "properties": {"api_key": {"type": "string"}}},
  "options_schema": null, "ingest": {"kind": "webhook"},
  "method_kinds": ["card"], "method_keys": ["card:visa"],
  "capabilities": [{"method": "card:visa", "charge": {"flows": ["pay"], "installments": {"counts": [2, 3, 6]},
    "amountMinor": {"min": "100", "max": "10000000"}}}],
  "suggested_allowed_capabilities": [{"method": "card:visa"}]
}`

func TestPaymentProvidersList(t *testing.T) {
	global := mustJSON(t, paymentProviderFixture)
	global["identifier"] = "global_psp"
	global["countries"] = "global"
	m := newMockServer(t, pageReply([]any{mustJSON(t, paymentProviderFixture), global}, nil))
	client, _ := newTestClient(t, m)
	page, err := client.PaymentProviders.List(ctx(), &PaymentProviderListParams{
		SandboxMode: Bool(false),
		Query:       String("psp"),
		MethodKind:  Ptr(PaymentProviderMethodKindCard),
		MethodKey:   String("card:visa"),
		Country:     String("TR"),
		PageParams:  PageParams{Page: Int(1)},
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-providers", map[string]string{
		"sandbox_mode": "false", "query": "psp", "method_kind": "card", "method_key": "card:visa", "country": "TR", "page": "1",
	})
	provider := page.Data[0]
	if provider.Countries.Global || provider.Countries.Codes[0] != "TR" || !provider.Countries.Serves("TR") || provider.Countries.Serves("US") {
		t.Fatalf("countries %+v", provider.Countries)
	}
	if !page.Data[1].Countries.Global || !page.Data[1].Countries.Serves("US") {
		t.Fatalf("global countries %+v", page.Data[1].Countries)
	}
	if provider.CredentialsFields[0].Key != "api_key" || !provider.CredentialsFields[0].Secret || *provider.CredentialsFields[0].Order != 1 {
		t.Fatalf("fields %+v", provider.CredentialsFields)
	}
	if provider.OptionsFields[0].Order != nil || provider.OptionsSchema != nil || provider.CredentialsSchema["type"] != "object" {
		t.Fatalf("decoded %+v", provider)
	}
	if provider.Environments[1] != PaymentProviderEnvironmentSandbox || provider.MethodKinds[0] != PaymentProviderMethodKindCard {
		t.Fatalf("enums %+v", provider)
	}
	var capability struct {
		Method string `json:"method"`
	}
	if err := json.Unmarshal(provider.Capabilities[0], &capability); err != nil || capability.Method != "card:visa" {
		t.Fatalf("capability %s", provider.Capabilities[0])
	}
	raw, _ := json.Marshal(page.Data[1].Countries)
	if string(raw) != `"global"` {
		t.Fatalf("countries marshal %s", raw)
	}
}

func TestPaymentProvidersGet(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, paymentProviderFixture)))
	client, _ := newTestClient(t, m)

	if _, err := client.PaymentProviders.Get(ctx(), "test_psp", nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-providers/test_psp", map[string]string{})

	if _, err := client.PaymentProviders.Get(ctx(), "test_psp", &PaymentProviderGetParams{SandboxMode: Bool(true)}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-providers/test_psp", map[string]string{"sandbox_mode": "true"})

	provider, err := client.PaymentProviders.Get(ctx(), "test_psp", &PaymentProviderGetParams{AccountID: String("acc_test_1")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payment-providers/test_psp", map[string]string{"account_id": "acc_test_1"})
	if provider.Identifier != "test_psp" || provider.Ingest["kind"] != "webhook" {
		t.Fatalf("decoded %+v", provider)
	}
}

func TestPaymentProvidersValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.PaymentProviders.Get(ctx(), "test_psp", &PaymentProviderGetParams{AccountID: String("acc_1"), SandboxMode: Bool(true)})
	paymentMethodsExpectIssues(t, m, err, "sandbox_mode")
	_, err = client.PaymentProviders.List(ctx(), &PaymentProviderListParams{MethodKind: Ptr(PaymentProviderMethodKind("bnpl")), AccountID: String(""), SandboxMode: Bool(false)})
	paymentMethodsExpectIssues(t, m, err, "method_kind", "account_id", "sandbox_mode")
}

func TestPaymentProvidersListAutoPaging(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, paymentProviderFixture)}, map[string]int{"page": 1, "pages": 2, "total": 2, "limit": 1}),
		pageReply([]any{mustJSON(t, paymentProviderFixture)}, map[string]int{"page": 2, "pages": 2, "total": 2, "limit": 1}),
	)
	client, _ := newTestClient(t, m)
	count := 0
	for _, err := range client.PaymentProviders.ListAutoPaging(ctx(), &PaymentProviderListParams{SandboxMode: Bool(true)}) {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 2 || m.Calls()[1].Query["sandbox_mode"] != "true" || m.Calls()[1].Query["page"] != "2" {
		t.Fatalf("count %d, second query %v", count, m.Calls()[1].Query)
	}
}
