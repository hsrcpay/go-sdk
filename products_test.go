package hsrcpay

import (
	"strings"
	"testing"
)

func productsProductFixture(t *testing.T) map[string]any {
	t.Helper()
	product := mustJSON(t, `{
  "object": "product", "id": "prod_1", "account_id": "acc_1", "lookup_key": "pro", "name": "Pro plan",
  "description": null, "status": "active", "active": true, "type": "good", "category": null,
  "images": ["https://cdn.example.com/a.png"], "marketing_features": [{"name": "Fast"}],
  "package_dimensions": {"height": 1.5, "length": 2, "weight": 0.25, "width": 3}, "shippable": true,
  "statement_descriptor": null, "tax_code": null, "unit_label": null, "entitlement_priority": 0, "url": null,
  "default_price_id": "price_1", "metadata": {}, "archived_at": null,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`)
	product["default_price"] = mustJSON(t, pricesPriceFixture)
	product["prices"] = []any{mustJSON(t, pricesPriceFixture)}
	return product
}

const productFeatureFixture = `{
  "id": "pf_1", "account_id": "acc_1", "product_id": "prod_1", "price_id": null, "feature_id": "feat_1",
  "value": {"type": "capacity", "limit": 5}, "created_at": "2026-01-01T00:00:00.000Z",
  "updated_at": "2026-01-01T00:00:00.000Z"
}`

func TestProductsCreate(t *testing.T) {
	m := newMockServer(t, reply{status: 201, body: string(billingCatalogMarshal(t, map[string]any{"data": productsProductFixture(t)}))})
	client, _ := newTestClient(t, m)
	product, err := client.Products.Create(ctx(), &ProductCreateParams{
		AccountID: String("acc_1"), Name: "Pro plan", Type: Ptr(ProductTypeGood), Images: []string{"https://cdn.example.com/a.png"},
		DefaultPriceData: &PriceDraft{Type: PriceTypeRecurring, Currency: CurrencyUSD, Interval: Ptr(PriceIntervalMonth), Amount: Int64(2900)},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/products", map[string]string{})
	body := call.JSON(t)
	if body["account_id"] != "acc_1" {
		t.Fatalf("account_id is part of the body: %v", body)
	}
	draft := body["default_price_data"].(map[string]any)
	if draft["amount"] != float64(2900) || draft["interval"] != "month" || body["type"] != "good" {
		t.Fatalf("body %v", body)
	}
	if _, sent := body["description"]; sent {
		t.Fatal("unset optional fields are left out")
	}
	if product.DefaultPrice == nil || product.DefaultPrice.ID != "price_1" || len(product.Prices) != 1 ||
		product.PackageDimensions.Height != 1.5 || !*product.Shippable || product.MarketingFeatures[0].Name != "Fast" ||
		product.Type != ProductTypeGood || product.Description != nil {
		t.Fatalf("decoded %+v", product)
	}
}

func TestProductsCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Products.Create(ctx(), &ProductCreateParams{
		Status: Ptr(ProductStatusArchived), Type: Ptr(ProductType("digital")),
		Images:              []string{"http://a.example/x.png", "https://user:pw@a.example/x.png", "a", "b", "c", "d", "e", "f", "g"},
		MarketingFeatures:   make([]ProductMarketingFeature, 16),
		StatementDescriptor: String("abc"), UnitLabel: String(strings.Repeat("u", 13)),
		DefaultPriceData: &PriceDraft{Currency: CurrencyUSD},
	})
	billingCatalogExpectPaths(t, err, "name", "status", "type", "images", "images.0", "images.1", "marketing_features",
		"statement_descriptor", "unit_label", "default_price_data.type")
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestProductsReadUpdateDelete(t *testing.T) {
	m := newMockServer(t,
		okReply(productsProductFixture(t)),
		okReply(mustJSON(t, `{"object": "product_usage", "product_id": "prod_1", "prices": 1, "payments": 3, "charges": 0,
		  "checkout_session_line_items": 0, "payment_link_line_items": 0, "invoice_line_items": 2, "deletable": false}`)),
		pageReply([]any{productsProductFixture(t)}, map[string]int{"total": 3, "pages": 3, "limit": 1}),
		okReply(productsProductFixture(t)),
		okReply(productsProductFixture(t)),
		okReply(map[string]any{"success": true}),
	)
	client, _ := newTestClient(t, m)

	if _, err := client.Products.Get(ctx(), "prod_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/products/prod_1", map[string]string{})

	usage, err := client.Products.Usage(ctx(), "prod_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/products/prod_1/usage", map[string]string{})
	if usage.Payments != 3 || usage.InvoiceLineItems != 2 || usage.Deletable {
		t.Fatalf("usage %+v", usage)
	}

	page, err := client.Products.List(ctx(), &ProductListParams{
		Query: String("pro"), Status: Ptr(ProductStatusActive), Category: String(""), PageParams: PageParams{Limit: Int(1)},
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/products", map[string]string{"query": "pro", "status": "active", "limit": "1"})
	if !page.HasMore() || page.Total != 3 {
		t.Fatalf("page %+v", page)
	}

	_, err = client.Products.Update(ctx(), "prod_1", &ProductUpdateParams{
		Name: String("Pro"), DefaultPriceID: Null[string](), Images: []string{}, Shippable: Value(false),
		PackageDimensions: Value(PackageDimensions{Height: 1, Length: 1, Weight: 1, Width: 1}),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PUT", "/v1/products/prod_1", nil)
	want := `{"name":"Pro","default_price_id":null,"images":[],"package_dimensions":{"height":1,"length":1,"weight":1,"width":1},"shippable":false}`
	if string(m.Last().Body) != want {
		t.Fatalf("body %s", m.Last().Body)
	}

	if _, err := client.Products.UpdateStatus(ctx(), "prod_1", ProductStatusInactive); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/products/prod_1/status", nil)
	if string(m.Last().Body) != `{"status":"inactive"}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	result, err := client.Products.Delete(ctx(), "prod_1")
	if err != nil || !result.Success {
		t.Fatalf("delete %+v %v", result, err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/products/prod_1", nil)
	if m.Last().Body != nil {
		t.Fatal("delete sends no body")
	}

	_, err = client.Products.Update(ctx(), "prod_1", &ProductUpdateParams{StatementDescriptor: Value("ab"), Metadata: Metadata{"x": []any{}}})
	billingCatalogExpectPaths(t, err, "statement_descriptor", "metadata.x")
	_, err = client.Products.UpdateStatus(ctx(), "prod_1", "deleted")
	billingCatalogExpectPaths(t, err, "status")
}

func TestProductsUpdateRetriesLikeEveryPut(t *testing.T) {
	m := newMockServer(t, errReply(503, "unavailable", nil), okReply(productsProductFixture(t)))
	client, _ := newTestClient(t, m)
	if _, err := client.Products.Update(ctx(), "prod_1", &ProductUpdateParams{Name: String("Pro")}); err != nil {
		t.Fatal(err)
	}
	if len(m.Calls()) != 2 {
		t.Fatalf("PUT is retried, got %d calls", len(m.Calls()))
	}
}

func TestProductFeatures(t *testing.T) {
	m := newMockServer(t,
		okReply([]any{mustJSON(t, productFeatureFixture)}),
		okReply(mustJSON(t, productFeatureFixture)),
		okReply(nil),
	)
	client, _ := newTestClient(t, m)

	features, err := client.Products.Features.List(ctx(), "prod_1", &ProductFeatureListParams{AccountID: String("acc_1")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/products/prod_1/features", map[string]string{"account_id": "acc_1"})
	if len(features) != 1 || features[0].PriceID != nil || *features[0].Value.Limit.Count != 5 {
		t.Fatalf("decoded %+v", features)
	}

	value := MeteredEntitlement("1000", EntitlementPeriodMonth, MeteredOnExceedBill)
	value.OveragePriceID = String("price_over")
	_, err = client.Products.Features.Set(ctx(), "prod_1", "feat_1", &ProductFeatureSetParams{
		AccountID: String("acc_1"), PriceID: String("price_1"), Value: value,
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PUT", "/v1/products/prod_1/features/feat_1", map[string]string{"account_id": "acc_1"})
	want := `{"price_id":"price_1","value":{"type":"metered","limit":"1000","period":"month","on_exceed":"bill","overage_price_id":"price_over"}}`
	if string(m.Last().Body) != want {
		t.Fatalf("body %s", m.Last().Body)
	}

	if err := client.Products.Features.Remove(ctx(), "prod_1", "feat_1", &ProductFeatureRemoveParams{PriceID: String("price_1")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/products/prod_1/features/feat_1", map[string]string{"price_id": "price_1"})

	_, err = client.Products.Features.Set(ctx(), "prod_1", "feat_1", &ProductFeatureSetParams{PriceID: String(""), Value: EntitlementValue{Type: FeatureTypeRate}})
	billingCatalogExpectPaths(t, err, "price_id", "value.limit", "value.window")
	err = client.Products.Features.Remove(ctx(), "prod_1", "feat_1", &ProductFeatureRemoveParams{PriceID: String("")})
	billingCatalogExpectPaths(t, err, "price_id")
	if len(m.Calls()) != 3 {
		t.Fatal("invalid calls are not sent")
	}
}
