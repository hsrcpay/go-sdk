package hsrcpay

import (
	"encoding/json"
	"testing"
)

const featuresFeatureFixture = `{
  "id": "feat_1", "account_id": "acc_1", "lookup_key": "seats", "name": "Seats", "description": null,
  "type": "capacity", "aggregation": "max", "config_kind": null, "allowed_values": null, "unit_label": "seat",
  "meter_id": null, "status": "active", "metadata": {}, "created_at": "2026-01-01T00:00:00.000Z",
  "updated_at": "2026-01-01T00:00:00.000Z", "future_field": true
}`

func billingCatalogValidationPaths(t *testing.T, err error) map[string]bool {
	t.Helper()
	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("want ValidationError, got %v", err)
	}
	paths := map[string]bool{}
	for _, issue := range valErr.Issues {
		paths[issue.Path] = true
	}
	return paths
}

func billingCatalogExpectPaths(t *testing.T, err error, want ...string) {
	t.Helper()
	paths := billingCatalogValidationPaths(t, err)
	for _, p := range want {
		if !paths[p] {
			t.Errorf("missing issue for %s in %v", p, err)
		}
	}
}

func TestFeaturesCreate(t *testing.T) {
	m := newMockServer(t, reply{status: 201, body: string(billingCatalogMarshal(t, map[string]any{"data": mustJSON(t, featuresFeatureFixture)}))})
	client, _ := newTestClient(t, m)
	feature, err := client.Features.Create(ctx(), &FeatureCreateParams{
		AccountID: String("acc_1"), LookupKey: "seats", Name: "Seats", Type: FeatureTypeCapacity, UnitLabel: String("seat"),
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/features", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if _, leaked := body["account_id"]; leaked {
		t.Fatal("account_id belongs in the query")
	}
	if body["lookup_key"] != "seats" || body["type"] != "capacity" || body["unit_label"] != "seat" || len(body) != 4 {
		t.Fatalf("body %v", body)
	}
	if feature.ID != "feat_1" || feature.Type != FeatureTypeCapacity || feature.Aggregation != FeatureAggregationMax ||
		feature.Description != nil || feature.ConfigKind != nil || *feature.UnitLabel != "seat" || feature.CreatedAt.IsZero() {
		t.Fatalf("decoded %+v", feature)
	}
}

func billingCatalogMarshal(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFeaturesCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Features.Create(ctx(), &FeatureCreateParams{
		LookupKey: "Seats", Type: "seat", Aggregation: Ptr(FeatureAggregation("avg")),
		AllowedValues: []any{"a", map[string]any{}}, UnitLabel: String(""), MeterID: String(""),
	})
	billingCatalogExpectPaths(t, err, "lookup_key", "name", "type", "aggregation", "allowed_values.1", "unit_label", "meter_id")
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestFeaturesReadUpdateArchive(t *testing.T) {
	m := newMockServer(t,
		okReply(mustJSON(t, featuresFeatureFixture)),
		pageReply([]any{mustJSON(t, featuresFeatureFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1}),
		pageReply([]any{mustJSON(t, featuresFeatureFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1, "page": 2}),
		okReply(mustJSON(t, featuresFeatureFixture)),
		okReply(mustJSON(t, featuresFeatureFixture)),
	)
	client, _ := newTestClient(t, m)

	if _, err := client.Features.Get(ctx(), "feat_1", &FeatureScopeParams{AccountID: String("acc_1")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/features/feat_1", map[string]string{"account_id": "acc_1"})

	count := 0
	for feature, err := range client.Features.ListAutoPaging(ctx(), &FeatureListParams{
		Status: Ptr(FeatureStatusArchived), Type: Ptr(FeatureTypeCapacity), PageParams: PageParams{Limit: Int(1)},
	}) {
		if err != nil {
			t.Fatal(err)
		}
		if feature.ID != "feat_1" {
			t.Fatalf("feature %+v", feature)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("got %d features", count)
	}
	calls := m.Calls()
	expectCall(t, calls[1], "GET", "/v1/features", map[string]string{"status": "archived", "type": "capacity", "limit": "1", "page": "1"})
	expectCall(t, calls[2], "GET", "/v1/features", map[string]string{"status": "archived", "type": "capacity", "limit": "1", "page": "2"})

	_, err := client.Features.Update(ctx(), "feat_1", &FeatureUpdateParams{
		AccountID: String("acc_1"), Name: String("Users"), Description: Null[string](),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/features/feat_1", map[string]string{"account_id": "acc_1"})
	if string(m.Last().Body) != `{"name":"Users","description":null}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	if _, err := client.Features.Archive(ctx(), "feat_1", nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/features/feat_1/archive", map[string]string{})
	if m.Last().Body != nil {
		t.Fatalf("archive sends no body, got %s", m.Last().Body)
	}
	if len(m.Calls()) != 5 {
		t.Fatal("POST is sent once")
	}
}

func TestFeaturesUpdateImmutableField(t *testing.T) {
	m := newMockServer(t, reply{status: 400, body: `{"code":"immutable_field","field":"type"}`})
	client, _ := newTestClient(t, m)
	_, err := client.Features.Update(ctx(), "feat_1", &FeatureUpdateParams{Type: Ptr(FeatureTypeMetered)})
	if Classify(err).ErrorCode != "immutable_field" {
		t.Fatalf("got %v", err)
	}
	_, err = client.Features.Update(ctx(), "feat_1", &FeatureUpdateParams{Name: String(""), MeterID: Value("")})
	billingCatalogExpectPaths(t, err, "name", "meter_id")
}

func TestEntitlementValueJSON(t *testing.T) {
	cases := map[string]EntitlementValue{
		`{"type":"boolean"}`:                                                      BooleanEntitlement(),
		`{"type":"config","value":false}`:                                         ConfigEntitlement(false),
		`{"type":"capacity","limit":5}`:                                           CapacityEntitlement(5),
		`{"type":"capacity","limit":"unlimited"}`:                                 UnlimitedCapacityEntitlement(),
		`{"type":"metered","limit":"1000.5","period":"month","on_exceed":"bill"}`: MeteredEntitlement("1000.5", EntitlementPeriodMonth, MeteredOnExceedBill),
		`{"type":"rate","limit":10,"window":"second"}`:                            RateEntitlement(10, RateWindowSecond),
		`{"type":"credit","amount":"100","grant":"once"}`:                         CreditEntitlement("100", CreditGrantOnce),
	}
	for want, value := range cases {
		raw, err := json.Marshal(value)
		if err != nil || string(raw) != want {
			t.Errorf("marshal %+v: %s %v, want %s", value, raw, err, want)
		}
		var back EntitlementValue
		if err := json.Unmarshal([]byte(want), &back); err != nil {
			t.Fatal(err)
		}
		again, _ := json.Marshal(back)
		if string(again) != want {
			t.Errorf("round trip %s -> %s", want, again)
		}
		var v validation
		back.validateAt(&v, "value")
		if len(v.issues) != 0 {
			t.Errorf("%s: unexpected issues %v", want, v.issues)
		}
	}
	var metered EntitlementValue
	if err := json.Unmarshal([]byte(`{"type":"metered","limit":"unlimited","period":"day","on_exceed":"block","warn_at":["80"]}`), &metered); err != nil {
		t.Fatal(err)
	}
	if !metered.Limit.Unlimited || metered.Limit.String() != "unlimited" || metered.WarnAt[0] != "80" {
		t.Fatalf("metered %+v", metered)
	}
}

func TestEntitlementValueValidation(t *testing.T) {
	bad := []struct {
		value EntitlementValue
		paths []string
	}{
		{EntitlementValue{}, []string{"v.type"}},
		{EntitlementValue{Type: "seat"}, []string{"v.type"}},
		{EntitlementValue{Type: FeatureTypeBoolean, Limit: CountLimit(1)}, []string{"v.limit"}},
		{EntitlementValue{Type: FeatureTypeConfig, Value: map[string]any{}}, []string{"v.value"}},
		{EntitlementValue{Type: FeatureTypeCapacity, Limit: DecimalLimit("1.5")}, []string{"v.limit"}},
		{CapacityEntitlement(-1), []string{"v.limit"}},
		{EntitlementValue{Type: FeatureTypeMetered, Limit: CountLimit(5), WarnAt: []string{"-1"}}, []string{"v.limit", "v.period", "v.on_exceed", "v.warn_at.0"}},
		{EntitlementValue{Type: FeatureTypeRate, Limit: UnlimitedLimit(), Burst: Int64(-1)}, []string{"v.limit", "v.window", "v.burst"}},
		{EntitlementValue{Type: FeatureTypeCredit, Amount: String("1.0000000001"), ExpiresAfterDays: Int64(0), Rollover: &CreditRollover{Enabled: true, Max: String("x")}}, []string{"v.amount", "v.grant", "v.expires_after_days", "v.rollover.max"}},
	}
	for _, c := range bad {
		var v validation
		c.value.validateAt(&v, "v")
		billingCatalogExpectPaths(t, v.err("value"), c.paths...)
	}
}
