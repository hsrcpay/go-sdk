package hsrcpay

import (
	"encoding/json"
	"errors"
	"testing"
)

const routingPolicyFixture = `{
  "object": "routing_policy", "id": "rpol_1", "account_id": "acc_1", "version": 3, "status": "active", "layout": null,
  "created_by": "usr_1", "created_at": "2026-01-01T00:00:00.000Z",
  "rules": [
    {"object": "routing_policy_rule", "id": "rpr_1", "priority": 1,
     "when": {"methodKinds": ["card"], "currencies": ["TRY"], "amountMinor": {"min": "1000", "max": "500000"}, "cardCountries": ["TR"]},
     "then": {"configIds": ["ppc_1", "ppc_2"], "strategy": "weighted", "weights": {"ppc_1": 70, "ppc_2": 30}}},
    {"object": "routing_policy_rule", "id": "rpr_2", "priority": 2, "when": {}, "then": {"configIds": ["ppc_3"], "strategy": "ordered"}}
  ]
}`

const routingSimulationFixture = `{
  "policy_source": "candidate", "routing_origin": "policy",
  "steps": [{"configId": "ppc_1", "providerIdentifier": "iyzico", "family": "iyzico", "methodKey": "card:visa", "operation": "sale",
    "captureMode": "native", "customerAction": "three_ds", "cardFlow": "three_ds", "installments": null,
    "estimatedCostMinor": null, "definitionHash": "def_1", "timeout": 30000}],
  "rejected": [{"configId": "ppc_3", "reason": "currency_unsupported"}],
  "warnings": []
}`

func TestRoutingPolicyGet(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, routingPolicyFixture)), okReply(nil))
	client, _ := newTestClient(t, m)

	policy, err := client.RoutingPolicy.Get(ctx(), &RoutingPolicyRetrieveParams{AccountID: String("acc_1")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/routing-policy", map[string]string{"account_id": "acc_1"})
	rule := policy.Rules[0]
	if policy.Version != 3 || policy.Status != RoutingPolicyStatusActive || string(policy.Layout) != "null" ||
		*rule.When.AmountMinor.Min != "1000" || rule.Then.Strategy != RoutingPolicyStrategyWeighted || rule.Then.Weights["ppc_1"] != 70 {
		t.Fatalf("policy %+v", policy)
	}
	if policy.Rules[1].When.MethodKinds != nil || policy.Rules[1].Then.ConfigIDs[0] != "ppc_3" {
		t.Fatalf("catch-all %+v", policy.Rules[1])
	}

	policy, err = client.RoutingPolicy.Get(ctx(), nil)
	if err != nil || policy != nil {
		t.Fatalf("autopilot returns nil, nil: %+v %v", policy, err)
	}
}

func TestRoutingPolicySave(t *testing.T) {
	saved := map[string]any{
		"policy":   mustJSON(t, routingPolicyFixture),
		"warnings": []any{map[string]any{"path": "rules[1].when", "code": "catch_all_not_last", "message": "A catch-all rule hides the rules after it"}},
	}
	m := newMockServer(t, okReply(saved))
	client, _ := newTestClient(t, m)

	result, err := client.RoutingPolicy.Save(ctx(), &RoutingPolicySaveParams{
		AccountID: String("acc_1"),
		Rules: []RoutingPolicyRuleParams{
			{
				When: &RoutingPolicyConditionsParams{
					MethodKinds: []PreferredMethodKind{PreferredMethodKindCard}, Currencies: []Currency{CurrencyTRY},
					AmountMinor:   &RoutingPolicyAmountRangeParams{Min: Int64(1000)},
					CardCountries: []RoutingPolicyCountry{RoutingPolicyCountryTR},
					BinRanges:     []RoutingPolicyBinRange{{From: "411111", To: "411199"}},
				},
				Then: RoutingPolicyTargetParams{ConfigIDs: []string{"ppc_1", "ppc_2"}, Strategy: RoutingPolicyStrategyWeighted, Weights: map[string]float64{"ppc_1": 70}},
			},
			{Then: RoutingPolicyTargetParams{ConfigIDs: []string{"ppc_3"}, Strategy: RoutingPolicyStrategyOrdered}},
		},
		Layout: map[string]any{"nodes": []any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "PUT", "/v1/routing-policy", map[string]string{"account_id": "acc_1"})
	var body struct {
		AccountID *string          `json:"account_id"`
		Rules     []map[string]any `json:"rules"`
		Layout    map[string]any   `json:"layout"`
	}
	if err := json.Unmarshal(call.Body, &body); err != nil {
		t.Fatal(err)
	}
	when := body.Rules[0]["when"].(map[string]any)
	if body.AccountID != nil || len(body.Rules) != 2 || when["amountMinor"].(map[string]any)["min"] != float64(1000) || body.Layout == nil {
		t.Fatalf("body %s", call.Body)
	}
	if _, sent := body.Rules[1]["when"]; sent {
		t.Fatal("a catch-all rule leaves out when")
	}
	if result.Policy.ID != "rpol_1" || result.Warnings[0].Code != "catch_all_not_last" {
		t.Fatalf("result %+v", result)
	}

	// An empty rule list is still sent as [].
	if _, err := client.RoutingPolicy.Save(ctx(), &RoutingPolicySaveParams{}); err != nil {
		t.Fatal(err)
	}
	if string(m.Last().Body) != `{"rules":[]}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	_, err = client.RoutingPolicy.Save(ctx(), &RoutingPolicySaveParams{Rules: []RoutingPolicyRuleParams{
		{When: &RoutingPolicyConditionsParams{Currencies: []Currency{"JPY"}, CardCountries: []RoutingPolicyCountry{"DE"}, AmountMinor: &RoutingPolicyAmountRangeParams{Max: Int64(-1)}},
			Then: RoutingPolicyTargetParams{Strategy: "random", Weights: map[string]float64{"b": -1, "a": -2}}},
	}})
	expectIssues(t, err, "rules.0.when.currencies.0", "rules.0.when.cardCountries.0", "rules.0.when.amountMinor.max",
		"rules.0.then.configIds", "rules.0.then.strategy", "rules.0.then.weights.a", "rules.0.then.weights.b")
	var valErr *ValidationError
	if !errors.As(err, &valErr) {
		t.Fatal(err)
	}
	last := valErr.Issues[len(valErr.Issues)-2:]
	if last[0].Path != "rules.0.then.weights.a" || last[1].Path != "rules.0.then.weights.b" {
		t.Fatalf("weight issues are ordered: %v", last)
	}
}

func TestRoutingPolicySaveIsSentOnce(t *testing.T) {
	m := newMockServer(t, errReply(503, "down", nil), okReply(map[string]any{"policy": mustJSON(t, routingPolicyFixture), "warnings": []any{}}))
	client, _ := newTestClient(t, m)
	if _, err := client.RoutingPolicy.Save(ctx(), &RoutingPolicySaveParams{}); !IsKind(err, ErrorKindServer) {
		t.Fatalf("want the 503, got %v", err)
	}
	if len(m.Calls()) != 1 {
		t.Fatalf("save is sent once, got %d calls", len(m.Calls()))
	}
	if _, err := client.RoutingPolicy.Save(ctx(), &RoutingPolicySaveParams{}, WithMaxRetries(1)); err != nil {
		t.Fatal(err)
	}
	if len(m.Calls()) != 2 {
		t.Fatalf("WithMaxRetries opts in, got %d calls", len(m.Calls()))
	}

	// Disable is a DELETE and keeps the default retries.
	m2 := newMockServer(t, errReply(503, "down", nil), okReply(map[string]any{"disabled": true, "policy_id": nil, "version": nil}))
	client2, _ := newTestClient(t, m2)
	disabled, err := client2.RoutingPolicy.Disable(ctx(), &RoutingPolicyDisableParams{AccountID: String("acc_1")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m2.Last(), "DELETE", "/v1/routing-policy", map[string]string{"account_id": "acc_1"})
	if len(m2.Calls()) != 2 || !disabled.Disabled || disabled.PolicyID != nil || disabled.Version != nil || m2.Last().Body != nil {
		t.Fatalf("disable %+v, %d calls", disabled, len(m2.Calls()))
	}
}

func TestRoutingPolicySimulate(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, routingSimulationFixture)))
	client, _ := newTestClient(t, m)

	sim, err := client.RoutingPolicy.Simulate(ctx(), &RoutingPolicySimulateParams{
		AccountID: String("acc_1"),
		Sample: RoutingSimulationSample{
			AmountMinor: 2500, Currency: CurrencyTRY,
			Method:      CardSampleMethod(RoutingSampleCard{Brand: RoutingSampleCardNetworkVisa, Country: Ptr(RoutingPolicyCountryTR), Bin: String("411111")}),
			Preferences: &RoutingSimulationPreferences{CardAuthentication: Ptr(CardAuthenticationOff), ConfigIDs: []string{"ppc_1"}},
			Seed:        Int64(7),
		},
		Rules: []RoutingPolicyRuleParams{},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/routing-policy/simulate", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	sample := body["sample"].(map[string]any)
	method := sample["method"].(map[string]any)
	if _, leaked := body["account_id"]; leaked || method["kind"] != "card" || method["brand"] != "visa" || method["bin"] != "411111" || len(method) != 4 {
		t.Fatalf("body %v", body)
	}
	if sample["preferences"].(map[string]any)["card_authentication"] != "off" || sample["seed"] != float64(7) || sample["amount_minor"] != float64(2500) {
		t.Fatalf("sample %v", sample)
	}
	if rules, ok := body["rules"].([]any); !ok || len(rules) != 0 {
		t.Fatalf("an empty candidate list is sent as []: %v", body["rules"])
	}
	if sim.PolicySource != RoutingPolicySourceCandidate || sim.RoutingOrigin != RoutingSimulationOriginPolicy ||
		sim.Steps[0].EstimatedCostMinor != nil || sim.Rejected[0].ConfigID != "ppc_3" || len(sim.Warnings) != 0 {
		t.Fatalf("simulation %+v", sim)
	}

	// nil Rules runs the active policy: the key is left out.
	if _, err := client.RoutingPolicy.Simulate(ctx(), &RoutingPolicySimulateParams{Sample: RoutingSimulationSample{
		AmountMinor: 100, Currency: CurrencyUSD, Method: MethodKeySampleMethod(PreferredMethodKindWallet, "wallet:cash_app_pay"),
	}}); err != nil {
		t.Fatal(err)
	}
	if string(m.Last().Body) != `{"sample":{"amount_minor":100,"currency":"USD","method":{"kind":"wallet","method_key":"wallet:cash_app_pay"}}}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	raw, err := json.Marshal(CryptoSampleMethod("usdc", "solana"))
	if err != nil || string(raw) != `{"kind":"crypto","asset":"usdc","network":"solana"}` {
		t.Fatalf("crypto %s %v", raw, err)
	}

	_, err = client.RoutingPolicy.Simulate(ctx(), &RoutingPolicySimulateParams{Sample: RoutingSimulationSample{
		AmountMinor: -1, Currency: "JPY", Seed: Int64(1 << 33), Installments: Int(0),
		Method: CardSampleMethod(RoutingSampleCard{Brand: "visa", Bin: String("41a")}),
	}})
	expectIssues(t, err, "sample.amount_minor", "sample.currency", "sample.seed", "sample.installments", "sample.method.bin")
	_, err = client.RoutingPolicy.Simulate(ctx(), &RoutingPolicySimulateParams{Sample: RoutingSimulationSample{
		AmountMinor: 1, Currency: CurrencyUSD, Method: CryptoSampleMethod("USDC", "sol-ana"),
	}})
	expectIssues(t, err, "sample.method.asset", "sample.method.network")
	_, err = client.RoutingPolicy.Simulate(ctx(), &RoutingPolicySimulateParams{Sample: RoutingSimulationSample{AmountMinor: 1, Currency: CurrencyUSD}})
	expectIssues(t, err, "sample.method")
	_, err = client.RoutingPolicy.Simulate(ctx(), &RoutingPolicySimulateParams{Sample: RoutingSimulationSample{
		AmountMinor: 1, Currency: CurrencyUSD, Method: MethodKeySampleMethod(PreferredMethodKindCard, ""),
	}})
	expectIssues(t, err, "sample.method.kind", "sample.method.method_key")
}

func TestRoutingPolicyVersions(t *testing.T) {
	version := mustJSON(t, `{"object": "routing_policy_version", "id": "rpol_1", "version": 3, "status": "active",
	  "created_by": "usr_1", "created_at": "2026-01-01T00:00:00.000Z", "rule_count": 2}`)
	m := newMockServer(t, pageReply([]any{version}, nil), okReply(mustJSON(t, routingPolicyFixture)))
	client, _ := newTestClient(t, m)

	var versions []RoutingPolicyVersion
	for v, err := range client.RoutingPolicy.Versions.ListAutoPaging(ctx(), &RoutingPolicyVersionListParams{AccountID: String("acc_1")}) {
		if err != nil {
			t.Fatal(err)
		}
		versions = append(versions, v)
	}
	expectCall(t, m.Last(), "GET", "/v1/routing-policy/versions", map[string]string{"account_id": "acc_1", "page": "1"})
	if len(versions) != 1 || versions[0].RuleCount != 2 || *versions[0].CreatedBy != "usr_1" {
		t.Fatalf("versions %+v", versions)
	}

	policy, err := client.RoutingPolicy.Versions.Get(ctx(), "rpol_1", nil)
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/routing-policy/versions/rpol_1", map[string]string{})
	if len(policy.Rules) != 2 {
		t.Fatalf("policy %+v", policy)
	}

	_, err = client.RoutingPolicy.Versions.List(ctx(), &RoutingPolicyVersionListParams{PageParams: PageParams{Page: Int(0)}})
	expectIssues(t, err, "page")
}
