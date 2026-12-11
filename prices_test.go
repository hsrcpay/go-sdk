package hsrcpay

import (
	"strings"
	"testing"
)

const pricesPriceFixture = `{
  "object": "price", "id": "price_1", "product_id": "prod_1", "lookup_key": "pro-monthly", "name": "Pro monthly",
  "description": null, "status": "active", "active": true, "type": "recurring", "interval": "month",
  "interval_count": 1,
  "recurring": {"interval": "month", "interval_count": 1, "usage_type": "licensed", "trial_period_days": null},
  "amount": 2900, "currency": "USD", "tax_behavior": "unspecified", "billing_scheme": "per_unit",
  "usage_type": "licensed", "meter_id": null, "tiers_mode": null, "tiers": null, "custom_unit_amount": null,
  "transform_quantity": null, "trial_period_days": null, "metadata": {}, "archived_at": null,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const pricesTieredFixture = `{
  "object": "price", "id": "price_2", "product_id": "prod_1", "lookup_key": "api", "name": "API",
  "description": "Per call", "status": "archived", "active": false, "type": "one_time", "interval": null,
  "interval_count": 1, "recurring": null, "amount": 0, "currency": "EUR", "tax_behavior": "exclude",
  "billing_scheme": "tiered", "usage_type": "licensed", "meter_id": null, "tiers_mode": "graduated",
  "tiers": [{"up_to": 10, "unit_amount": 100, "flat_amount": null}, {"up_to": null, "unit_amount": 50, "flat_amount": 500}],
  "custom_unit_amount": {"minimum": 100, "maximum": null, "preset": null},
  "transform_quantity": {"divide_by": 10, "round": "up"}, "trial_period_days": null, "metadata": {"k": "v"},
  "archived_at": "2026-02-01T00:00:00.000Z", "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

func TestPricesAccountReads(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, pricesPriceFixture), mustJSON(t, pricesTieredFixture)}, nil),
		okReply(mustJSON(t, pricesTieredFixture)),
	)
	client, _ := newTestClient(t, m)

	var ids []string
	for price, err := range client.Prices.ListAutoPaging(ctx(), &PriceListParams{
		LookupKeys: []string{"pro-monthly", "api"}, Currency: Ptr(CurrencyUSD), ProductID: String("prod_1"),
	}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, price.ID)
	}
	if strings.Join(ids, ",") != "price_1,price_2" {
		t.Fatalf("ids %v", ids)
	}
	expectCall(t, m.Calls()[0], "GET", "/v1/prices", map[string]string{
		"lookup_keys": "pro-monthly,api", "currency": "USD", "product_id": "prod_1", "page": "1",
	})

	price, err := client.Prices.Get(ctx(), "price_2")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/prices/price_2", map[string]string{})
	if price.Recurring != nil || price.Interval != nil || *price.TiersMode != PriceTiersModeGraduated ||
		*price.Tiers[0].UpTo != 10 || price.Tiers[1].UpTo != nil || *price.Tiers[1].FlatAmount != 500 ||
		*price.CustomUnitAmount.Minimum != 100 || price.TransformQuantity.Round != PriceTransformQuantityRoundUp ||
		price.ArchivedAt == nil || price.Currency != CurrencyEUR || price.Status != PriceStatusArchived {
		t.Fatalf("decoded %+v", price)
	}

	keys := make([]string, 11)
	for i := range keys {
		keys[i] = "k"
	}
	keys[3] = ""
	_, err = client.Prices.List(ctx(), &PriceListParams{LookupKeys: keys, Status: Ptr(PriceStatus("gone"))})
	billingCatalogExpectPaths(t, err, "lookup_keys", "lookup_keys.3", "status")
}

func TestProductPrices(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, pricesPriceFixture)}, nil),
		reply{status: 201, body: string(billingCatalogMarshal(t, map[string]any{"data": mustJSON(t, pricesPriceFixture)}))},
		okReply(mustJSON(t, pricesPriceFixture)),
		okReply(mustJSON(t, pricesPriceFixture)),
		okReply(mustJSON(t, pricesPriceFixture)),
	)
	client, _ := newTestClient(t, m)

	page, err := client.Products.Prices.List(ctx(), "prod_1", &ProductPriceListParams{Type: Ptr(PriceTypeRecurring)})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/products/prod_1/prices", map[string]string{"type": "recurring"})
	price := page.Data[0]
	if price.Recurring.UsageType != PriceUsageTypeLicensed || price.Amount != 2900 || price.Interval == nil || *price.Interval != PriceIntervalMonth {
		t.Fatalf("decoded %+v", price)
	}

	_, err = client.Products.Prices.Create(ctx(), "prod_1", &PriceCreateParams{
		PriceDraft: PriceDraft{
			Type: PriceTypeOneTime, Currency: CurrencyUSD, BillingScheme: Ptr(PriceBillingSchemeTiered),
			TiersMode: Ptr(PriceTiersModeVolume),
			Tiers:     []PriceTierInput{{UpTo: Int64(10), UnitAmount: Int64(100)}, {UpTo: nil, UnitAmount: Int64(50)}},
			Metadata:  Metadata{"plan": "pro"},
		},
		SetAsDefault: Bool(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/products/prod_1/prices", map[string]string{})
	body := m.Last().JSON(t)
	tiers := body["tiers"].([]any)
	last := tiers[1].(map[string]any)
	if body["set_as_default"] != true || body["type"] != "one_time" || body["currency"] != "USD" || len(tiers) != 2 {
		t.Fatalf("body %v", body)
	}
	if upTo, sent := last["up_to"]; !sent || upTo != nil {
		t.Fatalf("up_to is always sent, null for the last tier: %v", last)
	}
	if _, sent := last["flat_amount"]; sent {
		t.Fatal("unset tier amounts are left out")
	}
	if _, sent := body["amount"]; sent {
		t.Fatal("unset amount is left out")
	}

	if _, err := client.Products.Prices.Get(ctx(), "prod_1", "price_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/products/prod_1/prices/price_1", map[string]string{})

	_, err = client.Products.Prices.Update(ctx(), "prod_1", "price_1", &PriceUpdateParams{
		Name: String("Pro"), Description: Null[string](), TaxBehavior: Ptr(TaxBehaviorInclude),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PUT", "/v1/products/prod_1/prices/price_1", nil)
	if string(m.Last().Body) != `{"name":"Pro","description":null,"tax_behavior":"include"}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	if _, err := client.Products.Prices.UpdateStatus(ctx(), "prod_1", "price_1", PriceStatusArchived); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/products/prod_1/prices/price_1/status", nil)
	if string(m.Last().Body) != `{"status":"archived"}` {
		t.Fatalf("body %s", m.Last().Body)
	}
}

func TestProductPricesValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	meta := Metadata{"nested": map[string]any{}, strings.Repeat("k", 41): 1, "long": strings.Repeat("x", 501)}
	_, err := client.Products.Prices.Create(ctx(), "prod_1", &PriceCreateParams{PriceDraft: PriceDraft{
		Status: Ptr(PriceStatusArchived), Interval: Ptr(PriceInterval("decade")), Currency: "JPY",
		MeterID: String(""), TransformQuantity: &PriceTransformQuantityInput{DivideBy: 2}, Metadata: meta,
	}})
	billingCatalogExpectPaths(t, err, "status", "type", "interval", "currency", "meter_id", "transform_quantity.round",
		"metadata.nested", "metadata."+strings.Repeat("k", 41), "metadata.long")

	_, err = client.Products.Prices.Update(ctx(), "prod_1", "price_1", &PriceUpdateParams{TaxBehavior: Ptr(TaxBehavior("x")), MeterID: Value("")})
	billingCatalogExpectPaths(t, err, "tax_behavior", "meter_id")

	_, err = client.Products.Prices.UpdateStatus(ctx(), "prod_1", "price_1", "")
	billingCatalogExpectPaths(t, err, "status")

	_, err = client.Products.Prices.List(ctx(), "prod_1", &ProductPriceListParams{PageParams: PageParams{Page: Int(0)}})
	billingCatalogExpectPaths(t, err, "page")
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}
